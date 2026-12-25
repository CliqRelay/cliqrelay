package steps_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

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

func TestCreateStepHandler(t *testing.T) {
	t.Parallel()

	interaction := types.CreateStepRequest{Type: models.StepTypeInteraction, Action: new(models.StepActionClick)}
	conflictErr := fmt.Errorf("%w: client step id belongs to another guide", constants.ErrClientIDConflict)

	testCases := []struct {
		name       string
		payload    types.CreateStepRequest
		deletedAt  *time.Time
		guideErr   error
		authzErr   error
		createErr  error
		wantStatus int
		wantErr    error
	}{
		{name: "creates an interaction step", payload: interaction, wantStatus: http.StatusCreated},
		{name: "creates a callout canvas step", payload: types.CreateStepRequest{Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout}}, wantStatus: http.StatusCreated},
		{name: "creates a code canvas step", payload: types.CreateStepRequest{Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCode, Language: new("typescript"), Code: new("const answer = 42;"), Caption: new("example.ts")}}, wantStatus: http.StatusCreated},
		{name: "creates a step before an anchor", payload: types.CreateStepRequest{Type: models.StepTypeInteraction, Action: new(models.StepActionClick), InsertBeforeStepID: new(uuid.NewString())}, wantStatus: http.StatusCreated},
		{name: "reports a soft deleted guide as a conflict", payload: interaction, deletedAt: new(time.Now()), wantStatus: http.StatusConflict, wantErr: constants.ErrGuideDeleted},
		{name: "reports a client step id from another guide as a conflict", payload: interaction, createErr: conflictErr, wantStatus: http.StatusConflict, wantErr: conflictErr},
		{name: "reports a missing guide", payload: interaction, guideErr: constants.ErrGuideNotFound, wantStatus: http.StatusInternalServerError, wantErr: constants.ErrGuideNotFound},
		{name: "reports an actor who cannot edit the guide", payload: interaction, authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusInternalServerError, wantErr: constants.ErrGuideEditDenied},
		{name: "returns a server error when the service fails", payload: interaction, createErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			guide.DeletedAt = tc.deletedAt
			payload := tc.payload
			payload.GuideID = guide.ID
			created := newTestStep(guide.ID)
			created.Type, created.Action, created.CanvasContent = payload.Type, payload.Action, payload.CanvasContent
			fixture.expectGuideAccess("GetByIDUnfiltered", "CanEditGuide", guide, tc.guideErr, tc.authzErr)
			if tc.guideErr == nil && tc.authzErr == nil && tc.deletedAt == nil {
				call := fixture.steps.On("Create", mock.Anything, tests.NewTestActor(), &payload)
				if tc.createErr != nil {
					call.Return(nil, tc.createErr).Once()
				} else {
					call.Return(created, nil).Once()
				}
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/steps", payload)

			// WHEN
			handlerssteps.NewCreateStepHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantErr != nil {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			var response types.CreateStepResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.NotNil(t, response.Step)
			assert.Equal(t, created.ID, response.Step.ID)
			assert.Equal(t, created.Type, response.Step.Type)
			assert.Equal(t, created.Action, response.Step.Action)
			assert.Equal(t, created.CanvasContent, response.Step.CanvasContent)
		})
	}
}

func TestCreateStepHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	guideID := `"guide_id":"` + uuid.NewString() + `"`

	testCases := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "rejects a malformed body", body: "{invalid json}", wantMessage: "invalid character"},
		{name: "rejects a missing guide id", body: `{}`, wantMessage: "failed on the 'required' tag"},
		{name: "rejects an action on a canvas step", body: `{` + guideID + `,"type":"canvas","action":"click"}`, wantMessage: "action is not applicable for canvas steps"},
		{name: "rejects a url on a canvas step", body: `{` + guideID + `,"type":"canvas","url":"https://example.com"}`, wantMessage: "url is not applicable for canvas steps"},
		{name: "rejects canvas content on an interaction step", body: `{` + guideID + `,"type":"interaction","canvas_content":{"type":"callout"}}`, wantMessage: "canvas_content is not applicable for interaction steps"},
		{name: "rejects an invalid client step id", body: `{` + guideID + `,"type":"interaction","client_step_id":"not-a-uuid"}`, wantMessage: "failed on the 'uuid' tag"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			request := tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/steps", []byte(tc.body))

			// WHEN
			handlerssteps.NewCreateStepHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
