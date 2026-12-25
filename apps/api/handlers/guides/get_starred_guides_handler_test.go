package guides_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersguides "github.com/CliqRelay/cliqrelay/handlers/guides"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestGetStarredGuidesHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		guides      []*models.Guide
		authzErr    error
		listErr     error
		wantStatus  int
		wantMessage string
	}{
		{name: "lists the starred guides", guides: []*models.Guide{newTestGuide("Starred Guide 1", models.StatusDraft), newTestGuide("Starred Guide 2", models.StatusDraft)}, wantStatus: http.StatusOK},
		{name: "returns an empty list", guides: []*models.Guide{}, wantStatus: http.StatusOK},
		{name: "rejects an actor outside the team", authzErr: constants.ErrTeamAccessDenied, wantStatus: http.StatusForbidden, wantMessage: constants.ErrTeamAccessDenied.Error()},
		{name: "returns a server error when the service fails", listErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			teamID := uuid.New()
			fixture.authz.On("GuideListFilter", mock.Anything, tests.NewTestActor(), teamID.String()).Return(&types.GuideFilter{}, tc.authzErr).Once()
			if tc.authzErr == nil {
				wantFilter := &types.GuideFilter{TeamID: &teamID, Offset: 10, Limit: 10}
				fixture.starred.On("GetStarredGuides", mock.Anything, wantFilter).Return(tc.guides, len(tc.guides), tc.listErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/guides/starred?team_id="+teamID.String()+"&page=2&limit=10", nil)

			// WHEN
			handlersguides.NewGetStarredGuidesHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantMessage != "" {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
				return
			}

			var response types.GetStarredGuidesResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			assert.Len(t, response.Data, len(tc.guides))
			assert.Equal(t, len(tc.guides), response.Total)
			assert.Equal(t, 2, response.Page)
			assert.Equal(t, 10, response.Limit)
		})
	}
}
