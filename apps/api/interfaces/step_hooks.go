package interfaces

import (
	"context"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type StepHook func(ctx context.Context, step *models.Step) error

type CreateStepHook func(ctx context.Context, req *types.CreateStepRequest) error

type UpdateStepHook func(ctx context.Context, req *types.UpdateStepRequest) error

type StepChangedHook func(ctx context.Context, change types.ChangeContext, event types.StepEvent) error

type StepDeletedHook func(ctx context.Context, change types.ChangeContext, event types.StepDeletedEvent) error

type StepsReorderedHook func(ctx context.Context, change types.ChangeContext, event types.StepsReorderedEvent) error

type StepHooks struct {
	beforeCreate   []CreateStepHook
	afterCreate    []StepChangedHook
	beforeUpdate   []UpdateStepHook
	afterUpdate    []StepChangedHook
	beforeDelete   []StepHook
	afterDelete    []StepDeletedHook
	afterDuplicate []StepChangedHook
	afterReorder   []StepsReorderedHook
}

func (h *StepHooks) RegisterBeforeCreate(fn CreateStepHook) {
	h.beforeCreate = append(h.beforeCreate, fn)
}

func (h *StepHooks) RegisterAfterCreate(fn StepChangedHook) {
	h.afterCreate = append(h.afterCreate, fn)
}

func (h *StepHooks) RegisterBeforeUpdate(fn UpdateStepHook) {
	h.beforeUpdate = append(h.beforeUpdate, fn)
}

func (h *StepHooks) RegisterAfterUpdate(fn StepChangedHook) {
	h.afterUpdate = append(h.afterUpdate, fn)
}

func (h *StepHooks) RegisterBeforeDelete(fn StepHook) {
	h.beforeDelete = append(h.beforeDelete, fn)
}

func (h *StepHooks) RegisterAfterDelete(fn StepDeletedHook) {
	h.afterDelete = append(h.afterDelete, fn)
}

func (h *StepHooks) RegisterAfterDuplicate(fn StepChangedHook) {
	h.afterDuplicate = append(h.afterDuplicate, fn)
}

func (h *StepHooks) RegisterAfterReorder(fn StepsReorderedHook) {
	h.afterReorder = append(h.afterReorder, fn)
}

func (h *StepHooks) BeforeCreateHooks() []CreateStepHook     { return h.beforeCreate }
func (h *StepHooks) AfterCreateHooks() []StepChangedHook     { return h.afterCreate }
func (h *StepHooks) BeforeUpdateHooks() []UpdateStepHook     { return h.beforeUpdate }
func (h *StepHooks) AfterUpdateHooks() []StepChangedHook     { return h.afterUpdate }
func (h *StepHooks) BeforeDeleteHooks() []StepHook           { return h.beforeDelete }
func (h *StepHooks) AfterDeleteHooks() []StepDeletedHook     { return h.afterDelete }
func (h *StepHooks) AfterDuplicateHooks() []StepChangedHook  { return h.afterDuplicate }
func (h *StepHooks) AfterReorderHooks() []StepsReorderedHook { return h.afterReorder }
