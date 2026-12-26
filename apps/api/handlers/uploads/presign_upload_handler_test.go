package uploads_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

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

func TestPresignUploadHandler(t *testing.T) {
	t.Parallel()
	stepAction := models.StepActionClick
	guideID := uuid.New()
	stepID := uuid.New()

	cases := []struct {
		name           string
		payload        any
		setup          func(*tests.MockGuidesRepository, *tests.MockStepsRepository, *tests.MockMediaAssetsRepository, *tests.MockPresignService)
		expectedStatus int
	}{
		{
			name: "success",
			payload: types.PresignUploadRequest{
				GuideID: guideID.String(),
				StepID:  stepID.String(),
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignService *tests.MockPresignService) {
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).
					Return(&models.Guide{
						ID:        guideID,
						CreatorID: new("test-user-123"),
						Title:     "Test Guide",
						Status:    models.StatusDraft,
					}, nil).
					Once()
				mockStepsRepo.On("GetByID", mock.Anything, stepID.String()).
					Return(&models.Step{
						ID:        stepID,
						GuideID:   guideID,
						SortOrder: "a0",
						Action:    &stepAction,
					}, nil).
					Twice()
				mockPresignService.On("PutURL", mock.Anything, "test-bucket", mock.Anything, "image/webp").
					Return("https://storage.example.com/presigned-url", nil).
					Once()
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "missing guideId",
			payload: types.PresignUploadRequest{
				GuideID: "",
				StepID:  uuid.New().String(),
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignClient *tests.MockPresignService) {
			},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "invalid guideId",
			payload: types.PresignUploadRequest{
				GuideID: "not-a-uuid",
				StepID:  uuid.New().String(),
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignClient *tests.MockPresignService) {
			},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "missing stepId",
			payload: types.PresignUploadRequest{
				GuideID: uuid.New().String(),
				StepID:  "",
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignClient *tests.MockPresignService) {
			},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "guide not found",
			payload: types.PresignUploadRequest{
				GuideID: guideID.String(),
				StepID:  stepID.String(),
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignClient *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, stepID.String()).
					Return(&models.Step{ID: stepID, GuideID: guideID, SortOrder: "a0", Action: &stepAction}, nil).
					Once()
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).
					Return(nil, nil).
					Once()
			},
			expectedStatus: http.StatusNotFound,
		},
		{
			name: "step belongs to another guide",
			payload: types.PresignUploadRequest{
				GuideID: guideID.String(),
				StepID:  stepID.String(),
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignClient *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, stepID.String()).
					Return(&models.Step{ID: stepID, GuideID: uuid.New(), SortOrder: "a0", Action: &stepAction}, nil).
					Once()
			},
			expectedStatus: http.StatusNotFound,
		},
		{
			name: "header canvas step does not support media",
			payload: types.PresignUploadRequest{
				GuideID: guideID.String(),
				StepID:  stepID.String(),
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignClient *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, stepID.String()).
					Return(&models.Step{
						ID:            stepID,
						GuideID:       guideID,
						SortOrder:     "a0",
						Type:          models.StepTypeCanvas,
						CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader},
					}, nil).
					Once()
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name: "step not found",
			payload: types.PresignUploadRequest{
				GuideID: guideID.String(),
				StepID:  stepID.String(),
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignClient *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, stepID.String()).
					Return(nil, nil).
					Once()
			},
			expectedStatus: http.StatusNotFound,
		},
		{
			name: "service error",
			payload: types.PresignUploadRequest{
				GuideID: guideID.String(),
				StepID:  stepID.String(),
			},
			setup: func(mockGuidesRepo *tests.MockGuidesRepository, mockStepsRepo *tests.MockStepsRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository, mockPresignClient *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, stepID.String()).
					Return(nil, assert.AnError).
					Once()
			},
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockStepsRepo := new(tests.MockStepsRepository)
			mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
			mockPresignClient := new(tests.MockPresignService)
			tt.setup(mockGuidesRepo, mockStepsRepo, mockMediaAssetsRepo, mockPresignClient)
			mockAuthz := new(tests.MockAuthorizationService)
			mockAuthz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
			svc := uploadsservice.NewUploadsService(mockGuidesRepo, mockStepsRepo, mockMediaAssetsRepo, mockPresignClient, tests.NewTestRedisClient(t), nil, "test-bucket", nil)
			stepsSvc := stepsservice.NewStepsService(nil, mockStepsRepo, mockGuidesRepo, new(tests.MockPresignService), new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", nil, (*interfaces.StepHooks)(nil), nil)
			guidesSvc := guidesservice.NewGuidesService(mockGuidesRepo, nil, nil, nil, nil, nil)
			uc := usecases.NewUploadsUseCase(mockAuthz, svc, guidesSvc, stepsSvc)

			path := "/api/v1/uploads/presign"
			req := tests.NewHandlerRequest(t, http.MethodPost, path, tt.payload)

			handler := handlersuploads.NewPresignUploadHandler(uc)

			handler.Handle()(req.W, req.Req)

			tests.AssertResponseStatus(t, req.ReqCtx, tt.expectedStatus)

			if tt.expectedStatus == http.StatusOK {
				var resp types.PresignUploadResponse
				tests.DecodeResponsePayload(t, req.ReqCtx, &resp)
				assert.Equal(t, "https://storage.example.com/presigned-url", resp.PresignedURL)
				assert.Contains(t, resp.StoragePath, "uploads/guides/")
			}

			mockGuidesRepo.AssertExpectations(t)
			mockStepsRepo.AssertExpectations(t)
			mockMediaAssetsRepo.AssertExpectations(t)
			mockPresignClient.AssertExpectations(t)
		})
	}
}
