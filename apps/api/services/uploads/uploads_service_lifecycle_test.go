package uploads_test

import (
	"context"
	"fmt"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	uploadsservice "github.com/CliqRelay/cliqrelay/services/uploads"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestUploadsService_ReplaceUpload_Hooks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		presignErr error
		createErr  error
		wantNames  []events.HookEvent
		wantErr    error
	}{
		{name: "emits the removed and created assets", wantNames: []events.HookEvent{events.HookMediaAssetDeleted, events.HookMediaAssetCreated}},
		{name: "emits the committed replacement even when presigning fails", presignErr: assert.AnError, wantNames: []events.HookEvent{events.HookMediaAssetDeleted, events.HookMediaAssetCreated}, wantErr: assert.AnError},
		{name: "emits nothing when the transaction rolls back", createErr: constants.ErrStoragePathInUse, wantNames: []events.HookEvent{}, wantErr: constants.ErrStoragePathInUse},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New()}
			step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
			path := fmt.Sprintf("uploads/guides/%s/steps/%s/2.webp", guide.ID, step.ID)
			removed := &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: "old.webp"}
			created := &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: path}

			guides := new(tests.MockGuidesRepository)
			guides.On("GetByID", mock.Anything, guide.ID.String()).Return(guide, nil)
			steps := new(tests.MockStepsRepository)
			steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil).Once()
			media := new(tests.MockMediaAssetsRepository)
			media.On("LockStepForUpdate", mock.Anything, step.ID).Return(nil).Once()
			media.On("DeleteByStepID", mock.Anything, step.ID.String()).Return([]*models.MediaAsset{removed}, nil).Once()
			presign := new(tests.MockPresignService)
			if tc.createErr != nil {
				media.On("Create", mock.Anything, mock.Anything).Return(nil, tc.createErr).Once()
			} else {
				media.On("Create", mock.Anything, mock.Anything).Return(created, nil).Once()
				presign.On("GetURL", mock.Anything, "bucket", path).Return("https://cdn/asset", tc.presignErr).Once()
			}
			recorder := &tests.HookRecorder{}
			service := uploadsservice.NewUploadsService(guides, steps, media, presign, tests.NewTestRedisClient(t), nil, "bucket", recorder.MediaAssetHooks())

			// WHEN
			_, err := service.ReplaceUpload(context.Background(), &authulamodels.Actor{ID: "user-1"}, &types.ReplaceUploadDTO{
				StepID: step.ID.String(), StoragePath: path, MimeType: new(constants.StepUploadContentType), FileSize: new(1024),
			})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantNames, recorder.Names())
			for _, event := range recorder.Events() {
				assert.Equal(t, types.ChangeContext{ActorID: "user-1", TeamID: guide.TeamID}, event.Change)
			}
			media.AssertExpectations(t)
			presign.AssertExpectations(t)
		})
	}
}

func TestUploadsService_ReplaceUpload_QueuesCleanupBeforeRunningHooks(t *testing.T) {
	t.Parallel()

	// GIVEN
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New()}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	path := fmt.Sprintf("uploads/guides/%s/steps/%s/2.webp", guide.ID, step.ID)
	removed := &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: "old.webp"}

	guides := new(tests.MockGuidesRepository)
	guides.On("GetByID", mock.Anything, guide.ID.String()).Return(guide, nil)
	steps := new(tests.MockStepsRepository)
	steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil).Once()
	media := new(tests.MockMediaAssetsRepository)
	media.On("LockStepForUpdate", mock.Anything, step.ID).Return(nil).Once()
	media.On("DeleteByStepID", mock.Anything, step.ID.String()).Return([]*models.MediaAsset{removed}, nil).Once()
	media.On("Create", mock.Anything, mock.Anything).Return(&models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: path}, nil).Once()
	presign := new(tests.MockPresignService)
	presign.On("GetURL", mock.Anything, "bucket", path).Return("https://cdn/asset", nil).Once()
	redisClient := tests.NewTestRedisClient(t)

	var queued int64
	var queueErr error
	hooks := &interfaces.MediaAssetHooks{}
	hooks.RegisterAfterDelete(func(ctx context.Context, _ types.ChangeContext, _ types.MediaAssetDeletedEvent) error {
		queued, queueErr = redisClient.XLen(ctx, events.TopicMediaAssets).Result()
		return nil
	})
	service := uploadsservice.NewUploadsService(guides, steps, media, presign, redisClient, nil, "bucket", hooks)

	// WHEN
	_, err := service.ReplaceUpload(context.Background(), &authulamodels.Actor{ID: "user-1"}, &types.ReplaceUploadDTO{
		StepID: step.ID.String(), StoragePath: path, MimeType: new(constants.StepUploadContentType), FileSize: new(1024),
	})

	// THEN
	require.NoError(t, err)
	require.NoError(t, queueErr)
	assert.Equal(t, int64(1), queued)
}

func TestUploadsService_ReplaceUpload_QueuesCleanupWhenTheRequestIsCancelled(t *testing.T) {
	t.Parallel()

	// GIVEN
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New()}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	path := fmt.Sprintf("uploads/guides/%s/steps/%s/2.webp", guide.ID, step.ID)
	removed := &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: "old.webp"}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	guides := new(tests.MockGuidesRepository)
	steps := new(tests.MockStepsRepository)
	steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil).Once()
	media := new(tests.MockMediaAssetsRepository)
	media.On("LockStepForUpdate", mock.Anything, step.ID).Return(nil).Once()
	media.On("DeleteByStepID", mock.Anything, step.ID.String()).Return([]*models.MediaAsset{removed}, nil).Once()
	media.On("Create", mock.Anything, mock.Anything).
		Run(func(mock.Arguments) { cancel() }).
		Return(&models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: path}, nil).Once()
	presign := new(tests.MockPresignService)
	presign.On("GetURL", mock.Anything, "bucket", path).Return("https://cdn/asset", nil).Once()
	redisClient := tests.NewTestRedisClient(t)
	service := uploadsservice.NewUploadsService(guides, steps, media, presign, redisClient, nil, "bucket", nil)

	// WHEN
	_, err := service.ReplaceUpload(ctx, &authulamodels.Actor{ID: "user-1"}, &types.ReplaceUploadDTO{
		StepID: step.ID.String(), StoragePath: path, MimeType: new(constants.StepUploadContentType), FileSize: new(1024),
	})

	// THEN
	require.NoError(t, err)
	queued, err := redisClient.XLen(context.Background(), events.TopicMediaAssets).Result()
	require.NoError(t, err)
	assert.Equal(t, int64(1), queued)
}
