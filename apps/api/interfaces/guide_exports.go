package interfaces

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/models"
)

type GuideExportsRepository interface {
	Create(ctx context.Context, guideID uuid.UUID, userID string, format models.ExportGuideFormat) (*models.GuideExport, error)
	GetByID(ctx context.Context, id uuid.UUID, userID string) (*models.GuideExport, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status models.ExportStatus, storagePath string, errMsg string) (*models.GuideExport, error)
	Delete(ctx context.Context, id uuid.UUID) error
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
}
