package models

import (
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/swaggest/jsonschema-go"
	"github.com/uptrace/bun"

	"github.com/CliqRelay/cliqrelay/constants"
)

const (
	MaxRedactionBoxes   = 100
	MinRedactionBoxSize = 0.005
	redactionOverlapEps = 1e-6
	redactionBoundsEps  = 1e-6
)

type MaskMode string

const (
	MaskModeBlur  MaskMode = "blur"
	MaskModeSolid MaskMode = "solid"
)

func (MaskMode) PrepareJSONSchema(schema *jsonschema.Schema) error {
	schema.WithType(jsonschema.String.Type())
	schema.Enum = []any{
		string(MaskModeBlur),
		string(MaskModeSolid),
	}
	schema.WithDescription("How a redaction box hides its content")
	return nil
}

type RedactionBox struct {
	X         float64   `json:"x"`
	Y         float64   `json:"y"`
	Width     float64   `json:"width"`
	Height    float64   `json:"height"`
	Mode      MaskMode  `json:"mode"`
	AppliedAt time.Time `json:"applied_at"`
	AppliedBy uuid.UUID `json:"applied_by"`
}

type MediaAsset struct {
	bun.BaseModel `bun:"table:media_assets"`

	ID          uuid.UUID      `json:"id" bun:"column:id,pk" required:"true"`
	StepID      uuid.UUID      `json:"step_id" bun:"column:step_id" required:"true"`
	StoragePath string         `json:"storage_path" bun:"column:storage_path" required:"true"`
	Thumbnail   *string        `json:"thumbnail,omitempty" bun:"column:thumbnail" nullable:"true"`
	URL         *string        `json:"url,omitempty" bun:"-" nullable:"true"`
	MimeType    *string        `json:"mime_type,omitempty" bun:"column:mime_type" nullable:"true"`
	AltText     *string        `json:"alt_text,omitempty" bun:"column:alt_text" nullable:"true"`
	Height      *int           `json:"height,omitempty" bun:"column:height" nullable:"true"`
	Width       *int           `json:"width,omitempty" bun:"column:width" nullable:"true"`
	ByteSize    *int           `json:"byte_size,omitempty" bun:"column:byte_size" nullable:"true"`
	Redactions  []RedactionBox `json:"redactions,omitempty" bun:"column:redactions,type:jsonb" nullable:"true"`
	CreatedAt   time.Time      `json:"created_at" bun:"column:created_at,default:current_timestamp" required:"true"`
	UpdatedAt   time.Time      `json:"updated_at" bun:"column:updated_at,default:current_timestamp" required:"true"`
}

func ValidateRedactionBoxes(boxes []RedactionBox) error {
	if len(boxes) == 0 || len(boxes) > MaxRedactionBoxes {
		return fmt.Errorf("%w: box count must be between 1 and %d", constants.ErrInvalidRedaction, MaxRedactionBoxes)
	}

	for _, box := range boxes {
		if !isFinite(box.X) || !isFinite(box.Y) || !isFinite(box.Width) || !isFinite(box.Height) {
			return fmt.Errorf("%w: box coordinates must be finite", constants.ErrInvalidRedaction)
		}
		if box.X < 0 || box.Y < 0 || box.Width < MinRedactionBoxSize || box.Height < MinRedactionBoxSize {
			return fmt.Errorf("%w: box is too small or negative", constants.ErrInvalidRedaction)
		}
		if box.Mode != "" && box.Mode != MaskModeBlur && box.Mode != MaskModeSolid {
			return fmt.Errorf("%w: unknown mask mode", constants.ErrInvalidRedaction)
		}
		if box.X+box.Width > 1+redactionBoundsEps || box.Y+box.Height > 1+redactionBoundsEps {
			return fmt.Errorf("%w: box exceeds image bounds", constants.ErrInvalidRedaction)
		}
	}

	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			if boxesOverlap(boxes[i], boxes[j]) {
				return fmt.Errorf("%w: boxes must not overlap", constants.ErrInvalidRedaction)
			}
		}
	}

	return nil
}

func boxesOverlap(a, b RedactionBox) bool {
	overlapWidth := math.Min(a.X+a.Width, b.X+b.Width) - math.Max(a.X, b.X)
	overlapHeight := math.Min(a.Y+a.Height, b.Y+b.Height) - math.Max(a.Y, b.Y)
	return overlapWidth > redactionOverlapEps && overlapHeight > redactionOverlapEps
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
