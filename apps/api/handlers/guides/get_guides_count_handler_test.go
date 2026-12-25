package guides_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersguides "github.com/CliqRelay/cliqrelay/handlers/guides"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestGetGuidesCountHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		teamID      string
		orgID       string
		count       int
		authzErr    error
		countErr    error
		wantStatus  int
		wantMessage string
	}{
		{name: "counts the guides of a team", teamID: uuid.NewString(), count: 4, wantStatus: http.StatusOK},
		{name: "counts the guides of an organization", orgID: uuid.NewString(), count: 5, wantStatus: http.StatusOK},
		{name: "rejects a missing scope", wantStatus: http.StatusBadRequest, wantMessage: "either team_id or organization_id is required"},
		{name: "rejects two scopes", teamID: uuid.NewString(), orgID: uuid.NewString(), wantStatus: http.StatusBadRequest, wantMessage: "provide only one of team_id or organization_id"},
		{name: "returns not found for a missing organization", orgID: uuid.NewString(), authzErr: constants.ErrOrganizationNotFound, wantStatus: http.StatusNotFound, wantMessage: constants.ErrOrganizationNotFound.Error()},
		{name: "rejects an actor outside the organization", orgID: uuid.NewString(), authzErr: constants.ErrOrganizationAccessDenied, wantStatus: http.StatusForbidden, wantMessage: constants.ErrOrganizationAccessDenied.Error()},
		{name: "rejects an actor outside the team", teamID: uuid.NewString(), authzErr: constants.ErrTeamAccessDenied, wantStatus: http.StatusForbidden, wantMessage: constants.ErrTeamAccessDenied.Error()},
		{name: "returns a server error when the service fails", orgID: uuid.NewString(), countErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			viewerID := new(tests.NewTestActor().ID)
			switch {
			case tc.teamID != "" && tc.orgID == "":
				fixture.authz.On("GuideListFilter", mock.Anything, tests.NewTestActor(), tc.teamID).Return(&types.GuideFilter{}, tc.authzErr).Once()
				if tc.authzErr == nil {
					fixture.guides.On("GetCount", mock.Anything, tc.teamID, viewerID).Return(tc.count, tc.countErr).Once()
				}
			case tc.orgID != "" && tc.teamID == "":
				fixture.authz.On("GuideListFilterByOrganization", mock.Anything, tests.NewTestActor(), tc.orgID).Return(&types.GuideFilter{}, tc.authzErr).Once()
				if tc.authzErr == nil {
					fixture.guides.On("GetOrgCount", mock.Anything, tc.orgID, viewerID).Return(tc.count, tc.countErr).Once()
				}
			}
			query := url.Values{}
			if tc.teamID != "" {
				query.Set("team_id", tc.teamID)
			}
			if tc.orgID != "" {
				query.Set("organization_id", tc.orgID)
			}
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/guides/count?"+query.Encode(), nil)

			// WHEN
			handlersguides.NewGetGuidesCountHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantMessage != "" {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
				return
			}

			var response types.GetGuidesCountResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			assert.Equal(t, tc.count, response.Count)
		})
	}
}
