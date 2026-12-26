package uploads_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersuploads "github.com/CliqRelay/cliqrelay/handlers/uploads"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestReplaceUploadHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		serviceErr error
		wantStatus int
	}{
		{name: "returns the replaced media asset", wantStatus: http.StatusOK},
		{name: "rejects a storage path outside the step prefix", serviceErr: constants.ErrInvalidStoragePath, wantStatus: http.StatusBadRequest},
		{name: "rejects an unsupported content type", serviceErr: constants.ErrInvalidContentType, wantStatus: http.StatusBadRequest},
		{name: "rejects an invalid file size", serviceErr: constants.ErrInvalidFileSize, wantStatus: http.StatusBadRequest},
		{name: "reports a storage path held by another step as a conflict", serviceErr: constants.ErrStoragePathInUse, wantStatus: http.StatusConflict},
		{name: "returns a server error when the service fails", serviceErr: assert.AnError, wantStatus: http.StatusInternalServerError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			guide := newTestGuide()
			step := newTestStep(guide.ID)
			payload := types.ReplaceUploadRequest{
				StepID:      step.ID.String(),
				StoragePath: "uploads/guides/200.webp",
				FileSize:    new(2048),
				MimeType:    new("image/webp"),
				Thumbnail:   new("thumbnail"),
				Width:       new(800),
				Height:      new(600),
			}
			replaced := &types.ReplaceUploadResponse{
				URL:         "https://storage.example.com/200.webp",
				StoragePath: payload.StoragePath,
				MediaAsset:  &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: payload.StoragePath},
			}
			fixture.expectGetStep(step.ID.String(), step, nil)
			fixture.expectGuideAccess(guide, nil, nil)
			call := fixture.uploads.On("ReplaceUpload", mock.Anything, tests.NewTestActor(), &types.ReplaceUploadDTO{
				StepID:      payload.StepID,
				StoragePath: payload.StoragePath,
				FileSize:    payload.FileSize,
				MimeType:    payload.MimeType,
				Thumbnail:   payload.Thumbnail,
				Width:       payload.Width,
				Height:      payload.Height,
			})
			if tc.serviceErr != nil {
				call.Return(nil, tc.serviceErr).Once()
			} else {
				call.Return(replaced, nil).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/replace", payload)

			// WHEN
			handlersuploads.NewReplaceUploadHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.serviceErr != nil {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.serviceErr.Error())
				return
			}

			var response types.ReplaceUploadResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			assert.Equal(t, replaced.URL, response.URL)
			assert.Equal(t, replaced.StoragePath, response.StoragePath)
			require.NotNil(t, response.MediaAsset)
			assert.Equal(t, replaced.MediaAsset.ID, response.MediaAsset.ID)
		})
	}
}

func TestReplaceUploadHandler_StepRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		headerStep bool
		stepErr    error
		wantStatus int
		wantErr    error
	}{
		{name: "returns not found when the step does not exist", stepErr: constants.ErrStepNotFound, wantStatus: http.StatusNotFound, wantErr: constants.ErrStepNotFound},
		{name: "rejects a header canvas step", headerStep: true, wantStatus: http.StatusBadRequest, wantErr: constants.ErrStepMediaNotSupported},
		{name: "returns a server error when the step lookup fails", stepErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			step := newTestStep(uuid.New())
			if tc.headerStep {
				step = newTestHeaderStep(uuid.New())
			}
			fixture.expectGetStep(step.ID.String(), step, tc.stepErr)
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/replace",
				types.ReplaceUploadRequest{StepID: step.ID.String(), StoragePath: "uploads/guides/200.webp"})

			// WHEN
			handlersuploads.NewReplaceUploadHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
		})
	}
}

func TestReplaceUploadHandler_EditDenied(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newUploadHandlerFixture(t)
	guide := newTestGuide()
	step := newTestStep(guide.ID)
	fixture.expectGetStep(step.ID.String(), step, nil)
	fixture.expectGuideAccess(guide, nil, constants.ErrGuideEditDenied)
	request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/replace",
		types.ReplaceUploadRequest{StepID: step.ID.String(), StoragePath: "uploads/guides/200.webp"})

	// WHEN
	handlersuploads.NewReplaceUploadHandler(fixture.useCase).Handle()(request.W, request.Req)

	// THEN
	require.Equal(t, http.StatusForbidden, request.ReqCtx.ResponseStatus)
	tests.AssertResponseMessage(t, request.ReqCtx, constants.ErrGuideEditDenied.Error())
}

func TestReplaceUploadHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "rejects a malformed body", body: "{invalid json}", wantMessage: "invalid character"},
		{name: "rejects a missing step id", body: `{"storage_path":"uploads/guides/200.webp"}`, wantMessage: "failed on the 'required' tag"},
		{name: "rejects a missing storage path", body: `{"step_id":"` + uuid.NewString() + `"}`, wantMessage: "failed on the 'required' tag"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			request := tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/uploads/replace", []byte(tc.body))

			// WHEN
			handlersuploads.NewReplaceUploadHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
