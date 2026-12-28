package ai

import (
	"errors"
	"fmt"
)

var (
	ErrNotConfigured = errors.New("ai: not configured")
	ErrInvalidOutput = errors.New("ai: invalid model output")
	ErrModelFailure  = errors.New("ai: model failure")
)

type MediaPart struct {
	Data     []byte
	MimeType string
}

type GenerationRequest struct {
	Name   string
	System string
	Prompt string
	Media  []MediaPart
}

type Result[T any] struct {
	Output     T
	Text       string
	VisionUsed bool
	ModelID    string
}

func invalidOutputError(raw string) error {
	return fmt.Errorf("%w: %s", ErrInvalidOutput, raw)
}

func ErrorClass(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotConfigured):
		return "not_configured"
	case errors.Is(err, ErrInvalidOutput):
		return "invalid_output"
	case errors.Is(err, ErrModelFailure):
		return "model_failure"
	default:
		return "model_failure"
	}
}
