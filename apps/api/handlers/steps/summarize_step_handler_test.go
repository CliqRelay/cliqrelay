package steps_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlerssteps "github.com/CliqRelay/cliqrelay/handlers/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestSummarizeStepHandler_MalformedStepID(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepHandlerFixture(t)
	// No mock expectations: a malformed ID must be rejected before any DB work.
	request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/steps/not-a-uuid/summarize", nil)
	request.Req.SetPathValue("id", "not-a-uuid")

	// WHEN
	handlerssteps.NewSummarizeStepHandler(fixture.useCase, nil).Handle()(request.W, request.Req)

	// THEN
	require.Equal(t, http.StatusBadRequest, request.ReqCtx.ResponseStatus)
	tests.AssertResponseMessage(t, request.ReqCtx, "invalid step ID")
}

func TestSummarizeStepHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		stepErr      error
		authzErr     error
		summarizeErr error
		deleted      bool
		wantStatus   int
		wantMessage  string
	}{
		{name: "summarizes a step", wantStatus: http.StatusOK},
		{name: "reports a missing step", stepErr: constants.ErrStepNotFound, wantStatus: http.StatusNotFound, wantMessage: "step not found"},
		{name: "reports an invalid step id as a bad request", stepErr: constants.ErrInvalidStepID, wantStatus: http.StatusBadRequest, wantMessage: "invalid step ID"},
		{name: "reports an actor who cannot edit the guide", authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusForbidden, wantMessage: "you do not have permission to edit this guide"},
		{name: "reports a deleted guide", deleted: true, wantStatus: http.StatusConflict, wantMessage: "guide has been deleted"},
		{name: "reports ai not configured", summarizeErr: fmt.Errorf("%w: provider detail", constants.ErrAISummarizationNotConfigured), wantStatus: http.StatusServiceUnavailable, wantMessage: "AI summarization is not configured"},
		{name: "reports ai failure with a generic message", summarizeErr: fmt.Errorf("%w: provider secret detail", constants.ErrAISummarizationFailed), wantStatus: http.StatusBadGateway, wantMessage: "AI summarization failed"},
		{name: "reports ai deadline as gateway timeout", summarizeErr: fmt.Errorf("summarize: %w", context.DeadlineExceeded), wantStatus: http.StatusGatewayTimeout, wantMessage: "summarize: context deadline exceeded"},
		{name: "reports an unknown error as a generic internal server error", summarizeErr: fmt.Errorf("pq: password authentication failed host=db.internal provider secret detail"), wantStatus: http.StatusInternalServerError, wantMessage: "internal server error"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			if tc.deleted {
				guide.DeletedAt = new(time.Now())
			}
			step := newTestStep(guide.ID)

			if tc.stepErr != nil {
				fixture.steps.On("GetByIDWithoutMedia", mock.Anything, step.ID.String()).Return(nil, tc.stepErr).Once()
			} else {
				fixture.steps.On("GetByIDWithoutMedia", mock.Anything, step.ID.String()).Return(step, nil).Once()
				fixture.expectGuideAccess("GetByIDUnfiltered", "CanEditGuide", guide, nil, tc.authzErr)
			}
			if tc.stepErr == nil && tc.authzErr == nil && !tc.deleted {
				fixture.steps.On("SummarizeStep", mock.Anything, step, guide.Title).
					Return(&types.SummarizeStepResult{VisionUsed: true, Output: types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."}}, tc.summarizeErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/steps/"+step.ID.String()+"/summarize", nil)
			request.Req.SetPathValue("id", step.ID.String())

			// WHEN
			handlerssteps.NewSummarizeStepHandler(fixture.useCase, nil).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantStatus != http.StatusOK {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
				assert.NotContains(t, string(request.ReqCtx.ResponseBody), "provider secret detail")
				return
			}
			var response types.SummarizeStepResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			assert.True(t, response.VisionUsed)
			assert.Equal(t, "Click save", response.Output.Title)
			assert.Equal(t, "Saves the form.", response.Output.Summary)
		})
	}
}
