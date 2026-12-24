package tests

import (
	"context"
	"sync"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/types"
)

type HookEvent struct {
	Name    string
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

func (r *HookRecorder) Names() []string {
	events := r.Events()
	names := make([]string, len(events))
	for index, event := range events {
		names[index] = event.Name
	}
	return names
}

func (r *HookRecorder) record(name string, change types.ChangeContext, payload any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, HookEvent{Name: name, Change: change, Payload: payload})
	return r.Err
}

func recording[P any](r *HookRecorder, name string) func(context.Context, types.ChangeContext, P) error {
	return func(_ context.Context, change types.ChangeContext, payload P) error {
		return r.record(name, change, payload)
	}
}

func (r *HookRecorder) GuideHooks() *interfaces.GuideHooks {
	hooks := &interfaces.GuideHooks{}
	hooks.RegisterAfterCreate(recording[types.GuideSnapshot](r, "guide.created"))
	hooks.RegisterAfterUpdate(recording[types.GuideSnapshot](r, "guide.updated"))
	hooks.RegisterAfterPublish(recording[types.GuideSnapshot](r, "guide.published"))
	hooks.RegisterAfterUnpublish(recording[types.GuideSnapshot](r, "guide.unpublished"))
	hooks.RegisterAfterArchive(recording[types.GuideSnapshot](r, "guide.archived"))
	hooks.RegisterAfterUnarchive(recording[types.GuideSnapshot](r, "guide.unarchived"))
	hooks.RegisterAfterRestore(recording[types.GuideSnapshot](r, "guide.restored"))
	hooks.RegisterAfterDelete(recording[types.GuideDeletedEvent](r, "guide.deleted"))
	hooks.RegisterAfterPermanentDelete(recording[types.GuideDeletedEvent](r, "guide.permanently_deleted"))
	hooks.RegisterAfterBulkDelete(recording[[]types.GuideDeletedEvent](r, "guide.bulk_deleted"))
	hooks.RegisterAfterBulkPermanentDelete(recording[[]types.GuideDeletedEvent](r, "guide.bulk_permanently_deleted"))
	hooks.RegisterAfterBulkRestore(recording[[]types.GuideSnapshot](r, "guide.bulk_restored"))
	return hooks
}

func (r *HookRecorder) StepHooks() *interfaces.StepHooks {
	hooks := &interfaces.StepHooks{}
	hooks.RegisterAfterCreate(recording[types.StepEvent](r, "step.created"))
	hooks.RegisterAfterUpdate(recording[types.StepEvent](r, "step.updated"))
	hooks.RegisterAfterDuplicate(recording[types.StepEvent](r, "step.duplicated"))
	hooks.RegisterAfterDelete(recording[types.StepDeletedEvent](r, "step.deleted"))
	hooks.RegisterAfterReorder(recording[types.StepsReorderedEvent](r, "step.reordered"))
	return hooks
}

func (r *HookRecorder) MediaAssetHooks() *interfaces.MediaAssetHooks {
	hooks := &interfaces.MediaAssetHooks{}
	hooks.RegisterAfterCreate(recording[types.MediaAssetEvent](r, "media_asset.created"))
	hooks.RegisterAfterUpdate(recording[types.MediaAssetEvent](r, "media_asset.updated"))
	hooks.RegisterAfterDelete(recording[types.MediaAssetDeletedEvent](r, "media_asset.deleted"))
	return hooks
}

func (r *HookRecorder) GuideExportHooks() *interfaces.GuideExportHooks {
	hooks := &interfaces.GuideExportHooks{}
	hooks.RegisterAfterRequested(recording[types.GuideExportEvent](r, "guide_export.requested"))
	hooks.RegisterAfterProcessing(recording[types.GuideExportEvent](r, "guide_export.processing"))
	hooks.RegisterAfterCompleted(recording[types.GuideExportEvent](r, "guide_export.completed"))
	hooks.RegisterAfterFailed(recording[types.GuideExportEvent](r, "guide_export.failed"))
	return hooks
}
