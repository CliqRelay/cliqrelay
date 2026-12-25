package steps_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

type recordedStepsFixture struct {
	*stepsFixture
	recorder   *tests.HookRecorder
	mediaHooks *interfaces.MediaAssetHooks
	asset      *models.MediaAsset
}

func newRecordedStepsFixture(t *testing.T) *recordedStepsFixture {
	t.Helper()

	recorder := &tests.HookRecorder{}
	mediaHooks := recorder.MediaAssetHooks()
	base := newStepsFixtureWith(t, tests.NewTestRedisClient(t), recorder.StepHooks(), mediaHooks)

	return &recordedStepsFixture{stepsFixture: base, recorder: recorder, mediaHooks: mediaHooks, asset: base.mediaAsset("1")}
}

func (f *recordedStepsFixture) mediaDeletedEvent() types.MediaAssetDeletedEvent {
	return types.MediaAssetDeletedEvent{MediaAssetID: f.asset.ID, StepID: f.step.ID, GuideID: f.guide.ID, TeamID: f.guide.TeamID}
}

// expectDelete registers a delete of the fixture step and its media asset.
func (f *recordedStepsFixture) expectDelete(err error) *mock.Call {
	f.expectGetStep(f.step, nil)
	f.media.On("GetByStepID", mock.Anything, f.step.ID.String()).Return([]*models.MediaAsset{f.asset}, nil).Once()

	return f.steps.On("Delete", mock.Anything, f.step.ID.String()).Return(err).Once()
}

// expectHeaderUpdate registers an update that turns the step into a header, which cannot hold media.
func (f *recordedStepsFixture) expectHeaderUpdate() *types.UpdateStepRequest {
	updated := &models.Step{
		ID: f.step.ID, GuideID: f.guide.ID, Type: models.StepTypeCanvas,
		CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader},
		MediaAssets:   []*models.MediaAsset{f.asset},
	}
	request := &types.UpdateStepRequest{Type: new(models.StepTypeCanvas)}
	f.expectGetStep(f.step, nil)
	f.steps.On("Update", mock.Anything, &types.UpdateStepDTO{ID: f.step.ID, Type: request.Type}).Return(updated, nil).Once()
	f.expectDurationRecalculation()

	return request
}

func TestStepsService_Delete_EmitsStepAndCascadedMedia(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRecordedStepsFixture(t)
	fixture.expectDelete(nil)
	fixture.expectDurationRecalculation()
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGuide(fixture.guide, nil)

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
	fixture := newRecordedStepsFixture(t)
	fixture.expectDelete(nil)
	fixture.expectDurationRecalculation()
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGuide(fixture.guide, nil)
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
	fixture := newRecordedStepsFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	fixture.expectDelete(nil).Run(func(mock.Arguments) { cancel() })
	fixture.expectDurationRecalculation()
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGuide(fixture.guide, nil)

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
	fixture := newRecordedStepsFixture(t)
	fixture.expectDelete(assert.AnError)

	// WHEN
	err := fixture.service.Delete(context.Background(), fixture.actor, fixture.step.ID.String())

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Empty(t, fixture.recorder.Events())
}

func TestStepsService_Update_EmitsMediaRemovedByTheChange(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRecordedStepsFixture(t)
	request := fixture.expectHeaderUpdate()
	fixture.media.On("DeleteByStepID", mock.Anything, fixture.step.ID.String()).Return([]*models.MediaAsset{fixture.asset}, nil).Once()
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGuide(fixture.guide, nil)

	// WHEN
	_, err := fixture.service.Update(context.Background(), fixture.actor, fixture.step.ID.String(), request)

	// THEN
	require.NoError(t, err)
	require.Equal(t, []events.HookEvent{events.HookStepUpdated, events.HookMediaAssetDeleted}, fixture.recorder.Names())
	event, ok := fixture.recorder.Events()[0].Payload.(types.StepEvent)
	require.True(t, ok)
	assert.Equal(t, types.GuideRef{ID: fixture.guide.ID, Title: fixture.guide.Title}, event.Guide)
	assert.Empty(t, event.Step.MediaAssets)
	assert.Equal(t, fixture.mediaDeletedEvent(), fixture.recorder.Events()[1].Payload)
}

func TestStepsService_Update_EmitsCommittedStepWhenMediaCleanupFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRecordedStepsFixture(t)
	request := fixture.expectHeaderUpdate()
	fixture.media.On("DeleteByStepID", mock.Anything, fixture.step.ID.String()).Return(nil, assert.AnError).Once()
	fixture.expectGuide(fixture.guide, nil)

	// WHEN
	_, err := fixture.service.Update(context.Background(), fixture.actor, fixture.step.ID.String(), request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []events.HookEvent{events.HookStepUpdated}, fixture.recorder.Names())
}

func TestStepsService_Duplicate_EmitsDuplicateAndCopiedMedia(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		hookErr error
	}{
		{name: "emits each event once"},
		{name: "succeeds when the observers fail", hookErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newRecordedStepsFixture(t)
			fixture.recorder.Err = tc.hookErr
			copied := &models.MediaAsset{ID: uuid.New(), StepID: uuid.New(), StoragePath: "uploads/guides/g/steps/n/1.webp"}
			duplicate := &models.Step{ID: copied.StepID, GuideID: fixture.guide.ID, MediaAssets: []*models.MediaAsset{copied}}
			fixture.step.MediaAssets = []*models.MediaAsset{fixture.asset}
			fixture.expectGetStep(fixture.step, nil)
			var copiedTo []string
			fixture.expectCopy(fixture.asset.StoragePath, &copiedTo, nil)
			var written *types.CreateStepDTO
			fixture.expectDuplicateWrite(&written, duplicate, nil)
			fixture.expectDurationRecalculation()
			fixture.expectPresign(copied.StoragePath, "https://cdn/asset")
			fixture.expectGuide(fixture.guide, nil)
			fixture.expectGuide(fixture.guide, nil)

			// WHEN
			step, err := fixture.service.Duplicate(context.Background(), fixture.actor, fixture.step.ID.String(), &types.DuplicateStepRequest{})

			// THEN
			require.NoError(t, err)
			require.NotNil(t, step)
			require.NotNil(t, written)
			require.Len(t, written.MediaAssets, 1)
			assert.Equal(t, []string{written.MediaAssets[0].StoragePath}, copiedTo)
			assert.NotEqual(t, fixture.asset.StoragePath, written.MediaAssets[0].StoragePath)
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

	testCases := []struct {
		name         string
		targetInList bool
		unhyphenated bool
		wantNames    []events.HookEvent
	}{
		{name: "emits the order committed by the reorder with media", targetInList: true, wantNames: []events.HookEvent{events.HookStepReordered}},
		{name: "emits for a target spelled without hyphens", targetInList: true, unhyphenated: true, wantNames: []events.HookEvent{events.HookStepReordered}},
		{name: "does not emit when the target is not in the guide", wantNames: []events.HookEvent{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newRecordedStepsFixture(t)
			other := &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, SortOrder: "a1", MediaAssets: []*models.MediaAsset{fixture.asset}}
			targetID := uuid.New()
			if tc.targetInList {
				targetID = fixture.step.ID
				fixture.expectGuide(fixture.guide, nil)
			}
			fixture.steps.On("Reorder", mock.Anything, fixture.guide.ID.String(), targetID.String(), (*string)(nil), (*string)(nil)).
				Return([]*models.Step{other, fixture.step}, nil).
				Once()

			requestedID := targetID.String()
			if tc.unhyphenated {
				requestedID = strings.ReplaceAll(requestedID, "-", "")
			}

			// WHEN
			reordered, err := fixture.service.Reorder(context.Background(), fixture.actor, fixture.guide.ID.String(), requestedID, nil, nil)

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
	fixture := newRecordedStepsFixture(t)
	clientID := uuid.NewString()
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGetByClientID(clientID, fixture.step, nil)

	// WHEN
	step, err := fixture.service.Create(context.Background(), fixture.actor, &types.CreateStepRequest{
		GuideID: fixture.guide.ID, Type: fixture.step.Type, ClientStepID: &clientID,
	})

	// THEN
	require.NoError(t, err)
	assert.Same(t, fixture.step, step)
	assert.Empty(t, fixture.recorder.Events())
}
