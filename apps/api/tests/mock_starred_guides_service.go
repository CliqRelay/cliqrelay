package tests

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type MockStarredGuidesService struct {
	mock.Mock
}

func (m *MockStarredGuidesService) Star(ctx context.Context, userID string, guideID string) error {
	args := m.Called(ctx, userID, guideID)
	return args.Error(0)
}

func (m *MockStarredGuidesService) Unstar(ctx context.Context, userID string, guideID string) error {
	args := m.Called(ctx, userID, guideID)
	return args.Error(0)
}

func (m *MockStarredGuidesService) GetStarredGuides(ctx context.Context, filter *types.GuideFilter) ([]*models.Guide, int, error) {
	args := m.Called(ctx, filter)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*models.Guide), args.Int(1), args.Error(2)
}

func (m *MockStarredGuidesService) IsStarred(ctx context.Context, guideID string, userID string) (bool, error) {
	args := m.Called(ctx, guideID, userID)
	return args.Bool(0), args.Error(1)
}
