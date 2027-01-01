package steps

import (
	"log/slog"
	"net/http"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/types"
)

type SummarizeStepHandler struct {
	stepsUseCase interfaces.StepsUseCase
	logger       *slog.Logger
}

func NewSummarizeStepHandler(stepsUseCase interfaces.StepsUseCase, logger *slog.Logger) *SummarizeStepHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &SummarizeStepHandler{stepsUseCase: stepsUseCase, logger: logger}
}

func (h *SummarizeStepHandler) Handle() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		reqCtx, _ := authulamodels.GetRequestContext(ctx)
		actor := reqCtx.Actor

		stepID := r.PathValue("id")

		result, err := h.stepsUseCase.SummarizeStep(ctx, actor, stepID)
		if err != nil {
			status, message := summarizeError(err, h.logger)
			reqCtx.SetJSONResponse(status, map[string]any{"message": message})
			reqCtx.Handled = true
			return
		}

		reqCtx.SetJSONResponse(http.StatusOK, &types.SummarizeStepResponse{
			VisionUsed: result.VisionUsed,
			Output:     result.Output,
		})
	}
}
