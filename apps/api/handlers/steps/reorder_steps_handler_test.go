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

func TestReorderStepsHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		prevStepID *string
		nextStepID *string
		guideErr   error
		authzErr   error
		reorderErr error
		wantErr    error
	}{
		{name: "reorders the step between its neighbours", prevStepID: new(uuid.NewString()), nextStepID: new(uuid.NewString())},
		{name: "reports a guide lookup failure", guideErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports an actor who cannot edit the guide", authzErr: constants.ErrGuideEditDenied, wantErr: constants.ErrGuideEditDenied},
		{name: "reports a reorder failure", prevStepID: new(uuid.NewString()), reorderErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			payload := types.ReorderStepsRequest{GuideID: guide.ID, TargetStepID: uuid.NewString(), PrevStepID: tc.prevStepID, NextStepID: tc.nextStepID}
			reordered := []*models.Step{newTestStep(guide.ID), newTestStep(guide.ID)}
			fixture.expectGuideAccess("GetByID", "CanEditGuide", guide, tc.guideErr, tc.authzErr)
			if tc.guideErr == nil && tc.authzErr == nil {
				call := fixture.steps.On("Reorder", mock.Anything, tests.NewTestActor(), guide.ID.String(), payload.TargetStepID, tc.prevStepID, tc.nextStepID)
				if tc.reorderErr != nil {
					call.Return(nil, tc.reorderErr).Once()
				} else {
					call.Return(reordered, nil).Once()
				}
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/steps/reorder", payload)

			// WHEN
			handlerssteps.NewReorderStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			if tc.wantErr != nil {
				require.Equal(t, http.StatusInternalServerError, request.ReqCtx.ResponseStatus)
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			require.Equal(t, http.StatusOK, request.ReqCtx.ResponseStatus)
			var response types.ReorderStepsResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.Len(t, response.Steps, len(reordered))
			for index, step := range response.Steps {
				assert.Equal(t, reordered[index].ID, step.ID)
			}
		})
	}
}

func TestReorderStepsHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "rejects a malformed body", body: "{invalid json}", wantMessage: "invalid character"},
		{name: "rejects a missing guide id and target", body: `{}`, wantMessage: "failed on the 'required' tag"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			request := tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/steps/reorder", []byte(tc.body))

			// WHEN
			handlerssteps.NewReorderStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
