package media_assets

import (
	"net/http"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/utils"
)

const maxApplyRedactionsBodyBytes = 256 << 10

type ApplyRedactionsHandler struct {
	redactionsUseCase interfaces.RedactionsUseCase
}

func NewApplyRedactionsHandler(redactionsUseCase interfaces.RedactionsUseCase) *ApplyRedactionsHandler {
	return &ApplyRedactionsHandler{redactionsUseCase: redactionsUseCase}
}

func (h *ApplyRedactionsHandler) Handle() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		reqCtx, _ := authulamodels.GetRequestContext(ctx)
		actor := reqCtx.Actor

		mediaAssetID := r.PathValue("id")

		r.Body = http.MaxBytesReader(w, r.Body, maxApplyRedactionsBodyBytes)

		var request types.ApplyRedactionsRequest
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

		mediaAsset, err := h.redactionsUseCase.Apply(ctx, actor, mediaAssetID, &request)
		if err != nil {
			reqCtx.SetJSONResponse(utils.ErrorStatus(err), map[string]any{"message": err.Error()})
			reqCtx.Handled = true
			return
		}

		reqCtx.SetJSONResponse(http.StatusOK, &types.ApplyRedactionsResponse{
			MediaAsset: mediaAsset,
		})
	}
}
