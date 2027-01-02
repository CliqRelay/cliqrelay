package steps

import (
	"log/slog"
	"net/http"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/utils"
)

func summarizeError(err error, logger *slog.Logger) (int, string) {
	status := utils.ErrorStatus(err)
	if status == http.StatusInternalServerError {
		logger.Error("summarize step failed", "error", err)
		return status, "internal server error"
	}
	if status == http.StatusBadGateway {
		return status, constants.ErrAISummarizationFailed.Error()
	}
	return status, err.Error()
}
