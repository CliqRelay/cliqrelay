package guides_test

import (
	"fmt"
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

func TestCreateGuideHandler(t *testing.T) {
	t.Parallel()

	teamID := uuid.New()
	conflictErr := fmt.Errorf("%w: client guide id belongs to another user", constants.ErrClientIDConflict)

	testCases := []struct {
		name        string
		payload     types.CreateGuideRequest
		rawBody     string
		authzErr    error
		createErr   error
		wantStatus  int
		wantMessage string
	}{
		{
			name:       "creates the guide with its metadata",
			payload:    types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", Description: new("A description"), Metadata: map[string]any{"source": "extension"}},
			wantStatus: http.StatusCreated,
		},
		{name: "creates the guide with a url logo", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", Metadata: map[string]any{"logo": map[string]any{"url": "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true"}}}, wantStatus: http.StatusCreated},
		{name: "rejects an invalid logo", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", Metadata: map[string]any{"logo": map[string]any{"url": "file:///tmp/x.png", "icon": "Rocket"}}}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid metadata.logo"},
		{name: "rejects a malformed body", rawBody: "{invalid json}", wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid character"},
		{name: "creates the guide with an icon logo", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", Metadata: map[string]any{"source": "extension", "logo": map[string]any{"icon": "Rocket", "background_color": "#abc123"}}}, wantStatus: http.StatusCreated},
		{name: "rejects a mixed logo", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", Metadata: map[string]any{"logo": map[string]any{"url": "https://example.com/f.png", "icon": "Rocket"}}}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid metadata.logo"},
		{name: "creates the guide with domains", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", Metadata: map[string]any{"domains": []any{"react.dev"}, "excluded_domains": []any{"vuejs.org"}}}, wantStatus: http.StatusCreated},
		{name: "rejects an invalid domain", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", Metadata: map[string]any{"domains": []any{"www.react.dev"}}}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid metadata.domains"},
		{name: "rejects a camelCase excluded domains key", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", Metadata: map[string]any{"excludedDomains": []any{"vuejs.org"}}}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid metadata.excluded_domains"},
		{name: "rejects a missing title", payload: types.CreateGuideRequest{TeamID: teamID}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "failed on the 'required' tag"},
		{name: "rejects an invalid client guide id", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", ClientGuideID: new("not-a-uuid")}, wantStatus: http.StatusUnprocessableEntity, wantMessage: "failed on the 'uuid' tag"},
		{name: "rejects an actor who cannot create guides", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide"}, authzErr: constants.ErrGuideCreateDenied, wantStatus: http.StatusForbidden, wantMessage: constants.ErrGuideCreateDenied.Error()},
		{name: "reports a client guide id owned by another user as a conflict", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test Guide", ClientGuideID: new(uuid.NewString())}, createErr: conflictErr, wantStatus: http.StatusConflict, wantMessage: "client guide id belongs to another user"},
		{name: "returns a server error when the service fails", payload: types.CreateGuideRequest{TeamID: teamID, Title: "Test"}, createErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			created := newTestGuide(tc.payload.Title, models.StatusDraft)
			reachesUseCase := tc.wantStatus != http.StatusUnprocessableEntity
			if reachesUseCase {
				fixture.authz.On("CanCreateGuide", mock.Anything, tests.NewTestActor(), teamID.String()).Return(tc.authzErr).Once()
			}
			if reachesUseCase && tc.authzErr == nil {
				call := fixture.guides.On("Create", mock.Anything, tests.NewTestActor(), teamID.String(), &tc.payload)
				if tc.createErr != nil {
					call.Return(nil, tc.createErr).Once()
				} else {
					call.Return(created, nil).Once()
				}
			}
			var request tests.HandlerTestRequest
			if tc.rawBody != "" {
				request = tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/guides", []byte(tc.rawBody))
			} else {
				request = tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/guides", tc.payload)
			}

			// WHEN
			handlersguides.NewCreateGuideHandler(fixture.useCase).Handle()(request.W, request.Req)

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
			assert.Equal(t, created.ID, response.Guide.ID)
			assert.Equal(t, tc.payload.Title, response.Guide.Title)
		})
	}
}
