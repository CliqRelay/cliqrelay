package steps_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlerssteps "github.com/CliqRelay/cliqrelay/handlers/steps"
	"github.com/CliqRelay/cliqrelay/tests"
)

func TestDeleteStepHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		stepErr     error
		authzErr    error
		deleteErr   error
		wantStatus  int
		wantMessage string
	}{
		{name: "deletes the step", wantStatus: http.StatusOK, wantMessage: "Step deleted successfully"},
		{name: "reports a missing step", stepErr: constants.ErrStepNotFound, wantStatus: http.StatusInternalServerError, wantMessage: constants.ErrStepNotFound.Error()},
		{name: "reports an actor who cannot edit the guide", authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusInternalServerError, wantMessage: constants.ErrGuideEditDenied.Error()},
		{name: "returns a server error when the service fails", deleteErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			step := newTestStep(guide.ID)
			fixture.expectStepAccess("CanEditGuide", step, guide, tc.stepErr, tc.authzErr)
			if tc.stepErr == nil && tc.authzErr == nil {
				fixture.steps.On("Delete", mock.Anything, tests.NewTestActor(), step.ID.String()).Return(tc.deleteErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodDelete, "/api/v1/steps/"+step.ID.String(), nil)
			request.Req.SetPathValue("id", step.ID.String())

			// WHEN
			handlerssteps.NewDeleteStepHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
