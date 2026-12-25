package steps_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

type stepsLifecycleFixture struct {
	service  *stepsservice.StepsService
	steps    *tests.MockStepsRepository
	guides   *tests.MockGuidesRepository
	media    *tests.MockMediaAssetsRepository
	recorder *tests.HookRecorder
	actor    *authulamodels.Actor
	guide    *models.Guide
	step     *models.Step
	asset    *models.MediaAsset
	copiedTo []string

	redis      *redis.Client
	mediaHooks *interfaces.MediaAssetHooks
}

func newStepsLifecycleFixture(t *testing.T) *stepsLifecycleFixture {
	t.Helper()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID, Type: models.StepTypeInteraction, SortOrder: "a0"}
	asset := &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: fmt.Sprintf("uploads/guides/%s/steps/%s/1.webp", guide.ID, step.ID)}
	fixture := &stepsLifecycleFixture{
		steps:    new(tests.MockStepsRepository),
		guides:   new(tests.MockGuidesRepository),
		media:    new(tests.MockMediaAssetsRepository),
		recorder: &tests.HookRecorder{},
		actor:    &authulamodels.Actor{ID: "user-1"},
		guide:    guide,
		step:     step,
		asset:    asset,
	}
	presign := new(tests.MockPresignService)
	presign.On("GetURL", mock.Anything, mock.Anything, mock.Anything).Return("https://cdn/asset", nil).Maybe()
	storage := new(tests.MockStorageService)
	storage.On("CopyObject", mock.Anything, "test-bucket", asset.StoragePath, mock.Anything).
		Run(func(args mock.Arguments) {
			fixture.copiedTo = append(fixture.copiedTo, args.String(3))
		}).
		Return(nil).
		Maybe()
	fixture.redis = tests.NewTestRedisClient(t)
	fixture.mediaHooks = fixture.recorder.MediaAssetHooks()
	fixture.service = stepsservice.NewStepsService(
		fixture.redis, fixture.steps, fixture.guides, presign, storage, fixture.media, "test-bucket",
		slog.New(slog.DiscardHandler), fixture.recorder.StepHooks(), fixture.mediaHooks,
	)

	t.Cleanup(func() {
		fixture.steps.AssertExpectations(t)
		fixture.media.AssertExpectations(t)
	})

	return fixture
}

func (f *stepsLifecycleFixture) stubGuide() {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(f.guide, nil)
	tests.StubGuideDurationRecalculation(f.steps, f.guides)
}

func (f *stepsLifecycleFixture) change() types.ChangeContext {
	return types.ChangeContext{ActorID: f.actor.ID, TeamID: f.guide.TeamID}
}

func (f *stepsLifecycleFixture) mediaDeletedEvent() types.MediaAssetDeletedEvent {
	return types.MediaAssetDeletedEvent{MediaAssetID: f.asset.ID, StepID: f.step.ID, GuideID: f.guide.ID, TeamID: f.guide.TeamID}
}

func TestStepsService_Delete_EmitsStepAndCascadedMedia(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsLifecycleFixture(t)
	fixture.stubGuide()
	fixture.steps.On("GetByID", mock.Anything, fixture.step.ID.String()).Return(fixture.step, nil).Once()
	fixture.media.On("GetByStepID", mock.Anything, fixture.step.ID.String()).Return([]*models.MediaAsset{fixture.asset}, nil).Once()
	fixture.steps.On("Delete", mock.Anything, fixture.step.ID.String()).Return(nil).Once()

	// WHEN
	err := fixture.service.Delete(context.Background(), fixture.actor, fixture.step.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, []tests.HookEvent{
		{Name: events.HookStepDeleted, Change: fixture.change(), Payload: types.StepDeletedEvent{StepID: fixture.step.ID, GuideID: fixture.guide.ID, TeamID: fixture.guide.TeamID}},
		{Name: events.HookMediaAssetDeleted, Change: fixture.change(), Payload: fixture.mediaDeletedEvent()},
	}, fixture.recorder.Events())
}

func TestStepsService_Delete_QueuesCleanupBeforeHooks(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsLifecycleFixture(t)
	fixture.stubGuide()
	fixture.steps.On("GetByID", mock.Anything, fixture.step.ID.String()).Return(fixture.step, nil).Once()
	fixture.media.On("GetByStepID", mock.Anything, fixture.step.ID.String()).Return([]*models.MediaAsset{fixture.asset}, nil).Once()
	fixture.steps.On("Delete", mock.Anything, fixture.step.ID.String()).Return(nil).Once()
	var queued int64
	var queueErr error
	fixture.mediaHooks.RegisterAfterDelete(func(ctx context.Context, _ types.ChangeContext, _ types.MediaAssetDeletedEvent) error {
		queued, queueErr = fixture.redis.XLen(ctx, events.TopicMediaAssets).Result()
		return nil
	})

	// WHEN
	err := fixture.service.Delete(context.Background(), fixture.actor, fixture.step.ID.String())

	// THEN
	require.NoError(t, err)
	require.NoError(t, queueErr)
	assert.Equal(t, int64(1), queued)
}

func TestStepsService_Delete_QueuesCleanupWhenTheRequestIsCancelled(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsLifecycleFixture(t)
	fixture.stubGuide()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	fixture.steps.On("GetByID", mock.Anything, fixture.step.ID.String()).Return(fixture.step, nil).Once()
	fixture.media.On("GetByStepID", mock.Anything, fixture.step.ID.String()).Return([]*models.MediaAsset{fixture.asset}, nil).Once()
	fixture.steps.On("Delete", mock.Anything, fixture.step.ID.String()).Run(func(mock.Arguments) { cancel() }).Return(nil).Once()

	// WHEN
	err := fixture.service.Delete(ctx, fixture.actor, fixture.step.ID.String())

	// THEN
	require.NoError(t, err)
	queued, err := fixture.redis.XLen(context.Background(), events.TopicMediaAssets).Result()
	require.NoError(t, err)
	assert.Equal(t, int64(1), queued)
}

func TestStepsService_Delete_FailedWriteEmitsNothing(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsLifecycleFixture(t)
	fixture.steps.On("GetByID", mock.Anything, fixture.step.ID.String()).Return(fixture.step, nil).Once()
	fixture.media.On("GetByStepID", mock.Anything, fixture.step.ID.String()).Return([]*models.MediaAsset{fixture.asset}, nil).Once()
	fixture.steps.On("Delete", mock.Anything, fixture.step.ID.String()).Return(assert.AnError).Once()

	// WHEN
	err := fixture.service.Delete(context.Background(), fixture.actor, fixture.step.ID.String())

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Empty(t, fixture.recorder.Events())
}

func TestStepsService_Update_EmitsMediaRemovedByTheChange(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsLifecycleFixture(t)
	fixture.stubGuide()
	updated := &models.Step{
		ID: fixture.step.ID, GuideID: fixture.guide.ID, Type: models.StepTypeCanvas,
		CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader},
		MediaAssets:   []*models.MediaAsset{fixture.asset},
	}
	fixture.steps.On("GetByID", mock.Anything, fixture.step.ID.String()).Return(fixture.step, nil).Once()
	fixture.steps.On("Update", mock.Anything, mock.Anything).Return(updated, nil).Once()
	fixture.media.On("DeleteByStepID", mock.Anything, fixture.step.ID.String()).Return([]*models.MediaAsset{fixture.asset}, nil).Once()

	// WHEN
	_, err := fixture.service.Update(context.Background(), fixture.actor, fixture.step.ID.String(), &types.UpdateStepRequest{Type: new(models.StepTypeCanvas)})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, []events.HookEvent{events.HookStepUpdated, events.HookMediaAssetDeleted}, fixture.recorder.Names())
	event, ok := fixture.recorder.Events()[0].Payload.(types.StepEvent)
	require.True(t, ok)
	assert.Equal(t, types.GuideRef{ID: fixture.guide.ID, Title: fixture.guide.Title}, event.Guide)
	assert.Empty(t, event.Step.MediaAssets)
	assert.Equal(t, fixture.mediaDeletedEvent(), fixture.recorder.Events()[1].Payload)
}

func TestStepsService_Update_EmitsCommittedStepWhenMediaCleanupFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsLifecycleFixture(t)
	fixture.stubGuide()
	updated := &models.Step{
		ID: fixture.step.ID, GuideID: fixture.guide.ID, Type: models.StepTypeCanvas,
		CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader},
		MediaAssets:   []*models.MediaAsset{fixture.asset},
	}
	fixture.steps.On("GetByID", mock.Anything, fixture.step.ID.String()).Return(fixture.step, nil).Once()
	fixture.steps.On("Update", mock.Anything, mock.Anything).Return(updated, nil).Once()
	fixture.media.On("DeleteByStepID", mock.Anything, fixture.step.ID.String()).Return(nil, assert.AnError).Once()

	// WHEN
	_, err := fixture.service.Update(context.Background(), fixture.actor, fixture.step.ID.String(), &types.UpdateStepRequest{Type: new(models.StepTypeCanvas)})

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []events.HookEvent{events.HookStepUpdated}, fixture.recorder.Names())
}

func TestStepsService_Duplicate_EmitsDuplicateAndCopiedMedia(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		hookErr error
	}{
		{name: "emits each event once"},
		{name: "succeeds when the observers fail", hookErr: assert.AnError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsLifecycleFixture(t)
			fixture.recorder.Err = tc.hookErr
			fixture.stubGuide()
			copied := &models.MediaAsset{ID: uuid.New(), StepID: uuid.New(), StoragePath: "uploads/guides/g/steps/n/1.webp"}
			duplicate := &models.Step{ID: copied.StepID, GuideID: fixture.guide.ID, MediaAssets: []*models.MediaAsset{copied}}
			fixture.step.MediaAssets = []*models.MediaAsset{fixture.asset}
			fixture.steps.On("GetByID", mock.Anything, fixture.step.ID.String()).Return(fixture.step, nil).Once()
			var created *types.CreateStepDTO
			fixture.steps.On("Create", mock.Anything, mock.Anything).
				Run(func(args mock.Arguments) {
					created = args.Get(1).(*types.CreateStepDTO)
				}).
				Return(duplicate, nil).
				Once()

			// WHEN
			step, err := fixture.service.Duplicate(context.Background(), fixture.actor, fixture.step.ID.String(), &types.DuplicateStepRequest{})

			// THEN
			require.NoError(t, err)
			require.NotNil(t, step)
			require.NotNil(t, created)
			require.Len(t, created.MediaAssets, 1)
			assert.Equal(t, []string{created.MediaAssets[0].StoragePath}, fixture.copiedTo)
			assert.NotEqual(t, fixture.asset.StoragePath, created.MediaAssets[0].StoragePath)
			assert.Equal(t, []events.HookEvent{events.HookStepDuplicated, events.HookMediaAssetCreated}, fixture.recorder.Names())
			event, ok := fixture.recorder.Events()[0].Payload.(types.StepEvent)
			require.True(t, ok)
			require.Len(t, event.Step.MediaAssets, 1)
			assert.Equal(t, copied.StoragePath, event.Step.MediaAssets[0].StoragePath)
		})
	}
}

func TestStepsService_Reorder_Hooks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		targetInList bool
		spelling     func(uuid.UUID) string
		wantNames    []events.HookEvent
	}{
		{name: "emits the order committed by the reorder with media", targetInList: true, spelling: uuid.UUID.String, wantNames: []events.HookEvent{events.HookStepReordered}},
		{name: "emits for a target spelled without hyphens", targetInList: true, spelling: func(id uuid.UUID) string { return strings.ReplaceAll(id.String(), "-", "") }, wantNames: []events.HookEvent{events.HookStepReordered}},
		{name: "does not emit when the target is not in the guide", spelling: uuid.UUID.String, wantNames: []events.HookEvent{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsLifecycleFixture(t)
			other := &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, SortOrder: "a1", MediaAssets: []*models.MediaAsset{fixture.asset}}
			targetID := uuid.New()
			if tc.targetInList {
				targetID = fixture.step.ID
				fixture.guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil).Once()
			}
			fixture.steps.On("Reorder", mock.Anything, fixture.guide.ID.String(), targetID.String(), mock.Anything, mock.Anything).
				Return([]*models.Step{other, fixture.step}, nil).
				Once()

			// WHEN
			reordered, err := fixture.service.Reorder(context.Background(), fixture.actor, fixture.guide.ID.String(), tc.spelling(targetID), nil, nil)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantNames, fixture.recorder.Names())
			require.Len(t, reordered, 2)
			assert.Empty(t, reordered[0].MediaAssets)
			if !tc.targetInList {
				return
			}
			event, ok := fixture.recorder.Events()[0].Payload.(types.StepsReorderedEvent)
			require.True(t, ok)
			require.Len(t, event.Steps, 2)
			assert.Equal(t, other.ID, event.Steps[0].ID)
			assert.Len(t, event.Steps[0].MediaAssets, 1)
		})
	}
}

func TestStepsService_Create_RetryEmitsNothing(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsLifecycleFixture(t)
	fixture.stubGuide()
	clientID := uuid.NewString()
	fixture.steps.On("GetByClientID", mock.Anything, clientID).Return(fixture.step, nil).Once()

	// WHEN
	step, err := fixture.service.Create(context.Background(), fixture.actor, &types.CreateStepRequest{
		GuideID: fixture.guide.ID, Type: fixture.step.Type, ClientStepID: &clientID,
	})

	// THEN
	require.NoError(t, err)
	assert.Same(t, fixture.step, step)
	assert.Empty(t, fixture.recorder.Events())
}
