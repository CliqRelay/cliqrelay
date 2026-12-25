package interfaces

import (
	"context"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/types"
)

type UploadsService interface {
	GeneratePresignedPutURL(ctx context.Context, guideID, stepID string) (*types.PresignedURLResult, error)
	ReplaceUpload(ctx context.Context, actor *authulamodels.Actor, dto *types.ReplaceUploadDTO) (*types.ReplaceUploadResponse, error)
}
