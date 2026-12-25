package steps_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlerssteps "github.com/CliqRelay/cliqrelay/handlers/steps"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestUpdateStepHandler(t *testing.T) {
	t.Parallel()

	action := types.UpdateStepRequest{Action: new(models.StepActionNavigation)}

	testCases := []struct {
		name      string
		payload   types.UpdateStepRequest
		stepErr   error
		authzErr  error
		updateErr error
		wantErr   error
	}{
		{name: "updates the action", payload: action},
		{name: "updates to a callout canvas", payload: types.UpdateStepRequest{Type: new(models.StepTypeCanvas), CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout}}},
		{name: "updates code canvas content", payload: types.UpdateStepRequest{Type: new(models.StepTypeCanvas), CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCode, Language: new("bash"), Code: new("pnpm install"), Caption: new("install.sh")}}},
		{name: "reports a missing step", payload: action, stepErr: constants.ErrStepNotFound, wantErr: constants.ErrStepNotFound},
		{name: "reports an actor who cannot edit the guide", payload: action, authzErr: constants.ErrGuideEditDenied, wantErr: constants.ErrGuideEditDenied},
		{name: "reports an update failure", payload: action, updateErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			step := newTestStep(guide.ID)
			updated := *step
			if tc.payload.Type != nil {
				updated.Type = *tc.payload.Type
			}
			updated.Action, updated.CanvasContent = tc.payload.Action, tc.payload.CanvasContent
			fixture.expectStepAccess("CanEditGuide", step, guide, tc.stepErr, tc.authzErr)
			if tc.stepErr == nil && tc.authzErr == nil {
				call := fixture.steps.On("Update", mock.Anything, tests.NewTestActor(), step.ID.String(), &tc.payload)
				if tc.updateErr != nil {
					call.Return(nil, tc.updateErr).Once()
				} else {
					call.Return(&updated, nil).Once()
				}
			}
			request := tests.NewHandlerRequest(t, http.MethodPatch, "/api/v1/steps/"+step.ID.String(), tc.payload)
			request.Req.SetPathValue("id", step.ID.String())

			// WHEN
			handlerssteps.NewUpdateStepHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			if tc.wantErr != nil {
				require.Equal(t, http.StatusInternalServerError, request.ReqCtx.ResponseStatus)
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			require.Equal(t, http.StatusOK, request.ReqCtx.ResponseStatus)
			var response types.UpdateStepResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.NotNil(t, response.Step)
			assert.Equal(t, updated.Type, response.Step.Type)
			assert.Equal(t, updated.Action, response.Step.Action)
			assert.Equal(t, updated.CanvasContent, response.Step.CanvasContent)
		})
	}
}

func TestUpdateStepHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "rejects a malformed body", body: "{invalid json}", wantMessage: "invalid character"},
		{name: "rejects an unknown action", body: `{"action":"invalid_action"}`, wantMessage: "failed on the 'oneof' tag"},
		{name: "rejects an action on a canvas step", body: `{"type":"canvas","action":"click"}`, wantMessage: "action is not applicable for canvas steps"},
		{name: "rejects canvas content on an interaction step", body: `{"type":"interaction","canvas_content":{"type":"callout"}}`, wantMessage: "canvas_content is not applicable for interaction steps"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			stepID := uuid.NewString()
			request := tests.NewRawHandlerRequest(t, http.MethodPatch, "/api/v1/steps/"+stepID, []byte(tc.body))
			request.Req.SetPathValue("id", stepID)

			// WHEN
			handlerssteps.NewUpdateStepHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
