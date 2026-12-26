package steps_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func testRedisClient() *redis.Client {
	return redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
}

func queuedCopyDiscards(t *testing.T, redisClient *redis.Client) []string {
	t.Helper()

	entries, err := redisClient.XRange(context.Background(), events.TopicMediaAssets, "-", "+").Result()
	require.NoError(t, err)

	var storagePaths []string
	for _, entry := range entries {
		raw, ok := entry.Values["payload"].(string)
		require.True(t, ok)
		event, err := events.ReadEvent([]byte(raw))
		require.NoError(t, err)
		require.Equal(t, events.EventTypeMediaAssetDeleted, event.Type)
		var payload events.MediaAssetDeletePayload
		require.NoError(t, event.UnmarshalPayload(&payload))
		storagePaths = append(storagePaths, payload.StoragePath)
	}

	return storagePaths
}

func TestStepsService_Create(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		req     *types.CreateStepRequest
		setup   func(*tests.MockStepsRepository, *tests.MockGuidesRepository, *tests.MockPresignService)
		check   func(*testing.T, *models.Step)
		wantErr bool
	}{
		{
			name: "creates step successfully",
			req: &types.CreateStepRequest{
				GuideID: uuid.New(),
				Action:  new(models.StepActionClick),
			},
			setup: func(mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockGuidesRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(&models.Guide{
						ID:        uuid.New(),
						CreatorID: new("test-user"),
						Title:     "Test Guide",
						Status:    models.StatusDraft,
					}, nil).
					Once()
				mockStepsRepo.On("Create", mock.Anything, mock.Anything).
					Return(&models.Step{
						ID:        uuid.New(),
						GuideID:   uuid.New(),
						SortOrder: "a0",
						Action:    new(models.StepActionClick),
					}, nil).
					Once()
			},
		},
		{
			name: "creates canvas step",
			req: &types.CreateStepRequest{
				GuideID: uuid.New(),
				Type:    models.StepTypeCanvas,
				CanvasContent: &models.StepCanvasContent{
					Type: models.StepCanvasTypeCallout,
				},
			},
			setup: func(mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockGuidesRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(&models.Guide{
						ID:        uuid.New(),
						CreatorID: new("test-user"),
						Title:     "Test Guide",
						Status:    models.StatusDraft,
					}, nil).
					Once()
				mockStepsRepo.On("Create", mock.Anything, mock.Anything).
					Return(&models.Step{
						ID:        uuid.New(),
						GuideID:   uuid.New(),
						SortOrder: "a0",
						Type:      models.StepTypeCanvas,
						CanvasContent: &models.StepCanvasContent{
							Type: models.StepCanvasTypeCallout,
						},
					}, nil).
					Once()
			},
			check: func(t *testing.T, step *models.Step) {
				assert.Equal(t, models.StepTypeCanvas, step.Type)
				require.NotNil(t, step.CanvasContent)
				assert.Equal(t, models.StepCanvasTypeCallout, step.CanvasContent.Type)
			},
		},
		{
			name: "returns error when guide not found",
			req: &types.CreateStepRequest{
				GuideID: uuid.New(),
			},
			setup: func(mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockGuidesRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(nil, nil).
					Once()
			},
			wantErr: true,
		},
		{
			name: "propagates repository error",
			req: &types.CreateStepRequest{
				GuideID: uuid.New(),
			},
			setup: func(mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockGuidesRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(&models.Guide{
						ID:        uuid.New(),
						CreatorID: new("test-user"),
						Title:     "Test Guide",
						Status:    models.StatusDraft,
					}, nil).
					Once()
				mockStepsRepo.On("Create", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockPresignClient := new(tests.MockPresignService)
			tt.setup(mockStepsRepo, mockGuidesRepo, mockPresignClient)
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)
			mockStorageService := new(tests.MockStorageService)
			mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, mockStorageService, mockMediaAssetsRepo, "test-bucket", logger, (*interfaces.StepHooks)(nil), nil)

			step, err := svc.Create(context.Background(), nil, tt.req)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, step)
			} else {
				require.NoError(t, err)
				require.NotNil(t, step)
				if tt.check != nil {
					tt.check(t, step)
				} else {
					assert.Equal(t, models.StepActionClick, *step.Action)
				}
			}

			mockStepsRepo.AssertExpectations(t)
			mockGuidesRepo.AssertExpectations(t)
		})
	}
}

func TestStepsService_GetByID(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name    string
		stepID  string
		setup   func(*testing.T, *tests.MockStepsRepository, *tests.MockGuidesRepository, *tests.MockPresignService)
		wantErr bool
	}

	// Helper to create a success case setup with a fixed userID
	successCase := func(name string, withAssets bool) testCase {
		stepID := uuid.New().String()
		guideID := uuid.New()
		return testCase{
			name:   name,
			stepID: stepID,
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, mockPresignClient *tests.MockPresignService) {
				storagePath := "uploads/guides/abc/steps/def/123"
				step := &models.Step{
					ID:        uuid.New(),
					GuideID:   guideID,
					SortOrder: "a0",
					Action:    new(models.StepActionClick),
				}
				if withAssets {
					step.MediaAssets = []*models.MediaAsset{
						{ID: uuid.New(), StepID: uuid.New(), StoragePath: storagePath, MimeType: new("image/png")},
					}
				}
				mockStepsRepo.On("GetByID", mock.Anything, stepID).
					Return(step, nil).
					Once()
				if withAssets {
					mockPresignClient.On("GetURL", mock.Anything, "test-bucket", storagePath).
						Return("https://presigned.test/asset", nil).
						Once()
				}
			},
		}
	}

	cases := []testCase{
		successCase("returns step successfully", false),
		successCase("enriches media assets with presigned URLs", true),
		{
			name:   "returns error for empty stepID",
			stepID: "",
			setup: func(_ *testing.T, _ *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
			},
			wantErr: true,
		},
		{
			name:   "returns error when step not found",
			stepID: uuid.New().String(),
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(nil, nil).
					Once()
			},
			wantErr: true,
		},
		{
			name:   "propagates repository error",
			stepID: uuid.New().String(),
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockPresignClient := new(tests.MockPresignService)
			tt.setup(t, mockStepsRepo, mockGuidesRepo, mockPresignClient)
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)
			mockStorageService := new(tests.MockStorageService)
			mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, mockStorageService, mockMediaAssetsRepo, "test-bucket", logger, (*interfaces.StepHooks)(nil), nil)

			step, err := svc.GetByID(context.Background(), tt.stepID)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, step)
				if tt.stepID == "" {
					assert.ErrorIs(t, err, constants.ErrInvalidStepID)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, step)
				assert.Equal(t, models.StepActionClick, *step.Action)
				for _, asset := range step.MediaAssets {
					if asset.StoragePath != "" {
						require.NotNil(t, asset.URL)
						assert.Equal(t, "https://presigned.test/asset", *asset.URL)
					}
				}
			}

			mockStepsRepo.AssertExpectations(t)
			mockGuidesRepo.AssertExpectations(t)
			mockPresignClient.AssertExpectations(t)
		})
	}
}

func TestStepsService_ListByGuideID(t *testing.T) {
	t.Parallel()

	guideID := uuid.New()
	guideIDStr := guideID.String()
	storagePath := "uploads/guides/abc/steps/def/123"

	cases := []struct {
		name           string
		params         *types.ListStepsParams
		setup          func(*tests.MockStepsRepository, *tests.MockPresignService)
		wantErr        error
		wantLen        int
		wantTotal      int
		wantNextCursor *string
	}{
		{
			name:   "returns a page and passes cursor metadata through",
			params: &types.ListStepsParams{GuideID: guideIDStr, Cursor: new("a0"), Limit: 2},
			setup: func(mockStepsRepo *tests.MockStepsRepository, _ *tests.MockPresignService) {
				mockStepsRepo.On("ListByGuideID", mock.Anything, mock.MatchedBy(func(p *types.ListStepsParams) bool {
					return p.GuideID == guideIDStr && p.Cursor != nil && *p.Cursor == "a0" && p.Limit == 2
				})).
					Return(&types.StepsPage{
						Steps: []*models.Step{
							{ID: uuid.New(), GuideID: guideID, SortOrder: "a1"},
							{ID: uuid.New(), GuideID: guideID, SortOrder: "a2"},
						},
						NextCursor: new("a2"),
						Total:      7,
					}, nil).
					Once()
			},
			wantLen:        2,
			wantTotal:      7,
			wantNextCursor: new("a2"),
		},
		{
			name:   "enriches media assets with presigned URLs",
			params: &types.ListStepsParams{GuideID: guideIDStr, Limit: 20},
			setup: func(mockStepsRepo *tests.MockStepsRepository, mockPresignClient *tests.MockPresignService) {
				mockStepsRepo.On("ListByGuideID", mock.Anything, mock.Anything).
					Return(&types.StepsPage{
						Steps: []*models.Step{{
							ID:      uuid.New(),
							GuideID: guideID,
							MediaAssets: []*models.MediaAsset{
								{ID: uuid.New(), StepID: uuid.New(), StoragePath: storagePath, MimeType: new("image/png")},
							},
						}},
						Total: 1,
					}, nil).
					Once()
				mockPresignClient.On("GetURL", mock.Anything, "test-bucket", storagePath).
					Return("https://presigned.test/asset", nil).
					Once()
			},
			wantLen:   1,
			wantTotal: 1,
		},
		{
			name:    "returns error for empty guide ID",
			params:  &types.ListStepsParams{GuideID: "  ", Limit: 20},
			setup:   func(*tests.MockStepsRepository, *tests.MockPresignService) {},
			wantErr: constants.ErrInvalidGuideID,
		},
		{
			name:    "returns error for nil params",
			params:  nil,
			setup:   func(*tests.MockStepsRepository, *tests.MockPresignService) {},
			wantErr: constants.ErrInvalidGuideID,
		},
		{
			name:   "propagates repository error",
			params: &types.ListStepsParams{GuideID: guideIDStr, Limit: 20},
			setup: func(mockStepsRepo *tests.MockStepsRepository, _ *tests.MockPresignService) {
				mockStepsRepo.On("ListByGuideID", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
			},
			wantErr: assert.AnError,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockPresignClient := new(tests.MockPresignService)
			tt.setup(mockStepsRepo, mockPresignClient)
			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", logger, (*interfaces.StepHooks)(nil), nil)

			page, err := svc.ListByGuideID(context.Background(), tt.params)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, page)
			} else {
				require.NoError(t, err)
				assert.Len(t, page.Steps, tt.wantLen)
				assert.Equal(t, tt.wantTotal, page.Total)
				assert.Equal(t, tt.wantNextCursor, page.NextCursor)
				for _, step := range page.Steps {
					for _, asset := range step.MediaAssets {
						require.NotNil(t, asset.URL)
						assert.Equal(t, "https://presigned.test/asset", *asset.URL)
					}
				}
			}

			mockStepsRepo.AssertExpectations(t)
			mockPresignClient.AssertExpectations(t)
		})
	}
}

func TestStepsService_GetByGuideID(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name    string
		guideID string
		setup   func(*testing.T, *tests.MockStepsRepository, *tests.MockGuidesRepository, *tests.MockPresignService)
		wantErr bool
		wantLen int
	}

	guideID := uuid.New()
	guideIDStr := guideID.String()

	successCase := func(name string, withAssets bool, wantLen int) testCase {
		return testCase{
			name:    name,
			guideID: guideIDStr,
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, mockPresignClient *tests.MockPresignService) {
				storagePath := "uploads/guides/abc/steps/def/123"
				steps := make([]*models.Step, wantLen)
				for i := range steps {
					steps[i] = &models.Step{ID: uuid.New(), GuideID: guideID, SortOrder: string(rune('a'+i)) + "0", Action: new(models.StepActionClick)}
				}
				if withAssets && len(steps) > 0 {
					steps[0].MediaAssets = []*models.MediaAsset{
						{ID: uuid.New(), StepID: uuid.New(), StoragePath: storagePath, MimeType: new("image/png")},
					}
					mockPresignClient.On("GetURL", mock.Anything, "test-bucket", storagePath).
						Return("https://presigned.test/asset", nil).
						Once()
				}
				mockStepsRepo.On("GetByGuideID", mock.Anything, guideIDStr).
					Return(steps, nil).
					Once()
			},
			wantLen: wantLen,
		}
	}

	cases := []testCase{
		successCase("returns steps successfully", false, 2),
		successCase("enriches media assets with presigned URLs", true, 1),
		{
			name:    "returns error for empty guide ID",
			guideID: "",
			setup: func(_ *testing.T, _ *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
			},
			wantErr: true,
		},
		{
			name:    "propagates repository error",
			guideID: guideIDStr,
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockStepsRepo.On("GetByGuideID", mock.Anything, guideIDStr).
					Return([]*models.Step{}, assert.AnError).
					Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockPresignClient := new(tests.MockPresignService)
			tt.setup(t, mockStepsRepo, mockGuidesRepo, mockPresignClient)
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)
			mockStorageService := new(tests.MockStorageService)
			mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, mockStorageService, mockMediaAssetsRepo, "test-bucket", logger, (*interfaces.StepHooks)(nil), nil)

			steps, err := svc.GetByGuideID(context.Background(), tt.guideID)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, steps)
				if tt.guideID == "" {
					assert.ErrorIs(t, err, constants.ErrInvalidGuideID)
				}
			} else {
				require.NoError(t, err)
				assert.Len(t, steps, tt.wantLen)
				for _, step := range steps {
					for _, asset := range step.MediaAssets {
						if asset.StoragePath != "" {
							require.NotNil(t, asset.URL)
							assert.Equal(t, "https://presigned.test/asset", *asset.URL)
						}
					}
				}
			}

			mockStepsRepo.AssertExpectations(t)
			mockGuidesRepo.AssertExpectations(t)
			mockPresignClient.AssertExpectations(t)
		})
	}
}

func TestStepsService_Update(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name    string
		stepID  string
		req     *types.UpdateStepRequest
		setup   func(*testing.T, *tests.MockStepsRepository, *tests.MockGuidesRepository, *tests.MockPresignService)
		check   func(*testing.T, *models.Step)
		wantErr bool
	}

	updateSuccessCase := func(name string, req *types.UpdateStepRequest, check func(*testing.T, *models.Step)) testCase {
		stepID := uuid.New().String()
		guideID := uuid.New()
		return testCase{
			name:   name,
			stepID: stepID,
			req:    req,
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, stepID).
					Return(&models.Step{
						ID:        uuid.New(),
						GuideID:   guideID,
						SortOrder: "a0",
						Action:    new(models.StepActionClick),
					}, nil).
					Once()
				mockStepsRepo.On("Update", mock.Anything, mock.Anything).
					Return(&models.Step{
						ID:        uuid.New(),
						GuideID:   guideID,
						SortOrder: "a0",
						Action:    req.Action,
						Type: func() models.StepType {
							if req.Type != nil {
								return *req.Type
							}
							return ""
						}(),
						CanvasContent: req.CanvasContent,
					}, nil).
					Once()
			},
			check: check,
		}
	}

	cases := []testCase{
		updateSuccessCase("updates step successfully", &types.UpdateStepRequest{
			Action: new(models.StepActionNavigation),
		}, nil),
		updateSuccessCase("updates canvas content", &types.UpdateStepRequest{
			Type: new(models.StepType(models.StepTypeCanvas)),
			CanvasContent: &models.StepCanvasContent{
				Type: models.StepCanvasTypeCallout,
			},
		}, func(t *testing.T, step *models.Step) {
			assert.Equal(t, models.StepTypeCanvas, step.Type)
			require.NotNil(t, step.CanvasContent)
			assert.Equal(t, models.StepCanvasTypeCallout, step.CanvasContent.Type)
		}),
		{
			name:   "returns error for empty stepID",
			stepID: "",
			req:    &types.UpdateStepRequest{},
			setup: func(_ *testing.T, _ *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
			},
			wantErr: true,
		},
		{
			name:   "returns error for invalid UUID",
			stepID: "not-a-uuid",
			req:    &types.UpdateStepRequest{},
			setup: func(_ *testing.T, _ *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
			},
			wantErr: true,
		},
		{
			name:   "returns error when step not found",
			stepID: uuid.New().String(),
			req: &types.UpdateStepRequest{
				Action: new(models.StepActionClick),
			},
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockStepsRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(nil, nil).
					Once()
			},
			wantErr: true,
		},
		{
			name:   "propagates repository error",
			stepID: uuid.New().String(),
			req: &types.UpdateStepRequest{
				Action: new(models.StepActionClick),
			},
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				guideID := uuid.New()
				mockStepsRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(&models.Step{
						ID:        uuid.New(),
						GuideID:   guideID,
						SortOrder: "a0",
						Action:    new(models.StepActionClick),
					}, nil).
					Once()
				mockStepsRepo.On("Update", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockPresignClient := new(tests.MockPresignService)
			logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
			tt.setup(t, mockStepsRepo, mockGuidesRepo, mockPresignClient)
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)
			mockStorageService := new(tests.MockStorageService)
			mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, mockStorageService, mockMediaAssetsRepo, "test-bucket", logger, (*interfaces.StepHooks)(nil), nil)

			step, err := svc.Update(context.Background(), nil, tt.stepID, tt.req)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, step)
				if tt.stepID == "" || tt.stepID == "not-a-uuid" {
					assert.ErrorIs(t, err, constants.ErrInvalidStepID)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, step)
				if tt.check != nil {
					tt.check(t, step)
				} else {
					assert.Equal(t, models.StepActionNavigation, *step.Action)
				}
			}

			mockStepsRepo.AssertExpectations(t)
			mockGuidesRepo.AssertExpectations(t)
			mockPresignClient.AssertExpectations(t)
		})
	}
}

func TestStepsService_Delete(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name    string
		stepID  string
		setup   func(*testing.T, *tests.MockStepsRepository, *tests.MockGuidesRepository, *tests.MockMediaAssetsRepository)
		wantErr bool
	}

	deleteSuccessCase := func(name string, withAssets bool) testCase {
		stepID := uuid.New().String()
		guideID := uuid.New()
		storagePath := "uploads/test/asset.png"
		return testCase{
			name:   name,
			stepID: stepID,
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository) {
				mockStepsRepo.On("GetByID", mock.Anything, stepID).
					Return(&models.Step{
						ID:        uuid.New(),
						GuideID:   guideID,
						SortOrder: "a0",
						Action:    new(models.StepActionClick),
					}, nil).
					Once()
				if withAssets {
					mockMediaAssetsRepo.On("GetByStepID", mock.Anything, stepID).
						Return([]*models.MediaAsset{
							{ID: uuid.New(), StepID: uuid.New(), StoragePath: storagePath},
						}, nil).
						Once()
				} else {
					mockMediaAssetsRepo.On("GetByStepID", mock.Anything, stepID).
						Return([]*models.MediaAsset{}, nil).
						Once()
				}
				mockStepsRepo.On("Delete", mock.Anything, stepID).
					Return(nil).
					Once()
			},
		}
	}

	cases := []testCase{
		deleteSuccessCase("deletes step with assets", true),
		deleteSuccessCase("deletes step without assets", false),
		{
			name:   "returns error for empty stepID",
			stepID: "",
			setup: func(_ *testing.T, _ *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockMediaAssetsRepository) {
			},
			wantErr: true,
		},
		{
			name:   "returns error when GetByStepID fails",
			stepID: uuid.New().String(),
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository) {
				guideID := uuid.New()
				mockStepsRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(&models.Step{
						ID:        uuid.New(),
						GuideID:   guideID,
						SortOrder: "a0",
						Action:    new(models.StepActionClick),
					}, nil).
					Once()
				mockMediaAssetsRepo.On("GetByStepID", mock.Anything, mock.Anything).
					Return(nil, assert.AnError).
					Once()
			},
			wantErr: true,
		},
		{
			name:   "returns error when repo delete fails",
			stepID: uuid.New().String(),
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository, mockMediaAssetsRepo *tests.MockMediaAssetsRepository) {
				guideID := uuid.New()
				mockStepsRepo.On("GetByID", mock.Anything, mock.Anything).
					Return(&models.Step{
						ID:        uuid.New(),
						GuideID:   guideID,
						SortOrder: "a0",
						Action:    new(models.StepActionClick),
					}, nil).
					Once()
				mockMediaAssetsRepo.On("GetByStepID", mock.Anything, mock.Anything, mock.Anything).
					Return([]*models.MediaAsset{}, nil).
					Once()
				mockStepsRepo.On("Delete", mock.Anything, mock.Anything).
					Return(assert.AnError).
					Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
			logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
			tt.setup(t, mockStepsRepo, mockGuidesRepo, mockMediaAssetsRepo)
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)
			mockPresignClient := new(tests.MockPresignService)
			mockStorageService := new(tests.MockStorageService)
			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, mockStorageService, mockMediaAssetsRepo, "test-bucket", logger, (*interfaces.StepHooks)(nil), nil)

			err := svc.Delete(context.Background(), nil, tt.stepID)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.stepID == "" {
					assert.ErrorIs(t, err, constants.ErrInvalidStepID)
				}
			} else {
				require.NoError(t, err)
			}

			mockStepsRepo.AssertExpectations(t)
			mockGuidesRepo.AssertExpectations(t)
			mockMediaAssetsRepo.AssertExpectations(t)
		})
	}
}

func TestStepsService_Reorder(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name         string
		guideID      string
		targetStepID string
		prevStepID   *string
		nextStepID   *string
		setup        func(*testing.T, *tests.MockStepsRepository, *tests.MockGuidesRepository, *tests.MockPresignService)
		wantErr      bool
		wantLen      int
	}

	successCase := func(name string, wantLen int, prevStepID *string, nextStepID *string) testCase {
		guideID := uuid.New().String()
		guideUUID := uuid.MustParse(guideID)
		return testCase{
			name:         name,
			guideID:      guideID,
			targetStepID: uuid.New().String(),
			prevStepID:   prevStepID,
			nextStepID:   nextStepID,
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				reorderedSteps := make([]*models.Step, wantLen)
				for i := range reorderedSteps {
					reorderedSteps[i] = &models.Step{ID: uuid.New(), GuideID: guideUUID, SortOrder: string(rune('a'+i)) + "0", Action: new(models.StepActionClick)}
				}
				mockStepsRepo.On("Reorder", mock.Anything, guideID, mock.Anything, mock.Anything, mock.Anything).
					Return(reorderedSteps, nil).
					Once()
			},
			wantLen: wantLen,
		}
	}

	cases := []testCase{
		successCase("reorders steps successfully", 2, new(uuid.New().String()), new(uuid.New().String())),
		successCase("reorders step to beginning", 1, nil, new(uuid.New().String())),
		successCase("reorders step to end", 1, new(uuid.New().String()), nil),
		{
			name:         "returns error for empty guide ID",
			guideID:      "",
			targetStepID: uuid.New().String(),
			setup: func(_ *testing.T, _ *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
			},
			wantErr: true,
		},
		{
			name:         "rejects a malformed target step ID",
			guideID:      uuid.New().String(),
			targetStepID: "not-a-uuid",
			setup: func(_ *testing.T, _ *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
			},
			wantErr: true,
		},
		{
			name:         "propagates repository error",
			guideID:      uuid.New().String(),
			targetStepID: uuid.New().String(),
			setup: func(_ *testing.T, mockStepsRepo *tests.MockStepsRepository, _ *tests.MockGuidesRepository, _ *tests.MockPresignService) {
				mockStepsRepo.On("Reorder", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return([]*models.Step{}, assert.AnError).
					Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockPresignClient := new(tests.MockPresignService)
			tt.setup(t, mockStepsRepo, mockGuidesRepo, mockPresignClient)
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)
			mockStorageService := new(tests.MockStorageService)
			mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, mockStorageService, mockMediaAssetsRepo, "test-bucket", logger, (*interfaces.StepHooks)(nil), nil)

			steps, err := svc.Reorder(context.Background(), nil, tt.guideID, tt.targetStepID, tt.prevStepID, tt.nextStepID)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, steps)
				if tt.guideID == "" {
					assert.ErrorIs(t, err, constants.ErrInvalidGuideID)
				}
			} else {
				require.NoError(t, err)
				assert.Len(t, steps, tt.wantLen)
			}

			mockStepsRepo.AssertExpectations(t)
			mockGuidesRepo.AssertExpectations(t)
			mockPresignClient.AssertExpectations(t)
		})
	}
}

func TestStepsService_Duplicate(t *testing.T) {
	t.Parallel()

	guideID := uuid.New()
	stepID := uuid.New()
	thumbnail := "data:image/png;base64,iVBORw0KGgo="
	firstPath := "uploads/guides/" + guideID.String() + "/steps/" + stepID.String() + "/123.webp"
	secondPath := "uploads/guides/" + guideID.String() + "/steps/" + stepID.String() + "/456.webp"

	newSourceStep := func(storagePaths ...string) *models.Step {
		step := &models.Step{
			ID:         stepID,
			GuideID:    guideID,
			SortOrder:  "a0",
			Type:       models.StepTypeInteraction,
			Action:     new(models.StepActionClick),
			ActionText: new("click me"),
			URL:        new("https://example.com"),
		}
		for _, path := range storagePaths {
			step.MediaAssets = append(step.MediaAssets, &models.MediaAsset{
				ID: uuid.New(), StepID: stepID, StoragePath: path, MimeType: new("image/webp"), Thumbnail: &thumbnail,
			})
		}
		return step
	}

	anchorID := uuid.New()

	cases := []struct {
		name           string
		stepID         string
		req            *types.DuplicateStepRequest
		source         *models.Step
		anchor         *models.Step
		copyErrors     map[string]error
		createErr      error
		wantCopied     []string
		wantCreate     bool
		wantInsertSide string
		wantErr        error
		wantKept       bool
	}{
		{name: "duplicates a step without media", stepID: stepID.String(), source: newSourceStep(), wantCreate: true, wantInsertSide: "after"},
		{name: "copies media into the new step in the same write", stepID: stepID.String(), source: newSourceStep(firstPath, secondPath), wantCopied: []string{firstPath, secondPath}, wantCreate: true, wantInsertSide: "after"},
		{name: "honours a custom insert position", stepID: stepID.String(), req: &types.DuplicateStepRequest{InsertBeforeStepID: new(anchorID.String())}, source: newSourceStep(), anchor: &models.Step{ID: anchorID, GuideID: guideID}, wantCreate: true, wantInsertSide: "before"},
		{name: "copies nothing for a missing anchor", stepID: stepID.String(), req: &types.DuplicateStepRequest{InsertAfterStepID: new(anchorID.String())}, source: newSourceStep(firstPath), wantErr: constants.ErrStepNotFound},
		{name: "copies nothing for an anchor in another guide", stepID: stepID.String(), req: &types.DuplicateStepRequest{InsertBeforeStepID: new(anchorID.String())}, source: newSourceStep(firstPath), anchor: &models.Step{ID: anchorID, GuideID: uuid.New()}, wantErr: constants.ErrStepNotFound},
		{name: "rejects an empty step id", stepID: "", wantErr: constants.ErrInvalidStepID},
		{name: "returns not found for a missing step", stepID: stepID.String(), wantErr: constants.ErrStepNotFound},
		{name: "persists nothing when a copy fails", stepID: stepID.String(), source: newSourceStep(firstPath, secondPath), copyErrors: map[string]error{secondPath: assert.AnError}, wantCopied: []string{firstPath, secondPath}, wantErr: constants.ErrMediaAssetCopyFailed},
		{name: "never discards an original whose path is not under its step", stepID: stepID.String(), source: newSourceStep(firstPath, "uploads/legacy/789.webp"), wantCopied: []string{firstPath}, wantErr: constants.ErrMediaAssetCopyFailed},
		{name: "copies nothing for media outside the guide uploads", stepID: stepID.String(), source: newSourceStep("legacy/steps/" + stepID.String() + "/789.webp"), wantErr: constants.ErrMediaAssetCopyFailed},
		{name: "returns the error when the write fails", stepID: stepID.String(), source: newSourceStep(firstPath), createErr: assert.AnError, wantCopied: []string{firstPath}, wantCreate: true, wantInsertSide: "after", wantErr: assert.AnError},
		{name: "keeps the copies when the write may have committed", stepID: stepID.String(), source: newSourceStep(firstPath), createErr: fmt.Errorf("%w: %w", constants.ErrCommitOutcomeUnknown, assert.AnError), wantCopied: []string{firstPath}, wantCreate: true, wantInsertSide: "after", wantErr: constants.ErrCommitOutcomeUnknown, wantKept: true},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockPresignClient := new(tests.MockPresignService)
			mockStorageService := new(tests.MockStorageService)
			if tt.stepID != "" {
				mockStepsRepo.On("GetByID", mock.Anything, tt.stepID).Return(tt.source, nil).Once()
			}
			if tt.req != nil {
				mockStepsRepo.On("GetByID", mock.Anything, anchorID.String()).Return(tt.anchor, nil).Once()
			}
			redisClient := tests.NewTestRedisClient(t)
			var copiedTo []string
			for _, path := range tt.wantCopied {
				mockStorageService.On("CopyObject", mock.Anything, "test-bucket", path, mock.Anything).
					Run(func(args mock.Arguments) {
						copiedTo = append(copiedTo, args.String(3))
					}).
					Return(tt.copyErrors[path]).
					Once()
			}
			var created *types.CreateStepDTO
			if tt.wantCreate {
				call := mockStepsRepo.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					created = args.Get(1).(*types.CreateStepDTO)
				}).Once()
				if tt.createErr != nil {
					call.Return(nil, tt.createErr)
				} else {
					call.Return(&models.Step{ID: uuid.New(), GuideID: guideID, SortOrder: "b0"}, nil)
				}
			}
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)
			svc := stepsservice.NewStepsService(redisClient, mockStepsRepo, mockGuidesRepo, mockPresignClient, mockStorageService, new(tests.MockMediaAssetsRepository), "test-bucket", slog.New(slog.NewTextHandler(os.Stdout, nil)), (*interfaces.StepHooks)(nil), nil)
			req := tt.req
			if req == nil {
				req = &types.DuplicateStepRequest{}
			}

			// WHEN
			step, err := svc.Duplicate(context.Background(), nil, tt.stepID, req)

			// THEN
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, step)
				if tt.wantKept {
					assert.Empty(t, queuedCopyDiscards(t, redisClient))
				} else {
					assert.Equal(t, copiedTo, queuedCopyDiscards(t, redisClient))
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, step)
				assert.Empty(t, queuedCopyDiscards(t, redisClient))
			}
			if tt.wantCreate {
				require.NotNil(t, created)
				assert.NotEqual(t, uuid.Nil, created.ID)
				assert.NotEqual(t, stepID, created.ID)
				assert.Equal(t, tt.wantInsertSide == "before", created.InsertBeforeStepID != nil)
				assert.Equal(t, tt.wantInsertSide == "after", created.InsertAfterStepID != nil)
				require.Len(t, created.MediaAssets, len(tt.wantCopied))
				require.Len(t, copiedTo, len(tt.wantCopied))
				for index, asset := range created.MediaAssets {
					assert.Equal(t, strings.Replace(tt.wantCopied[index], stepID.String(), created.ID.String(), 1), asset.StoragePath)
					assert.Equal(t, copiedTo[index], asset.StoragePath)
					assert.Equal(t, created.ID, asset.StepID)
					assert.Equal(t, &thumbnail, asset.Thumbnail)
				}
			}
			mockStepsRepo.AssertExpectations(t)
			mockStorageService.AssertExpectations(t)
		})
	}
}

func TestStepsService_Update_MediaOnCanvasTypeChange(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		canvasType    models.StepCanvasType
		expectDeleted bool
	}{
		{name: "deletes media when step becomes a header", canvasType: models.StepCanvasTypeHeader, expectDeleted: true},
		{name: "keeps media when step stays a callout", canvasType: models.StepCanvasTypeCallout, expectDeleted: false},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stepID := uuid.New()
			guideID := uuid.New()
			asset := &models.MediaAsset{ID: uuid.New(), StepID: stepID, StoragePath: "uploads/test/asset.webp"}
			req := &types.UpdateStepRequest{
				CanvasContent: &models.StepCanvasContent{Type: tt.canvasType},
			}

			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockMediaAssetsRepo := new(tests.MockMediaAssetsRepository)
			mockPresignClient := new(tests.MockPresignService)
			mockStepsRepo.On("GetByID", mock.Anything, stepID.String()).
				Return(&models.Step{ID: stepID, GuideID: guideID, Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout}}, nil).
				Once()
			mockStepsRepo.On("Update", mock.Anything, mock.Anything).
				Return(&models.Step{ID: stepID, GuideID: guideID, Type: models.StepTypeCanvas, CanvasContent: req.CanvasContent, MediaAssets: []*models.MediaAsset{asset}}, nil).
				Once()
			if tt.expectDeleted {
				mockMediaAssetsRepo.On("DeleteByStepID", mock.Anything, stepID.String()).
					Return([]*models.MediaAsset{asset}, nil).
					Once()
			} else {
				mockPresignClient.On("GetURL", mock.Anything, "test-bucket", asset.StoragePath).
					Return("https://example.com/asset.webp", nil).
					Once()
			}
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)
			logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, new(tests.MockStorageService), mockMediaAssetsRepo, "test-bucket", logger, (*interfaces.StepHooks)(nil), nil)

			step, err := svc.Update(context.Background(), nil, stepID.String(), req)

			require.NoError(t, err)
			require.NotNil(t, step)
			if tt.expectDeleted {
				assert.Empty(t, step.MediaAssets)
			} else {
				assert.Len(t, step.MediaAssets, 1)
			}
			mockMediaAssetsRepo.AssertExpectations(t)
			mockPresignClient.AssertExpectations(t)
		})
	}
}

func TestStepsService_CreateBatch(t *testing.T) {
	t.Parallel()

	guideID := uuid.New()
	guide := &models.Guide{ID: guideID, CreatorID: new("test-user"), Title: "Test Guide", Status: models.StatusDraft}

	cases := []struct {
		name      string
		steps     []types.CreateStepRequest
		setup     func(*testing.T, *tests.MockStepsRepository, *tests.MockGuidesRepository)
		hooks     func() *interfaces.StepHooks
		wantErr   bool
		wantErrIs error
		check     func(*testing.T, []*models.Step)
	}{
		{
			name: "creates new steps in request order",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(guide, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(nil, nil).Twice()
				mockStepsRepo.On("CreateBatch", mock.Anything, mock.MatchedBy(func(dtos []*types.CreateStepDTO) bool {
					return len(dtos) == 2 && dtos[0].ClientStepID != nil && dtos[1].ClientStepID != nil
				})).
					Return([]*models.Step{
						{ID: uuid.New(), GuideID: guideID, SortOrder: "a0"},
						{ID: uuid.New(), GuideID: guideID, SortOrder: "a1"},
					}, nil).
					Once()
			},
			check: func(t *testing.T, created []*models.Step) {
				require.Len(t, created, 2)
				assert.Equal(t, "a0", created[0].SortOrder)
				assert.Equal(t, "a1", created[1].SortOrder)
			},
		},
		{
			name: "reuses existing steps for duplicate client IDs",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				existingA := &models.Step{ID: uuid.New(), GuideID: guideID, Type: models.StepTypeInteraction}
				existingB := &models.Step{ID: uuid.New(), GuideID: guideID, Type: models.StepTypeInteraction}
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(guide, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(existingA, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(existingB, nil).Once()

				t.Cleanup(func() {
					mockStepsRepo.AssertNotCalled(t, "CreateBatch", mock.Anything, mock.Anything)
				})
			},
			check: func(t *testing.T, created []*models.Step) {
				require.Len(t, created, 2)
				assert.Equal(t, models.StepTypeInteraction, created[0].Type)
				assert.Equal(t, models.StepTypeInteraction, created[1].Type)
			},
		},
		{
			name: "creates only the steps that do not already exist",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				existing := &models.Step{ID: uuid.New(), GuideID: guideID, Type: models.StepTypeInteraction}
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(guide, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(existing, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(nil, nil).Once()
				mockStepsRepo.On("CreateBatch", mock.Anything, mock.MatchedBy(func(dtos []*types.CreateStepDTO) bool {
					return len(dtos) == 1
				})).
					Return([]*models.Step{{ID: uuid.New(), GuideID: guideID, SortOrder: "a0"}}, nil).
					Once()
			},
			check: func(t *testing.T, created []*models.Step) {
				require.Len(t, created, 2)
				assert.Equal(t, "a0", created[1].SortOrder)
			},
		},
		{
			name: "returns an error when the guide does not exist",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(nil, nil).Once()
			},
			wantErr:   true,
			wantErrIs: constants.ErrGuideNotFound,
		},
		{
			name: "propagates a guide lookup error",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(nil, assert.AnError).Once()
			},
			wantErr:   true,
			wantErrIs: assert.AnError,
		},
		{
			name: "propagates a batch repository error",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(guide, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(nil, nil).Once()
				mockStepsRepo.On("CreateBatch", mock.Anything, mock.Anything).Return(nil, assert.AnError).Once()
			},
			wantErr:   true,
			wantErrIs: assert.AnError,
		},
		{
			name: "resolves steps created concurrently after a duplicate client ID",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				existingA := &models.Step{ID: uuid.New(), GuideID: guideID, Type: models.StepTypeInteraction}
				existingB := &models.Step{ID: uuid.New(), GuideID: guideID, Type: models.StepTypeInteraction}
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(guide, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(nil, nil).Twice()
				mockStepsRepo.On("CreateBatch", mock.Anything, mock.Anything).Return(nil, constants.ErrDuplicateClientID).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(existingA, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(existingB, nil).Once()
			},
			check: func(t *testing.T, created []*models.Step) {
				require.Len(t, created, 2)
			},
		},
		{
			name: "stops before creating when a before-create hook fails",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(guide, nil).Once()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(nil, nil).Once()
			},
			hooks: func() *interfaces.StepHooks {
				hooks := &interfaces.StepHooks{}
				hooks.RegisterBeforeCreate(func(context.Context, *types.CreateStepRequest) error {
					return assert.AnError
				})
				return hooks
			},
			wantErr:   true,
			wantErrIs: assert.AnError,
		},
		{
			name: "an after-create hook error does not fail the batch",
			steps: []types.CreateStepRequest{
				{GuideID: guideID, Type: models.StepTypeInteraction, ClientStepID: new(uuid.New().String())},
			},
			setup: func(t *testing.T, mockStepsRepo *tests.MockStepsRepository, mockGuidesRepo *tests.MockGuidesRepository) {
				mockGuidesRepo.On("GetByID", mock.Anything, guideID.String()).Return(guide, nil).Twice()
				mockStepsRepo.On("GetByClientID", mock.Anything, mock.Anything).Return(nil, nil).Once()
				mockStepsRepo.On("CreateBatch", mock.Anything, mock.Anything).
					Return([]*models.Step{{ID: uuid.New(), GuideID: guideID, SortOrder: "a0"}}, nil).
					Once()
			},
			hooks: func() *interfaces.StepHooks {
				hooks := &interfaces.StepHooks{}
				hooks.RegisterAfterCreate(func(context.Context, types.ChangeContext, types.StepEvent) error {
					return assert.AnError
				})
				return hooks
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockStepsRepo := new(tests.MockStepsRepository)
			mockGuidesRepo := new(tests.MockGuidesRepository)
			mockPresignClient := new(tests.MockPresignService)
			tt.setup(t, mockStepsRepo, mockGuidesRepo)
			tests.StubGuideDurationRecalculation(mockStepsRepo, mockGuidesRepo)

			var hooks *interfaces.StepHooks
			if tt.hooks != nil {
				hooks = tt.hooks()
			}

			svc := stepsservice.NewStepsService(testRedisClient(), mockStepsRepo, mockGuidesRepo, mockPresignClient, new(tests.MockStorageService), new(tests.MockMediaAssetsRepository), "test-bucket", slog.New(slog.NewTextHandler(os.Stdout, nil)), hooks, nil)

			created, err := svc.CreateBatch(context.Background(), nil, &types.CreateStepsRequest{
				GuideID: guideID,
				Steps:   tt.steps,
			})

			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, created)
				if tt.wantErrIs != nil {
					assert.ErrorIs(t, err, tt.wantErrIs)
				}
			} else {
				require.NoError(t, err)
				if tt.check != nil {
					tt.check(t, created)
				}
			}

			mockStepsRepo.AssertExpectations(t)
			mockGuidesRepo.AssertExpectations(t)
		})
	}
}
