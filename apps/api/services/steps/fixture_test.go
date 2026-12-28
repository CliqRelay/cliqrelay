package steps_test

import (
	"context"
	"fmt"
	"log/slog"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

type stepsFixture struct {
	service    *stepsservice.StepsService
	steps      *tests.MockStepsRepository
	guides     *tests.MockGuidesRepository
	media      *tests.MockMediaAssetsRepository
	presign    *tests.MockPresignService
	storage    *tests.MockStorageService
	summarizer *tests.FakeStepSummarizer
	redis      *redis.Client
	actor      *authulamodels.Actor
	guide      *models.Guide
	step       *models.Step
}

func newStepsFixture(t *testing.T) *stepsFixture {
	t.Helper()

	return newStepsFixtureWith(t, tests.NewTestRedisClient(t), nil, nil)
}

func newStepsFixtureWith(t *testing.T, redisClient *redis.Client, hooks *interfaces.StepHooks, mediaHooks *interfaces.MediaAssetHooks) *stepsFixture {
	t.Helper()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide", Status: models.StatusDraft}
	fixture := &stepsFixture{
		steps:      new(tests.MockStepsRepository),
		guides:     new(tests.MockGuidesRepository),
		media:      new(tests.MockMediaAssetsRepository),
		presign:    new(tests.MockPresignService),
		storage:    new(tests.MockStorageService),
		summarizer: tests.NewFakeStepSummarizer(),
		redis:      redisClient,
		actor:      tests.NewTestActor(),
		guide:      guide,
		step:       &models.Step{ID: uuid.New(), GuideID: guide.ID, Type: models.StepTypeInteraction, SortOrder: "a0"},
	}
	fixture.service = stepsservice.NewStepsService(
		fixture.redis, fixture.steps, fixture.guides, fixture.presign, fixture.storage, fixture.media,
		"test-bucket", slog.New(slog.DiscardHandler), hooks, mediaHooks, fixture.summarizer,
	)
	t.Cleanup(func() {
		fixture.steps.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
		fixture.media.AssertExpectations(t)
		fixture.presign.AssertExpectations(t)
		fixture.storage.AssertExpectations(t)
	})

	return fixture
}

func (f *stepsFixture) mediaAsset(name string) *models.MediaAsset {
	return &models.MediaAsset{
		ID:          uuid.New(),
		StepID:      f.step.ID,
		StoragePath: fmt.Sprintf("uploads/guides/%s/steps/%s/%s.webp", f.guide.ID, f.step.ID, name),
	}
}

func (f *stepsFixture) expectGuide(guide *models.Guide, err error) {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(guide, err).Once()
}

func (f *stepsFixture) expectGetStep(step *models.Step, err error) {
	f.steps.On("GetByID", mock.Anything, f.step.ID.String()).Return(step, err).Once()
}

func (f *stepsFixture) expectGetByClientID(clientStepID string, step *models.Step, err error) {
	f.steps.On("GetByClientID", mock.Anything, clientStepID).Return(step, err).Once()
}

func (f *stepsFixture) expectDurationRecalculation() {
	steps := []*models.Step{
		{ID: uuid.New(), GuideID: f.guide.ID, Action: new(models.StepActionClick), ActionText: new("Click the save button")},
		{ID: uuid.New(), GuideID: f.guide.ID, Action: new(models.StepActionInput), ActionText: new("Type your email address")},
	}
	f.steps.On("GetByGuideID", mock.Anything, f.guide.ID.String()).Return(steps, nil).Once()
	f.guides.On("UpdateDuration", mock.Anything, f.guide.ID.String(), models.CalculateSyntheticDuration(steps)).Return(f.guide, nil).Once()
}

func (f *stepsFixture) expectPresign(storagePath, url string) {
	f.presign.On("GetURL", mock.Anything, "test-bucket", storagePath).Return(url, nil).Once()
}

func (f *stepsFixture) change() types.ChangeContext {
	return types.ChangeContext{ActorID: f.actor.ID, TeamID: f.guide.TeamID}
}

func (f *stepsFixture) queuedMediaDeletes(t *testing.T) []events.MediaAssetDeletePayload {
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

func (f *stepsFixture) queuedStoragePaths(t *testing.T) []string {
	t.Helper()

	var storagePaths []string
	for _, payload := range f.queuedMediaDeletes(t) {
		storagePaths = append(storagePaths, payload.StoragePath)
	}

	return storagePaths
}
