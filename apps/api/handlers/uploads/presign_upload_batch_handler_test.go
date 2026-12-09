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

func TestPresignUploadBatchHandler(t *testing.T) {
	t.Parallel()

	guideID := uuid.New()
	stepIDs := []string{uuid.New().String(), uuid.New().String()}

	mockGuidesRepo := new(tests.MockGuidesRepository)
	mockStepsRepo := new(tests.MockStepsRepository)
	mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
	mockPresignClient := new(tests.MockPresignService)

	mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).
		Return(&models.Guide{ID: guideID, CreatorID: new("test-user-123"), Title: "Test Guide", Status: models.StatusDraft}, nil).
		Once()
	for _, stepID := range stepIDs {
		mockStepsRepo.On("GetByID", mock.Anything, stepID).
			Return(&models.Step{ID: uuid.MustParse(stepID), GuideID: guideID, SortOrder: "a0"}, nil).
			Twice()
		mockPresignClient.On("PutURL", mock.Anything, "test-bucket", mock.Anything, "image/webp").
			Return("https://storage.example.com/presigned-url", nil).
			Once()
	}

	mockAuthz := new(tests.MockAuthorizationService)
	mockAuthz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)

	svc := uploadsservice.NewUploadsService(mockGuidesRepo, mockStepsRepo, mockMediaAssetsRepo, mockPresignClient, tests.NewTestRedisClient(t), nil, "test-bucket")
	stepsSvc := stepsservice.NewStepsService(nil, mockStepsRepo, mockGuidesRepo, new(tests.MockPresignService), new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", nil, (*interfaces.StepHooks)(nil))
	guidesSvc := guidesservice.NewGuidesService(mockGuidesRepo, nil, nil, nil, nil)
	uc := usecases.NewUploadsUseCase(mockAuthz, svc, guidesSvc, stepsSvc)
	handler := handlersuploads.NewPresignUploadBatchHandler(uc)

	req := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/uploads/presign/batch", types.PresignUploadBatchRequest{
		GuideID: guideID.String(),
		StepIDs: stepIDs,
	})
	handler.Handle()(req.W, req.Req)

	tests.AssertResponseStatus(t, req.ReqCtx, http.StatusOK)
	var resp types.PresignUploadBatchResponse
	tests.DecodeResponsePayload(t, req.ReqCtx, &resp)
	assert.Len(t, resp.Uploads, 2)

	mockGuidesRepo.AssertExpectations(t)
	mockStepsRepo.AssertExpectations(t)
	mockMediaAssetsRepo.AssertExpectations(t)
	mockPresignClient.AssertExpectations(t)
}
