package media_assets_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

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

type expectedMediaAssetResult struct {
	mediaAsset    *models.MediaAsset
	errorContains string
}

func TestCreateMediaAssetsHandler(t *testing.T) {
	t.Parallel()

	stepA := &models.Step{ID: uuid.New(), GuideID: uuid.New(), SortOrder: "a0"}
	stepB := &models.Step{ID: uuid.New(), GuideID: uuid.New(), SortOrder: "a1"}
	guideA := &models.Guide{ID: stepA.GuideID, TeamID: uuid.New(), CreatorID: new("test-user-123"), Title: "Guide A", Status: models.StatusDraft}
	guideB := &models.Guide{ID: stepB.GuideID, TeamID: uuid.New(), CreatorID: new("test-user-123"), Title: "Guide B", Status: models.StatusDraft}
	assetA := &models.MediaAsset{ID: uuid.New(), StepID: stepA.ID, StoragePath: "uploads/a.png"}
	assetB := &models.MediaAsset{ID: uuid.New(), StepID: stepB.ID, StoragePath: "uploads/b.png"}

	request := types.CreateMediaAssetsRequest{
		MediaAssets: []types.CreateMediaAssetRequest{
			{StepID: stepA.ID, StoragePath: assetA.StoragePath},
			{StepID: stepB.ID, StoragePath: assetB.StoragePath},
		},
	}

	cases := []struct {
		name            string
		payload         any
		rawBody         []byte
		setup           func(*mediaAssetHandlerMocks)
		expectedStatus  int
		expectedBody    string
		expectedResults []expectedMediaAssetResult
	}{
		{
			name:    "creates every media asset and preserves item order",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, stepA, nil, 2)
				expectGuideLookup(m, guideA, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.MatchedBy(func(dto *types.CreateMediaAssetDTO) bool {
					return dto.StepID == stepA.ID && dto.StoragePath == assetA.StoragePath
				})).
					Return(assetA, nil).
					Once()

				expectStepLookup(m, stepB, nil, 2)
				expectGuideLookup(m, guideB, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.MatchedBy(func(dto *types.CreateMediaAssetDTO) bool {
					return dto.StepID == stepB.ID && dto.StoragePath == assetB.StoragePath
				})).
					Return(assetB, nil).
					Once()
			},
			expectedStatus: http.StatusCreated,
			expectedResults: []expectedMediaAssetResult{
				{mediaAsset: assetA},
				{mediaAsset: assetB},
			},
		},
		{
			name:    "returns a per-item error without failing the whole request",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, stepA, nil, 2)
				expectGuideLookup(m, guideA, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.Anything).
					Return(assetA, nil).
					Once()
				expectStepLookup(m, nil, nil, 1)
			},
			expectedStatus: http.StatusCreated,
			expectedResults: []expectedMediaAssetResult{
				{mediaAsset: assetA},
				{errorContains: "step not found"},
			},
		},
		{
			name:    "returns an error for every item when every item fails",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, nil, nil, 2)
			},
			expectedStatus: http.StatusCreated,
			expectedResults: []expectedMediaAssetResult{
				{errorContains: "step not found"},
				{errorContains: "step not found"},
			},
		},
		{
			name:    "reports an authorization error per item",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, stepA, nil, 1)
				expectGuideLookup(m, guideA, nil)
				m.authz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(assert.AnError).
					Twice()
				expectStepLookup(m, stepB, nil, 1)
				expectGuideLookup(m, guideB, nil)
			},
			expectedStatus: http.StatusCreated,
			expectedResults: []expectedMediaAssetResult{
				{errorContains: assert.AnError.Error()},
				{errorContains: assert.AnError.Error()},
			},
		},
		{
			name:    "reports a media repository error per item",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, stepA, nil, 2)
				expectGuideLookup(m, guideA, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
				expectStepLookup(m, stepB, nil, 2)
				expectGuideLookup(m, guideB, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
			},
			expectedStatus: http.StatusCreated,
			expectedResults: []expectedMediaAssetResult{
				{errorContains: assert.AnError.Error()},
				{errorContains: assert.AnError.Error()},
			},
		},
		{
			name:           "rejects malformed JSON",
			rawBody:        []byte("{invalid json}"),
			setup:          func(*mediaAssetHandlerMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "invalid character",
		},
		{
			name:           "rejects an empty batch",
			payload:        types.CreateMediaAssetsRequest{MediaAssets: []types.CreateMediaAssetRequest{}},
			setup:          func(*mediaAssetHandlerMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'min' tag",
		},
		{
			name: "rejects an item without a step id",
			payload: types.CreateMediaAssetsRequest{
				MediaAssets: []types.CreateMediaAssetRequest{{StoragePath: "uploads/a.png"}},
			},
			setup:          func(*mediaAssetHandlerMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'required' tag",
		},
		{
			name: "rejects an item without a storage path",
			payload: types.CreateMediaAssetsRequest{
				MediaAssets: []types.CreateMediaAssetRequest{{StepID: stepA.ID}},
			},
			setup:          func(*mediaAssetHandlerMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'required' tag",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mocks := newMediaAssetHandlerMocks()
			tt.setup(mocks)
			mocks.authz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Return(nil).
				Maybe()

			maSvc := media_assetsservice.NewMediaAssetsService(mocks.mediaAssetsRepo, mocks.stepsRepo, mocks.guidesRepo, tests.NewTestRedisClient(t), nil, (*interfaces.MediaAssetHooks)(nil))
			stepsSvc := stepsservice.NewStepsService(nil, mocks.stepsRepo, mocks.guidesRepo, new(tests.MockPresignService), new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", nil, (*interfaces.StepHooks)(nil), nil)
			guidesSvc := guidesservice.NewGuidesService(mocks.guidesRepo, nil, nil, nil, nil, nil)
			uc := usecases.NewMediaAssetsUseCase(mocks.authz, maSvc, stepsSvc, guidesSvc)
			handler := handlersmediaassets.NewCreateMediaAssetsHandler(uc)

			var req tests.HandlerTestRequest
			if tt.rawBody != nil {
				req = tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/media-assets/batch", tt.rawBody)
			} else {
				req = tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/media-assets/batch", tt.payload)
			}

			handler.Handle()(req.W, req.Req)

			tests.AssertResponseStatus(t, req.ReqCtx, tt.expectedStatus)

			if tt.expectedStatus == http.StatusCreated {
				var response types.CreateMediaAssetsResponse
				tests.DecodeResponsePayload(t, req.ReqCtx, &response)
				require.Len(t, response.Results, len(tt.expectedResults))
				for index, expected := range tt.expectedResults {
					result := response.Results[index]
					require.NotNil(t, result)
					if expected.mediaAsset != nil {
						require.NotNil(t, result.MediaAsset)
						assert.Equal(t, expected.mediaAsset.ID, result.MediaAsset.ID)
						assert.Equal(t, expected.mediaAsset.StepID, result.MediaAsset.StepID)
						assert.Equal(t, expected.mediaAsset.StoragePath, result.MediaAsset.StoragePath)
						assert.Nil(t, result.Error)
					} else {
						require.NotNil(t, result.Error)
						assert.Contains(t, *result.Error, expected.errorContains)
						assert.Nil(t, result.MediaAsset)
					}
				}
			} else if tt.expectedBody != "" {
				tests.AssertResponseMessage(t, req.ReqCtx, tt.expectedBody)
			}

			mocks.mediaAssetsRepo.AssertExpectations(t)
			mocks.stepsRepo.AssertExpectations(t)
			mocks.guidesRepo.AssertExpectations(t)
		})
	}
}
