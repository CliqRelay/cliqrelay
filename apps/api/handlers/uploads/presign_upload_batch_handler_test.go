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
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
	uploadsservice "github.com/CliqRelay/cliqrelay/services/uploads"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/usecases"
)

type presignBatchMocks struct {
	guidesRepo      *tests.MockGuidesRepository
	stepsRepo       *tests.MockStepsRepository
	mediaAssetsRepo *tests.MockMediaAssetsRepository
	presignClient   *tests.MockPresignService
	authz           *tests.MockAuthorizationService
}

func newPresignBatchMocks() *presignBatchMocks {
	return &presignBatchMocks{
		guidesRepo:      new(tests.MockGuidesRepository),
		stepsRepo:       new(tests.MockStepsRepository),
		mediaAssetsRepo: new(tests.MockMediaAssetsRepository),
		presignClient:   new(tests.MockPresignService),
		authz:           new(tests.MockAuthorizationService),
	}
}

func expectPresignStepLookup(m *presignBatchMocks, step *models.Step, err error, times int) {
	m.stepsRepo.On("GetByID", mock.Anything, mock.Anything).
		Return(step, err).
		Times(times)
}

func expectPresignGuideLookup(m *presignBatchMocks, guide *models.Guide, err error) {
	m.guidesRepo.On("GetByID", mock.Anything, mock.Anything).
		Return(guide, err).
		Once()
}

type expectedPresignUpload struct {
	stepID            string
	presignedURL      string
	storagePathPrefix string
}

func TestPresignUploadBatchHandler(t *testing.T) {
	t.Parallel()

	guideID := uuid.New()
	stepA := &models.Step{ID: uuid.New(), GuideID: guideID, SortOrder: "a0"}
	stepB := &models.Step{ID: uuid.New(), GuideID: guideID, SortOrder: "a1"}
	guide := &models.Guide{ID: guideID, TeamID: uuid.New(), CreatorID: new("test-user-123"), Title: "Test Guide", Status: models.StatusDraft}
	stepIDs := []string{stepA.ID.String(), stepB.ID.String()}

	request := types.PresignUploadBatchRequest{
		GuideID: guideID.String(),
		StepIDs: stepIDs,
	}

	cases := []struct {
		name            string
		payload         any
		rawBody         []byte
		setup           func(*presignBatchMocks)
		expectedStatus  int
		expectedBody    string
		expectedUploads []expectedPresignUpload
	}{
		{
			name:    "presigns an upload for every step in order",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, guide, nil)
				expectPresignStepLookup(m, stepA, nil, 2)
				expectPresignStepLookup(m, stepB, nil, 2)
				m.presignClient.On("PutURL", mock.Anything, "test-bucket", mock.Anything, "image/webp").
					Return("https://storage.example.com/a", nil).
					Once()
				m.presignClient.On("PutURL", mock.Anything, "test-bucket", mock.Anything, "image/webp").
					Return("https://storage.example.com/b", nil).
					Once()
			},
			expectedStatus: http.StatusOK,
			expectedUploads: []expectedPresignUpload{
				{stepID: stepA.ID.String(), presignedURL: "https://storage.example.com/a", storagePathPrefix: "uploads/guides/"},
				{stepID: stepB.ID.String(), presignedURL: "https://storage.example.com/b", storagePathPrefix: "uploads/guides/"},
			},
		},
		{
			name:           "rejects malformed JSON",
			rawBody:        []byte("{invalid json}"),
			setup:          func(*presignBatchMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "invalid character",
		},
		{
			name: "rejects a missing guide id",
			payload: types.PresignUploadBatchRequest{
				StepIDs: stepIDs,
			},
			setup:          func(*presignBatchMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'required' tag",
		},
		{
			name: "rejects an invalid guide id",
			payload: types.PresignUploadBatchRequest{
				GuideID: "not-a-uuid",
				StepIDs: stepIDs,
			},
			setup:          func(*presignBatchMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'uuid' tag",
		},
		{
			name: "rejects an empty step list",
			payload: types.PresignUploadBatchRequest{
				GuideID: guideID.String(),
				StepIDs: []string{},
			},
			setup:          func(*presignBatchMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'min' tag",
		},
		{
			name: "rejects an invalid step id",
			payload: types.PresignUploadBatchRequest{
				GuideID: guideID.String(),
				StepIDs: []string{"not-a-uuid"},
			},
			setup:          func(*presignBatchMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'uuid' tag",
		},
		{
			name:    "returns not found when the guide does not exist",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, nil, nil)
			},
			expectedStatus: http.StatusNotFound,
			expectedBody:   constants.ErrGuideNotFound.Error(),
		},
		{
			name:    "propagates a guide lookup error",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, nil, assert.AnError)
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "propagates an authorization error",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, guide, nil)
				m.authz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(assert.AnError).
					Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "returns not found when a step does not exist",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, guide, nil)
				expectPresignStepLookup(m, nil, nil, 1)
			},
			expectedStatus: http.StatusNotFound,
			expectedBody:   constants.ErrStepNotFound.Error(),
		},
		{
			name:    "returns not found when a step belongs to another guide",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, guide, nil)
				expectPresignStepLookup(m, &models.Step{ID: stepA.ID, GuideID: uuid.New(), SortOrder: "a0"}, nil, 1)
			},
			expectedStatus: http.StatusNotFound,
			expectedBody:   constants.ErrStepNotInGuide.Error(),
		},
		{
			name:    "rejects a step that cannot hold media",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, guide, nil)
				expectPresignStepLookup(m, &models.Step{
					ID:            stepA.ID,
					GuideID:       guideID,
					SortOrder:     "a0",
					Type:          models.StepTypeCanvas,
					CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader},
				}, nil, 1)
			},
			expectedStatus: http.StatusBadRequest,
			expectedBody:   constants.ErrStepMediaNotSupported.Error(),
		},
		{
			name:    "propagates a step lookup error",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, guide, nil)
				expectPresignStepLookup(m, nil, assert.AnError, 1)
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "propagates a second step lookup error from the uploads service",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, guide, nil)
				m.stepsRepo.On("GetByID", mock.Anything, mock.Anything).Return(stepA, nil).Once()
				m.stepsRepo.On("GetByID", mock.Anything, mock.Anything).Return(nil, assert.AnError).Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "propagates a presign error",
			payload: request,
			setup: func(m *presignBatchMocks) {
				expectPresignGuideLookup(m, guide, nil)
				expectPresignStepLookup(m, stepA, nil, 2)
				m.presignClient.On("PutURL", mock.Anything, "test-bucket", mock.Anything, "image/webp").
					Return("", assert.AnError).
					Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mocks := newPresignBatchMocks()
			tt.setup(mocks)
			mocks.authz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Return(nil).
				Maybe()

			svc := uploadsservice.NewUploadsService(mocks.guidesRepo, mocks.stepsRepo, mocks.mediaAssetsRepo, mocks.presignClient, tests.NewTestRedisClient(t), nil, "test-bucket", nil)
			stepsSvc := stepsservice.NewStepsService(nil, mocks.stepsRepo, mocks.guidesRepo, new(tests.MockPresignService), new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", nil, (*interfaces.StepHooks)(nil), nil)
			guidesSvc := guidesservice.NewGuidesService(mocks.guidesRepo, nil, nil, nil, nil, nil)
			uc := usecases.NewUploadsUseCase(mocks.authz, svc, guidesSvc, stepsSvc)
			handler := handlersuploads.NewPresignUploadBatchHandler(uc)

			var req tests.HandlerTestRequest
			if tt.rawBody != nil {
				req = tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign/batch", tt.rawBody)
			} else {
				req = tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign/batch", tt.payload)
			}

			handler.Handle()(req.W, req.Req)

			tests.AssertResponseStatus(t, req.ReqCtx, tt.expectedStatus)

			if tt.expectedStatus == http.StatusOK {
				var response types.PresignUploadBatchResponse
				tests.DecodeResponsePayload(t, req.ReqCtx, &response)
				require.Len(t, response.Uploads, len(tt.expectedUploads))
				for index, expected := range tt.expectedUploads {
					upload := response.Uploads[index]
					require.NotNil(t, upload)
					assert.Equal(t, expected.stepID, upload.StepID)
					assert.Equal(t, expected.presignedURL, upload.PresignedURL)
					assert.Contains(t, upload.StoragePath, expected.storagePathPrefix)
				}
			} else if tt.expectedBody != "" {
				tests.AssertResponseMessage(t, req.ReqCtx, tt.expectedBody)
			}

			mocks.guidesRepo.AssertExpectations(t)
			mocks.stepsRepo.AssertExpectations(t)
			mocks.mediaAssetsRepo.AssertExpectations(t)
			mocks.presignClient.AssertExpectations(t)
		})
	}
}
