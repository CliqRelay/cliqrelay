package lifecycle

import (
	"context"
	"log/slog"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type MediaAssetEvents struct {
	hooks      *interfaces.MediaAssetHooks
	stepsRepo  interfaces.StepsRepository
	guidesRepo interfaces.GuidesRepository
	logger     *slog.Logger
}

func NewMediaAssetEvents(
	hooks *interfaces.MediaAssetHooks,
	stepsRepo interfaces.StepsRepository,
	guidesRepo interfaces.GuidesRepository,
	logger *slog.Logger,
) *MediaAssetEvents {
	if hooks == nil {
		hooks = &interfaces.MediaAssetHooks{}
	}
	return &MediaAssetEvents{hooks: hooks, stepsRepo: stepsRepo, guidesRepo: guidesRepo, logger: logger}
}

func (e *MediaAssetEvents) Created(ctx context.Context, actor *authulamodels.Actor, guideID uuid.UUID, assets ...*models.MediaAsset) {
	e.changed(ctx, events.HookMediaAssetCreated, e.hooks.AfterCreateHooks(), actor, guideID, assets)
}

func (e *MediaAssetEvents) Updated(ctx context.Context, actor *authulamodels.Actor, asset *models.MediaAsset) {
	const name = events.HookMediaAssetUpdated
	hooks := e.hooks.AfterUpdateHooks()
	if len(hooks) == 0 {
		return
	}

	guideID, ok := e.parentGuideID(ctx, name, asset)
	if !ok {
		return
	}

	e.changed(ctx, name, hooks, actor, guideID, []*models.MediaAsset{asset})
}

func (e *MediaAssetEvents) Deleted(ctx context.Context, actor *authulamodels.Actor, asset *models.MediaAsset) {
	if len(e.hooks.AfterDeleteHooks()) == 0 {
		return
	}

	guideID, ok := e.parentGuideID(ctx, events.HookMediaAssetDeleted, asset)
	if !ok {
		return
	}

	e.DeletedInGuide(ctx, actor, guideID, asset)
}

// DeletedInGuide is for callers that already know the guide, including cascades
// where the parent step no longer exists.
func (e *MediaAssetEvents) DeletedInGuide(ctx context.Context, actor *authulamodels.Actor, guideID uuid.UUID, assets ...*models.MediaAsset) {
	const name = events.HookMediaAssetDeleted
	hooks := e.hooks.AfterDeleteHooks()
	if len(hooks) == 0 || len(assets) == 0 {
		return
	}

	guide, ok := ResolveGuide(ctx, e.logger, e.guidesRepo, name, guideID)
	if !ok {
		return
	}

	change := NewChangeContext(actor, guide.TeamID)
	for _, asset := range assets {
		event := types.MediaAssetDeletedEvent{MediaAssetID: asset.ID, StepID: asset.StepID, GuideID: guide.ID, TeamID: guide.TeamID}
		Dispatch(ctx, e.logger, name, hooks, func(ctx context.Context, hook interfaces.MediaAssetDeletedHook) error {
			return hook(ctx, change, event)
		})
	}
}

func (e *MediaAssetEvents) changed(
	ctx context.Context,
	name events.HookEvent,
	hooks []interfaces.MediaAssetChangedHook,
	actor *authulamodels.Actor,
	guideID uuid.UUID,
	assets []*models.MediaAsset,
) {
	if len(hooks) == 0 || len(assets) == 0 {
		return
	}

	guide, ok := ResolveGuide(ctx, e.logger, e.guidesRepo, name, guideID)
	if !ok {
		return
	}

	change := NewChangeContext(actor, guide.TeamID)
	for _, asset := range assets {
		event := types.MediaAssetEvent{MediaAsset: MediaAssetSnapshot(asset), Step: types.StepRef{ID: asset.StepID}, Guide: GuideRef(guide)}
		Dispatch(ctx, e.logger, name, hooks, func(ctx context.Context, hook interfaces.MediaAssetChangedHook) error {
			return hook(ctx, change, event)
		})
	}
}

func (e *MediaAssetEvents) parentGuideID(ctx context.Context, name events.HookEvent, asset *models.MediaAsset) (uuid.UUID, bool) {
	step, err := e.stepsRepo.GetByID(context.WithoutCancel(ctx), asset.StepID.String())
	if err != nil || step == nil {
		loggerOrDefault(e.logger).Error("after hook skipped: step not resolved", "event", name, "step_id", asset.StepID, "err", err)
		return uuid.Nil, false
	}
	return step.GuideID, true
}
