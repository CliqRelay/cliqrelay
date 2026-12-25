package types

import (
	"time"

	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/models"
)

type ChangeContext struct {
	// The actor who made the change
	ActorID string
	// The team that owns the guide
	TeamID uuid.UUID
}

type GuideRef struct {
	ID    uuid.UUID
	Title string
}

type StepRef struct {
	ID uuid.UUID
}

type GuideSnapshot struct {
	ID              uuid.UUID
	TeamID          uuid.UUID
	CreatorID       *string
	Title           string
	Description     *string
	Status          models.GuideStatus
	Visibility      models.Visibility
	DurationSeconds int
	Metadata        map[string]any
	PublishedAt     *time.Time
	ArchivedAt      *time.Time
	DeletedAt       *time.Time
	RestoredAt      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type StepSnapshot struct {
	ID            uuid.UUID
	GuideID       uuid.UUID
	Type          models.StepType
	SortOrder     string
	Notes         *string
	Action        *models.StepAction
	ActionText    *string
	URL           *string
	TargetElement map[string]any
	CanvasContent *models.StepCanvasContent
	MediaAssets   []MediaAssetSnapshot
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type MediaAssetSnapshot struct {
	ID          uuid.UUID
	StepID      uuid.UUID
	StoragePath string
	MimeType    *string
	AltText     *string
	Height      *int
	Width       *int
	ByteSize    *int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type GuideExportSnapshot struct {
	ID           uuid.UUID
	GuideID      uuid.UUID
	UserID       string
	Format       models.ExportGuideFormat
	Status       models.ExportStatus
	StoragePath  *string
	ErrorMessage *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type StepEvent struct {
	Step  StepSnapshot
	Guide GuideRef
}

type StepsReorderedEvent struct {
	Guide GuideRef
	Steps []StepSnapshot
}

type MediaAssetEvent struct {
	MediaAsset MediaAssetSnapshot
	Step       StepRef
	Guide      GuideRef
}

type GuideExportEvent struct {
	Export GuideExportSnapshot
	Guide  GuideRef
}

type GuideDeletedEvent struct {
	GuideID uuid.UUID
	TeamID  uuid.UUID
}

type StepDeletedEvent struct {
	StepID  uuid.UUID
	GuideID uuid.UUID
	TeamID  uuid.UUID
}

type MediaAssetDeletedEvent struct {
	MediaAssetID uuid.UUID
	StepID       uuid.UUID
	GuideID      uuid.UUID
	TeamID       uuid.UUID
}
