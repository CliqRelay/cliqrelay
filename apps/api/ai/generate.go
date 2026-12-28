package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	genkitaipb "github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core/status"
)

func GenerateData[Out any](ctx context.Context, e *Engine, req GenerationRequest) (Result[Out], error) {
	var zero Result[Out]

	start := time.Now()
	out, text, visionUsed, err := callData[Out](ctx, e, req)
	if err != nil {
		return zero, err
	}

	e.logCall(req.Name, e.modelID(), time.Since(start), visionUsed, nil)
	return Result[Out]{
		Output:     *out,
		Text:       text,
		VisionUsed: visionUsed,
		ModelID:    e.modelID(),
	}, nil
}

func GenerateText(ctx context.Context, e *Engine, req GenerationRequest) (Result[string], error) {
	var zero Result[string]

	start := time.Now()
	text, visionUsed, err := e.callText(ctx, req)
	if err != nil {
		return zero, err
	}

	e.logCall(req.Name, e.modelID(), time.Since(start), visionUsed, nil)
	return Result[string]{
		Output:     text,
		Text:       text,
		VisionUsed: visionUsed,
		ModelID:    e.modelID(),
	}, nil
}

func (e *Engine) callText(ctx context.Context, req GenerationRequest) (string, bool, error) {
	if e == nil || !e.Enabled() {
		e.logCall(req.Name, e.modelID(), 0, false, ErrNotConfigured)
		return "", false, ErrNotConfigured
	}

	start := time.Now()
	req, visionUsed := e.prepareGenerationRequest(req)

	callCtx, cancel := e.callContext(ctx)
	defer cancel()

	resp, err := e.generateText(callCtx, req)
	if err != nil {
		mapped := mapModelError(err)
		e.logCall(req.Name, e.spec.ID, time.Since(start), visionUsed, mapped)
		return "", visionUsed, mapped
	}

	if resp == nil || isAbnormalFinish(resp.FinishReason) {
		mapped := abnormalFinishError(resp)
		e.logCall(req.Name, e.spec.ID, time.Since(start), visionUsed, mapped)
		return "", visionUsed, mapped
	}

	return responseText(resp), visionUsed, nil
}

func isAbnormalFinish(reason genkitaipb.FinishReason) bool {
	switch reason {
	case genkitaipb.FinishReasonBlocked, genkitaipb.FinishReasonAborted, genkitaipb.FinishReasonFailed, genkitaipb.FinishReasonInterrupted, genkitaipb.FinishReasonOther:
		return true
	default:
		return false
	}
}

func abnormalFinishError(resp *genkitaipb.ModelResponse) error {
	if resp == nil {
		return fmt.Errorf("%w: empty model response", ErrModelFailure)
	}
	if resp.FinishReason == genkitaipb.FinishReasonBlocked {
		if resp.FinishMessage != "" {
			return fmt.Errorf("%w: %w: %s", ErrModelFailure, genkitaipb.ErrGenerationBlocked, resp.FinishMessage)
		}
		return fmt.Errorf("%w: %w", ErrModelFailure, genkitaipb.ErrGenerationBlocked)
	}
	return fmt.Errorf("%w: generation finished with reason %q", ErrModelFailure, resp.FinishReason)
}

func (e *Engine) generateText(ctx context.Context, req GenerationRequest) (*genkitaipb.ModelResponse, error) {
	if e.generate != nil {
		return e.generate(ctx, e, req)
	}
	return runGenerateText(ctx, e, req)
}

func callData[Out any](ctx context.Context, e *Engine, req GenerationRequest) (*Out, string, bool, error) {
	if e == nil || !e.Enabled() {
		e.logCall(req.Name, e.modelID(), 0, false, ErrNotConfigured)
		return nil, "", false, ErrNotConfigured
	}

	start := time.Now()
	req, visionUsed := e.prepareGenerationRequest(req)

	callCtx, cancel := e.callContext(ctx)
	defer cancel()

	out, resp, err := generateData[Out](callCtx, e, req)
	if err != nil {
		mapped := mapModelError(err)
		if errors.Is(mapped, ErrInvalidOutput) {
			if raw := responseText(resp); raw != "" && !strings.Contains(mapped.Error(), raw) {
				mapped = fmt.Errorf("%w: %s", mapped, raw)
			}
		}
		e.logCall(req.Name, e.spec.ID, time.Since(start), visionUsed, mapped)
		return nil, "", visionUsed, mapped
	}

	if out == nil {
		invalid := invalidOutputError(responseText(resp))
		e.logCall(req.Name, e.spec.ID, time.Since(start), visionUsed, invalid)
		return nil, "", visionUsed, invalid
	}

	return out, responseText(resp), visionUsed, nil
}

func generateData[Out any](ctx context.Context, e *Engine, req GenerationRequest) (*Out, *genkitaipb.ModelResponse, error) {
	if e.generate != nil {
		return decodeGeneratedData[Out](ctx, e, req)
	}
	return runGenerateData[Out](ctx, e, req)
}

func decodeGeneratedData[Out any](ctx context.Context, e *Engine, req GenerationRequest) (*Out, *genkitaipb.ModelResponse, error) {
	resp, err := e.generate(ctx, e, req)
	if err != nil {
		return nil, resp, err
	}

	if resp != nil && resp.FinishReason == genkitaipb.FinishReasonBlocked {
		return nil, resp, genkitaipb.ErrGenerationBlocked
	}

	text := responseText(resp)
	if strings.TrimSpace(text) == "" {
		return nil, resp, invalidOutputError(text)
	}

	var out Out
	if err := resp.Output(&out); err != nil {
		return nil, resp, invalidOutputError(text)
	}

	return &out, resp, nil
}

func responseText(resp *genkitaipb.ModelResponse) string {
	if resp == nil {
		return ""
	}
	return resp.Text()
}

func (e *Engine) modelID() string {
	if e == nil {
		return ""
	}
	return e.spec.ID
}

func (e *Engine) prepareGenerationRequest(req GenerationRequest) (GenerationRequest, bool) {
	if !e.SupportsVision() || len(req.Media) == 0 {
		req.Media = nil
		return req, false
	}
	return req, true
}

func (e *Engine) callContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if e.timeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, e.timeout)
}

func mapModelError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrInvalidOutput) {
		return err
	}
	if errors.Is(err, status.ErrInvalidOutput) {
		return fmt.Errorf("%w: %w", ErrInvalidOutput, err)
	}
	return fmt.Errorf("%w: %w", ErrModelFailure, err)
}

func MapModelError(err error) error {
	return mapModelError(err)
}

func (e *Engine) logCall(name, modelID string, duration time.Duration, visionUsed bool, err error) {
	logger := e.loggerOrDefault()
	logger.Info("ai generate",
		slog.String("name", name),
		slog.String("model", modelID),
		slog.Duration("duration", duration),
		slog.Bool("vision_used", visionUsed),
		slog.String("error_class", ErrorClass(err)),
	)
}

func (e *Engine) loggerOrDefault() *slog.Logger {
	if e != nil && e.logger != nil {
		return e.logger
	}
	return slog.Default()
}
