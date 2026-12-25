package steps_test

import (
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

func TestCreateStepsHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		deletedAt  *time.Time
		createErr  error
		wantStatus int
		wantErr    error
	}{
		{name: "creates the steps in request order", wantStatus: http.StatusCreated},
		{name: "reports a soft deleted guide as a conflict", deletedAt: new(time.Now()), wantStatus: http.StatusConflict, wantErr: constants.ErrGuideDeleted},
		{name: "returns a server error when the service fails", createErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			guide.DeletedAt = tc.deletedAt
			payload := types.CreateStepsRequest{
				GuideID: guide.ID,
				Steps: []types.CreateStepRequest{
					{GuideID: guide.ID, Type: models.StepTypeInteraction, Action: new(models.StepActionClick), ClientStepID: new(uuid.NewString())},
					{GuideID: guide.ID, Type: models.StepTypeInteraction, Action: new(models.StepActionInput), ClientStepID: new(uuid.NewString())},
				},
			}
			created := []*models.Step{newTestStep(guide.ID), newTestStep(guide.ID)}
			fixture.expectGuideAccess("GetByIDUnfiltered", "CanEditGuide", guide, nil, nil)
			if tc.deletedAt == nil {
				call := fixture.steps.On("CreateBatch", mock.Anything, tests.NewTestActor(), &payload)
				if tc.createErr != nil {
					call.Return(nil, tc.createErr).Once()
				} else {
					call.Return(created, nil).Once()
				}
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/steps/batch", payload)

			// WHEN
			handlerssteps.NewCreateStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantErr != nil {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			var response types.CreateStepsResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.Len(t, response.Steps, len(created))
			for index, step := range response.Steps {
				assert.Equal(t, created[index].ID, step.ID)
			}
		})
	}
}

func TestCreateStepsHandler_StepsOfAnotherGuide(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepHandlerFixture(t)
	request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/steps/batch", types.CreateStepsRequest{
		GuideID: uuid.New(),
		Steps:   []types.CreateStepRequest{{GuideID: uuid.New(), Type: models.StepTypeInteraction}},
	})

	// WHEN
	handlerssteps.NewCreateStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

	// THEN
	require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
	tests.AssertResponseMessage(t, request.ReqCtx, "all steps must belong to the same guide")
}
