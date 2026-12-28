package steps_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlerssteps "github.com/CliqRelay/cliqrelay/handlers/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestSummarizeAllStepsHandler_PartialSuccess(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepHandlerFixture(t)
	guide := newTestGuide()
	succeededStep := newTestStep(guide.ID)
	failedID := uuid.New()
	output := &types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."}

	fixture.expectGuideAccess("GetByIDUnfiltered", "CanEditGuide", guide, nil, nil)
	fixture.steps.On("SummarizeAllSteps", mock.Anything, tests.NewTestActor(), guide.ID.String()).
		Return(&types.SummarizeAllStepsResult{
			GuideID: guide.ID.String(),
			Results: []*types.StepSummarizeResult{
				{StepID: succeededStep.ID.String(), Status: types.StepSummarizeStatusSucceeded, VisionUsed: false, Output: output},
				{StepID: failedID.String(), Status: types.StepSummarizeStatusFailed, Error: "summarization failed"},
			},
			SucceededCount: 1,
			FailedCount:    1,
		}, nil).Once()
	request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/guides/"+guide.ID.String()+"/summarize-all-steps", nil)
	request.Req.SetPathValue("id", guide.ID.String())

	// WHEN
	handlerssteps.NewSummarizeAllStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

	// THEN
	require.Equal(t, http.StatusOK, request.ReqCtx.ResponseStatus)
	var response types.SummarizeAllStepsResponse
	tests.DecodeResponsePayload(t, request.ReqCtx, &response)
	assert.Equal(t, guide.ID.String(), response.GuideID)
	assert.Equal(t, 1, response.SucceededCount)
	assert.Equal(t, 1, response.FailedCount)
	require.Len(t, response.Results, 2)
	assert.Equal(t, "succeeded", response.Results[0].Status)
	require.NotNil(t, response.Results[0].Output)
	assert.Equal(t, "Click save", response.Results[0].Output.Title)
	assert.Equal(t, "failed", response.Results[1].Status)
	assert.Equal(t, "summarization failed", response.Results[1].Error)
}

func TestSummarizeAllStepsHandler_MalformedGuideID(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepHandlerFixture(t)
	// No mock expectations: a malformed ID must be rejected before any DB work.
	request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/guides/not-a-uuid/summarize-all-steps", nil)
	request.Req.SetPathValue("id", "not-a-uuid")

	// WHEN
	handlerssteps.NewSummarizeAllStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

	// THEN
	require.Equal(t, http.StatusBadRequest, request.ReqCtx.ResponseStatus)
	tests.AssertResponseMessage(t, request.ReqCtx, "invalid guide ID")
}

func TestSummarizeAllStepsHandler_InvalidGuideID(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepHandlerFixture(t)
	guide := newTestGuide()
	fixture.guides.On("GetByIDUnfiltered", mock.Anything, guide.ID.String()).
		Return(nil, constants.ErrInvalidGuideID).Once()
	request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/guides/"+guide.ID.String()+"/summarize-all-steps", nil)
	request.Req.SetPathValue("id", guide.ID.String())

	// WHEN
	handlerssteps.NewSummarizeAllStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

	// THEN
	require.Equal(t, http.StatusBadRequest, request.ReqCtx.ResponseStatus)
	tests.AssertResponseMessage(t, request.ReqCtx, "invalid guide ID")
}

func TestSummarizeAllStepsHandler_Errors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		authzErr     error
		summarizeErr error
		wantStatus   int
		wantMessage  string
	}{
		{name: "reports an actor who cannot edit the guide", authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusForbidden, wantMessage: "you do not have permission to edit this guide"},
		{name: "reports ai not configured before any step work", summarizeErr: fmt.Errorf("%w: provider detail", constants.ErrAISummarizationNotConfigured), wantStatus: http.StatusServiceUnavailable, wantMessage: "AI summarization is not configured."},
		{name: "reports a guide with too many steps", summarizeErr: constants.ErrTooManyStepsToSummarize, wantStatus: http.StatusUnprocessableEntity, wantMessage: "guide has too many steps to summarize in one request"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			fixture.expectGuideAccess("GetByIDUnfiltered", "CanEditGuide", guide, nil, tc.authzErr)
			if tc.authzErr == nil {
				fixture.steps.On("SummarizeAllSteps", mock.Anything, tests.NewTestActor(), guide.ID.String()).
					Return(nil, tc.summarizeErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/guides/"+guide.ID.String()+"/summarize-all-steps", nil)
			request.Req.SetPathValue("id", guide.ID.String())

			// WHEN
			handlerssteps.NewSummarizeAllStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
			assert.NotContains(t, string(request.ReqCtx.ResponseBody), "provider detail")
		})
	}
}
