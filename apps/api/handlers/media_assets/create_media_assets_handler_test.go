package media_assets_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	media_assetsservice "github.com/CliqRelay/cliqrelay/services/media_assets"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/usecases"
)

func TestCreateMediaAssetsHandler(t *testing.T) {
	t.Parallel()

	mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
	mockStepsRepo := new(tests.MockStepsRepository)
	mockGuidesRepo := new(tests.MockGuidesRepository)

	stepIDs := []uuid.UUID{uuid.New(), uuid.New()}
	for _, stepID := range stepIDs {
		mockStepsRepo.On("GetByID", mock.Anything, stepID.String()).
			Return(&models.Step{ID: stepID, GuideID: uuid.New(), SortOrder: "a0"}, nil).
			Twice()
		mockGuidesRepo.On("GetByID", mock.Anything, mock.Anything).
			Return(&models.Guide{ID: uuid.New(), CreatorID: new("test-user-123"), Title: "Test Guide", Status: models.StatusDraft}, nil).
			Once()
	}
	mockMediaAssetsRepo.On("Create", mock.Anything, mock.Anything).
		Return(&models.MediaAsset{ID: uuid.New(), StepID: stepIDs[0], StoragePath: "uploads/a.png"}, nil).
		Once()
	mockMediaAssetsRepo.On("Create", mock.Anything, mock.Anything).
		Return(&models.MediaAsset{ID: uuid.New(), StepID: stepIDs[1], StoragePath: "uploads/b.png"}, nil).
		Once()

	mockAuthz := new(tests.MockAuthorizationService)
	mockAuthz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)

	maSvc := media_assetsservice.NewMediaAssetsService(mockMediaAssetsRepo, mockStepsRepo, mockGuidesRepo, tests.NewTestRedisClient(t), nil, (*interfaces.MediaAssetHooks)(nil))
	stepsSvc := stepsservice.NewStepsService(nil, mockStepsRepo, mockGuidesRepo, new(tests.MockPresignService), new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", nil, (*interfaces.StepHooks)(nil))
	guidesSvc := guidesservice.NewGuidesService(mockGuidesRepo, nil, nil, nil, nil)
	uc := usecases.NewMediaAssetsUseCase(mockAuthz, maSvc, stepsSvc, guidesSvc)
	handler := handlersmediaassets.NewCreateMediaAssetsHandler(uc)

	req := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/media-assets/batch", types.CreateMediaAssetsRequest{
		MediaAssets: []types.CreateMediaAssetRequest{
			{StepID: stepIDs[0], StoragePath: "uploads/a.png"},
			{StepID: stepIDs[1], StoragePath: "uploads/b.png"},
		},
	})
	handler.Handle()(req.W, req.Req)

	tests.AssertResponseStatus(t, req.ReqCtx, http.StatusCreated)
	var resp types.CreateMediaAssetsResponse
	tests.DecodeResponsePayload(t, req.ReqCtx, &resp)
	assert.Len(t, resp.Results, 2)
	assert.NotNil(t, resp.Results[0].MediaAsset)
	assert.NotNil(t, resp.Results[1].MediaAsset)

	mockMediaAssetsRepo.AssertExpectations(t)
	mockStepsRepo.AssertExpectations(t)
	mockGuidesRepo.AssertExpectations(t)
}
