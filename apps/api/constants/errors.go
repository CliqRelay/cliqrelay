package constants

import "errors"

var (
	ErrUnauthorized = errors.New("unauthorized")

	ErrInvalidUserID           = errors.New("invalid user ID")
	ErrInvalidGuideID          = errors.New("invalid guide ID")
	ErrGuideNotFound           = errors.New("guide not found")
	ErrGuideDeleted            = errors.New("guide has been deleted")
	ErrGuidePermanentlyDeleted = errors.New("guide has been permanently deleted")
	ErrGuideNotOwnedByUser     = errors.New("you do not own this guide")

	ErrInvalidStepID         = errors.New("invalid step ID")
	ErrStepNotFound          = errors.New("step not found")
	ErrInvalidStoragePath    = errors.New("invalid storage path")
	ErrStoragePathInUse      = errors.New("storage path is already in use")
	ErrInvalidMediaAssetID   = errors.New("invalid media asset ID")
	ErrMediaAssetNotFound    = errors.New("media asset not found")
	ErrInvalidContentType    = errors.New("invalid content type")
	ErrInvalidFileSize       = errors.New("invalid file size")
	ErrStepNotInGuide        = errors.New("step does not belong to the specified guide")
	ErrDuplicateClientID     = errors.New("client id already exists")
	ErrMediaAssetCopyFailed  = errors.New("failed to copy media asset")
	ErrStepMediaNotSupported = errors.New("step does not support media")
	ErrInvalidRedaction      = errors.New("invalid redaction")
	ErrRedactionUnsupported  = errors.New("media asset does not support redaction")

	ErrOrganizationNotFound       = errors.New("organization not found")
	ErrOrganizationAccessDenied   = errors.New("organization access denied")
	ErrOrganizationMemberNotFound = errors.New("organization membership not found")

	ErrTeamNotFound     = errors.New("team not found")
	ErrTeamAccessDenied = errors.New("team access denied")

	ErrClientIDConflict = errors.New("client id conflicts with an existing resource")

	ErrCommitOutcomeUnknown = errors.New("write may or may not have been committed")

	ErrGuideAccessDenied       = errors.New("you do not have permission to access this guide")
	ErrGuideCreateDenied       = errors.New("you do not have permission to create guides")
	ErrGuideEditDenied         = errors.New("you do not have permission to edit this guide")
	ErrGuideReadDenied         = errors.New("you do not have permission to view this guide")
	ErrGuideDeleteDenied       = errors.New("you do not have permission to delete this guide")
	ErrCannotSetGuideToPrivate = errors.New("only the creator can set a guide to private")

	ErrAISummarizationNotConfigured = errors.New("AI summarization is not configured")
	ErrAISummarizationFailed        = errors.New("AI summarization failed")
	ErrTooManyStepsToSummarize      = errors.New("guide has too many steps to summarize in one request")
)
