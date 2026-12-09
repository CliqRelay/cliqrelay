package tests

import (
	"context"

	authulamodels "github.com/Authula/authula/models"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type MockRedactionsUseCase struct {
	mock.Mock
}

func (m *MockRedactionsUseCase) Apply(
	ctx context.Context,
	actor *authulamodels.Actor,
	mediaAssetID string,
	req *types.ApplyRedactionsRequest,
) (*models.MediaAsset, error) {
	args := m.Called(ctx, actor, mediaAssetID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.MediaAsset), args.Error(1)
}
