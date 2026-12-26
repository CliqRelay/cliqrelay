package media_assets_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestGetMediaAssetByIDHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		loadErr  error
		authzErr error
		wantErr  error
	}{
		{name: "returns the media asset"},
		{name: "reports a lookup failure", loadErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports an actor who cannot read the guide", authzErr: constants.ErrGuideReadDenied, wantErr: constants.ErrGuideReadDenied},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetHandlerFixture(t)
			target := newTestMediaAssetTarget()
			fixture.expectGetAsset(target.asset, tc.loadErr)
			if tc.loadErr == nil {
				fixture.expectParentLookup(target, "CanReadGuide", nil, nil, tc.authzErr)
			}
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/media-assets/"+target.asset.ID.String(), nil)
			request.Req.SetPathValue("id", target.asset.ID.String())

			// WHEN
			handlersmediaassets.NewGetMediaAssetByIDHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			if tc.wantErr != nil {
				require.Equal(t, http.StatusInternalServerError, request.ReqCtx.ResponseStatus)
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			require.Equal(t, http.StatusOK, request.ReqCtx.ResponseStatus)
			var response types.GetMediaAssetByIDResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.NotNil(t, response.MediaAsset)
			assert.Equal(t, target.asset.ID, response.MediaAsset.ID)
			assert.Equal(t, target.asset.StoragePath, response.MediaAsset.StoragePath)
		})
	}
}
