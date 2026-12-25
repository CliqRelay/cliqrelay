package export

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	cliqmodels "github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/services/lifecycle"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/utils"
)

// defaultHookWait stays below the worker's shutdown timeout.
const defaultHookWait = 5 * time.Second

type ExportService struct {
	guideExportsRepo interfaces.GuideExportsRepository
	guidesRepo       interfaces.GuidesRepository
	stepsRepo        interfaces.StepsRepository
	storageService   interfaces.StorageService
	presignService   interfaces.PresignService
	redisClient      *redis.Client
	bucket           string
	hooks            *interfaces.GuideExportHooks
	hookWait         time.Duration
}

func NewExportService(
	guideExportsRepo interfaces.GuideExportsRepository,
	guidesRepo interfaces.GuidesRepository,
	stepsRepo interfaces.StepsRepository,
	storageService interfaces.StorageService,
	presignService interfaces.PresignService,
	redisClient *redis.Client,
	bucket string,
	hooks *interfaces.GuideExportHooks,
) *ExportService {
	if hooks == nil {
		hooks = &interfaces.GuideExportHooks{}
	}
	return &ExportService{
		guideExportsRepo: guideExportsRepo,
		guidesRepo:       guidesRepo,
		stepsRepo:        stepsRepo,
		storageService:   storageService,
		presignService:   presignService,
		redisClient:      redisClient,
		bucket:           bucket,
		hooks:            hooks,
		hookWait:         defaultHookWait,
	}
}

func (s *ExportService) RequestExport(ctx context.Context, actorID, guideID string, format cliqmodels.ExportGuideFormat) (*uuid.UUID, error) {
	parsedGuideID, err := uuid.Parse(guideID)
	if err != nil {
		return nil, fmt.Errorf("invalid guide ID: %w", err)
	}

	export, err := s.guideExportsRepo.Create(ctx, parsedGuideID, actorID, format)
	if err != nil {
		return nil, fmt.Errorf("create export: %w", err)
	}

	if err := events.Publish(ctx, s.redisClient, events.TopicGuideExports, events.EventTypeGuideExport, &events.GuideExportPayload{
		ExportID: export.ID.String(),
		GuideID:  guideID,
		UserID:   actorID,
		Format:   format.ToString(),
	}); err != nil {
		// The row stays because Redis may have accepted the job and lost only the reply.
		return nil, fmt.Errorf("publish export event: %w", err)
	}

	s.emit(context.WithoutCancel(ctx), events.HookGuideExportRequested, s.hooks.AfterRequestedHooks(), actorID, export)

	return &export.ID, nil
}

func (s *ExportService) GetExportStatus(ctx context.Context, actorID, exportID string) (*cliqmodels.GuideExport, error) {
	parsedID, err := uuid.Parse(exportID)
	if err != nil {
		return nil, fmt.Errorf("invalid export ID: %w", err)
	}

	export, err := s.guideExportsRepo.GetByID(ctx, parsedID, actorID)
	if err != nil {
		return nil, fmt.Errorf("get export: %w", err)
	}
	if export == nil {
		return nil, nil
	}

	if export.Status == cliqmodels.ExportStatusCompleted && export.StoragePath != nil {
		downloadURL, err := s.presignService.GetURL(ctx, s.bucket, *export.StoragePath)
		if err != nil {
			slog.Error("failed to presign download URL", "export_id", exportID, "path", *export.StoragePath, "err", err)
		} else {
			export.DownloadURL = &downloadURL
		}
	}

	return export, nil
}

func (s *ExportService) GenerateExport(ctx context.Context, exportID uuid.UUID, guideID uuid.UUID, format cliqmodels.ExportGuideFormat) error {
	switch format {
	case cliqmodels.ExportGuideFormatPDF:
		return s.GeneratePDF(ctx, exportID, guideID)
	default:
		errMsg := fmt.Sprintf("unsupported export format: %s", format)
		s.markFailed(ctx, exportID, errMsg)
		return fmt.Errorf("%s", errMsg)
	}
}

func (s *ExportService) GeneratePDF(ctx context.Context, exportID uuid.UUID, guideID uuid.UUID) error {
	processing, err := s.updateStatus(ctx, exportID, cliqmodels.ExportStatusProcessing, "", "", events.HookGuideExportProcessing, s.hooks.AfterProcessingHooks())
	if err != nil {
		return fmt.Errorf("update status to processing: %w", err)
	}
	if processing == nil {
		return nil
	}

	guide, err := s.guidesRepo.GetByID(ctx, guideID.String())
	if err != nil {
		s.markFailed(ctx, exportID, fmt.Sprintf("fetch guide: %v", err))
		return fmt.Errorf("fetch guide: %w", err)
	}
	if guide == nil {
		s.markFailed(ctx, exportID, "guide not found")
		return fmt.Errorf("guide not found")
	}

	steps, err := s.stepsRepo.GetByGuideID(ctx, guideID.String())
	if err != nil {
		s.markFailed(ctx, exportID, fmt.Sprintf("fetch steps: %v", err))
		return fmt.Errorf("fetch steps: %w", err)
	}

	pdfBytes, err := GeneratePDFWithTypst(ctx, guide, steps, s.storageService, s.bucket, nil)
	if err != nil {
		s.markFailed(ctx, exportID, fmt.Sprintf("generate PDF: %v", err))
		return fmt.Errorf("generate PDF: %w", err)
	}

	storagePath := fmt.Sprintf("%s%s.pdf", utils.GuideExportsPrefix(guideID.String()), exportID.String())
	if err := s.storageService.PutObject(ctx, s.bucket, storagePath, bytes.NewReader(pdfBytes), "application/pdf"); err != nil {
		s.markFailed(ctx, exportID, fmt.Sprintf("upload PDF: %v", err))
		return fmt.Errorf("upload PDF: %w", err)
	}

	if _, err := s.updateStatus(ctx, exportID, cliqmodels.ExportStatusCompleted, storagePath, "", events.HookGuideExportCompleted, s.hooks.AfterCompletedHooks()); err != nil {
		return fmt.Errorf("update status to completed: %w", err)
	}

	return nil
}

func (s *ExportService) markFailed(ctx context.Context, exportID uuid.UUID, errMsg string) {
	if _, uErr := s.updateStatus(ctx, exportID, cliqmodels.ExportStatusFailed, "", errMsg, events.HookGuideExportFailed, s.hooks.AfterFailedHooks()); uErr != nil {
		slog.Error("failed to mark export as failed", "export_id", exportID, "err", uErr)
	}
}

// updateStatus records a worker transition, which has no actor.
func (s *ExportService) updateStatus(
	ctx context.Context,
	exportID uuid.UUID,
	status cliqmodels.ExportStatus,
	storagePath string,
	errMsg string,
	event events.HookEvent,
	hooks []interfaces.GuideExportHook,
) (*cliqmodels.GuideExport, error) {
	export, err := s.guideExportsRepo.UpdateStatus(ctx, exportID, status, storagePath, errMsg)
	if err != nil {
		return nil, err
	}
	if export != nil && export.PreviousStatus != status {
		s.emit(ctx, event, hooks, "", export)
	}
	return export, nil
}

// emit waits at most hookWait for the hooks, including the guide lookup they need.
func (s *ExportService) emit(ctx context.Context, event events.HookEvent, hooks []interfaces.GuideExportHook, actorID string, export *cliqmodels.GuideExport) {
	if len(hooks) == 0 {
		return
	}

	snapshot := lifecycle.GuideExportSnapshot(export)
	lifecycle.DispatchWithin(ctx, s.hookWait, nil, event, hooks, func(ctx context.Context) (func(context.Context, interfaces.GuideExportHook) error, bool) {
		guide, ok := lifecycle.LookupGuide(ctx, nil, s.guidesRepo, event, snapshot.GuideID)
		if !ok {
			return nil, false
		}

		change := types.ChangeContext{ActorID: actorID, TeamID: guide.TeamID}
		payload := types.GuideExportEvent{Export: snapshot, Guide: lifecycle.GuideRef(guide)}
		return func(ctx context.Context, hook interfaces.GuideExportHook) error {
			return hook(ctx, change, payload)
		}, true
	})
}
