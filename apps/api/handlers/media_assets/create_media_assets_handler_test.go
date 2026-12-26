package media_assets_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestCreateMediaAssetsHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		stepErrs   [2]error
		authzErrs  [2]error
		createErrs [2]error
		wantErrs   [2]error
	}{
		{name: "creates every media asset in request order"},
		{name: "reports a failed item without failing the request", stepErrs: [2]error{nil, constants.ErrStepNotFound}, wantErrs: [2]error{nil, constants.ErrStepNotFound}},
		{name: "reports an error for every item when every item fails", stepErrs: [2]error{constants.ErrStepNotFound, constants.ErrStepNotFound}, wantErrs: [2]error{constants.ErrStepNotFound, constants.ErrStepNotFound}},
		{name: "reports an authorization failure per item", authzErrs: [2]error{assert.AnError, assert.AnError}, wantErrs: [2]error{assert.AnError, assert.AnError}},
		{name: "reports a creation failure per item", createErrs: [2]error{assert.AnError, assert.AnError}, wantErrs: [2]error{assert.AnError, assert.AnError}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetHandlerFixture(t)
			targets := [2]mediaAssetTarget{newTestMediaAssetTarget(), newTestMediaAssetTarget()}
			payload := types.CreateMediaAssetsRequest{}
			for index, target := range targets {
				item := types.CreateMediaAssetRequest{StepID: target.step.ID, StoragePath: target.asset.StoragePath}
				payload.MediaAssets = append(payload.MediaAssets, item)
				fixture.expectParentLookup(target, "CanEditGuide", tc.stepErrs[index], nil, tc.authzErrs[index])
				if tc.stepErrs[index] != nil || tc.authzErrs[index] != nil {
					continue
				}
				call := fixture.assets.On("Create", mock.Anything, tests.NewTestActor(), &item)
				if tc.createErrs[index] != nil {
					call.Return(nil, tc.createErrs[index]).Once()
				} else {
					call.Return(target.asset, nil).Once()
				}
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/media-assets/batch", payload)

			// WHEN
			handlersmediaassets.NewCreateMediaAssetsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusCreated, request.ReqCtx.ResponseStatus)
			var response types.CreateMediaAssetsResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.Len(t, response.Results, len(targets))
			for index, result := range response.Results {
				require.NotNil(t, result)
				if tc.wantErrs[index] != nil {
					require.NotNil(t, result.Error)
					assert.Contains(t, *result.Error, tc.wantErrs[index].Error())
					assert.Nil(t, result.MediaAsset)
					continue
				}
				require.NotNil(t, result.MediaAsset)
				assert.Equal(t, targets[index].asset.ID, result.MediaAsset.ID)
				assert.Equal(t, targets[index].asset.StoragePath, result.MediaAsset.StoragePath)
				assert.Nil(t, result.Error)
			}
		})
	}
}

func TestCreateMediaAssetsHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "rejects a malformed body", body: "{invalid json}", wantMessage: "invalid character"},
		{name: "rejects an empty batch", body: `{"media_assets":[]}`, wantMessage: "failed on the 'min' tag"},
		{name: "rejects an item without a step id", body: `{"media_assets":[{"storage_path":"uploads/a.png"}]}`, wantMessage: "failed on the 'required' tag"},
		{name: "rejects an item without a storage path", body: `{"media_assets":[{"step_id":"` + uuid.NewString() + `"}]}`, wantMessage: "failed on the 'required' tag"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetHandlerFixture(t)
			request := tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/media-assets/batch", []byte(tc.body))

			// WHEN
			handlersmediaassets.NewCreateMediaAssetsHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
