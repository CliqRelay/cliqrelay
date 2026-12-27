package steps

import (
	"net/http"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/types"
)

type SummarizeAllStepsHandler struct {
	stepsUseCase interfaces.StepsUseCase
}

func NewSummarizeAllStepsHandler(stepsUseCase interfaces.StepsUseCase) *SummarizeAllStepsHandler {
	return &SummarizeAllStepsHandler{stepsUseCase: stepsUseCase}
}

func (h *SummarizeAllStepsHandler) Handle() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		reqCtx, _ := authulamodels.GetRequestContext(ctx)
		actor := reqCtx.Actor

		guideID := r.PathValue("id")

		result, err := h.stepsUseCase.SummarizeAllSteps(ctx, actor, guideID)
		if err != nil {
			status, message := summarizeError(err)
			reqCtx.SetJSONResponse(status, map[string]any{"message": message})
			reqCtx.Handled = true
			return
		}

		results := result.Results
		if results == nil {
			results = []*types.StepSummarizeResult{}
		}

		reqCtx.SetJSONResponse(http.StatusOK, &types.SummarizeAllStepsResponse{
			GuideID:        result.GuideID,
			Results:        results,
			SucceededCount: result.SucceededCount,
			FailedCount:    result.FailedCount,
		})
	}
}
