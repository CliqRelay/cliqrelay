package media_assets

import (
	"context"
	"log/slog"
	"path"
	"strings"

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

type MediaAssetsService struct {
	mediaAssetsRepo interfaces.MediaAssetsRepository
	stepsRepo       interfaces.StepsRepository
	guidesRepo      interfaces.GuidesRepository
	redisClient     *redis.Client
	logger          *slog.Logger
	hooks           *interfaces.MediaAssetHooks
	events          *lifecycle.MediaAssetEvents
}

func NewMediaAssetsService(
	mediaAssetsRepo interfaces.MediaAssetsRepository,
	stepsRepo interfaces.StepsRepository,
	guidesRepo interfaces.GuidesRepository,
	redisClient *redis.Client,
	logger *slog.Logger,
	hooks *interfaces.MediaAssetHooks,
) *MediaAssetsService {
	if hooks == nil {
		hooks = &interfaces.MediaAssetHooks{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &MediaAssetsService{
		mediaAssetsRepo: mediaAssetsRepo,
		stepsRepo:       stepsRepo,
		guidesRepo:      guidesRepo,
		redisClient:     redisClient,
		logger:          logger,
		hooks:           hooks,
		events:          lifecycle.NewMediaAssetEvents(hooks, stepsRepo, guidesRepo, logger),
	}
}

func runCreateMediaAssetHooks(hooks []interfaces.CreateMediaAssetHook, ctx context.Context, req *types.CreateMediaAssetRequest) error {
	for _, hook := range hooks {
		if err := hook(ctx, req); err != nil {
			return err
		}
	}
	return nil
}

func runUpdateMediaAssetHooks(hooks []interfaces.UpdateMediaAssetHook, ctx context.Context, req *types.UpdateMediaAssetRequest) error {
	for _, hook := range hooks {
		if err := hook(ctx, req); err != nil {
			return err
		}
	}
	return nil
}

func runDeleteMediaAssetHooks(hooks []interfaces.DeleteMediaAssetHook, ctx context.Context, assetID string) error {
	for _, hook := range hooks {
		if err := hook(ctx, assetID); err != nil {
			return err
		}
	}
	return nil
}

func (s *MediaAssetsService) Create(ctx context.Context, actor *authulamodels.Actor, req *types.CreateMediaAssetRequest) (*models.MediaAsset, error) {
	step, err := s.stepsRepo.GetByID(ctx, req.StepID.String())
	if err != nil {
		return nil, err
	}
	if step == nil {
		return nil, constants.ErrStepNotFound
	}

	uploadPrefix := utils.StepUploadPrefix(step.GuideID.String(), req.StepID.String())
	if path.Clean(req.StoragePath) != req.StoragePath || !strings.HasPrefix(req.StoragePath, uploadPrefix) {
		return nil, constants.ErrInvalidStoragePath
	}

	if err := runCreateMediaAssetHooks(s.hooks.BeforeCreateHooks(), ctx, req); err != nil {
		return nil, err
	}

	mediaAsset, err := s.mediaAssetsRepo.Create(ctx, &types.CreateMediaAssetDTO{
		StepID:      req.StepID,
		StoragePath: req.StoragePath,
		MimeType:    req.MimeType,
		AltText:     req.AltText,
		Thumbnail:   req.Thumbnail,
		Height:      req.Height,
		Width:       req.Width,
		ByteSize:    req.ByteSize,
	})
	if err != nil {
		return nil, err
	}

	s.events.Created(ctx, actor, step.GuideID, mediaAsset)

	return mediaAsset, nil
}

func (s *MediaAssetsService) GetByID(ctx context.Context, mediaAssetID string) (*models.MediaAsset, error) {
	if strings.TrimSpace(mediaAssetID) == "" {
		return nil, constants.ErrInvalidMediaAssetID
	}

	mediaAsset, err := s.mediaAssetsRepo.GetByID(ctx, mediaAssetID)
	if err != nil {
		return nil, err
	}
	if mediaAsset == nil {
		return nil, constants.ErrMediaAssetNotFound
	}

	return mediaAsset, nil
}

func (s *MediaAssetsService) GetByStepID(ctx context.Context, stepID string) ([]*models.MediaAsset, error) {
	if strings.TrimSpace(stepID) == "" {
		return nil, constants.ErrInvalidStepID
	}

	mediaAssets, err := s.mediaAssetsRepo.GetByStepID(ctx, stepID)
	if err != nil {
		return nil, err
	}

	return mediaAssets, nil
}

func (s *MediaAssetsService) Update(ctx context.Context, actor *authulamodels.Actor, mediaAssetID string, req *types.UpdateMediaAssetRequest) (*models.MediaAsset, error) {
	if strings.TrimSpace(mediaAssetID) == "" {
		return nil, constants.ErrInvalidMediaAssetID
	}

	parsedID, err := uuid.Parse(mediaAssetID)
	if err != nil {
		return nil, constants.ErrInvalidMediaAssetID
	}

	mediaAsset, err := s.mediaAssetsRepo.GetByID(ctx, mediaAssetID)
	if err != nil {
		return nil, err
	}
	if mediaAsset == nil {
		return nil, constants.ErrMediaAssetNotFound
	}

	if err := runUpdateMediaAssetHooks(s.hooks.BeforeUpdateHooks(), ctx, req); err != nil {
		return nil, err
	}

	updated, err := s.mediaAssetsRepo.Update(ctx, &types.UpdateMediaAssetDTO{
		ID:       parsedID,
		AltText:  req.AltText,
		MimeType: req.MimeType,
		Height:   req.Height,
		Width:    req.Width,
		ByteSize: req.ByteSize,
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, constants.ErrMediaAssetNotFound
	}

	if req.HasChanges() {
		s.events.Updated(ctx, actor, updated)
	}

	return updated, nil
}

func (s *MediaAssetsService) Delete(ctx context.Context, actor *authulamodels.Actor, mediaAssetID string) (*models.MediaAsset, error) {
	if strings.TrimSpace(mediaAssetID) == "" {
		return nil, constants.ErrInvalidMediaAssetID
	}

	if _, err := uuid.Parse(mediaAssetID); err != nil {
		return nil, constants.ErrInvalidMediaAssetID
	}

	mediaAsset, err := s.mediaAssetsRepo.GetByID(ctx, mediaAssetID)
	if err != nil {
		return nil, err
	}
	if mediaAsset == nil {
		return nil, constants.ErrMediaAssetNotFound
	}

	if err := runDeleteMediaAssetHooks(s.hooks.BeforeDeleteHooks(), ctx, mediaAssetID); err != nil {
		return nil, err
	}

	deleted, err := s.mediaAssetsRepo.Delete(ctx, mediaAssetID)
	if err != nil {
		return nil, err
	}
	if deleted == nil {
		return nil, constants.ErrMediaAssetNotFound
	}

	if err := events.Publish(ctx, s.redisClient, events.TopicMediaAssets, events.EventTypeMediaAssetDeleted, &events.MediaAssetDeletePayload{
		StepID:      deleted.StepID.String(),
		StoragePath: deleted.StoragePath,
	}); err != nil {
		s.logger.Error("publish event for asset", "err", err, "media_asset_id", mediaAssetID, "storage_path", deleted.StoragePath)
	}

	s.events.Deleted(ctx, actor, deleted)

	return deleted, nil
}
