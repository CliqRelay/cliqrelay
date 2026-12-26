package media_assets

import (
	"errors"
	"net/http"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/utils"
)

type CreateMediaAssetHandler struct {
	mediaAssetsUseCase interfaces.MediaAssetsUseCase
}

func NewCreateMediaAssetHandler(mediaAssetsUseCase interfaces.MediaAssetsUseCase) *CreateMediaAssetHandler {
	return &CreateMediaAssetHandler{mediaAssetsUseCase: mediaAssetsUseCase}
}

func (h *CreateMediaAssetHandler) Handle() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		reqCtx, _ := authulamodels.GetRequestContext(ctx)
		actor := reqCtx.Actor

		var request types.CreateMediaAssetRequest
		if err := utils.ParseJSON(r, &request); err != nil {
			reqCtx.SetJSONResponse(http.StatusUnprocessableEntity, map[string]any{"message": err.Error()})
			reqCtx.Handled = true
			return
		}
		if err := request.Validate(); err != nil {
			reqCtx.SetJSONResponse(http.StatusUnprocessableEntity, map[string]any{"message": err.Error()})
			reqCtx.Handled = true
			return
		}

		mediaAsset, err := h.mediaAssetsUseCase.Create(ctx, actor, &request)
		if err != nil {
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, constants.ErrInvalidStoragePath):
				status = http.StatusBadRequest
			case errors.Is(err, constants.ErrStoragePathInUse):
				status = http.StatusConflict
			}
			reqCtx.SetJSONResponse(status, map[string]any{"message": err.Error()})
			reqCtx.Handled = true
			return
		}

		reqCtx.SetJSONResponse(http.StatusCreated, &types.CreateMediaAssetResponse{
			MediaAsset: mediaAsset,
		})
	}
}
