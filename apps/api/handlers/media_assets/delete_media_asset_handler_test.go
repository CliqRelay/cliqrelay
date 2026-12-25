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
)

func TestDeleteMediaAssetHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		loadErr     error
		authzErr    error
		deleteErr   error
		wantStatus  int
		wantMessage string
	}{
		{name: "deletes the media asset", wantStatus: http.StatusOK, wantMessage: "Media asset deleted successfully"},
		{name: "returns not found for a missing media asset", loadErr: constants.ErrMediaAssetNotFound, wantStatus: http.StatusNotFound, wantMessage: constants.ErrMediaAssetNotFound.Error()},
		{name: "rejects an invalid media asset id", loadErr: constants.ErrInvalidMediaAssetID, wantStatus: http.StatusBadRequest, wantMessage: constants.ErrInvalidMediaAssetID.Error()},
		{name: "rejects an actor who cannot edit the guide", authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusForbidden, wantMessage: constants.ErrGuideEditDenied.Error()},
		{name: "returns a server error when the service fails", deleteErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantMessage: assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetHandlerFixture(t)
			target := newTestMediaAssetTarget()
			fixture.expectGetAsset(target.asset, tc.loadErr)
			if tc.loadErr == nil {
				fixture.expectParentLookup(target, "CanEditGuide", nil, nil, tc.authzErr)
			}
			if tc.loadErr == nil && tc.authzErr == nil {
				call := fixture.assets.On("Delete", mock.Anything, tests.NewTestActor(), target.asset.ID.String())
				if tc.deleteErr != nil {
					call.Return(nil, tc.deleteErr).Once()
				} else {
					call.Return(target.asset, nil).Once()
				}
			}
			request := tests.NewHandlerRequest(t, http.MethodDelete, "/api/v1/media-assets/"+target.asset.ID.String(), nil)
			request.Req.SetPathValue("id", target.asset.ID.String())

			// WHEN
			handlersmediaassets.NewDeleteMediaAssetHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
