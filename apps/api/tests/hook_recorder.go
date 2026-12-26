package tests

import (
	"context"
	"sync"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/types"
)

type HookEvent struct {
	Name    events.HookEvent
	Change  types.ChangeContext
	Payload any
}

// HookRecorder registers an observer on every after hook. Set Err to make each observer fail.
type HookRecorder struct {
	Err error

	mu     sync.Mutex
	events []HookEvent
}

func (r *HookRecorder) Events() []HookEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]HookEvent(nil), r.events...)
}

func (r *HookRecorder) Names() []events.HookEvent {
	recorded := r.Events()
	names := make([]events.HookEvent, len(recorded))
	for index, event := range recorded {
		names[index] = event.Name
	}
	return names
}

func (r *HookRecorder) record(name events.HookEvent, change types.ChangeContext, payload any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, HookEvent{Name: name, Change: change, Payload: payload})
	return r.Err
}

func recording[P any](r *HookRecorder, name events.HookEvent) func(context.Context, types.ChangeContext, P) error {
	return func(_ context.Context, change types.ChangeContext, payload P) error {
		return r.record(name, change, payload)
	}
}

func (r *HookRecorder) GuideHooks() *interfaces.GuideHooks {
	hooks := &interfaces.GuideHooks{}
	hooks.RegisterAfterCreate(recording[types.GuideSnapshot](r, events.HookGuideCreated))
	hooks.RegisterAfterUpdate(recording[types.GuideSnapshot](r, events.HookGuideUpdated))
	hooks.RegisterAfterPublish(recording[types.GuideSnapshot](r, events.HookGuidePublished))
	hooks.RegisterAfterUnpublish(recording[types.GuideSnapshot](r, events.HookGuideUnpublished))
	hooks.RegisterAfterArchive(recording[types.GuideSnapshot](r, events.HookGuideArchived))
	hooks.RegisterAfterUnarchive(recording[types.GuideSnapshot](r, events.HookGuideUnarchived))
	hooks.RegisterAfterRestore(recording[types.GuideSnapshot](r, events.HookGuideRestored))
	hooks.RegisterAfterDelete(recording[types.GuideDeletedEvent](r, events.HookGuideDeleted))
	hooks.RegisterAfterPermanentDelete(recording[types.GuideDeletedEvent](r, events.HookGuidePermanentlyDeleted))
	hooks.RegisterAfterBulkDelete(recording[[]types.GuideDeletedEvent](r, events.HookGuideBulkDeleted))
	hooks.RegisterAfterBulkPermanentDelete(recording[[]types.GuideDeletedEvent](r, events.HookGuideBulkPermanentlyDeleted))
	hooks.RegisterAfterBulkRestore(recording[[]types.GuideSnapshot](r, events.HookGuideBulkRestored))
	return hooks
}

func (r *HookRecorder) StepHooks() *interfaces.StepHooks {
	hooks := &interfaces.StepHooks{}
	hooks.RegisterAfterCreate(recording[types.StepEvent](r, events.HookStepCreated))
	hooks.RegisterAfterUpdate(recording[types.StepEvent](r, events.HookStepUpdated))
	hooks.RegisterAfterDuplicate(recording[types.StepEvent](r, events.HookStepDuplicated))
	hooks.RegisterAfterDelete(recording[types.StepDeletedEvent](r, events.HookStepDeleted))
	hooks.RegisterAfterReorder(recording[types.StepsReorderedEvent](r, events.HookStepReordered))
	return hooks
}

func (r *HookRecorder) MediaAssetHooks() *interfaces.MediaAssetHooks {
	hooks := &interfaces.MediaAssetHooks{}
	hooks.RegisterAfterCreate(recording[types.MediaAssetEvent](r, events.HookMediaAssetCreated))
	hooks.RegisterAfterUpdate(recording[types.MediaAssetEvent](r, events.HookMediaAssetUpdated))
	hooks.RegisterAfterDelete(recording[types.MediaAssetDeletedEvent](r, events.HookMediaAssetDeleted))
	return hooks
}

func (r *HookRecorder) GuideExportHooks() *interfaces.GuideExportHooks {
	hooks := &interfaces.GuideExportHooks{}
	hooks.RegisterAfterRequested(recording[types.GuideExportEvent](r, events.HookGuideExportRequested))
	hooks.RegisterAfterProcessing(recording[types.GuideExportEvent](r, events.HookGuideExportProcessing))
	hooks.RegisterAfterCompleted(recording[types.GuideExportEvent](r, events.HookGuideExportCompleted))
	hooks.RegisterAfterFailed(recording[types.GuideExportEvent](r, events.HookGuideExportFailed))
	return hooks
}
