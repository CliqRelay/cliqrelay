package steps_test

import (
	"log/slog"
	"net/http"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	handlerssteps "github.com/CliqRelay/cliqrelay/handlers/steps"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/usecases"
)

func TestCreateStepsHandler(t *testing.T) {
	t.Parallel()

	guideID := uuid.New()

	cases := []struct {
		name           string
		payload        any
		setup          func(*tests.MockStepsRepository, *tests.MockGuidesRepository)
		expectedStatus int
	}{
		{
			name: "success",
			payload: types.CreateStepsRequest{
				GuideID: guideID,
				Steps: []types.CreateStepRequest{
					{GuideID: guideID, Type: models.StepTypeInteraction, Action: new(models.StepActionClick), ClientStepID: new(uuid.New().String())},
					{GuideID: guideID, Type: models.StepTypeInteraction, Action: new(models.StepActionInput), ClientStepID: new(uuid.New().String())},
				},
			},
			setup: func(mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				mockGuidesRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(&models.Guide{ID: guideID, CreatorID: new("test-user-123"), Title: "Test Guide", Status: models.StatusDraft}, nil).
					Twice()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).
					Return(nil, nil).
					Twice()
				mockStepsRepo.On("CreateBatch", mock.Anything, mock.Anything).
					Return([]*models.Step{
						{ID: uuid.New(), GuideID: guideID, SortOrder: "a0"},
						{ID: uuid.New(), GuideID: guideID, SortOrder: "a1"},
					}, nil).
					Once()
			},
			expectedStatus: http.StatusCreated,
		},
		{
			name: "steps belong to another guide",
			payload: types.CreateStepsRequest{
				GuideID: guideID,
				Steps: []types.CreateStepRequest{
					{GuideID: uuid.New(), Type: models.StepTypeInteraction},
				},
			},
			setup:          func(mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {},
			expectedStatus: http.StatusUnprocessableEntity,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			tt.setup(mockStepsRepo, mockGuidesRepo)
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)

			mockAuthz := new(tests.MockAuthorizationService)
			mockAuthz.On("CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)

			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, new(tests.MockPresignService), new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", slog.New(slog.NewTextHandler(os.Stdout, nil)), (*interfaces.StepHooks)(nil), nil)
			guidesSvc := guidesservice.NewGuidesService(mockGuidesRepo, nil, nil, nil, nil, nil)
			uc := usecases.NewStepsUseCase(mockAuthz, svc, guidesSvc)
			handler := handlerssteps.NewCreateStepsHandler(uc)

			req := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/steps/batch", tt.payload)
			handler.Handle()(req.W, req.Req)

			tests.AssertResponseStatus(t, req.ReqCtx, tt.expectedStatus)
			assert.NotNil(t, req.ReqCtx)

			mockStepsRepo.AssertExpectations(t)
			mockGuidesRepo.AssertExpectations(t)
		})
	}
}
