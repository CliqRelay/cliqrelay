package guides_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersguides "github.com/CliqRelay/cliqrelay/handlers/guides"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
)

func TestUnstarGuideHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		loadErr     error
		authzErr    error
		actionErr   error
		wantStatus  int
		wantMessage string
	}{
		{name: "unstars the guide", wantStatus: http.StatusOK, wantMessage: "Guide unstarred successfully"},
		{name: "returns not found for a missing guide", loadErr: constants.ErrGuideNotFound, wantStatus: http.StatusNotFound, wantMessage: constants.ErrGuideNotFound.Error()},
		{name: "rejects an actor who cannot read the guide", authzErr: constants.ErrGuideReadDenied, wantStatus: http.StatusForbidden, wantMessage: constants.ErrGuideReadDenied.Error()},
		{name: "returns a server error when the service fails", actionErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			guide := newTestGuide("Guide Title", models.StatusDraft)
			fixture.expectGetGuide(guide, tc.loadErr)
			if tc.loadErr == nil {
				fixture.expectAuthorization("CanReadGuide", guide, tc.authzErr)
			}
			if tc.loadErr == nil && tc.authzErr == nil {
				fixture.starred.On("Unstar", mock.Anything, tests.NewTestActor().ID, guide.ID.String()).Return(tc.actionErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodDelete, "/api/v1/guides/"+guide.ID.String()+"/star", nil)
			request.Req.SetPathValue("id", guide.ID.String())

			// WHEN
			handlersguides.NewUnstarGuideHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
