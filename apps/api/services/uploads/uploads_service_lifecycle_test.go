package uploads_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func (f *uploadsFixture) expectGuideLookup() {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(f.guide, nil).Once()
}

func TestUploadsService_ReplaceUpload_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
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

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			recorder := &tests.HookRecorder{}
			fixture := newUploadsFixtureWith(t, tests.NewTestRedisClient(t), recorder.MediaAssetHooks())
			request := fixture.replaceRequest()
			removed := []*models.MediaAsset{fixture.asset(fixture.storagePath("100"))}
			fixture.expectGetStep(fixture.step, nil)
			var created *models.MediaAsset
			if tc.createErr == nil {
				created = fixture.asset(request.StoragePath)
				fixture.expectPresignGet(request.StoragePath, tc.presignErr)
				fixture.expectGuideLookup()
				fixture.expectGuideLookup()
			}
			fixture.expectReplacement(request, removed, created, tc.createErr)

			// WHEN
			_, err := fixture.service.ReplaceUpload(context.Background(), fixture.actor, request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantNames, recorder.Names())
			for _, event := range recorder.Events() {
				assert.Equal(t, types.ChangeContext{ActorID: fixture.actor.ID, TeamID: fixture.guide.TeamID}, event.Change)
			}
		})
	}
}

func TestUploadsService_ReplaceUpload_QueuesCleanupBeforeRunningHooks(t *testing.T) {
	t.Parallel()

	// GIVEN
	hooks := &interfaces.MediaAssetHooks{}
	fixture := newUploadsFixtureWith(t, tests.NewTestRedisClient(t), hooks)
	request := fixture.replaceRequest()
	var queued int
	hooks.RegisterAfterDelete(func(context.Context, types.ChangeContext, types.MediaAssetDeletedEvent) error {
		queued = len(fixture.queuedDeletes(t))
		return nil
	})
	fixture.expectGetStep(fixture.step, nil)
	fixture.expectReplacement(request, []*models.MediaAsset{fixture.asset(fixture.storagePath("100"))}, fixture.asset(request.StoragePath), nil)
	fixture.expectGuideLookup()
	fixture.expectPresignGet(request.StoragePath, nil)

	// WHEN
	_, err := fixture.service.ReplaceUpload(context.Background(), fixture.actor, request)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, 1, queued)
}

func TestUploadsService_ReplaceUpload_QueuesCleanupWhenTheRequestIsCancelled(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newUploadsFixture(t)
	request := fixture.replaceRequest()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	fixture.expectGetStep(fixture.step, nil)
	fixture.expectReplacement(request, []*models.MediaAsset{fixture.asset(fixture.storagePath("100"))}, fixture.asset(request.StoragePath), nil).
		Run(func(mock.Arguments) { cancel() })
	fixture.expectPresignGet(request.StoragePath, nil)

	// WHEN
	_, err := fixture.service.ReplaceUpload(ctx, fixture.actor, request)

	// THEN
	require.NoError(t, err)
	assert.Len(t, fixture.queuedDeletes(t), 1)
}
