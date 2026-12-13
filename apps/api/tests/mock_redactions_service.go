package tests

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type MockRedactionsService struct {
	mock.Mock
}

func (m *MockRedactionsService) Apply(ctx context.Context, mediaAssetID string, req *types.ApplyRedactionsRequest) (*models.MediaAsset, error) {
	args := m.Called(ctx, mediaAssetID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.MediaAsset), args.Error(1)
}
