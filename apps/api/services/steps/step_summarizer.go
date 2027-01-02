package steps

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/CliqRelay/cliqrelay/ai"
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

const (
	maxTitleRunes   = 120
	maxSummaryRunes = 500
	requestName     = "summarize-step"
)

const defaultSummarizeTimeout = 2 * time.Minute

type generationPort interface {
	GenerateStructured(ctx context.Context, input types.StepSummaryInput, withImage bool) (ai.Result[types.StepSummaryOutput], error)
	GenerateText(ctx context.Context, input types.StepSummaryInput) (ai.Result[string], error)
	SupportsVision() bool
}

func imageEligible(withImage bool, supportsVision bool, input types.StepSummaryInput) bool {
	return withImage && supportsVision && len(input.ImageData) > 0 && input.ImageMimeType != ""
}

type aiGenerationPort struct {
	engine *ai.Engine
}

func (p *aiGenerationPort) GenerateStructured(ctx context.Context, input types.StepSummaryInput, withImage bool) (ai.Result[types.StepSummaryOutput], error) {
	if p.engine == nil || !p.engine.Enabled() {
		return ai.Result[types.StepSummaryOutput]{}, ai.ErrNotConfigured
	}

	req := ai.GenerationRequest{
		Name:   requestName,
		System: structuredSystemPrompt(withImage),
		Prompt: structuredUserPrompt(input, withImage),
	}
	if withImage {
		req.Media = []ai.MediaPart{{Data: input.ImageData, MimeType: input.ImageMimeType}}
	}

	return ai.GenerateData[types.StepSummaryOutput](ctx, p.engine, req)
}

func (p *aiGenerationPort) SupportsVision() bool {
	return p.engine != nil && p.engine.SupportsVision()
}

func (p *aiGenerationPort) GenerateText(ctx context.Context, input types.StepSummaryInput) (ai.Result[string], error) {
	if p.engine == nil || !p.engine.Enabled() {
		return ai.Result[string]{}, ai.ErrNotConfigured
	}

	req := ai.GenerationRequest{
		Name:   requestName,
		System: textSystemPrompt,
		Prompt: textUserPrompt(input),
	}

	return ai.GenerateText(ctx, p.engine, req)
}

type stepSummarizer struct {
	port    generationPort
	enabled bool
	timeout time.Duration
	logger  *slog.Logger
}

func NewStepSummarizer(engine *ai.Engine, logger *slog.Logger) interfaces.StepSummarizer {
	summarizer := &stepSummarizer{logger: loggerOrDefault(logger)}
	if engine == nil {
		return summarizer
	}
	summarizer.port = &aiGenerationPort{engine: engine}
	summarizer.enabled = engine.Enabled()
	summarizer.timeout = engine.RequestTimeout()
	return summarizer
}

func (s *stepSummarizer) Enabled() bool {
	return s != nil && s.enabled
}

func (s *stepSummarizer) SupportsVision() bool {
	return s != nil && s.port != nil && s.port.SupportsVision()
}

func (s *stepSummarizer) Summarize(ctx context.Context, input types.StepSummaryInput) (types.SummarizeStepResult, error) {
	if !s.Enabled() || s.port == nil {
		return types.SummarizeStepResult{}, constants.ErrAISummarizationNotConfigured
	}

	ctx, cancel := context.WithTimeout(ctx, s.totalTimeout())
	defer cancel()

	if result, ok := s.tryStructured(ctx, input, true); ok {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return types.SummarizeStepResult{}, mapSummarizationError(err)
	}

	if result, ok := s.tryStructured(ctx, input, false); ok {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return types.SummarizeStepResult{}, mapSummarizationError(err)
	}

	result, err := s.tryText(ctx, input)
	if err == nil {
		return result, nil
	}
	loggerOrDefault(s.logger).Error("ai step summarization failed", "error_class", ai.ErrorClass(err))
	return types.SummarizeStepResult{}, mapSummarizationError(err)
}

func (s *stepSummarizer) totalTimeout() time.Duration {
	if s.timeout > 0 {
		return 2 * s.timeout
	}
	return defaultSummarizeTimeout
}

func (s *stepSummarizer) tryStructured(ctx context.Context, input types.StepSummaryInput, withImage bool) (types.SummarizeStepResult, bool) {
	withImage = imageEligible(withImage, s.SupportsVision(), input)

	result, err := s.port.GenerateStructured(ctx, input, withImage)
	if err != nil {
		loggerOrDefault(s.logger).Error("ai step summarization structured attempt failed", "error_class", ai.ErrorClass(err), "with_image", withImage)
		return types.SummarizeStepResult{}, false
	}

	output, reason := validateOutput(result.Output)
	if reason != "" {
		loggerOrDefault(s.logger).Warn("ai step summarization structured output invalid", "with_image", withImage, "reason", reason)
		return types.SummarizeStepResult{}, false
	}

	if !withImage {
		result.VisionUsed = false
	}
	return types.SummarizeStepResult{Output: output, VisionUsed: result.VisionUsed}, true
}

func (s *stepSummarizer) tryText(ctx context.Context, input types.StepSummaryInput) (types.SummarizeStepResult, error) {
	result, err := s.port.GenerateText(ctx, input)
	if err != nil {
		return types.SummarizeStepResult{}, err
	}

	summary := cleanText(result.Text)
	if summary == "" {
		return types.SummarizeStepResult{}, ai.ErrModelFailure
	}

	return types.SummarizeStepResult{
		Output: types.StepSummaryOutput{
			Title:   truncateRunes(fallbackTitle(input), maxTitleRunes),
			Summary: truncateRunes(summary, maxSummaryRunes),
		},
		VisionUsed: false,
	}, nil
}

func validateOutput(output types.StepSummaryOutput) (types.StepSummaryOutput, string) {
	title := strings.TrimSpace(output.Title)
	summary := strings.TrimSpace(output.Summary)
	switch {
	case title == "" && summary == "":
		return types.StepSummaryOutput{}, "empty_title_and_summary"
	case title == "":
		return types.StepSummaryOutput{}, "empty_title"
	case summary == "":
		return types.StepSummaryOutput{}, "empty_summary"
	}
	return types.StepSummaryOutput{
		Title:   truncateRunes(title, maxTitleRunes),
		Summary: truncateRunes(summary, maxSummaryRunes),
	}, ""
}

func fallbackTitle(input types.StepSummaryInput) string {
	if title := displayText(input.ActionText, input.CanvasContent); title != "" {
		return title
	}
	if input.CanvasContent != nil && input.CanvasContent.Type == models.StepCanvasTypeCode {
		if caption := strings.TrimSpace(stringValue(input.CanvasContent.Caption)); caption != "" {
			return caption
		}
	}
	return "Untitled step"
}

func displayText(actionText *string, canvasContent *models.StepCanvasContent) string {
	if text := strings.TrimSpace(stringValue(actionText)); text != "" {
		return text
	}
	if canvasContent != nil {
		return strings.TrimSpace(stringValue(canvasContent.HeadingText))
	}
	return ""
}

func cleanText(text string) string {
	return truncateRunes(strings.Join(strings.Fields(text), " "), maxSummaryRunes)
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

func mapSummarizationError(err error) error {
	if errors.Is(err, ai.ErrNotConfigured) {
		return constants.ErrAISummarizationNotConfigured
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return constants.ErrAISummarizationFailed
}

func loggerOrDefault(logger *slog.Logger) *slog.Logger {
	if logger != nil {
		return logger
	}
	return slog.Default()
}
