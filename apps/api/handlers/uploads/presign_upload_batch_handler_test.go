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

func TestPresignUploadBatchHandler(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newUploadHandlerFixture(t)
	guide := newTestGuide()
	first, second := newTestStep(guide.ID), newTestStep(guide.ID)
	fixture.expectGuideAccess(guide, nil, nil)
	fixture.expectGetStep(first.ID.String(), first, nil)
	fixture.expectGetStep(second.ID.String(), second, nil)
	fixture.uploads.On("GeneratePresignedPutURL", mock.Anything, guide.ID.String(), first.ID.String()).
		Return(&types.PresignedURLResult{URL: "https://storage.example.com/a", StoragePath: "uploads/guides/a.webp"}, nil).Once()
	fixture.uploads.On("GeneratePresignedPutURL", mock.Anything, guide.ID.String(), second.ID.String()).
		Return(&types.PresignedURLResult{URL: "https://storage.example.com/b", StoragePath: "uploads/guides/b.webp"}, nil).Once()
	request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign/batch",
		types.PresignUploadBatchRequest{GuideID: guide.ID.String(), StepIDs: []string{first.ID.String(), second.ID.String()}})

	// WHEN
	handlersuploads.NewPresignUploadBatchHandler(fixture.useCase).Handle()(request.W, request.Req)

	// THEN
	require.Equal(t, http.StatusOK, request.ReqCtx.ResponseStatus)
	var response types.PresignUploadBatchResponse
	tests.DecodeResponsePayload(t, request.ReqCtx, &response)
	assert.Equal(t, []*types.PresignUploadBatchItem{
		{StepID: first.ID.String(), PresignedURL: "https://storage.example.com/a", StoragePath: "uploads/guides/a.webp"},
		{StepID: second.ID.String(), PresignedURL: "https://storage.example.com/b", StoragePath: "uploads/guides/b.webp"},
	}, response.Uploads)
}

func TestPresignUploadBatchHandler_GuideRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		guideErr   error
		authzErr   error
		wantStatus int
		wantErr    error
	}{
		{name: "returns not found when the guide does not exist", guideErr: constants.ErrGuideNotFound, wantStatus: http.StatusNotFound, wantErr: constants.ErrGuideNotFound},
		{name: "returns a server error when the guide lookup fails", guideErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
		{name: "reports an actor who cannot edit the guide", authzErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			guide := newTestGuide()
			fixture.expectGuideAccess(guide, tc.guideErr, tc.authzErr)
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign/batch",
				types.PresignUploadBatchRequest{GuideID: guide.ID.String(), StepIDs: []string{uuid.NewString()}})

			// WHEN
			handlersuploads.NewPresignUploadBatchHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
		})
	}
}

func TestPresignUploadBatchHandler_StepRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		otherGuide bool
		headerStep bool
		stepErr    error
		presignErr error
		wantStatus int
		wantErr    error
	}{
		{name: "returns not found when a step does not exist", stepErr: constants.ErrStepNotFound, wantStatus: http.StatusNotFound, wantErr: constants.ErrStepNotFound},
		{name: "returns not found when a step belongs to another guide", otherGuide: true, wantStatus: http.StatusNotFound, wantErr: constants.ErrStepNotInGuide},
		{name: "rejects a step that cannot hold media", headerStep: true, wantStatus: http.StatusBadRequest, wantErr: constants.ErrStepMediaNotSupported},
		{name: "returns a server error when a step lookup fails", stepErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
		{name: "returns a server error when presigning fails", presignErr: assert.AnError, wantStatus: http.StatusInternalServerError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			guide := newTestGuide()
			stepGuideID := guide.ID
			if tc.otherGuide {
				stepGuideID = uuid.New()
			}
			step := newTestStep(stepGuideID)
			if tc.headerStep {
				step = newTestHeaderStep(stepGuideID)
			}
			fixture.expectGuideAccess(guide, nil, nil)
			fixture.expectGetStep(step.ID.String(), step, tc.stepErr)
			if tc.presignErr != nil {
				fixture.uploads.On("GeneratePresignedPutURL", mock.Anything, guide.ID.String(), step.ID.String()).Return(nil, tc.presignErr).Once()
			}
			request := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign/batch",
				types.PresignUploadBatchRequest{GuideID: guide.ID.String(), StepIDs: []string{step.ID.String()}})

			// WHEN
			handlersuploads.NewPresignUploadBatchHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, tc.wantStatus, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantErr.Error())
		})
	}
}

func TestPresignUploadBatchHandler_InvalidRequest(t *testing.T) {
	t.Parallel()

	guideID := `"guide_id":"` + uuid.NewString() + `"`
	stepIDs := `"step_ids":["` + uuid.NewString() + `"]`

	testCases := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "rejects a malformed body", body: "{invalid json}", wantMessage: "invalid character"},
		{name: "rejects a missing guide id", body: `{` + stepIDs + `}`, wantMessage: "failed on the 'required' tag"},
		{name: "rejects an invalid guide id", body: `{"guide_id":"not-a-uuid",` + stepIDs + `}`, wantMessage: "failed on the 'uuid' tag"},
		{name: "rejects an empty step list", body: `{` + guideID + `,"step_ids":[]}`, wantMessage: "failed on the 'min' tag"},
		{name: "rejects an invalid step id", body: `{` + guideID + `,"step_ids":["not-a-uuid"]}`, wantMessage: "failed on the 'uuid' tag"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadHandlerFixture(t)
			request := tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign/batch", []byte(tc.body))

			// WHEN
			handlersuploads.NewPresignUploadBatchHandler(fixture.useCase).Handle()(request.W, request.Req)

			// THEN
			require.Equal(t, http.StatusUnprocessableEntity, request.ReqCtx.ResponseStatus)
			tests.AssertResponseMessage(t, request.ReqCtx, tc.wantMessage)
		})
	}
}
