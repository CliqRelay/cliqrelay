package media_assets_test

import (
	"context"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	mediaassetsservice "github.com/CliqRelay/cliqrelay/services/media_assets"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/utils"
)

type mediaAssetsFixture struct {
	service *mediaassetsservice.MediaAssetsService
	assets  *tests.MockMediaAssetsRepository
	steps   *tests.MockStepsRepository
	guides  *tests.MockGuidesRepository
	redis   *redis.Client
	actor   *authulamodels.Actor
	guide   *models.Guide
	step    *models.Step
	asset   *models.MediaAsset
}

func newMediaAssetsFixture(t *testing.T) *mediaAssetsFixture {
	t.Helper()

	return newMediaAssetsFixtureWith(t, tests.NewTestRedisClient(t), nil)
}

func newMediaAssetsFixtureWith(t *testing.T, redisClient *redis.Client, hooks *interfaces.MediaAssetHooks) *mediaAssetsFixture {
	t.Helper()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	fixture := &mediaAssetsFixture{
		assets: new(tests.MockMediaAssetsRepository),
		steps:  new(tests.MockStepsRepository),
		guides: new(tests.MockGuidesRepository),
		redis:  redisClient,
		actor:  tests.NewTestActor(),
		guide:  guide,
		step:   step,
		asset:  &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: "uploads/1.webp", Thumbnail: new("data:image/webp;base64,AA==")},
	}
	fixture.service = mediaassetsservice.NewMediaAssetsService(fixture.assets, fixture.steps, fixture.guides, fixture.redis, nil, hooks)
	t.Cleanup(func() {
		fixture.assets.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
	})

	return fixture
}

func (f *mediaAssetsFixture) uploadPath() string {
	return utils.StepUploadPrefix(f.guide.ID.String(), f.step.ID.String()) + "1.webp"
}

func (f *mediaAssetsFixture) expectGetStep(step *models.Step, err error) {
	f.steps.On("GetByID", mock.Anything, f.step.ID.String()).Return(step, err).Once()
}

func (f *mediaAssetsFixture) expectGetAsset(asset *models.MediaAsset, err error) {
	f.assets.On("GetByID", mock.Anything, f.asset.ID.String()).Return(asset, err).Once()
}

func (f *mediaAssetsFixture) queuedDeletes(t *testing.T) []events.MediaAssetDeletePayload {
	t.Helper()

	entries, err := f.redis.XRange(context.Background(), events.TopicMediaAssets, "-", "+").Result()
	require.NoError(t, err)

	var payloads []events.MediaAssetDeletePayload
	for _, entry := range entries {
		require.Equal(t, events.EventTypeMediaAssetDeleted, entry.Values["event_type"])
		raw, ok := entry.Values["payload"].(string)
		require.True(t, ok)
		event, err := events.ReadEvent([]byte(raw))
		require.NoError(t, err)
		var payload events.MediaAssetDeletePayload
		require.NoError(t, event.UnmarshalPayload(&payload))
		payloads = append(payloads, payload)
	}

	return payloads
}
