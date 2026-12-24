package lifecycle

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
)

// Dispatch runs after hooks for an already committed change, so neither a hook error
// nor a cancelled request may affect the outcome of the operation.
func Dispatch[H any](ctx context.Context, logger *slog.Logger, event string, hooks []H, invoke func(context.Context, H) error) {
	ctx = context.WithoutCancel(ctx)
	for _, hook := range hooks {
		if err := invoke(ctx, hook); err != nil {
			loggerOrDefault(logger).Error("after hook failed", "event", event, "err", err)
		}
	}
}

func ResolveGuide(ctx context.Context, logger *slog.Logger, guidesRepo interfaces.GuidesRepository, event string, guideID uuid.UUID) (*models.Guide, bool) {
	guide, err := guidesRepo.GetByID(context.WithoutCancel(ctx), guideID.String())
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
