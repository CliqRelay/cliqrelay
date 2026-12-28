package steps

import (
	"errors"
	"fmt"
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
		{name: "known unprocessable sentinels keep their message", err: constants.ErrTooManyStepsToSummarize, wantStatus: http.StatusUnprocessableEntity, wantMessage: "guide has too many steps to summarize in one request"},
		{name: "deleted guide keeps its conflict message", err: constants.ErrGuideDeleted, wantStatus: http.StatusConflict, wantMessage: "guide has been deleted"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// WHEN
			status, message := summarizeError(tc.err)

			// THEN
			assert.Equal(t, tc.wantStatus, status)
			assert.Equal(t, tc.wantMessage, message)
			assert.NotContains(t, message, "db.internal")
			assert.NotContains(t, message, "pq:")
		})
	}
}
