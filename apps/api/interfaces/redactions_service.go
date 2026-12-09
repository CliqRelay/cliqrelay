package interfaces

import (
	"context"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type RedactionsService interface {
	Apply(ctx context.Context, mediaAssetID string, req *types.ApplyRedactionsRequest, actorID string) (*models.MediaAsset, error)
}
