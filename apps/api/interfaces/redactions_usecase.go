package interfaces

import (
	"context"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type RedactionsUseCase interface {
	Apply(ctx context.Context, actor *authulamodels.Actor, mediaAssetID string, req *types.ApplyRedactionsRequest) (*models.MediaAsset, error)
}
