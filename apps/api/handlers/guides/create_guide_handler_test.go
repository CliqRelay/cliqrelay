package guides_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	handlersguides "github.com/CliqRelay/cliqrelay/handlers/guides"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/usecases"
)

func TestCreateGuideHandler(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		payload        any
		rawBody        []byte
		setup          func(*tests.MockGuidesRepository)
		expectedStatus int
		expectedBody   string
	}{
		{
			name: "success",
			payload: types.CreateGuideRequest{
				TeamID:      uuid.New(),
				Title:       "Test Guide",
				Description: new("A description"),
				Metadata:    map[string]any{"source": "extension"},
			},
			setup: func(mockRepo *tests.MockGuidesRepository) {
				mockRepo.On("LockOrganizationForUpdate", mock.Anything, mock.Anything).
					Return(nil).
					Once()
				mockRepo.On("Create", mock.Anything, mock.MatchedBy(func(dto *types.CreateGuideDTO) bool {
					return assert.ObjectsAreEqual(map[string]any{"source": "extension"}, dto.Metadata)
				})).
					Return(&models.Guide{
						ID:        uuid.New(),
						CreatorID: new("test-user-123"),
						Title:     "Test Guide",
						Status:    models.StatusDraft,
					}, nil).
					Once()
			},
			expectedStatus: http.StatusCreated,
			expectedBody:   "Test Guide",
		},
		{
			name:           "invalid JSON body",
			rawBody:        []byte("{invalid json}"),
			setup:          func(mockRepo *tests.MockGuidesRepository) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "invalid character",
		},
		{
			name: "validation error",
			payload: types.CreateGuideRequest{
				TeamID: uuid.New(),
				Title:  "",
			},
			setup:          func(mockRepo *tests.MockGuidesRepository) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'required' tag",
		},
		{
			name: "invalid client_guide_id",
			payload: types.CreateGuideRequest{
				TeamID:        uuid.New(),
				Title:         "Test Guide",
				ClientGuideID: new("not-a-uuid"),
			},
			setup:          func(mockRepo *tests.MockGuidesRepository) {},
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody:   "failed on the 'uuid' tag",
		},
		{
			name: "conflicts with another user's client guide id",
			payload: types.CreateGuideRequest{
				TeamID:        uuid.New(),
				Title:         "Test Guide",
				ClientGuideID: new(uuid.New().String()),
			},
			setup: func(mockRepo *tests.MockGuidesRepository) {
				mockRepo.On("GetByClientID", mock.Anything, mock.Anything).
					Return(&models.Guide{
						ID:        uuid.New(),
						CreatorID: new("another-user"),
						Title:     "Test Guide",
						Status:    models.StatusDraft,
					}, nil).
					Once()
			},
			expectedStatus: http.StatusConflict,
			expectedBody:   "client guide id belongs to another user",
		},
		{
			name: "service error",
			payload: types.CreateGuideRequest{
				TeamID: uuid.New(),
				Title:  "Test",
			},
			setup: func(mockRepo *tests.MockGuidesRepository) {
				mockRepo.On("LockOrganizationForUpdate", mock.Anything, mock.Anything).
					Return(nil).
					Once()
				mockRepo.On("Create", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   assert.AnError.Error(),
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockRepo := new(tests.MockGuidesRepository)
			tt.setup(mockRepo)
			mockAuthz := new(tests.MockAuthorizationService)
			mockAuthz.On("CanCreateGuide", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			svc := guidesservice.NewGuidesService(mockRepo, nil, nil, nil, (*interfaces.GuideHooks)(nil), nil)
			uc := usecases.NewGuidesUseCase(mockAuthz, svc, nil, nil)
			handler := handlersguides.NewCreateGuideHandler(uc)

			var req tests.HandlerTestRequest
			if tt.rawBody != nil {
				req = tests.NewRawHandlerRequest(t, http.MethodPost, "/api/v1/guides", tt.rawBody)
			} else {
				req = tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/guides", tt.payload)
			}

			handler.Handle()(req.W, req.Req)

			tests.AssertResponseStatus(t, req.ReqCtx, tt.expectedStatus)

			if tt.expectedBody != "" {
				if tt.expectedStatus < http.StatusBadRequest {
					tests.AssertResponseContains(t, req.ReqCtx, "guide.title", tt.expectedBody)
				} else {
					tests.AssertResponseMessage(t, req.ReqCtx, tt.expectedBody)
				}
			}

			mockRepo.AssertExpectations(t)
		})
	}
}
