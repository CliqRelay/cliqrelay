package interfaces

import (
	"context"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/types"
)

type UploadsUseCase interface {
	PresignUpload(ctx context.Context, actor *authulamodels.Actor, req *types.PresignUploadRequest) (*types.PresignUploadResponse, error)
	PresignUploadBatch(ctx context.Context, actor *authulamodels.Actor, req *types.PresignUploadBatchRequest) (*types.PresignUploadBatchResponse, error)
	ReplaceUpload(ctx context.Context, actor *authulamodels.Actor, req *types.ReplaceUploadRequest) (*types.ReplaceUploadResponse, error)
}
