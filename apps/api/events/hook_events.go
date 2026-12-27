package events

// HookEvent names the change an after hook observes. It labels logs and is never published.
type HookEvent string

const (
	HookUserSignedUp HookEvent = "user.signed_up"

	HookGuideCreated                HookEvent = "guide.created"
	HookGuideUpdated                HookEvent = "guide.updated"
	HookGuidePublished              HookEvent = "guide.published"
	HookGuideUnpublished            HookEvent = "guide.unpublished"
	HookGuideArchived               HookEvent = "guide.archived"
	HookGuideUnarchived             HookEvent = "guide.unarchived"
	HookGuideRestored               HookEvent = "guide.restored"
	HookGuideDeleted                HookEvent = "guide.deleted"
	HookGuidePermanentlyDeleted     HookEvent = "guide.permanently_deleted"
	HookGuideBulkDeleted            HookEvent = "guide.bulk_deleted"
	HookGuideBulkPermanentlyDeleted HookEvent = "guide.bulk_permanently_deleted"
	HookGuideBulkRestored           HookEvent = "guide.bulk_restored"

	HookStepCreated    HookEvent = "step.created"
	HookStepUpdated    HookEvent = "step.updated"
	HookStepDuplicated HookEvent = "step.duplicated"
	HookStepDeleted    HookEvent = "step.deleted"
	HookStepReordered  HookEvent = "step.reordered"

	HookMediaAssetCreated HookEvent = "media_asset.created"
	HookMediaAssetUpdated HookEvent = "media_asset.updated"
	HookMediaAssetDeleted HookEvent = "media_asset.deleted"

	HookGuideExportRequested  HookEvent = "guide_export.requested"
	HookGuideExportProcessing HookEvent = "guide_export.processing"
	HookGuideExportCompleted  HookEvent = "guide_export.completed"
	HookGuideExportFailed     HookEvent = "guide_export.failed"
)
