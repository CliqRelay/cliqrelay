package aisummarize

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
	GenerateStructured(ctx context.Context, req ai.Request) (ai.Result[types.StepSummaryOutput], error)
	GenerateText(ctx context.Context, req ai.Request) (ai.Result[string], error)
}

type enginePort struct {
	engine *ai.Engine
}

func (p enginePort) GenerateStructured(ctx context.Context, req ai.Request) (ai.Result[types.StepSummaryOutput], error) {
	return ai.GenerateData[types.StepSummaryOutput](ctx, p.engine, req)
}

func (p enginePort) GenerateText(ctx context.Context, req ai.Request) (ai.Result[string], error) {
	return ai.GenerateText(ctx, p.engine, req)
}

type summarizer struct {
	engine  *ai.Engine
	port    generationPort
	enabled bool
	vision  bool
	logger  *slog.Logger
}

func NewSummarizer(engine *ai.Engine, logger *slog.Logger) interfaces.StepSummarizer {
	summarizer := &summarizer{engine: engine, logger: loggerOrDefault(logger)}
	if engine == nil {
		return summarizer
	}
	summarizer.port = enginePort{engine: engine}
	summarizer.enabled = engine.Enabled()
	summarizer.vision = engine.SupportsVision()
	return summarizer
}

func (s *summarizer) Enabled() bool {
	return s != nil && s.enabled
}

func (s *summarizer) SupportsVision() bool {
	return s != nil && s.vision
}

func (s *summarizer) Summarize(ctx context.Context, input types.StepSummaryInput) (types.StepSummaryResult, error) {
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
	s.loggerOrDefault().Error("ai step summarization failed", "error_class", ai.ErrorClass(err))
	return types.StepSummaryResult{}, mapSummarizationError(err)
}

func (s *summarizer) tryStructured(ctx context.Context, input types.StepSummaryInput, withImage bool) (types.StepSummaryResult, bool) {
	withImage = withImage && s.SupportsVision() && len(input.ImageData) > 0 && input.ImageMimeType != ""
	system, prompt := buildStructuredPrompt(input, withImage)
	req := ai.Request{Name: requestName, System: system, Prompt: prompt}
	if withImage {
		req.Media = []ai.MediaPart{{Data: input.ImageData, MimeType: input.ImageMimeType}}
	}

	result, err := s.port.GenerateStructured(ctx, req)
	if err != nil {
		s.loggerOrDefault().Error("ai step summarization structured attempt failed", "error_class", ai.ErrorClass(err), "with_image", withImage)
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

func (s *summarizer) tryText(ctx context.Context, input types.StepSummaryInput) (types.StepSummaryResult, error) {
	system, prompt := buildTextPrompt(input)
	result, err := s.port.GenerateText(ctx, ai.Request{Name: requestName, System: system, Prompt: prompt})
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

func (s *summarizer) loggerOrDefault() *slog.Logger {
	if s != nil && s.logger != nil {
		return s.logger
	}
	return slog.Default()
}

func loggerOrDefault(logger *slog.Logger) *slog.Logger {
	if logger != nil {
		return logger
	}
	return slog.Default()
}
