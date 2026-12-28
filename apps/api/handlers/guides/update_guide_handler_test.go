package guides_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersguides "github.com/CliqRelay/cliqrelay/handlers/guides"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestUpdateGuideHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		payload     types.UpdateGuideRequest
		rawBody     string
		creatorID   string
		authzErr    error
		updateErr   error
		wantStatus  int
		wantMessage string
	}{
		{name: "updates the guide with its metadata", payload: types.UpdateGuideRequest{Title: new("Updated Title"), Metadata: map[string]any{"source": "extension"}}, wantStatus: http.StatusOK},
		{name: "rejects an invalid logo", payload: types.UpdateGuideRequest{Metadata: map[string]any{"logo": map[string]any{"icon": "Rocket", "background_color": "blue"}}}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid metadata.logo"},
		{name: "updates the guide with a url logo", payload: types.UpdateGuideRequest{Metadata: map[string]any{"logo": map[string]any{"url": "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true"}}}, wantStatus: http.StatusOK},
		{name: "rejects a logo with a named colour", payload: types.UpdateGuideRequest{Metadata: map[string]any{"logo": map[string]any{"icon": "Rocket", "background_color": "red"}}}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid metadata.logo"},
		{name: "updates the guide with domains", payload: types.UpdateGuideRequest{Metadata: map[string]any{"domains": []any{"react.dev"}, "excluded_domains": []any{"vuejs.org"}}}, wantStatus: http.StatusOK},
		{name: "rejects an invalid excluded domain", payload: types.UpdateGuideRequest{Metadata: map[string]any{"excluded_domains": []any{"localhost"}}}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid metadata.excluded_domains"},
		{name: "rejects a malformed body", rawBody: "{invalid json}", wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid character"},
		{name: "rejects a title that is too long", payload: types.UpdateGuideRequest{Title: new(strings.Repeat("a", 256))}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "failed on the 'lte' tag"},
		{name: "rejects an actor who cannot edit the guide", payload: types.UpdateGuideRequest{Title: new("Test")}, authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusForbidden, wantMessage: constants.ErrGuideEditDenied.Error()},
		{name: "rejects making another creator's guide private", payload: types.UpdateGuideRequest{Visibility: new(models.VisibilityPrivate)}, creatorID: "another-user", wantStatus: http.StatusForbidden, wantMessage: constants.ErrCannotSetGuideToPrivate.Error()},
		{name: "returns a server error when the service fails", payload: types.UpdateGuideRequest{Title: new("Test")}, updateErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			guide := newTestGuide("Draft Title", models.StatusDraft)
			if tc.creatorID != "" {
				guide.CreatorID = &tc.creatorID
			}
			updated := newTestGuide("Updated Title", models.StatusDraft)
			updated.ID = guide.ID
			reachesUseCase := tc.wantStatus != http.StatusUnprocessableEntity
			if reachesUseCase {
				fixture.expectGetGuide(guide, nil)
				fixture.expectAuthorization("CanEditGuide", guide, tc.authzErr)
			}
			if tc.wantStatus == http.StatusOK || tc.updateErr != nil {
				call := fixture.guides.On("Update", mock.Anything, tests.NewTestActor(), guide.ID.String(), &tc.payload)
				if tc.updateErr != nil {
					call.Return(nil, tc.updateErr).Once()
				} else {
					call.Return(updated, nil).Once()
				}
			}
			if tc.wantStatus == http.StatusOK {
				fixture.starred.On("IsStarred", mock.Anything, guide.ID.String(), tests.NewTestActor().ID).Return(true, nil).Once()
			}
			path := "/api/v1/guides/" + guide.ID.String()
			var request tests.HandlerTestRequest
			if tc.rawBody != "" {
				request = tests.NewRawHandlerRequest(t, http.MethodPut, path, []byte(tc.rawBody))
			} else {
				request = tests.NewHandlerRequest(t, http.MethodPut, path, tc.payload)
			}
			request.Req.SetPathValue("id", guide.ID.String())

			// WHEN
			handlersguides.NewUpdateGuideHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantMessage != "" {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
				return
			}

			var response struct {
				Guide *models.Guide `json:"guide"`
			}
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.NotNil(t, response.Guide)
			assert.Equal(t, "Updated Title", response.Guide.Title)
			assert.True(t, response.Guide.IsStarred)
		})
	}
}
