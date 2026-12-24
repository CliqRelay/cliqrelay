package interfaces

import (
	"context"

	"github.com/CliqRelay/cliqrelay/types"
)

type GuideExportHook func(ctx context.Context, change types.ChangeContext, event types.GuideExportEvent) error

type GuideExportHooks struct {
	afterRequested  []GuideExportHook
	afterProcessing []GuideExportHook
	afterCompleted  []GuideExportHook
	afterFailed     []GuideExportHook
}

func (h *GuideExportHooks) RegisterAfterRequested(fn GuideExportHook) {
	h.afterRequested = append(h.afterRequested, fn)
}

func (h *GuideExportHooks) RegisterAfterProcessing(fn GuideExportHook) {
	h.afterProcessing = append(h.afterProcessing, fn)
}

func (h *GuideExportHooks) RegisterAfterCompleted(fn GuideExportHook) {
	h.afterCompleted = append(h.afterCompleted, fn)
}

func (h *GuideExportHooks) RegisterAfterFailed(fn GuideExportHook) {
	h.afterFailed = append(h.afterFailed, fn)
}

func (h *GuideExportHooks) AfterRequestedHooks() []GuideExportHook  { return h.afterRequested }
func (h *GuideExportHooks) AfterProcessingHooks() []GuideExportHook { return h.afterProcessing }
func (h *GuideExportHooks) AfterCompletedHooks() []GuideExportHook  { return h.afterCompleted }
func (h *GuideExportHooks) AfterFailedHooks() []GuideExportHook     { return h.afterFailed }
