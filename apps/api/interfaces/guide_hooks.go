package interfaces

import (
	"context"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type CreateGuideHook func(ctx context.Context, actor *authulamodels.Actor, teamID string, req *types.CreateGuideRequest) error

type DeleteGuideHook func(ctx context.Context, actor *authulamodels.Actor, guideID string) error

type BulkRestoreGuideHook func(ctx context.Context, actor *authulamodels.Actor, teamID string, guideIDs []string) error

type GuideHook func(ctx context.Context, actor *authulamodels.Actor, guide *models.Guide) error

type GuideChangedHook func(ctx context.Context, change types.ChangeContext, guide types.GuideSnapshot) error

type GuideDeletedHook func(ctx context.Context, change types.ChangeContext, event types.GuideDeletedEvent) error

type GuidesDeletedHook func(ctx context.Context, change types.ChangeContext, events []types.GuideDeletedEvent) error

type GuidesRestoredHook func(ctx context.Context, change types.ChangeContext, guides []types.GuideSnapshot) error

type GuideHooks struct {
	beforeCreate             []CreateGuideHook
	afterCreate              []GuideChangedHook
	beforeUpdate             []GuideHook
	afterUpdate              []GuideChangedHook
	beforeDelete             []DeleteGuideHook
	afterDelete              []GuideDeletedHook
	beforePublish            []GuideHook
	afterPublish             []GuideChangedHook
	beforeArchive            []GuideHook
	afterArchive             []GuideChangedHook
	beforeUnarchive          []GuideHook
	afterUnarchive           []GuideChangedHook
	beforeUnpublish          []GuideHook
	afterUnpublish           []GuideChangedHook
	beforeRestore            []GuideHook
	afterRestore             []GuideChangedHook
	beforeBulkRestore        []BulkRestoreGuideHook
	afterBulkRestore         []GuidesRestoredHook
	afterPermanentDelete     []GuideDeletedHook
	afterBulkDelete          []GuidesDeletedHook
	afterBulkPermanentDelete []GuidesDeletedHook
}

func (h *GuideHooks) RegisterBeforeCreate(fn CreateGuideHook) {
	h.beforeCreate = append(h.beforeCreate, fn)
}

func (h *GuideHooks) RegisterAfterCreate(fn GuideChangedHook) {
	h.afterCreate = append(h.afterCreate, fn)
}

func (h *GuideHooks) RegisterBeforeUpdate(fn GuideHook) {
	h.beforeUpdate = append(h.beforeUpdate, fn)
}

func (h *GuideHooks) RegisterAfterUpdate(fn GuideChangedHook) {
	h.afterUpdate = append(h.afterUpdate, fn)
}

func (h *GuideHooks) RegisterBeforeDelete(fn DeleteGuideHook) {
	h.beforeDelete = append(h.beforeDelete, fn)
}

func (h *GuideHooks) RegisterAfterDelete(fn GuideDeletedHook) {
	h.afterDelete = append(h.afterDelete, fn)
}

func (h *GuideHooks) RegisterBeforePublish(fn GuideHook) {
	h.beforePublish = append(h.beforePublish, fn)
}

func (h *GuideHooks) RegisterAfterPublish(fn GuideChangedHook) {
	h.afterPublish = append(h.afterPublish, fn)
}

func (h *GuideHooks) RegisterBeforeArchive(fn GuideHook) {
	h.beforeArchive = append(h.beforeArchive, fn)
}

func (h *GuideHooks) RegisterAfterArchive(fn GuideChangedHook) {
	h.afterArchive = append(h.afterArchive, fn)
}

func (h *GuideHooks) RegisterBeforeUnarchive(fn GuideHook) {
	h.beforeUnarchive = append(h.beforeUnarchive, fn)
}

func (h *GuideHooks) RegisterAfterUnarchive(fn GuideChangedHook) {
	h.afterUnarchive = append(h.afterUnarchive, fn)
}

func (h *GuideHooks) RegisterBeforeUnpublish(fn GuideHook) {
	h.beforeUnpublish = append(h.beforeUnpublish, fn)
}

func (h *GuideHooks) RegisterAfterUnpublish(fn GuideChangedHook) {
	h.afterUnpublish = append(h.afterUnpublish, fn)
}

func (h *GuideHooks) RegisterBeforeRestore(fn GuideHook) {
	h.beforeRestore = append(h.beforeRestore, fn)
}

func (h *GuideHooks) RegisterAfterRestore(fn GuideChangedHook) {
	h.afterRestore = append(h.afterRestore, fn)
}

func (h *GuideHooks) RegisterBeforeBulkRestore(fn BulkRestoreGuideHook) {
	h.beforeBulkRestore = append(h.beforeBulkRestore, fn)
}

func (h *GuideHooks) RegisterAfterBulkRestore(fn GuidesRestoredHook) {
	h.afterBulkRestore = append(h.afterBulkRestore, fn)
}

func (h *GuideHooks) RegisterAfterPermanentDelete(fn GuideDeletedHook) {
	h.afterPermanentDelete = append(h.afterPermanentDelete, fn)
}

func (h *GuideHooks) RegisterAfterBulkDelete(fn GuidesDeletedHook) {
	h.afterBulkDelete = append(h.afterBulkDelete, fn)
}

func (h *GuideHooks) RegisterAfterBulkPermanentDelete(fn GuidesDeletedHook) {
	h.afterBulkPermanentDelete = append(h.afterBulkPermanentDelete, fn)
}

func (h *GuideHooks) BeforeCreateHooks() []CreateGuideHook           { return h.beforeCreate }
func (h *GuideHooks) AfterCreateHooks() []GuideChangedHook           { return h.afterCreate }
func (h *GuideHooks) BeforeUpdateHooks() []GuideHook                 { return h.beforeUpdate }
func (h *GuideHooks) AfterUpdateHooks() []GuideChangedHook           { return h.afterUpdate }
func (h *GuideHooks) BeforeDeleteHooks() []DeleteGuideHook           { return h.beforeDelete }
func (h *GuideHooks) AfterDeleteHooks() []GuideDeletedHook           { return h.afterDelete }
func (h *GuideHooks) BeforePublishHooks() []GuideHook                { return h.beforePublish }
func (h *GuideHooks) AfterPublishHooks() []GuideChangedHook          { return h.afterPublish }
func (h *GuideHooks) BeforeArchiveHooks() []GuideHook                { return h.beforeArchive }
func (h *GuideHooks) AfterArchiveHooks() []GuideChangedHook          { return h.afterArchive }
func (h *GuideHooks) BeforeUnarchiveHooks() []GuideHook              { return h.beforeUnarchive }
func (h *GuideHooks) AfterUnarchiveHooks() []GuideChangedHook        { return h.afterUnarchive }
func (h *GuideHooks) BeforeUnpublishHooks() []GuideHook              { return h.beforeUnpublish }
func (h *GuideHooks) AfterUnpublishHooks() []GuideChangedHook        { return h.afterUnpublish }
func (h *GuideHooks) BeforeRestoreHooks() []GuideHook                { return h.beforeRestore }
func (h *GuideHooks) AfterRestoreHooks() []GuideChangedHook          { return h.afterRestore }
func (h *GuideHooks) BeforeBulkRestoreHooks() []BulkRestoreGuideHook { return h.beforeBulkRestore }
func (h *GuideHooks) AfterBulkRestoreHooks() []GuidesRestoredHook    { return h.afterBulkRestore }
func (h *GuideHooks) AfterPermanentDeleteHooks() []GuideDeletedHook  { return h.afterPermanentDelete }
func (h *GuideHooks) AfterBulkDeleteHooks() []GuidesDeletedHook      { return h.afterBulkDelete }
func (h *GuideHooks) AfterBulkPermanentDeleteHooks() []GuidesDeletedHook {
	return h.afterBulkPermanentDelete
}
