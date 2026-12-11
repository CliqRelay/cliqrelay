package models

import (
	"fmt"
	"math"
	"time"

	"github.com/swaggest/jsonschema-go"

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
	X      float64  `json:"x"`
	Y      float64  `json:"y"`
	Width  float64  `json:"width"`
	Height float64  `json:"height"`
	Mode   MaskMode `json:"mode"`
}

type AppliedRedactions struct {
	Boxes     []RedactionBox `json:"boxes"`
	AppliedAt time.Time      `json:"applied_at"`
	AppliedBy string         `json:"applied_by"`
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
