package lifecycle

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
)

// Dispatch runs after hooks for an already committed change, so neither a hook error
// or panic nor a cancelled request may affect the outcome of the operation.
func Dispatch[H any](ctx context.Context, logger *slog.Logger, event events.HookEvent, hooks []H, invoke func(context.Context, H) error) {
	invokeAll(context.WithoutCancel(ctx), logger, event, hooks, invoke)
}

// DispatchWithin is Dispatch for a caller that must not be held up. prepare, which builds
// the hook call, and the hooks are cancelled, and no longer waited for, once the limit
// passes or ctx is cancelled.
func DispatchWithin[H any](
	ctx context.Context,
	limit time.Duration,
	logger *slog.Logger,
	event events.HookEvent,
	hooks []H,
	prepare func(context.Context) (func(context.Context, H) error, bool),
) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer recoverPanic(logger, event)
		if invoke, ok := prepare(ctx); ok {
			invokeAll(ctx, logger, event, hooks, invoke)
		}
	}()

	select {
	case <-done:
	case <-ctx.Done():
		loggerOrDefault(logger).Error("stopped waiting for after hooks", "event", event, "err", ctx.Err())
	}
}

func invokeAll[H any](ctx context.Context, logger *slog.Logger, event events.HookEvent, hooks []H, invoke func(context.Context, H) error) {
	for _, hook := range hooks {
		invokeOne(ctx, logger, event, hook, invoke)
	}
}

func invokeOne[H any](ctx context.Context, logger *slog.Logger, event events.HookEvent, hook H, invoke func(context.Context, H) error) {
	defer recoverPanic(logger, event)
	if err := invoke(ctx, hook); err != nil {
		loggerOrDefault(logger).Error("after hook failed", "event", event, "err", err)
	}
}

func recoverPanic(logger *slog.Logger, event events.HookEvent) {
	if recovered := recover(); recovered != nil {
		loggerOrDefault(logger).Error("after hook panicked", "event", event, "panic", recovered, "stack", string(debug.Stack()))
	}
}

func ResolveGuide(ctx context.Context, logger *slog.Logger, guidesRepo interfaces.GuidesRepository, event events.HookEvent, guideID uuid.UUID) (*models.Guide, bool) {
	return LookupGuide(context.WithoutCancel(ctx), logger, guidesRepo, event, guideID)
}

// LookupGuide is ResolveGuide for callers whose ctx cancellation must still apply.
func LookupGuide(ctx context.Context, logger *slog.Logger, guidesRepo interfaces.GuidesRepository, event events.HookEvent, guideID uuid.UUID) (*models.Guide, bool) {
	guide, err := guidesRepo.GetByID(ctx, guideID.String())
	if err != nil || guide == nil {
		loggerOrDefault(logger).Error("after hook skipped: guide not resolved", "event", event, "guide_id", guideID, "err", err)
		return nil, false
	}
	return guide, true
}

func loggerOrDefault(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return slog.Default()
	}
	return logger
}
