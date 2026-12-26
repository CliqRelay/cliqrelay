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

func TestCreateMediaAssetHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		stepErr    error
		guideErr   error
		authzErr   error
		createErr  error
		wantStatus int
		wantErr    error
	}{
		{name: "creates the media asset from the whole request", wantStatus: http.StatusCreated},
		{name: "reports a missing step", stepErr: constants.ErrStepNotFound, wantStatus: http.StatusInternalServerError, wantErr: constants.ErrStepNotFound},
		{name: "reports a step lookup failure", stepErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
		{name: "reports a missing guide", guideErr: constants.ErrGuideNotFound, wantStatus: http.StatusInternalServerError, wantErr: constants.ErrGuideNotFound},
		{name: "reports an authorization failure", authzErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
		{name: "reports a creation failure", createErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
		{name: "rejects a storage path outside the step", createErr: constants.ErrInvalidStoragePath, wantStatus: http.StatusBadRequest, wantErr: constants.ErrInvalidStoragePath},
		{name: "reports a storage path conflict", createErr: constants.ErrStoragePathInUse, wantStatus: http.StatusConflict, wantErr: constants.ErrStoragePathInUse},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetHandlerFixture(t)
			target := newTestMediaAssetTarget()
			payload := types.CreateMediaAssetRequest{
				StepID:      target.step.ID,
				StoragePath: target.asset.StoragePath,
				MimeType:    new("image/png"),
				AltText:     new("Screenshot"),
				Thumbnail:   new("data:image/webp;base64,AAAA"),
				Width:       new(1280),
				Height:      new(720),
				ByteSize:    new(4096),
			}
			fixture.expectParentLookup(target, "CanEditGuide", tc.stepErr, tc.guideErr, tc.authzErr)
			if tc.stepErr == nil && tc.guideErr == nil && tc.authzErr == nil {
				call := fixture.assets.On("Create", mock.Anything, tests.NewTestActor(), &payload)
				if tc.createErr != nil {
					call.Return(nil, tc.createErr).Once()
				} else {
					call.Return(target.asset, nil).Once()
				}
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/media-assets", payload)

			// WHEN
			handlersmediaassets.NewCreateMediaAssetHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantErr != nil {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			var response types.CreateMediaAssetResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			require.NotNil(t, response.MediaAsset)
			assert.Equal(t, target.asset.ID, response.MediaAsset.ID)
			assert.Equal(t, target.asset.StepID, response.MediaAsset.StepID)
			assert.Equal(t, target.asset.StoragePath, response.MediaAsset.StoragePath)
		})
	}
}

func TestCreateMediaAssetHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "rejects a malformed body", body: "{invalid json}", wantMessage: "invalid character"},
		{name: "rejects a missing step id", body: `{"storage_path":"uploads/test.png"}`, wantMessage: "failed on the 'required' tag"},
		{name: "rejects a missing storage path", body: `{"step_id":"` + uuid.NewString() + `"}`, wantMessage: "failed on the 'required' tag"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetHandlerFixture(t)
			request := tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/media-assets", []byte(tc.body))

			// WHEN
			handlersmediaassets.NewCreateMediaAssetHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
