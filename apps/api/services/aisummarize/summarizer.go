package aisummarize

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	genkitaipb "github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core"
	"github.com/firebase/genkit/go/genkit"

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
}

type flowInput struct {
	Structured bool        `json:"structured"`
	Prompt     promptInput `json:"prompt"`
}

type flowOutput struct {
	Output     *types.StepSummaryOutput `json:"output,omitempty"`
	Text       string                   `json:"text,omitempty"`
	VisionUsed bool                     `json:"vision_used"`
	ModelID    string                   `json:"model_id"`
}

type enginePort struct {
	engine           *ai.Engine
	logger           *slog.Logger
	flow             *core.Flow[flowInput, flowOutput, struct{}]
	structuredPrompt *genkitaipb.DataPrompt[promptInput, *types.StepSummaryOutput]
	textPrompt       *genkitaipb.DataPrompt[promptInput, string]
}

func newEnginePort(engine *ai.Engine, logger *slog.Logger) *enginePort {
	port := &enginePort{engine: engine, logger: loggerOrDefault(logger)}

	g := engine.Genkit()
	if g == nil {
		return port
	}

	port.structuredPrompt = lookupOrDefineStructuredPrompt(g)
	port.textPrompt = lookupOrDefineTextPrompt(g)
	if !flowRegistered(g, summarizeFlowName) {
		port.flow = genkit.DefineFlow(g, summarizeFlowName, func(ctx context.Context, in flowInput) (flowOutput, error) {
			return port.runFlow(ctx, in)
		})
	}

	return port
}

func lookupOrDefineStructuredPrompt(g *genkit.Genkit) *genkitaipb.DataPrompt[promptInput, *types.StepSummaryOutput] {
	if prompt := genkit.LookupDataPrompt[promptInput, *types.StepSummaryOutput](g, structuredPromptName); prompt != nil {
		return prompt
	}
	return genkit.DefineDataPrompt[promptInput, *types.StepSummaryOutput](g, structuredPromptName,
		genkitaipb.WithSystem(structuredSystemTemplate),
		genkitaipb.WithPrompt(structuredUserTemplate),
	)
}

func lookupOrDefineTextPrompt(g *genkit.Genkit) *genkitaipb.DataPrompt[promptInput, string] {
	if prompt := genkit.LookupDataPrompt[promptInput, string](g, textPromptName); prompt != nil {
		return prompt
	}
	return genkit.DefineDataPrompt[promptInput, string](g, textPromptName,
		genkitaipb.WithSystem(textSystemTemplate),
		genkitaipb.WithPrompt(textUserTemplate),
	)
}

func flowRegistered(g *genkit.Genkit, name string) bool {
	for _, flow := range genkit.ListFlows(g) {
		if flow.Name() == name {
			return true
		}
	}
	return false
}

func (p *enginePort) GenerateStructured(ctx context.Context, input types.StepSummaryInput, withImage bool) (ai.Result[types.StepSummaryOutput], error) {
	if p.engine == nil || !p.engine.Enabled() || p.structuredPrompt == nil {
		p.logCall(0, withImage, ai.ErrNotConfigured)
		return ai.Result[types.StepSummaryOutput]{}, ai.ErrNotConfigured
	}

	promptIn := p.promptInputFor(input, withImage)

	start := time.Now()
	callCtx, cancel := p.callContext(ctx)
	defer cancel()

	out, err := p.execute(callCtx, flowInput{Structured: true, Prompt: promptIn})
	if err != nil {
		mapped := ai.MapModelError(err)
		p.logCall(time.Since(start), promptIn.WithImage, mapped)
		return ai.Result[types.StepSummaryOutput]{}, mapped
	}

	if out.Output == nil {
		invalid := fmt.Errorf("%w: %s", ai.ErrInvalidOutput, out.Text)
		p.logCall(time.Since(start), promptIn.WithImage, invalid)
		return ai.Result[types.StepSummaryOutput]{}, invalid
	}

	p.logCall(time.Since(start), promptIn.WithImage, nil)
	return ai.Result[types.StepSummaryOutput]{
		Output:     *out.Output,
		Text:       out.Text,
		VisionUsed: out.VisionUsed,
		ModelID:    p.engine.Model().ID,
	}, nil
}

func (p *enginePort) GenerateText(ctx context.Context, input types.StepSummaryInput) (ai.Result[string], error) {
	if p.engine == nil || !p.engine.Enabled() || p.textPrompt == nil {
		p.logCall(0, false, ai.ErrNotConfigured)
		return ai.Result[string]{}, ai.ErrNotConfigured
	}

	promptIn := p.promptInputFor(input, false)

	start := time.Now()
	callCtx, cancel := p.callContext(ctx)
	defer cancel()

	out, err := p.execute(callCtx, flowInput{Structured: false, Prompt: promptIn})
	if err != nil {
		mapped := ai.MapModelError(err)
		p.logCall(time.Since(start), false, mapped)
		return ai.Result[string]{}, mapped
	}

	p.logCall(time.Since(start), false, nil)
	return ai.Result[string]{
		Output:     out.Text,
		Text:       out.Text,
		VisionUsed: false,
		ModelID:    p.engine.Model().ID,
	}, nil
}

func (p *enginePort) execute(ctx context.Context, in flowInput) (flowOutput, error) {
	if p.flow != nil {
		return p.flow.Run(ctx, in)
	}
	return p.runFlow(ctx, in)
}

func (p *enginePort) runFlow(ctx context.Context, in flowInput) (flowOutput, error) {
	if in.Structured {
		output, resp, err := p.structuredPrompt.Execute(ctx, in.Prompt, genkitaipb.WithModelName(p.engine.ModelRef()))
		if err != nil {
			return flowOutput{}, err
		}
		return flowOutput{
			Output:     output,
			Text:       responseText(resp),
			VisionUsed: in.Prompt.WithImage,
			ModelID:    p.engine.Model().ID,
		}, nil
	}

	text, _, err := p.textPrompt.Execute(ctx, in.Prompt, genkitaipb.WithModelName(p.engine.ModelRef()))
	if err != nil {
		return flowOutput{}, err
	}
	return flowOutput{
		Text:    text,
		ModelID: p.engine.Model().ID,
	}, nil
}

func responseText(resp *genkitaipb.ModelResponse) string {
	if resp == nil {
		return ""
	}
	return resp.Text()
}

func (p *enginePort) promptInputFor(input types.StepSummaryInput, withImage bool) promptInput {
	withImage = withImage && p.engine.SupportsVision() && len(input.ImageData) > 0 && input.ImageMimeType != ""

	promptIn := promptInput{
		StepFields: formatStepFields(input),
		WithImage:  withImage,
	}
	if withImage {
		promptIn.ImageDataURL = "data:" + input.ImageMimeType + ";base64," + base64.StdEncoding.EncodeToString(input.ImageData)
		promptIn.ImageMimeType = input.ImageMimeType
	}
	return promptIn
}

func (p *enginePort) callContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if timeout := p.engine.RequestTimeout(); timeout > 0 {
		return context.WithTimeout(ctx, timeout)
	}
	return ctx, func() {}
}

func (p *enginePort) logCall(duration time.Duration, visionUsed bool, err error) {
	modelID := ""
	if p.engine != nil {
		modelID = p.engine.Model().ID
	}
	p.loggerOrDefault().Info("ai generate",
		"name", requestName,
		"model", modelID,
		"duration", duration,
		"vision_used", visionUsed,
		"error_class", ai.ErrorClass(err),
	)
}

func (p *enginePort) loggerOrDefault() *slog.Logger {
	if p != nil && p.logger != nil {
		return p.logger
	}
	return slog.Default()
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
	summarizer.port = newEnginePort(engine, summarizer.logger)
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

	result, err := s.port.GenerateStructured(ctx, input, withImage)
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
