package media_assets_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	media_assetsservice "github.com/CliqRelay/cliqrelay/services/media_assets"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/usecases"
	"github.com/CliqRelay/cliqrelay/utils"
)

type mediaAssetHandlerMocks struct {
	mediaAssetsRepo *tests.MockMediaAssetsRepository
	stepsRepo       *tests.MockStepsRepository
	guidesRepo      *tests.MockGuidesRepository
	authz           *tests.MockAuthorizationService
}

func newMediaAssetHandlerMocks() *mediaAssetHandlerMocks {
	return &mediaAssetHandlerMocks{
		mediaAssetsRepo: new(tests.MockMediaAssetsRepository),
		stepsRepo:       new(tests.MockStepsRepository),
		guidesRepo:      new(tests.MockGuidesRepository),
		authz:           new(tests.MockAuthorizationService),
	}
}

func expectStepLookup(m *mediaAssetHandlerMocks, step *models.Step, err error, times int) {
	m.stepsRepo.On("GetByID", mock.Anything, mock.Anything).
		Return(step, err).
		Times(times)
}

func expectGuideLookup(m *mediaAssetHandlerMocks, guide *models.Guide, err error) {
	m.guidesRepo.On("GetByID", mock.Anything, mock.Anything).
		Return(guide, err).
		Once()
}

func TestCreateMediaAssetHandler(t *testing.T) {
	t.Parallel()

	stepID := uuid.New()
	guideID := uuid.New()
	step := &models.Step{ID: stepID, GuideID: guideID, SortOrder: "a0"}
	guide := &models.Guide{
		ID:        guideID,
		TeamID:    uuid.New(),
		CreatorID: new("test-user-123"),
		Title:     "Test Guide",
		Status:    models.StatusDraft,
	}
	asset := &models.MediaAsset{
		ID:          uuid.New(),
		StepID:      stepID,
		StoragePath: "uploads/test.png",
		MimeType:    new("image/png"),
		AltText:     new("Screenshot"),
		Thumbnail:   new("data:image/webp;base64,AAAA"),
		Width:       new(1280),
		Height:      new(720),
		ByteSize:    new(4096),
	}
	request := types.CreateMediaAssetRequest{
		StepID:      stepID,
		StoragePath: asset.StoragePath,
		MimeType:    asset.MimeType,
		AltText:     asset.AltText,
		Thumbnail:   asset.Thumbnail,
		Width:       asset.Width,
		Height:      asset.Height,
		ByteSize:    asset.ByteSize,
	}

	cases := []struct {
		name           string
		payload        any
		rawBody        []byte
		setup          func(*mediaAssetHandlerMocks)
		hooks          func() *interfaces.MediaAssetHooks
		expectedStatus int
		expectedBody   string
		expectedAsset  *models.MediaAsset
	}{
		{
			name:    "creates media asset and maps the request to the repository DTO",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, step, nil, 2)
				expectGuideLookup(m, guide, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.MatchedBy(func(dto *types.CreateMediaAssetDTO) bool {
					return dto.StepID == stepID &&
						dto.StoragePath == asset.StoragePath &&
						utils.SamePtr(dto.MimeType, asset.MimeType) &&
						utils.SamePtr(dto.AltText, asset.AltText) &&
						utils.SamePtr(dto.Thumbnail, asset.Thumbnail) &&
						utils.SamePtr(dto.Width, asset.Width) &&
						utils.SamePtr(dto.Height, asset.Height) &&
						utils.SamePtr(dto.ByteSize, asset.ByteSize)
				})).
					Return(asset, nil).
					Once()
			},
			expectedStatus: http.StatusCreated,
			expectedAsset:  asset,
		},
		{
			name:           "rejects malformed JSON",
			rawBody:        []byte("{invalid json}"),
			setup:          func(*mediaAssetHandlerMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "invalid character",
		},
		{
			name:           "rejects a missing step id",
			payload:        types.CreateMediaAssetRequest{StoragePath: "uploads/test.png"},
			setup:          func(*mediaAssetHandlerMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'required' tag",
		},
		{
			name:           "rejects a missing storage path",
			payload:        types.CreateMediaAssetRequest{StepID: stepID},
			setup:          func(*mediaAssetHandlerMocks) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'required' tag",
		},
		{
			name:    "returns not found when the step does not exist",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, nil, nil, 1)
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   constants.ErrStepNotFound.Error(),
		},
		{
			name:    "propagates a step lookup error",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, nil, assert.AnError, 1)
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "returns not found when the guide does not exist",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, step, nil, 1)
				expectGuideLookup(m, nil, nil)
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   constants.ErrGuideNotFound.Error(),
		},
		{
			name:    "propagates an authorization error",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, step, nil, 1)
				expectGuideLookup(m, guide, nil)
				m.authz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(assert.AnError).
					Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "propagates a second step lookup error from the media service",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				m.stepsRepo.On("GetByID", mock.Anything, mock.Anything).Return(step, nil).Once()
				m.stepsRepo.On("GetByID", mock.Anything, mock.Anything).Return(nil, assert.AnError).Once()
				expectGuideLookup(m, guide, nil)
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "propagates a media asset creation error",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, step, nil, 2)
				expectGuideLookup(m, guide, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "maps a storage path conflict to 409",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, step, nil, 2)
				expectGuideLookup(m, guide, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.Anything).
					Return(nil, constants.ErrStoragePathInUse).
					Once()
			},
			expectedStatus: http.StatusConflict,
			expectedBody:   constants.ErrStoragePathInUse.Error(),
		},
		{
			name:    "stops before creating when a before-create hook fails",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, step, nil, 2)
				expectGuideLookup(m, guide, nil)
			},
			hooks: func() *interfaces.MediaAssetHooks {
				hooks := &interfaces.MediaAssetHooks{}
				hooks.RegisterBeforeCreate(func(context.Context, *types.CreateMediaAssetRequest) error {
					return assert.AnError
				})
				return hooks
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
		{
			name:    "an after-create hook error does not fail the request",
			payload: request,
			setup: func(m *mediaAssetHandlerMocks) {
				expectStepLookup(m, step, nil, 2)
				expectGuideLookup(m, guide, nil)
				expectGuideLookup(m, guide, nil)
				m.mediaAssetsRepo.On("Create", mock.Anything, mock.Anything).
					Return(asset, nil).
					Once()
			},
			hooks: func() *interfaces.MediaAssetHooks {
				hooks := &interfaces.MediaAssetHooks{}
				hooks.RegisterAfterCreate(func(context.Context, types.ChangeContext, types.MediaAssetEvent) error {
					return assert.AnError
				})
				return hooks
			},
			expectedStatus: http.StatusCreated,
			expectedAsset:  asset,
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

			var hooks *interfaces.MediaAssetHooks
			if tt.hooks != nil {
				hooks = tt.hooks()
			}

			maSvc := media_assetsservice.NewMediaAssetsService(mocks.mediaAssetsRepo, mocks.stepsRepo, mocks.guidesRepo, tests.NewTestRedisClient(t), nil, hooks)
			stepsSvc := stepsservice.NewStepsService(nil, mocks.stepsRepo, mocks.guidesRepo, new(tests.MockPresignService), new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", nil, (*interfaces.StepHooks)(nil), nil)
			guidesSvc := guidesservice.NewGuidesService(mocks.guidesRepo, nil, nil, nil, nil, nil)
			uc := usecases.NewMediaAssetsUseCase(mocks.authz, maSvc, stepsSvc, guidesSvc)
			handler := handlersmediaassets.NewCreateMediaAssetHandler(uc)

			var req tests.HandlerTestRequest
			if tt.rawBody != nil {
				req = tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/media-assets", tt.rawBody)
			} else {
				req = tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/media-assets", tt.payload)
			}

			handler.Handle()(req.W, req.Req)

			tests.AssertResponseStatus(t, req.ReqCtx, tt.expectedStatus)

			if tt.expectedAsset != nil {
				var response types.CreateMediaAssetResponse
				tests.DecodeResponsePayload(t, req.ReqCtx, &response)
				require.NotNil(t, response.MediaAsset)
				assert.Equal(t, tt.expectedAsset.ID, response.MediaAsset.ID)
				assert.Equal(t, tt.expectedAsset.StepID, response.MediaAsset.StepID)
				assert.Equal(t, tt.expectedAsset.StoragePath, response.MediaAsset.StoragePath)
				assert.Equal(t, tt.expectedAsset.Thumbnail, response.MediaAsset.Thumbnail)
			} else if tt.expectedBody != "" {
				tests.AssertResponseMessage(t, req.ReqCtx, tt.expectedBody)
			}

			mocks.mediaAssetsRepo.AssertExpectations(t)
			mocks.stepsRepo.AssertExpectations(t)
			mocks.guidesRepo.AssertExpectations(t)
		})
	}
}
