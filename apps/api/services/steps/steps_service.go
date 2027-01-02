package steps

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/services/lifecycle"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/utils"
)

type StepsService struct {
	redisClient     *redis.Client
	stepsRepo       interfaces.StepsRepository
	guidesRepo      interfaces.GuidesRepository
	presignClient   interfaces.PresignService
	storageService  interfaces.StorageService
	mediaAssetsRepo interfaces.MediaAssetsRepository
	logger          *slog.Logger
	bucket          string
	hooks           *interfaces.StepHooks
	events          *lifecycle.StepEvents
	mediaEvents     *lifecycle.MediaAssetEvents
	summarizer      interfaces.StepSummarizer
}

func NewStepsService(
	redisClient *redis.Client,
	stepsRepo interfaces.StepsRepository,
	guidesRepo interfaces.GuidesRepository,
	presignClient interfaces.PresignService,
	storageService interfaces.StorageService,
	mediaAssetsRepo interfaces.MediaAssetsRepository,
	bucket string,
	logger *slog.Logger,
	hooks *interfaces.StepHooks,
	mediaHooks *interfaces.MediaAssetHooks,
	summarizer interfaces.StepSummarizer,
) *StepsService {
	if hooks == nil {
		hooks = &interfaces.StepHooks{}
	}
	return &StepsService{
		redisClient:     redisClient,
		stepsRepo:       stepsRepo,
		guidesRepo:      guidesRepo,
		presignClient:   presignClient,
		storageService:  storageService,
		mediaAssetsRepo: mediaAssetsRepo,
		logger:          logger,
		bucket:          bucket,
		hooks:           hooks,
		events:          lifecycle.NewStepEvents(hooks, guidesRepo, logger),
		mediaEvents:     lifecycle.NewMediaAssetEvents(mediaHooks, stepsRepo, guidesRepo, logger),
		summarizer:      summarizer,
	}
}

func runStepHooks(hooks []interfaces.StepHook, ctx context.Context, step *models.Step) error {
	for _, hook := range hooks {
		if err := hook(ctx, step); err != nil {
			return err
		}
	}
	return nil
}

func runCreateStepHooks(hooks []interfaces.CreateStepHook, ctx context.Context, req *types.CreateStepRequest) error {
	for _, hook := range hooks {
		if err := hook(ctx, req); err != nil {
			return err
		}
	}
	return nil
}

func runUpdateStepHooks(hooks []interfaces.UpdateStepHook, ctx context.Context, req *types.UpdateStepRequest) error {
	for _, hook := range hooks {
		if err := hook(ctx, req); err != nil {
			return err
		}
	}
	return nil
}

func (s *StepsService) Create(ctx context.Context, actor *authulamodels.Actor, req *types.CreateStepRequest) (*models.Step, error) {
	guide, err := s.getGuideForStep(ctx, req.GuideID.String())
	if err != nil {
		return nil, err
	}

	if req.ClientStepID != nil {
		existing, err := s.resolveClientStep(ctx, req)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return existing, nil
		}
	}

	if err := runCreateStepHooks(s.hooks.BeforeCreateHooks(), ctx, req); err != nil {
		return nil, err
	}

	step, err := s.stepsRepo.Create(ctx, &types.CreateStepDTO{
		GuideID:            guide.ID,
		Type:               req.Type,
		Action:             req.Action,
		ActionText:         req.ActionText,
		URL:                req.URL,
		Notes:              req.Notes,
		TargetElement:      req.TargetElement,
		CanvasContent:      req.CanvasContent,
		InsertBeforeStepID: req.InsertBeforeStepID,
		InsertAfterStepID:  req.InsertAfterStepID,
		ClientStepID:       req.ClientStepID,
	})
	if err != nil {
		if req.ClientStepID != nil && errors.Is(err, constants.ErrDuplicateClientID) {
			return s.resolveClientStepAfterRace(ctx, req)
		}
		return nil, err
	}

	s.recalculateGuideDuration(ctx, guide.ID.String())

	s.events.Created(ctx, actor, guide.ID, step)

	return step, nil
}

func (s *StepsService) CreateBatch(ctx context.Context, actor *authulamodels.Actor, req *types.CreateStepsRequest) ([]*models.Step, error) {
	guide, err := s.getGuideForStep(ctx, req.GuideID.String())
	if err != nil {
		return nil, err
	}

	results := make([]*models.Step, len(req.Steps))
	pending := make([]*types.CreateStepDTO, 0, len(req.Steps))
	pendingIndexes := make([]int, 0, len(req.Steps))

	for index := range req.Steps {
		step := &req.Steps[index]
		step.GuideID = guide.ID

		if step.ClientStepID != nil {
			existing, err := s.resolveClientStep(ctx, step)
			if err != nil {
				return nil, err
			}
			if existing != nil {
				results[index] = existing
				continue
			}
		}

		if err := runCreateStepHooks(s.hooks.BeforeCreateHooks(), ctx, step); err != nil {
			return nil, err
		}

		pending = append(pending, &types.CreateStepDTO{
			GuideID:       guide.ID,
			Type:          step.Type,
			Action:        step.Action,
			ActionText:    step.ActionText,
			URL:           step.URL,
			Notes:         step.Notes,
			TargetElement: step.TargetElement,
			CanvasContent: step.CanvasContent,
			ClientStepID:  step.ClientStepID,
		})
		pendingIndexes = append(pendingIndexes, index)
	}

	if len(pending) == 0 {
		return results, nil
	}

	created, err := s.stepsRepo.CreateBatch(ctx, pending)
	if err != nil {
		if errors.Is(err, constants.ErrDuplicateClientID) {
			return s.resolveBatchAfterRace(ctx, req, results)
		}
		return nil, err
	}

	for index, step := range created {
		results[pendingIndexes[index]] = step
	}

	s.recalculateGuideDuration(ctx, guide.ID.String())

	s.events.Created(ctx, actor, guide.ID, created...)

	return results, nil
}

func (s *StepsService) resolveBatchAfterRace(ctx context.Context, req *types.CreateStepsRequest, results []*models.Step) ([]*models.Step, error) {
	for index := range req.Steps {
		if results[index] != nil {
			continue
		}

		existing, err := s.resolveClientStep(ctx, &req.Steps[index])
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, fmt.Errorf("%w: batch contains a client step id created concurrently", constants.ErrClientIDConflict)
		}
		results[index] = existing
	}

	return results, nil
}

func (s *StepsService) resolveClientStepAfterRace(ctx context.Context, req *types.CreateStepRequest) (*models.Step, error) {
	existing, err := s.resolveClientStep(ctx, req)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("%w: step was created concurrently but could not be read back", constants.ErrClientIDConflict)
	}

	return existing, nil
}

// resolveClientStep returns the step already created for the request's client id,
// or nil when the client id has not been used yet.
func (s *StepsService) resolveClientStep(ctx context.Context, req *types.CreateStepRequest) (*models.Step, error) {
	existing, err := s.stepsRepo.GetByClientID(ctx, *req.ClientStepID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if existing.GuideID != req.GuideID {
		return nil, fmt.Errorf("%w: client step id belongs to another guide", constants.ErrClientIDConflict)
	}
	if !sameStepCreatePayload(existing, req) {
		return nil, fmt.Errorf("%w: payload does not match the original create request", constants.ErrClientIDConflict)
	}

	return existing, nil
}

// Insert anchors are excluded from the payload identity because retries may anchor
// the same step differently.
func sameStepCreatePayload(step *models.Step, req *types.CreateStepRequest) bool {
	return step.Type == req.Type &&
		reflect.DeepEqual(step.Action, req.Action) &&
		reflect.DeepEqual(step.ActionText, req.ActionText) &&
		reflect.DeepEqual(step.URL, req.URL) &&
		reflect.DeepEqual(step.Notes, req.Notes) &&
		reflect.DeepEqual(step.TargetElement, req.TargetElement) &&
		reflect.DeepEqual(step.CanvasContent, req.CanvasContent)
}

func (s *StepsService) GetByID(ctx context.Context, stepID string) (*models.Step, error) {
	step, err := s.GetByIDWithoutMedia(ctx, stepID)
	if err != nil {
		return nil, err
	}

	s.enrichMediaAssets(ctx, step)

	return step, nil
}

func (s *StepsService) GetByIDWithoutMedia(ctx context.Context, stepID string) (*models.Step, error) {
	if strings.TrimSpace(stepID) == "" {
		return nil, constants.ErrInvalidStepID
	}

	step, err := s.stepsRepo.GetByID(ctx, stepID)
	if err != nil {
		return nil, err
	}
	if step == nil {
		return nil, constants.ErrStepNotFound
	}

	return step, nil
}

func (s *StepsService) GetByGuideID(ctx context.Context, guideID string) ([]*models.Step, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	steps, err := s.stepsRepo.GetByGuideID(ctx, guideID)
	if err != nil {
		return nil, err
	}

	s.enrichMediaAssets(ctx, steps...)

	return steps, nil
}

func (s *StepsService) ListByGuideID(ctx context.Context, params *types.ListStepsParams) (*types.StepsPage, error) {
	if params == nil || strings.TrimSpace(params.GuideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	page, err := s.stepsRepo.ListByGuideID(ctx, params)
	if err != nil {
		return nil, err
	}

	s.enrichMediaAssets(ctx, page.Steps...)

	return page, nil
}

func (s *StepsService) Update(ctx context.Context, actor *authulamodels.Actor, stepID string, req *types.UpdateStepRequest) (*models.Step, error) {
	if strings.TrimSpace(stepID) == "" {
		return nil, constants.ErrInvalidStepID
	}

	parsedID, err := uuid.Parse(stepID)
	if err != nil {
		return nil, constants.ErrInvalidStepID
	}

	step, err := s.stepsRepo.GetByID(ctx, stepID)
	if err != nil {
		return nil, err
	}
	if step == nil {
		return nil, constants.ErrStepNotFound
	}

	if err := runUpdateStepHooks(s.hooks.BeforeUpdateHooks(), ctx, req); err != nil {
		return nil, err
	}

	updated, err := s.stepsRepo.Update(ctx, &types.UpdateStepDTO{
		ID:            parsedID,
		Type:          req.Type,
		Action:        req.Action,
		ActionText:    req.ActionText,
		URL:           req.URL,
		Notes:         req.Notes,
		TargetElement: req.TargetElement,
		CanvasContent: req.CanvasContent,
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, constants.ErrStepNotFound
	}

	s.recalculateGuideDuration(ctx, updated.GuideID.String())

	var removedMedia []*models.MediaAsset
	if !updated.SupportsMedia() && len(updated.MediaAssets) > 0 {
		removedMedia, err = s.mediaAssetsRepo.DeleteByStepID(ctx, stepID)
		if err != nil {
			if req.HasChanges() {
				s.events.Updated(ctx, actor, updated)
			}
			return nil, err
		}
		s.publishMediaAssetsDeleted(ctx, stepID, removedMedia)
		updated.MediaAssets = nil
	}

	s.enrichMediaAssets(ctx, updated)

	if req.HasChanges() || len(removedMedia) > 0 {
		s.events.Updated(ctx, actor, updated)
	}
	s.mediaEvents.DeletedInGuide(ctx, actor, updated.GuideID, removedMedia...)

	return updated, nil
}

func (s *StepsService) Delete(ctx context.Context, actor *authulamodels.Actor, stepID string) error {
	if strings.TrimSpace(stepID) == "" {
		return constants.ErrInvalidStepID
	}

	step, err := s.stepsRepo.GetByID(ctx, stepID)
	if err != nil {
		return err
	}
	if step == nil {
		return constants.ErrStepNotFound
	}

	if err := runStepHooks(s.hooks.BeforeDeleteHooks(), ctx, step); err != nil {
		return err
	}

	guideID := step.GuideID.String()

	mediaAssets, err := s.mediaAssetsRepo.GetByStepID(ctx, stepID)
	if err != nil {
		return err
	}

	if err := s.stepsRepo.Delete(ctx, stepID); err != nil {
		return err
	}

	s.recalculateGuideDuration(ctx, guideID)

	s.publishMediaAssetsDeleted(ctx, stepID, mediaAssets)

	s.events.Deleted(ctx, actor, step)
	s.mediaEvents.DeletedInGuide(ctx, actor, step.GuideID, mediaAssets...)

	return nil
}

func (s *StepsService) publishMediaAssetsDeleted(ctx context.Context, stepID string, mediaAssets []*models.MediaAsset) {
	// The rows are already gone, so a cancelled request must not lose the cleanup.
	ctx = context.WithoutCancel(ctx)
	for _, asset := range mediaAssets {
		if err := events.Publish(ctx, s.redisClient, events.TopicMediaAssets, events.EventTypeMediaAssetDeleted, &events.MediaAssetDeletePayload{
			StepID:      stepID,
			StoragePath: asset.StoragePath,
		}); err != nil {
			s.logger.Error("publish event for asset", "err", err, "step_id", stepID, "storage_path", asset.StoragePath)
		}
	}
}

func (s *StepsService) Reorder(ctx context.Context, actor *authulamodels.Actor, guideID string, targetStepID string, prevStepID *string, nextStepID *string) ([]*models.Step, error) {
	if strings.TrimSpace(guideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	targetID, err := uuid.Parse(targetStepID)
	if err != nil {
		return nil, constants.ErrInvalidStepID
	}

	steps, err := s.stepsRepo.Reorder(ctx, guideID, targetID.String(), prevStepID, nextStepID)
	if err != nil {
		return nil, err
	}

	targetIndex := slices.IndexFunc(steps, func(step *models.Step) bool {
		return step.ID == targetID
	})
	if targetIndex >= 0 {
		s.events.Reordered(ctx, actor, steps[targetIndex].GuideID, steps)
	}

	// The media is loaded for the event only and is not part of the reorder response.
	for _, step := range steps {
		step.MediaAssets = nil
	}

	return steps, nil
}

func (s *StepsService) Duplicate(ctx context.Context, actor *authulamodels.Actor, stepID string, req *types.DuplicateStepRequest) (*models.Step, error) {
	if strings.TrimSpace(stepID) == "" {
		return nil, constants.ErrInvalidStepID
	}

	original, err := s.stepsRepo.GetByID(ctx, stepID)
	if err != nil {
		return nil, err
	}
	if original == nil {
		return nil, constants.ErrStepNotFound
	}

	insertBeforeStepID := req.InsertBeforeStepID
	insertAfterStepID := req.InsertAfterStepID
	if insertBeforeStepID == nil && insertAfterStepID == nil {
		insertAfterStepID = &stepID
	}

	if anchorID := cmp.Or(insertBeforeStepID, insertAfterStepID); *anchorID != stepID {
		if err := s.requireStepInGuide(ctx, *anchorID, original.GuideID); err != nil {
			return nil, err
		}
	}

	newStepID := uuid.New()
	mediaAssets, err := s.copyStepMedia(ctx, original, newStepID)
	if err != nil {
		s.discardCopiedMedia(ctx, newStepID, mediaAssets)
		return nil, err
	}

	newStep, err := s.stepsRepo.Create(ctx, &types.CreateStepDTO{
		ID:                 newStepID,
		GuideID:            original.GuideID,
		Type:               original.Type,
		Action:             original.Action,
		ActionText:         original.ActionText,
		URL:                original.URL,
		Notes:              original.Notes,
		TargetElement:      original.TargetElement,
		CanvasContent:      original.CanvasContent,
		InsertBeforeStepID: insertBeforeStepID,
		InsertAfterStepID:  insertAfterStepID,
		MediaAssets:        mediaAssets,
	})
	if err != nil {
		// Copies a commit may still reference are left to the orphaned uploads sweep.
		if !errors.Is(err, constants.ErrCommitOutcomeUnknown) {
			s.discardCopiedMedia(ctx, newStepID, mediaAssets)
		}
		return nil, err
	}

	s.recalculateGuideDuration(ctx, original.GuideID.String())
	s.enrichMediaAssets(ctx, newStep)

	s.events.Duplicated(ctx, actor, newStep)
	s.mediaEvents.Created(ctx, actor, newStep.GuideID, newStep.MediaAssets...)

	return newStep, nil
}

func (s *StepsService) requireStepInGuide(ctx context.Context, stepID string, guideID uuid.UUID) error {
	step, err := s.stepsRepo.GetByID(ctx, stepID)
	if err != nil {
		return err
	}
	if step == nil || step.GuideID != guideID {
		return constants.ErrStepNotFound
	}

	return nil
}

// copyStepMedia copies the storage objects before anything is written to the database,
// so a failed duplication persists nothing. On failure it also returns the attempted
// copies, so they can be discarded.
func (s *StepsService) copyStepMedia(ctx context.Context, original *models.Step, newStepID uuid.UUID) ([]*types.CreateMediaAssetDTO, error) {
	mediaAssets := make([]*types.CreateMediaAssetDTO, 0, len(original.MediaAssets))
	sourcePrefix := utils.StepUploadPrefix(original.GuideID.String(), original.ID.String())
	targetPrefix := utils.StepUploadPrefix(original.GuideID.String(), newStepID.String())

	for _, asset := range original.MediaAssets {
		if asset == nil || asset.StoragePath == "" {
			continue
		}

		fileName, found := strings.CutPrefix(asset.StoragePath, sourcePrefix)
		if !found {
			return mediaAssets, fmt.Errorf("%w: %s is not stored under its step", constants.ErrMediaAssetCopyFailed, asset.StoragePath)
		}

		newStoragePath := targetPrefix + fileName
		mediaAssets = append(mediaAssets, &types.CreateMediaAssetDTO{
			StepID:      newStepID,
			StoragePath: newStoragePath,
			MimeType:    asset.MimeType,
			AltText:     asset.AltText,
			Thumbnail:   asset.Thumbnail,
			Height:      asset.Height,
			Width:       asset.Width,
			ByteSize:    asset.ByteSize,
		})

		if err := s.storageService.CopyObject(ctx, s.bucket, asset.StoragePath, newStoragePath); err != nil {
			return mediaAssets, fmt.Errorf("%w: %s -> %s: %w", constants.ErrMediaAssetCopyFailed, asset.StoragePath, newStoragePath, err)
		}
	}

	return mediaAssets, nil
}

func (s *StepsService) discardCopiedMedia(ctx context.Context, stepID uuid.UUID, copies []*types.CreateMediaAssetDTO) {
	ctx = context.WithoutCancel(ctx)
	for _, dto := range copies {
		if err := events.Publish(ctx, s.redisClient, events.TopicMediaAssets, events.EventTypeMediaAssetDeleted, &events.MediaAssetDeletePayload{
			StepID:      stepID.String(),
			StoragePath: dto.StoragePath,
		}); err != nil {
			s.logger.Error("publish discarded media copy", "err", err, "step_id", stepID, "storage_path", dto.StoragePath)
		}
	}
}

// recalculateGuideDuration refreshes the owning guide's synthetic duration after a
// step mutation. The step change itself has already been persisted, so a failure here
// is logged rather than propagated -- the manual recalculate endpoint remains the repair path.
func (s *StepsService) recalculateGuideDuration(ctx context.Context, guideID string) {
	steps, err := s.stepsRepo.GetByGuideID(ctx, guideID)
	if err != nil {
		s.logger.Error("recalculate guide duration: get steps", "err", err, "guide_id", guideID)
		return
	}

	if _, err := s.guidesRepo.UpdateDuration(ctx, guideID, models.CalculateSyntheticDuration(steps)); err != nil {
		s.logger.Error("recalculate guide duration: update duration", "err", err, "guide_id", guideID)
	}
}

func (s *StepsService) getGuideForStep(ctx context.Context, guideID string) (*models.Guide, error) {
	guide, err := s.guidesRepo.GetByID(ctx, guideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}
	if guide.DeletedAt != nil {
		return nil, constants.ErrGuideDeleted
	}

	return guide, nil
}

func (s *StepsService) enrichMediaAssets(ctx context.Context, steps ...*models.Step) {
	var wg sync.WaitGroup

	for _, step := range steps {
		if step == nil {
			continue
		}
		for _, asset := range step.MediaAssets {
			if asset == nil || asset.StoragePath == "" {
				continue
			}
			wg.Go(func() {
				url, err := s.presignClient.GetURL(ctx, s.bucket, asset.StoragePath)
				if err != nil {
					return
				}
				asset.URL = &url
			})
		}
	}

	wg.Wait()
}
