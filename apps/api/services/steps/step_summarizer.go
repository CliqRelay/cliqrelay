package steps

import (
	"context"
	"errors"
	"log/slog"
	"strings"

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

	withImage = imageEligible(withImage, p.SupportsVision(), input)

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
	logger  *slog.Logger
}

func NewStepSummarizer(engine *ai.Engine, logger *slog.Logger) interfaces.StepSummarizer {
	summarizer := &stepSummarizer{logger: loggerOrDefault(logger)}
	if engine == nil {
		return summarizer
	}
	summarizer.port = &aiGenerationPort{engine: engine}
	summarizer.enabled = engine.Enabled()
	return summarizer
}

func (s *stepSummarizer) Enabled() bool {
	return s != nil && s.enabled
}

func (s *stepSummarizer) SupportsVision() bool {
	return s != nil && s.port != nil && s.port.SupportsVision()
}

func (s *stepSummarizer) Summarize(ctx context.Context, input types.StepSummaryInput) (types.StepSummaryResult, error) {
	if !s.Enabled() || s.port == nil {
		return types.StepSummaryResult{}, constants.ErrAISummarizationNotConfigured
	}

	if result, ok := s.tryStructured(ctx, input, true); ok {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return types.StepSummaryResult{}, mapSummarizationError(err)
	}

	if result, ok := s.tryStructured(ctx, input, false); ok {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return types.StepSummaryResult{}, mapSummarizationError(err)
	}

	result, err := s.tryText(ctx, input)
	if err == nil {
		return result, nil
	}
	loggerOrDefault(s.logger).Error("ai step summarization failed", "error_class", ai.ErrorClass(err))
	return types.StepSummaryResult{}, mapSummarizationError(err)
}

func (s *stepSummarizer) tryStructured(ctx context.Context, input types.StepSummaryInput, withImage bool) (types.StepSummaryResult, bool) {
	withImage = imageEligible(withImage, s.SupportsVision(), input)

	result, err := s.port.GenerateStructured(ctx, input, withImage)
	if err != nil {
		loggerOrDefault(s.logger).Error("ai step summarization structured attempt failed", "error_class", ai.ErrorClass(err), "with_image", withImage)
		return types.StepSummaryResult{}, false
	}

	output, valid := validateOutput(result.Output)
	if !valid {
		return types.StepSummaryResult{}, false
	}

	if !withImage {
		result.VisionUsed = false
	}
	return types.StepSummaryResult{Output: output, VisionUsed: result.VisionUsed}, true
}

func (s *stepSummarizer) tryText(ctx context.Context, input types.StepSummaryInput) (types.StepSummaryResult, error) {
	result, err := s.port.GenerateText(ctx, input)
	if err != nil {
		return types.StepSummaryResult{}, err
	}

	summary := cleanText(result.Text)
	if summary == "" {
		return types.StepSummaryResult{}, ai.ErrModelFailure
	}

	return types.StepSummaryResult{
		Output: types.StepSummaryOutput{
			Title:   truncateRunes(fallbackTitle(input), maxTitleRunes),
			Summary: truncateRunes(summary, maxSummaryRunes),
		},
		VisionUsed: false,
	}, nil
}

func validateOutput(output types.StepSummaryOutput) (types.StepSummaryOutput, bool) {
	title := strings.TrimSpace(output.Title)
	summary := strings.TrimSpace(output.Summary)
	if title == "" || summary == "" {
		return types.StepSummaryOutput{}, false
	}
	return types.StepSummaryOutput{
		Title:   truncateRunes(title, maxTitleRunes),
		Summary: truncateRunes(summary, maxSummaryRunes),
	}, true
}

func fallbackTitle(input types.StepSummaryInput) string {
	if title := strings.TrimSpace(stringValue(input.ActionText)); title != "" {
		return title
	}
	if input.CanvasContent != nil {
		if heading := strings.TrimSpace(stringValue(input.CanvasContent.HeadingText)); heading != "" {
			return heading
		}
		if input.CanvasContent.Type == models.StepCanvasTypeCode {
			if caption := strings.TrimSpace(stringValue(input.CanvasContent.Caption)); caption != "" {
				return caption
			}
		}
	}
	return "Untitled step"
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
	return constants.ErrAISummarizationFailed
}

func loggerOrDefault(logger *slog.Logger) *slog.Logger {
	if logger != nil {
		return logger
	}
	return slog.Default()
}
