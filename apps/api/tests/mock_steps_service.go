package tests

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type MockStepsService struct {
	mock.Mock
}

func (m *MockStepsService) Create(ctx context.Context, req *types.CreateStepRequest) (*models.Step, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Step), args.Error(1)
}

func (m *MockStepsService) CreateBatch(ctx context.Context, req *types.CreateStepsRequest) ([]*models.Step, error) {
	args := m.Called(ctx, req)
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

func (m *MockStepsService) Update(ctx context.Context, stepID string, req *types.UpdateStepRequest) (*models.Step, error) {
	args := m.Called(ctx, stepID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Step), args.Error(1)
}

func (m *MockStepsService) Delete(ctx context.Context, stepID string) error {
	args := m.Called(ctx, stepID)
	return args.Error(0)
}

func (m *MockStepsService) Reorder(ctx context.Context, guideID string, targetStepID string, prevStepID *string, nextStepID *string) ([]*models.Step, error) {
	args := m.Called(ctx, guideID, targetStepID, prevStepID, nextStepID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.Step), args.Error(1)
}

func (m *MockStepsService) Duplicate(ctx context.Context, stepID string, req *types.DuplicateStepRequest) (*models.Step, error) {
	args := m.Called(ctx, stepID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.Step), args.Error(1)
}
