package utils

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CliqRelay/cliqrelay/constants"
)

func TestErrorStatus(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "ai not configured", err: constants.ErrAISummarizationNotConfigured, wantStatus: http.StatusServiceUnavailable},
		{name: "ai failed", err: constants.ErrAISummarizationFailed, wantStatus: http.StatusBadGateway},
		{name: "deleted guide", err: constants.ErrGuideDeleted, wantStatus: http.StatusConflict},
		{name: "deadline exceeded", err: context.DeadlineExceeded, wantStatus: http.StatusGatewayTimeout},
		{name: "client canceled", err: context.Canceled, wantStatus: 499},
		{name: "unknown error", err: errors.New("unexpected"), wantStatus: http.StatusInternalServerError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			err := tc.err

			// WHEN
			status := ErrorStatus(err)

			// THEN
			assert.Equal(t, tc.wantStatus, status)
		})
	}
}
