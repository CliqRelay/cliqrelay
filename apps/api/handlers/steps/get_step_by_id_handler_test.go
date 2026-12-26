package steps_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlerssteps "github.com/CliqRelay/cliqrelay/handlers/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestGetStepByIDHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		stepErr  error
		authzErr error
		wantErr  error
	}{
		{name: "returns the step"},
		{name: "reports a lookup failure", stepErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports an actor who cannot read the guide", authzErr: constants.ErrGuideReadDenied, wantErr: constants.ErrGuideReadDenied},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			step := newTestStep(guide.ID)
			fixture.expectStepAccess("CanReadGuide", step, guide, tc.stepErr, tc.authzErr)
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/steps/"+step.ID.String(), nil)
			request.Req.SetPathValue("id", step.ID.String())

			// WHEN
			handlerssteps.NewGetStepByIDHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			if tc.wantErr != nil {
				require.Equal(t, http.StatusInternalServerError, request.ReqCtx.ResponseStatus)
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			require.Equal(t, http.StatusOK, request.ReqCtx.ResponseStatus)
			var response types.GetStepByIDResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.NotNil(t, response.Step)
			assert.Equal(t, step.ID, response.Step.ID)
			assert.Equal(t, step.Action, response.Step.Action)
		})
	}
}
