package steps

import (
	"errors"
	"net/http"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/types"
)

type SummarizeStepHandler struct {
	stepsUseCase interfaces.StepsUseCase
}

func NewSummarizeStepHandler(stepsUseCase interfaces.StepsUseCase) *SummarizeStepHandler {
	return &SummarizeStepHandler{stepsUseCase: stepsUseCase}
}

func (h *SummarizeStepHandler) Handle() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		reqCtx, _ := authulamodels.GetRequestContext(ctx)
		actor := reqCtx.Actor

		stepID := r.PathValue("id")

		result, err := h.stepsUseCase.SummarizeStep(ctx, actor, stepID)
		if err != nil {
			status, message := summarizeError(err)
			reqCtx.SetJSONResponse(status, map[string]any{"message": message})
			reqCtx.Handled = true
			return
		}

		reqCtx.SetJSONResponse(http.StatusOK, &types.SummarizeStepResponse{
			Step:       result.Step,
			VisionUsed: result.VisionUsed,
			Output:     result.Output,
		})
	}
}

func summarizeError(err error) (int, string) {
	switch {
	case errors.Is(err, constants.ErrGuideEditDenied):
		return http.StatusForbidden, constants.ErrGuideEditDenied.Error()
	case errors.Is(err, constants.ErrStepNotFound) || errors.Is(err, constants.ErrGuideNotFound) || errors.Is(err, constants.ErrInvalidStepID) || errors.Is(err, constants.ErrInvalidGuideID):
		return http.StatusNotFound, constants.ErrStepNotFound.Error()
	case errors.Is(err, constants.ErrGuideDeleted):
		return http.StatusConflict, constants.ErrGuideDeleted.Error()
	case errors.Is(err, constants.ErrAISummarizationNotConfigured):
		return http.StatusServiceUnavailable, "AI summarization is not configured."
	case errors.Is(err, constants.ErrAISummarizationFailed):
		return http.StatusBadGateway, "AI summarization failed"
	default:
		return http.StatusInternalServerError, "internal server error"
	}
}
