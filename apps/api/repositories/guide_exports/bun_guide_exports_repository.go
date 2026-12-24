package guideexports

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/repositories/dbutil"
)

type BunGuideExportsRepository struct {
	db bun.IDB
}

func NewBunGuideExportsRepository(db bun.IDB) *BunGuideExportsRepository {
	return &BunGuideExportsRepository{db: db}
}

func (r *BunGuideExportsRepository) Create(ctx context.Context, guideID uuid.UUID, userID string, format models.ExportGuideFormat) (*models.GuideExport, error) {
	export := &models.GuideExport{
		ID:      uuid.New(),
		GuideID: guideID,
		UserID:  userID,
		Format:  format,
		Status:  models.ExportStatusPending,
	}

	_, err := r.db.NewInsert().
		Model(export).
		Returning("*").
		Exec(ctx)

	if err != nil {
		return nil, err
	}

	return export, nil
}

func (r *BunGuideExportsRepository) GetByID(ctx context.Context, id uuid.UUID, userID string) (*models.GuideExport, error) {
	export := &models.GuideExport{}

	err := r.db.NewSelect().
		Model(export).
		Where("id = ?", id).
		Where("user_id = ?", userID).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	return export, nil
}

func (r *BunGuideExportsRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status models.ExportStatus, storagePath string, errMsg string) (*models.GuideExport, error) {
	export := &models.GuideExport{
		ID:           id,
		Status:       status,
		StoragePath:  &storagePath,
		ErrorMessage: &errMsg,
	}

	query := r.db.NewUpdate().
		Model(export).
		Column("status", "storage_path", "error_message").
		WherePK().
		Returning("*")

	return dbutil.ExecReturningOne(ctx, query, export)
}

func (r *BunGuideExportsRepository) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.NewDelete().
		Model((*models.GuideExport)(nil)).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

func (r *BunGuideExportsRepository) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := r.db.NewDelete().
		Model((*models.GuideExport)(nil)).
		Where("created_at < ?", cutoff).
		Exec(ctx)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}
