package steps

import (
	"errors"
	"net/http"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/utils"
)

func summarizeError(err error) (int, string) {
	switch {
	case errors.Is(err, constants.ErrAISummarizationNotConfigured):
		return http.StatusServiceUnavailable, "AI summarization is not configured."
	case errors.Is(err, constants.ErrAISummarizationFailed):
		return http.StatusBadGateway, "AI summarization failed"
	case errors.Is(err, constants.ErrGuideDeleted):
		return http.StatusConflict, err.Error()
	default:
		return utils.ErrorStatus(err), err.Error()
	}
}
