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
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestPresignUploadHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		presignErr error
		wantStatus int
		wantErr    error
	}{
		{name: "returns the presigned url and storage path", wantStatus: http.StatusOK},
		{name: "returns a server error when presigning fails", presignErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			guide := newTestGuide()
			step := newTestStep(guide.ID)
			presigned := &types.PresignedURLResult{URL: "https://storage.example.com/presigned-url", StoragePath: "uploads/guides/1.webp"}
			fixture.expectGetStep(step.ID.String(), step, nil)
			fixture.expectGuideAccess(guide, nil, nil)
			call := fixture.uploads.On("GeneratePresignedPutURL", mock.Anything, guide.ID.String(), step.ID.String())
			if tc.presignErr != nil {
				call.Return(nil, tc.presignErr).Once()
			} else {
				call.Return(presigned, nil).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign", types.PresignUploadRequest{GuideID: guide.ID.String(), StepID: step.ID.String()})

			// WHEN
			handlersuploads.NewPresignUploadHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			if tc.wantErr != nil {
				tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
				return
			}

			var response types.PresignUploadResponse
			tests.DecodeResponsePayload(t, request.ReqCtx, &response)
			assert.Equal(t, presigned.URL, response.PresignedURL)
			assert.Equal(t, presigned.StoragePath, response.StoragePath)
		})
	}
}

func TestPresignUploadHandler_StepRejected(t *testing.T) {
	t.Parallel()

	guideID := uuid.New()

	testCases := []struct {
		name       string
		guideID    uuid.UUID
		headerStep bool
		stepErr    error
		wantStatus int
		wantErr    error
	}{
		{name: "returns not found when the step does not exist", guideID: guideID, stepErr: constants.ErrStepNotFound, wantStatus: http.StatusNotFound, wantErr: constants.ErrStepNotFound},
		{name: "returns not found when the step belongs to another guide", guideID: uuid.New(), wantStatus: http.StatusNotFound, wantErr: constants.ErrStepNotInGuide},
		{name: "rejects a header canvas step", guideID: guideID, headerStep: true, wantStatus: http.StatusBadRequest, wantErr: constants.ErrStepMediaNotSupported},
		{name: "returns a server error when the step lookup fails", guideID: guideID, stepErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			step := newTestStep(guideID)
			if tc.headerStep {
				step = newTestHeaderStep(guideID)
			}
			fixture.expectGetStep(step.ID.String(), step, tc.stepErr)
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign", types.PresignUploadRequest{GuideID: tc.guideID.String(), StepID: step.ID.String()})

			// WHEN
			handlersuploads.NewPresignUploadHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
		})
	}
}

func TestPresignUploadHandler_GuideRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		guideErr   error
		authzErr   error
		wantStatus int
		wantErr    error
	}{
		{name: "returns not found when the guide does not exist", guideErr: constants.ErrGuideNotFound, wantStatus: http.StatusNotFound, wantErr: constants.ErrGuideNotFound},
		{name: "reports an actor who cannot edit the guide", authzErr: constants.ErrGuideEditDenied, wantStatus: http.StatusInternalServerError, wantErr: constants.ErrGuideEditDenied},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			guide := newTestGuide()
			step := newTestStep(guide.ID)
			fixture.expectGetStep(step.ID.String(), step, nil)
			fixture.expectGuideAccess(guide, tc.guideErr, tc.authzErr)
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign", types.PresignUploadRequest{GuideID: guide.ID.String(), StepID: step.ID.String()})

			// WHEN
			handlersuploads.NewPresignUploadHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
		})
	}
}

func TestPresignUploadHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "rejects a malformed body", body: "{invalid json}", wantMessage: "invalid character"},
		{name: "rejects a missing guide id", body: `{"step_id":"` + uuid.NewString() + `"}`, wantMessage: "failed on the 'required' tag"},
		{name: "rejects an invalid guide id", body: `{"guide_id":"not-a-uuid","step_id":"` + uuid.NewString() + `"}`, wantMessage: "failed on the 'uuid' tag"},
		{name: "rejects a missing step id", body: `{"guide_id":"` + uuid.NewString() + `"}`, wantMessage: "failed on the 'required' tag"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			request := tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign", []byte(tc.body))

			// WHEN
			handlersuploads.NewPresignUploadHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
