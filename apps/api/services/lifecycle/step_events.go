package lifecycle

import (
	"context"
	"log/slog"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type StepEvents struct {
	hooks      *interfaces.StepHooks
	stepsRepo  interfaces.StepsRepository
	guidesRepo interfaces.GuidesRepository
	logger     *slog.Logger
}

func NewStepEvents(
	hooks *interfaces.StepHooks,
	stepsRepo interfaces.StepsRepository,
	guidesRepo interfaces.GuidesRepository,
	logger *slog.Logger,
) *StepEvents {
	if hooks == nil {
		hooks = &interfaces.StepHooks{}
	}
	return &StepEvents{hooks: hooks, stepsRepo: stepsRepo, guidesRepo: guidesRepo, logger: logger}
}

func (e *StepEvents) Created(ctx context.Context, actor *authulamodels.Actor, guideID uuid.UUID, steps ...*models.Step) {
	e.changed(ctx, "step.created", e.hooks.AfterCreateHooks(), actor, guideID, steps)
}

func (e *StepEvents) Updated(ctx context.Context, actor *authulamodels.Actor, step *models.Step) {
	e.changed(ctx, "step.updated", e.hooks.AfterUpdateHooks(), actor, step.GuideID, []*models.Step{step})
}

func (e *StepEvents) Duplicated(ctx context.Context, actor *authulamodels.Actor, step *models.Step) {
	e.changed(ctx, "step.duplicated", e.hooks.AfterDuplicateHooks(), actor, step.GuideID, []*models.Step{step})
}

func (e *StepEvents) Deleted(ctx context.Context, actor *authulamodels.Actor, step *models.Step) {
	const name = "step.deleted"
	hooks := e.hooks.AfterDeleteHooks()
	if len(hooks) == 0 {
		return
	}

	guide, ok := ResolveGuide(ctx, e.logger, e.guidesRepo, name, step.GuideID)
	if !ok {
		return
	}

	change := NewChangeContext(actor, guide.TeamID)
	event := types.StepDeletedEvent{StepID: step.ID, GuideID: guide.ID, TeamID: guide.TeamID}
	Dispatch(ctx, e.logger, name, hooks, func(ctx context.Context, hook interfaces.StepDeletedHook) error {
		return hook(ctx, change, event)
	})
}

// Reordered re-reads the steps because the reorder result does not include their media.
func (e *StepEvents) Reordered(ctx context.Context, actor *authulamodels.Actor, guideID uuid.UUID) {
	const name = "step.reordered"
	hooks := e.hooks.AfterReorderHooks()
	if len(hooks) == 0 {
		return
	}

	guide, ok := ResolveGuide(ctx, e.logger, e.guidesRepo, name, guideID)
	if !ok {
		return
	}

	steps, err := e.stepsRepo.GetByGuideID(context.WithoutCancel(ctx), guideID.String())
	if err != nil {
		loggerOrDefault(e.logger).Error("after hook skipped: steps not loaded", "event", name, "guide_id", guideID, "err", err)
		return
	}

	change := NewChangeContext(actor, guide.TeamID)
	event := types.StepsReorderedEvent{Guide: GuideRef(guide), Steps: make([]types.StepSnapshot, len(steps))}
	for index, step := range steps {
		event.Steps[index] = StepSnapshot(step)
	}
	Dispatch(ctx, e.logger, name, hooks, func(ctx context.Context, hook interfaces.StepsReorderedHook) error {
		return hook(ctx, change, event)
	})
}

func (e *StepEvents) changed(
	ctx context.Context,
	name string,
	hooks []interfaces.StepChangedHook,
	actor *authulamodels.Actor,
	guideID uuid.UUID,
	steps []*models.Step,
) {
	if len(hooks) == 0 || len(steps) == 0 {
		return
	}

	guide, ok := ResolveGuide(ctx, e.logger, e.guidesRepo, name, guideID)
	if !ok {
		return
	}

	change := NewChangeContext(actor, guide.TeamID)
	for _, step := range steps {
		event := types.StepEvent{Step: StepSnapshot(step), Guide: GuideRef(guide)}
		Dispatch(ctx, e.logger, name, hooks, func(ctx context.Context, hook interfaces.StepChangedHook) error {
			return hook(ctx, change, event)
		})
	}
}
