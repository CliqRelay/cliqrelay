package media_assets_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestGetAllMediaAssetsHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		count    int
		stepErr  error
		authzErr error
		listErr  error
		wantErr  error
	}{
		{name: "lists the media assets of the step", count: 2},
		{name: "returns an empty list"},
		{name: "reports a step lookup failure", stepErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports an actor who cannot read the guide", authzErr: constants.ErrGuideReadDenied, wantErr: constants.ErrGuideReadDenied},
		{name: "reports a listing failure", listErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetHandlerFixture(t)
			target := newTestMediaAssetTarget()
			listed := make([]*models.MediaAsset, tc.count)
			for index := range listed {
				listed[index] = newTestMediaAssetTarget().asset
			}
			fixture.expectParentLookup(target, "CanReadGuide", tc.stepErr, nil, tc.authzErr)
			if tc.stepErr == nil && tc.authzErr == nil {
				fixture.assets.On("GetByStepID", mock.Anything, target.step.ID.String()).Return(listed, tc.listErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodGet, "/api/v1/media-assets?step_id="+target.step.ID.String(), nil)

			// WHEN
			handlersmediaassets.NewGetAllMediaAssetsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			if tc.wantErr != nil {
				require.Equal(t, http.StatusInternalServerError, request.ReqCtx.ResponseStatus)
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			require.Equal(t, http.StatusOK, request.ReqCtx.ResponseStatus)
			var response types.GetAllMediaAssetsResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.Len(t, response.MediaAssets, tc.count)
			for index, asset := range response.MediaAssets {
				assert.Equal(t, listed[index].ID, asset.ID)
			}
		})
	}
}
