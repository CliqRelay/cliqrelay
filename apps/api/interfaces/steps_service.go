package interfaces

import (
	"context"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type StepsService interface {
	Create(ctx context.Context, actor *authulamodels.Actor, req *types.CreateStepRequest) (*models.Step, error)
	CreateBatch(ctx context.Context, actor *authulamodels.Actor, req *types.CreateStepsRequest) ([]*models.Step, error)
	GetByID(ctx context.Context, stepID string) (*models.Step, error)
	GetByGuideID(ctx context.Context, guideID string) ([]*models.Step, error)
	ListByGuideID(ctx context.Context, params *types.ListStepsParams) (*types.StepsPage, error)
	Update(ctx context.Context, actor *authulamodels.Actor, stepID string, req *types.UpdateStepRequest) (*models.Step, error)
	Delete(ctx context.Context, actor *authulamodels.Actor, stepID string) error
	Reorder(ctx context.Context, actor *authulamodels.Actor, guideID string, targetStepID string, prevStepID *string, nextStepID *string) ([]*models.Step, error)
	Duplicate(ctx context.Context, actor *authulamodels.Actor, stepID string, req *types.DuplicateStepRequest) (*models.Step, error)
	SummarizeStep(ctx context.Context, actor *authulamodels.Actor, step *models.Step) (*types.SummarizeStepResult, error)
	SummarizeAllSteps(ctx context.Context, actor *authulamodels.Actor, guideID string) (*types.SummarizeAllStepsResult, error)
}
