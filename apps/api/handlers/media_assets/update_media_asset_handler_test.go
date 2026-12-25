package media_assets_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestUpdateMediaAssetHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		rawBody     string
		authzErr    error
		updateErr   error
		wantStatus  int
		wantMessage string
	}{
		{name: "updates the media asset", wantStatus: http.StatusOK},
		{name: "rejects a malformed body", rawBody: "{invalid json}", wantStatus: http.StatusUnprocessableEntity, wantMessage: "invalid character"},
		{name: "reports an actor who cannot edit the guide", authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusInternalServerError, wantMessage: constants.ErrGuideEditDenied.Error()},
		{name: "returns a server error when the service fails", updateErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetHandlerFixture(t)
			target := newTestMediaAssetTarget()
			payload := types.UpdateMediaAssetRequest{AltText: new("updated alt text")}
			updated := *target.asset
			updated.AltText = payload.AltText
			if tc.rawBody == "" {
				fixture.expectGetAsset(target.asset, nil)
				fixture.expectParentLookup(target, "CanEditGuide", nil, nil, tc.authzErr)
			}
			if tc.rawBody == "" && tc.authzErr == nil {
				call := fixture.assets.On("Update", mock.Anything, tests.NewTestActor(), target.asset.ID.String(), &payload)
				if tc.updateErr != nil {
					call.Return(nil, tc.updateErr).Once()
				} else {
					call.Return(&updated, nil).Once()
				}
			}
			path := "/api/v1/media-assets/" + target.asset.ID.String()
			var request tests.HandlerTestRequest
			if tc.rawBody != "" {
				request = tests.NewRawHandlerRequest(t, http.MethodPatch, path, []byte(tc.rawBody))
			} else {
				request = tests.NewHandlerRequest(t, http.MethodPatch, path, payload)
			}
			request.Req.SetPathValue("id", target.asset.ID.String())

			// WHEN
			handlersmediaassets.NewUpdateMediaAssetHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantMessage != "" {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
				return
			}

			var response types.UpdateMediaAssetResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.NotNil(t, response.MediaAsset)
			assert.Equal(t, target.asset.ID, response.MediaAsset.ID)
			assert.Equal(t, payload.AltText, response.MediaAsset.AltText)
		})
	}
}
