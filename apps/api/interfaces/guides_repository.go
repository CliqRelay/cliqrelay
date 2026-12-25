package interfaces

import (
	"context"

	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type GuidesRepository interface {
	Tx(ctx context.Context, fn func(ctx context.Context, repo GuidesRepository) error) error
	LockOrganizationForUpdate(ctx context.Context, teamID uuid.UUID) error
	Create(ctx context.Context, data *types.CreateGuideDTO) (*models.Guide, error)
	GetByID(ctx context.Context, id string) (*models.Guide, error)
	GetByClientID(ctx context.Context, clientGuideID string) (*models.Guide, error)
	GetAll(ctx context.Context, filter *types.GuideFilter) ([]*models.Guide, int, error)
	Update(ctx context.Context, data *types.UpdateGuideDTO) (*models.Guide, error)
	Delete(ctx context.Context, id string) (*models.Guide, error)
	Publish(ctx context.Context, id string) (*models.Guide, error)
	Unpublish(ctx context.Context, id string) (*models.Guide, error)
	Archive(ctx context.Context, id string) (*models.Guide, error)
	Unarchive(ctx context.Context, id string) (*models.Guide, error)
	Restore(ctx context.Context, id string) (*models.Guide, error)
	PermanentlyDelete(ctx context.Context, id string) (*models.Guide, bool, error)
	HardDelete(ctx context.Context, id string) error
	UpdateDuration(ctx context.Context, id string, durationSeconds int) (*models.Guide, error)
	GetCount(ctx context.Context, filter *types.GuideFilter) (int, error)
	GetPendingPurge(ctx context.Context) ([]uuid.UUID, error)
	BulkDelete(ctx context.Context, ids []uuid.UUID, teamID uuid.UUID, actorID string, isAdmin bool) ([]uuid.UUID, error)
	BulkRestore(ctx context.Context, ids []uuid.UUID, teamID uuid.UUID, actorID string, isAdmin bool) ([]*models.Guide, error)
	BulkPermanentlyDelete(ctx context.Context, ids []uuid.UUID, teamID uuid.UUID, actorID string, isAdmin bool) ([]uuid.UUID, error)
	GetMarkedForPurge(ctx context.Context, ids []uuid.UUID, teamID uuid.UUID, actorID string, isAdmin bool) ([]uuid.UUID, error)
}
