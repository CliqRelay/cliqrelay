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

func TestGetAllStepsHandler(t *testing.T) {
	t.Parallel()

	withMedia := newTestStep(uuid.New())
	withMedia.MediaAssets = []*models.MediaAsset{{ID: uuid.New(), StepID: withMedia.ID, StoragePath: "/path/to/image.png"}}

	testCases := []struct {
		name       string
		query      string
		wantCursor *string
		wantLimit  int
		page       types.StepsPage
	}{
		{name: "lists the steps", wantLimit: 20, page: types.StepsPage{Steps: []*models.Step{newTestStep(uuid.New()), newTestStep(uuid.New())}, Total: 2}},
		{name: "returns an empty list with the default limit and no cursor", wantLimit: 20, page: types.StepsPage{Steps: []*models.Step{}}},
		{name: "returns the media assets of each step", wantLimit: 20, page: types.StepsPage{Steps: []*models.Step{withMedia}, Total: 1}},
		{name: "returns the next cursor when more pages exist", wantLimit: 20, page: types.StepsPage{Steps: []*models.Step{newTestStep(uuid.New())}, NextCursor: new("a0"), Total: 45}},
		{name: "clamps the limit to 100", query: "&limit=500", wantLimit: 100, page: types.StepsPage{Steps: []*models.Step{}}},
		{name: "replaces a non-positive limit with the default", query: "&limit=0", wantLimit: 20, page: types.StepsPage{Steps: []*models.Step{}}},
		{name: "replaces a non-numeric limit with the default", query: "&limit=abc", wantLimit: 20, page: types.StepsPage{Steps: []*models.Step{}}},
		{name: "forwards the cursor and limit", query: "&cursor=a0V&limit=5", wantCursor: new("a0V"), wantLimit: 5, page: types.StepsPage{Steps: []*models.Step{}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			fixture.expectGuideAccess("GetByID", "CanReadGuide", guide, nil, nil)
			fixture.steps.On("ListByGuideID", mock.Anything, &types.ListStepsParams{GuideID: guide.ID.String(), Cursor: tc.wantCursor, Limit: tc.wantLimit}).
				Return(&tc.page, nil).Once()
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/steps?guide_id="+guide.ID.String()+tc.query, nil)

			// WHEN
			handlerssteps.NewGetAllStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusOK, request.ReqCtx.ResponseStatus)
			var response types.GetAllStepsResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			assert.Equal(t, tc.page.Total, response.Total)
			assert.Equal(t, tc.page.NextCursor, response.NextCursor)
			require.Len(t, response.Steps, len(tc.page.Steps))
			for index, step := range response.Steps {
				assert.Equal(t, tc.page.Steps[index].ID, step.ID)
				require.Len(t, step.MediaAssets, len(tc.page.Steps[index].MediaAssets))
				for assetIndex, asset := range step.MediaAssets {
					assert.Equal(t, tc.page.Steps[index].MediaAssets[assetIndex].StoragePath, asset.StoragePath)
				}
			}
		})
	}
}

func TestGetAllStepsHandler_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		guideErr   error
		authzErr   error
		listErr    error
		wantStatus int
		wantErr    error
	}{
		{name: "returns not found for a missing guide", guideErr: constants.ErrGuideNotFound, wantStatus: http.StatusNotFound, wantErr: constants.ErrGuideNotFound},
		{name: "returns a server error when the guide lookup fails", guideErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
		{name: "rejects an actor who cannot read the guide", authzErr: constants.ErrGuideReadDenied, wantStatus: http.StatusForbidden, wantErr: constants.ErrGuideReadDenied},
		{name: "returns a server error when listing fails", listErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			guide := newTestGuide()
			fixture.expectGuideAccess("GetByID", "CanReadGuide", guide, tc.guideErr, tc.authzErr)
			if tc.guideErr == nil && tc.authzErr == nil {
				fixture.steps.On("ListByGuideID", mock.Anything, &types.ListStepsParams{GuideID: guide.ID.String(), Limit: 20}).
					Return(nil, tc.listErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/steps?guide_id="+guide.ID.String(), nil)

			// WHEN
			handlerssteps.NewGetAllStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
		})
	}
}

func TestGetAllStepsHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		query string
	}{
		{name: "rejects a missing guide id", query: ""},
		{name: "rejects a guide id that is not a uuid", query: "?guide_id=not-a-uuid"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepHandlerFixture(t)
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/steps"+tc.query, nil)

			// WHEN
			handlerssteps.NewGetAllStepsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, "GuideID")
		})
	}
}
