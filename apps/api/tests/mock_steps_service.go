package tests

import (
	"context"

	authulamodels "github.com/Authula/authula/models"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type MockStepsService struct {
	mock.Mock
}

func (m *MockStepsService) Create(ctx context.Context, actor *authulamodels.Actor, req *types.CreateStepRequest) (*models.Step, error) {
	args := m.Called(ctx, actor, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Step), args.Error(1)
}

func (m *MockStepsService) CreateBatch(ctx context.Context, actor *authulamodels.Actor, req *types.CreateStepsRequest) ([]*models.Step, error) {
	args := m.Called(ctx, actor, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Step), args.Error(1)
}

func (m *MockStepsService) GetByID(ctx context.Context, stepID string) (*models.Step, error) {
	args := m.Called(ctx, stepID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Step), args.Error(1)
}

func (m *MockStepsService) GetByGuideID(ctx context.Context, guideID string) ([]*models.Step, error) {
	args := m.Called(ctx, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Step), args.Error(1)
}

func (m *MockStepsService) ListByGuideID(ctx context.Context, params *types.ListStepsParams) (*types.StepsPage, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.StepsPage), args.Error(1)
}

func (m *MockStepsService) Update(ctx context.Context, actor *authulamodels.Actor, stepID string, req *types.UpdateStepRequest) (*models.Step, error) {
	args := m.Called(ctx, actor, stepID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Step), args.Error(1)
}

func (m *MockStepsService) Delete(ctx context.Context, actor *authulamodels.Actor, stepID string) error {
	args := m.Called(ctx, actor, stepID)
	return args.Error(0)
}

func (m *MockStepsService) Reorder(ctx context.Context, actor *authulamodels.Actor, guideID string, targetStepID string, prevStepID *string, nextStepID *string) ([]*models.Step, error) {
	args := m.Called(ctx, actor, guideID, targetStepID, prevStepID, nextStepID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Step), args.Error(1)
}

func (m *MockStepsService) Duplicate(ctx context.Context, actor *authulamodels.Actor, stepID string, req *types.DuplicateStepRequest) (*models.Step, error) {
	args := m.Called(ctx, actor, stepID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Step), args.Error(1)
}

func (m *MockStepsService) SummarizeStep(ctx context.Context, actor *authulamodels.Actor, step *models.Step) (*types.SummarizeStepResult, error) {
	args := m.Called(ctx, actor, step)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.SummarizeStepResult), args.Error(1)
}

func (m *MockStepsService) SummarizeAllSteps(ctx context.Context, actor *authulamodels.Actor, guideID string) (*types.SummarizeAllStepsResult, error) {
	args := m.Called(ctx, actor, guideID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.SummarizeAllStepsResult), args.Error(1)
}
