package uploads_test

import (
	"context"
	"fmt"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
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

type uploadsFixture struct {
	service *uploadsservice.UploadsService
	guides  *tests.MockGuidesRepository
	steps   *tests.MockStepsRepository
	media   *tests.MockMediaAssetsRepository
	presign *tests.MockPresignService
	redis   *redis.Client
	actor   *authulamodels.Actor
	guide   *models.Guide
	step    *models.Step
}

func newUploadsFixture(t *testing.T) *uploadsFixture {
	t.Helper()

	return newUploadsFixtureWith(t, tests.NewTestRedisClient(t), nil)
}

func newUploadsFixtureWith(t *testing.T, redisClient *redis.Client, hooks *interfaces.MediaAssetHooks) *uploadsFixture {
	t.Helper()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New()}
	fixture := &uploadsFixture{
		guides:  new(tests.MockGuidesRepository),
		steps:   new(tests.MockStepsRepository),
		media:   new(tests.MockMediaAssetsRepository),
		presign: new(tests.MockPresignService),
		redis:   redisClient,
		actor:   tests.NewTestActor(),
		guide:   guide,
		step:    &models.Step{ID: uuid.New(), GuideID: guide.ID, SortOrder: "a0", Action: new(models.StepActionClick)},
	}
	fixture.service = uploadsservice.NewUploadsService(fixture.guides, fixture.steps, fixture.media, fixture.presign, fixture.redis, nil, "test-bucket", hooks)
	t.Cleanup(func() {
		fixture.guides.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
		fixture.media.AssertExpectations(t)
		fixture.presign.AssertExpectations(t)
	})

	return fixture
}

func (f *uploadsFixture) storagePath(name string) string {
	return fmt.Sprintf("uploads/guides/%s/steps/%s/%s.webp", f.guide.ID, f.step.ID, name)
}

func (f *uploadsFixture) asset(storagePath string) *models.MediaAsset {
	return &models.MediaAsset{ID: uuid.New(), StepID: f.step.ID, StoragePath: storagePath}
}

func (f *uploadsFixture) replaceRequest() *types.ReplaceUploadDTO {
	return &types.ReplaceUploadDTO{
		StepID:      f.step.ID.String(),
		StoragePath: f.storagePath("200"),
		MimeType:    new(constants.StepUploadContentType),
		FileSize:    new(2048),
		Thumbnail:   new("thumbnail"),
		Width:       new(800),
		Height:      new(600),
	}
}

func (f *uploadsFixture) expectGetStep(step *models.Step, err error) {
	f.steps.On("GetByID", mock.Anything, f.step.ID.String()).Return(step, err).Once()
}

// expectReplacement registers the transaction that swaps the step's media for the requested upload.
func (f *uploadsFixture) expectReplacement(request *types.ReplaceUploadDTO, removed []*models.MediaAsset, created *models.MediaAsset, createErr error) *mock.Call {
	f.media.On("LockStepForUpdate", mock.Anything, f.step.ID).Return(nil).Once()
	f.media.On("DeleteByStepID", mock.Anything, f.step.ID.String()).Return(removed, nil).Once()

	return f.media.On("Create", mock.Anything, &types.CreateMediaAssetDTO{
		StepID:      f.step.ID,
		StoragePath: request.StoragePath,
		MimeType:    request.MimeType,
		Thumbnail:   request.Thumbnail,
		ByteSize:    request.FileSize,
		Width:       request.Width,
		Height:      request.Height,
	}).Return(created, createErr).Once()
}

func (f *uploadsFixture) expectPresignGet(storagePath string, err error) {
	f.presign.On("GetURL", mock.Anything, "test-bucket", storagePath).Return("https://cdn/asset", err).Once()
}

func (f *uploadsFixture) queuedDeletes(t *testing.T) []events.MediaAssetDeletePayload {
	t.Helper()

	entries, err := f.redis.XRange(context.Background(), events.TopicMediaAssets, "-", "+").Result()
	require.NoError(t, err)

	var payloads []events.MediaAssetDeletePayload
	for _, entry := range entries {
		raw, ok := entry.Values["payload"].(string)
		require.True(t, ok)
		event, err := events.ReadEvent([]byte(raw))
		require.NoError(t, err)
		require.Equal(t, events.EventTypeMediaAssetDeleted, event.Type)
		var payload events.MediaAssetDeletePayload
		require.NoError(t, event.UnmarshalPayload(&payload))
		payloads = append(payloads, payload)
	}

	return payloads
}
