package steps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CliqRelay/cliqrelay/constants"
)

func TestSummarizeError(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		err         error
		wantStatus  int
		wantMessage string
	}{
		{name: "unknown errors return a fixed internal server error message", err: errors.New("pq: password authentication failed host=db.internal"), wantStatus: http.StatusInternalServerError, wantMessage: "internal server error"},
		{name: "wrapped unknown errors do not leak their cause", err: fmt.Errorf("get steps: %w", errors.New("connection refused db.internal:5432")), wantStatus: http.StatusInternalServerError, wantMessage: "internal server error"},
		{name: "known not found sentinels keep their message", err: constants.ErrStepNotFound, wantStatus: http.StatusNotFound, wantMessage: "step not found"},
		{name: "known bad request sentinels keep their message", err: constants.ErrInvalidStepID, wantStatus: http.StatusBadRequest, wantMessage: "invalid step ID"},
		{name: "known unprocessable sentinels keep their message", err: constants.ErrRedactionUnsupported, wantStatus: http.StatusUnprocessableEntity, wantMessage: "media asset does not support redaction"},
		{name: "deleted guide keeps its conflict message", err: constants.ErrGuideDeleted, wantStatus: http.StatusConflict, wantMessage: "guide has been deleted"},
		{name: "ai not configured maps to service unavailable", err: constants.ErrAISummarizationNotConfigured, wantStatus: http.StatusServiceUnavailable, wantMessage: "AI summarization is not configured"},
		{name: "ai failure maps to bad gateway", err: constants.ErrAISummarizationFailed, wantStatus: http.StatusBadGateway, wantMessage: "AI summarization failed"},
		{name: "deadline exceeded maps to gateway timeout", err: context.DeadlineExceeded, wantStatus: http.StatusGatewayTimeout, wantMessage: "context deadline exceeded"},
		{name: "client cancellation maps to client closed request", err: context.Canceled, wantStatus: 499, wantMessage: "context canceled"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			logger := slog.New(slog.DiscardHandler)

			// WHEN
			status, message := summarizeError(tc.err, logger)

			// THEN
			assert.Equal(t, tc.wantStatus, status)
			assert.Equal(t, tc.wantMessage, message)
			assert.NotContains(t, message, "db.internal")
			assert.NotContains(t, message, "pq:")
		})
	}
}
