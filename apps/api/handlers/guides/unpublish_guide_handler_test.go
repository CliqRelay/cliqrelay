package guides_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersguides "github.com/CliqRelay/cliqrelay/handlers/guides"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
)

func TestUnpublishGuideHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		loadErr    error
		authzErr   error
		actionErr  error
		wantStatus int
		wantErr    error
	}{
		{name: "unpublishes the guide", wantStatus: http.StatusOK},
		{name: "returns not found for a missing guide", loadErr: constants.ErrGuideNotFound, wantStatus: http.StatusNotFound, wantErr: constants.ErrGuideNotFound},
		{name: "rejects an actor without permission", authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusForbidden, wantErr: constants.ErrGuideEditDenied},
		{name: "returns a server error when the service fails", actionErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideHandlerFixture(t)
			guide := newTestGuide("Existing Guide", models.StatusPublished)
			result := newTestGuide("Changed Guide", models.StatusDraft)
			result.ID = guide.ID
			fixture.expectGetGuide(guide, tc.loadErr)
			if tc.loadErr == nil {
				fixture.expectAuthorization("CanEditGuide", guide, tc.authzErr)
			}
			if tc.loadErr == nil && tc.authzErr == nil {
				call := fixture.guides.On("Unpublish", mock.Anything, tests.NewTestActor(), guide.ID.String())
				if tc.actionErr != nil {
					call.Return(nil, tc.actionErr).Once()
				} else {
					call.Return(result, nil).Once()
				}
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/guides/"+guide.ID.String()+"/unpublish", nil)
			request.Req.SetPathValue("id", guide.ID.String())

			// WHEN
			handlersguides.NewUnpublishGuideHandler(fixture.useCase).Handle()(request.W, request.Req)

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
			assert.Equal(t, result.ID, response.Guide.ID)
			assert.Equal(t, result.Title, response.Guide.Title)
			assert.Equal(t, result.Status, response.Guide.Status)
		})
	}
}
