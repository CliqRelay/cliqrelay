package tests

import (
	"context"

	authulamodels "github.com/Authula/authula/models"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/types"
)

type MockUploadsService struct {
	mock.Mock
}

func (m *MockUploadsService) GeneratePresignedPutURL(ctx context.Context, guideID, stepID string) (*types.PresignedURLResult, error) {
	args := m.Called(ctx, guideID, stepID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.PresignedURLResult), args.Error(1)
}

func (m *MockUploadsService) ReplaceUpload(ctx context.Context, actor *authulamodels.Actor, dto *types.ReplaceUploadDTO) (*types.ReplaceUploadResponse, error) {
	args := m.Called(ctx, actor, dto)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.ReplaceUploadResponse), args.Error(1)
}
