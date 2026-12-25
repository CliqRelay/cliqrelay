package guides_test

import (
	"errors"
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

func TestGetAllGuidesHandler(t *testing.T) {
	t.Parallel()

	invalidStatusErr := errors.New("invalid status: invalid")

	testCases := []struct {
		name                string
		query               string
		guides              []*models.Guide
		authzErr            error
		listErr             error
		wantStatusFilter    *string
		wantExcludeArchived bool
		wantPage            int
		wantLimit           int
		wantSortBy          string
		wantSortDir         string
		wantStatus          int
		wantMessage         string
	}{
		{name: "lists the guides", guides: []*models.Guide{newTestGuide("Guide 1", models.StatusDraft), newTestGuide("Guide 2", models.StatusDraft)}, wantPage: 1, wantLimit: 10, wantStatus: http.StatusOK},
		{name: "returns an empty list", guides: []*models.Guide{}, wantPage: 1, wantLimit: 10, wantStatus: http.StatusOK},
		{name: "filters by archived status", query: "status=archived", guides: []*models.Guide{newTestGuide("Archived Guide", models.StatusArchived)}, wantStatusFilter: new("archived"), wantPage: 1, wantLimit: 10, wantStatus: http.StatusOK},
		{name: "filters by deleted status", query: "status=deleted", guides: []*models.Guide{newTestGuide("Deleted Guide", models.StatusDeleted)}, wantStatusFilter: new("deleted"), wantPage: 1, wantLimit: 10, wantStatus: http.StatusOK},
		{name: "passes paging, sorting and archive options through", query: "page=3&limit=500&exclude_archived=true&sort_by=title&sort_dir=asc", guides: []*models.Guide{}, wantExcludeArchived: true, wantPage: 3, wantLimit: 100, wantSortBy: "title", wantSortDir: "asc", wantStatus: http.StatusOK},
		{name: "rejects an actor outside the team", authzErr: constants.ErrTeamAccessDenied, wantStatus: http.StatusForbidden, wantMessage: constants.ErrTeamAccessDenied.Error()},
		{name: "reports an invalid status", query: "status=invalid", listErr: invalidStatusErr, wantStatusFilter: new("invalid"), wantPage: 1, wantLimit: 10, wantStatus: http.StatusInternalServerError, wantMessage: invalidStatusErr.Error()},
		{name: "returns a server error when the service fails", listErr: assert.AnError, wantPage: 1, wantLimit: 10, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			teamID := uuid.NewString()
			fixture.authz.On("GuideListFilter", mock.Anything, tests.NewTestActor(), teamID).Return(&types.GuideFilter{}, tc.authzErr).Once()
			if tc.authzErr == nil {
				fixture.guides.On("GetAll", mock.Anything, teamID, tc.wantStatusFilter, new(tests.NewTestActor().ID), tc.wantExcludeArchived, tc.wantPage, tc.wantLimit, tc.wantSortBy, tc.wantSortDir).
					Return(tc.guides, len(tc.guides), tc.listErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/guides?team_id="+teamID+"&"+tc.query, nil)

			// WHEN
			handlersguides.NewGetAllGuidesHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantMessage != "" {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
				return
			}

			var response types.GetAllGuidesResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			assert.Len(t, response.Data, len(tc.guides))
			assert.Equal(t, len(tc.guides), response.Total)
			assert.Equal(t, tc.wantPage, response.Page)
			assert.Equal(t, tc.wantLimit, response.Limit)
		})
	}
}
