package guides_test

import (
	"net/http"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersguides "github.com/CliqRelay/cliqrelay/handlers/guides"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
)

func TestGetGuideHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		starred     bool
		starredErr  error
		loadErr     error
		authzErr    error
		wantStatus  int
		wantStarred bool
		wantErr     error
	}{
		{name: "returns the guide", wantStatus: http.StatusOK},
		{name: "marks a starred guide", starred: true, wantStatus: http.StatusOK, wantStarred: true},
		{name: "returns the guide when the star lookup fails", starredErr: assert.AnError, wantStatus: http.StatusOK},
		{name: "returns not found for a missing guide", loadErr: constants.ErrGuideNotFound, wantStatus: http.StatusNotFound, wantErr: constants.ErrGuideNotFound},
		{name: "rejects an actor who cannot read the guide", authzErr: constants.ErrGuideReadDenied, wantStatus: http.StatusForbidden, wantErr: constants.ErrGuideReadDenied},
		{name: "returns a server error when the service fails", loadErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			guide := newTestGuide("Found Guide", models.StatusDraft)
			fixture.expectGetGuide(guide, tc.loadErr)
			if tc.loadErr == nil {
				fixture.expectAuthorization("CanReadGuide", guide, tc.authzErr)
			}
			if tc.loadErr == nil && tc.authzErr == nil {
				fixture.starred.On("IsStarred", mock.Anything, guide.ID.String(), tests.NewTestActor().ID).Return(tc.starred, tc.starredErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/guides/"+guide.ID.String(), nil)
			request.Req.SetPathValue("id", guide.ID.String())

			// WHEN
			handlersguides.NewGetGuideByIDHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantErr != nil {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			var response struct {
				Guide *models.Guide `json:"guide"`
			}
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.NotNil(t, response.Guide)
			assert.Equal(t, guide.ID, response.Guide.ID)
			assert.Equal(t, "Found Guide", response.Guide.Title)
			assert.Equal(t, tc.wantStarred, response.Guide.IsStarred)
		})
	}
}

func TestGetGuideHandler_AnonymousVisitor(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		visibility models.Visibility
		authzErr   error
		wantStatus int
	}{
		{name: "public guide is readable", visibility: models.VisibilityPublic, wantStatus: http.StatusOK},
		{name: "team guide is denied", visibility: models.VisibilityTeam, authzErr: constants.ErrUnauthorized, wantStatus: http.StatusUnauthorized},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			guide := newTestGuide("Anonymous Guide", models.StatusPublished)
			guide.Visibility = tc.visibility
			fixture.expectGetGuide(guide, nil)
			fixture.authz.On("CanReadGuide", mock.Anything, (*authulamodels.Actor)(nil), guide.TeamID.String(), guide).Return(tc.authzErr).Once()
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/guides/"+guide.ID.String(), nil)
			request.ReqCtx.Actor = nil
			request.Req.SetPathValue("id", guide.ID.String())

			// WHEN
			handlersguides.NewGetGuideByIDHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.authzErr != nil {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.authzErr.Error())
				return
			}
			tests.AssertResponseContains(t, request.ReqCtx, "guide.title", "Anonymous Guide")
		})
	}
}
