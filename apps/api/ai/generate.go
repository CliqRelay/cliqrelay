package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/firebase/genkit/go/core/status"
)

func GenerateData[Out any](ctx context.Context, e *Engine, req Request) (Result[Out], error) {
	var zero Result[Out]

	var out Out
	start := time.Now()
	text, visionUsed, err := e.call(ctx, req, &out)
	if err != nil {
		return zero, err
	}

	if strings.TrimSpace(text) == "" {
		invalid := invalidOutputError(text)
		e.logCall(req.Name, e.modelID(), time.Since(start), visionUsed, invalid)
		return zero, invalid
	}

	if err := json.Unmarshal([]byte(text), &out); err != nil {
		invalid := invalidOutputError(text)
		e.logCall(req.Name, e.modelID(), time.Since(start), visionUsed, invalid)
		return zero, invalid
	}

	e.logCall(req.Name, e.modelID(), time.Since(start), visionUsed, nil)
	return Result[Out]{
		Output:     out,
		Text:       text,
		VisionUsed: visionUsed,
		ModelID:    e.modelID(),
	}, nil
}

func GenerateText(ctx context.Context, e *Engine, req Request) (Result[string], error) {
	var zero Result[string]

	start := time.Now()
	text, visionUsed, err := e.call(ctx, req, nil)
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

func (e *Engine) call(ctx context.Context, req Request, out any) (string, bool, error) {
	if e == nil || !e.Enabled() {
		e.logCall(req.Name, e.modelID(), 0, false, ErrNotConfigured)
		return "", false, ErrNotConfigured
	}

	start := time.Now()
	req, visionUsed := e.prepareRequest(req)

	callCtx, cancel := e.callContext(ctx)
	defer cancel()

	text, err := e.generator()(callCtx, e, req, out)
	if err != nil {
		mapped := mapModelError(err)
		e.logCall(req.Name, e.spec.ID, time.Since(start), visionUsed, mapped)
		return "", visionUsed, mapped
	}

	return text, visionUsed, nil
}

func (e *Engine) modelID() string {
	if e == nil {
		return ""
	}
	return e.spec.ID
}

func (e *Engine) generator() generateFunc {
	if e.generate != nil {
		return e.generate
	}
	return runGenerate
}

func (e *Engine) prepareRequest(req Request) (Request, bool) {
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
	if errors.Is(err, status.ErrInvalidOutput) {
		return fmt.Errorf("%w: %w", ErrInvalidOutput, err)
	}
	return fmt.Errorf("%w: %w", ErrModelFailure, err)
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
