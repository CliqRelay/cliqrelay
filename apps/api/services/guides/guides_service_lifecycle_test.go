package guides_test

import (
	"context"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/models"
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

type guidesLifecycleFixture struct {
	service   *guidesservice.GuidesService
	guides    *tests.MockGuidesRepository
	steps     *tests.MockStepsRepository
	recorder  *tests.HookRecorder
	actor     *authulamodels.Actor
	teamID    uuid.UUID
	guide     *models.Guide
	secondID  uuid.UUID
	bulkInput []string
	redis     *redis.Client
}

func newGuidesLifecycleFixture(t *testing.T) *guidesLifecycleFixture {
	t.Helper()

	teamID := uuid.MustParse(hookTestTeamID)
	fixture := &guidesLifecycleFixture{
		guides:   new(tests.MockGuidesRepository),
		steps:    new(tests.MockStepsRepository),
		recorder: &tests.HookRecorder{},
		actor:    &authulamodels.Actor{ID: "user-1"},
		teamID:   teamID,
		guide:    &models.Guide{ID: uuid.New(), TeamID: teamID, Title: "Guide", Status: models.StatusDraft},
		secondID: uuid.New(),
	}
	fixture.redis = tests.NewTestRedisClient(t)
	fixture.bulkInput = []string{fixture.guide.ID.String(), fixture.secondID.String()}
	fixture.service = guidesservice.NewGuidesService(
		fixture.guides, nil, fixture.steps, fixture.redis, fixture.recorder.GuideHooks(), fixture.recorder.StepHooks(),
	)

	t.Cleanup(func() {
		fixture.guides.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
	})

	return fixture
}

func (f *guidesLifecycleFixture) expectGetByID(guide *models.Guide) {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(guide, nil).Once()
}

func (f *guidesLifecycleFixture) change() types.ChangeContext {
	return types.ChangeContext{ActorID: f.actor.ID, TeamID: f.teamID}
}

func (f *guidesLifecycleFixture) deletedEvent() types.GuideDeletedEvent {
	return types.GuideDeletedEvent{GuideID: f.guide.ID, TeamID: f.teamID}
}

func TestGuidesService_Delete_EmitsIdentifiers(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesLifecycleFixture(t)
	fixture.expectGetByID(fixture.guide)
	fixture.guides.On("Delete", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil).Once()

	// WHEN
	_, err := fixture.service.Delete(context.Background(), fixture.actor, fixture.guide.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, []tests.HookEvent{{Name: events.HookGuideDeleted, Change: fixture.change(), Payload: fixture.deletedEvent()}}, fixture.recorder.Events())
}

func TestGuidesService_PermanentlyDelete_Hooks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		marked    bool
		wantNames []events.HookEvent
	}{
		{name: "emits when this request marks the guide", marked: true, wantNames: []events.HookEvent{events.HookGuidePermanentlyDeleted}},
		{name: "does not emit when the guide was already marked", wantNames: []events.HookEvent{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesLifecycleFixture(t)
			fixture.expectGetByID(fixture.guide)
			fixture.guides.On("PermanentlyDelete", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, tc.marked, nil).Once()

			// WHEN
			_, err := fixture.service.PermanentlyDelete(context.Background(), fixture.actor, fixture.guide.ID.String())

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantNames, fixture.recorder.Names())
		})
	}
}

func TestGuidesService_Bulk_EmitsOnlyAffectedGuides(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		method     string
		eventName  events.HookEvent
		affected   bool
		act        func(*guidesLifecycleFixture) (int64, error)
		wantResult int64
	}{
		{
			name: "bulk delete", method: "BulkDelete", eventName: events.HookGuideBulkDeleted, affected: true, wantResult: 1,
			act: func(f *guidesLifecycleFixture) (int64, error) {
				return f.service.BulkDelete(context.Background(), f.bulkInput, hookTestTeamID, f.actor.ID, false)
			},
		},
		{
			name: "bulk permanent delete", method: "BulkPermanentlyDelete", eventName: events.HookGuideBulkPermanentlyDeleted, affected: true, wantResult: 1,
			act: func(f *guidesLifecycleFixture) (int64, error) {
				return f.service.BulkPermanentlyDelete(context.Background(), f.bulkInput, hookTestTeamID, f.actor.ID, false)
			},
		},
		{
			name: "bulk delete with nothing affected", method: "BulkDelete",
			act: func(f *guidesLifecycleFixture) (int64, error) {
				return f.service.BulkDelete(context.Background(), f.bulkInput, hookTestTeamID, f.actor.ID, false)
			},
		},
		{
			name: "bulk permanent delete with nothing affected", method: "BulkPermanentlyDelete",
			act: func(f *guidesLifecycleFixture) (int64, error) {
				return f.service.BulkPermanentlyDelete(context.Background(), f.bulkInput, hookTestTeamID, f.actor.ID, false)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesLifecycleFixture(t)
			affected := []uuid.UUID{}
			if tc.affected {
				affected = append(affected, fixture.guide.ID)
			}
			if tc.method == "BulkPermanentlyDelete" {
				fixture.guides.On("GetMarkedForPurge", mock.Anything, mock.Anything, fixture.teamID, fixture.actor.ID, false).Return([]uuid.UUID{}, nil).Once()
			}
			fixture.guides.On(tc.method, mock.Anything, mock.Anything, fixture.teamID, fixture.actor.ID, false).Return(affected, nil).Once()

			// WHEN
			count, err := tc.act(fixture)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantResult, count)
			want := []tests.HookEvent(nil)
			if tc.affected {
				want = []tests.HookEvent{{Name: tc.eventName, Change: fixture.change(), Payload: []types.GuideDeletedEvent{fixture.deletedEvent()}}}
			}
			assert.Equal(t, want, fixture.recorder.Events())
		})
	}
}

func TestGuidesService_BulkPermanentlyDelete_RequeuesPendingPurges(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		newlyAffected bool
		wantCount     int64
		wantNames     []events.HookEvent
	}{
		{name: "requeues a pending purge without counting it again", wantNames: []events.HookEvent{}},
		{name: "queues pending and newly marked guides", newlyAffected: true, wantCount: 1, wantNames: []events.HookEvent{events.HookGuideBulkPermanentlyDeleted}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesLifecycleFixture(t)
			marked := []uuid.UUID{}
			wantQueued := []string{fixture.secondID.String()}
			if tc.newlyAffected {
				marked = append(marked, fixture.guide.ID)
				wantQueued = append(wantQueued, fixture.guide.ID.String())
			}
			mark := fixture.guides.On("BulkPermanentlyDelete", mock.Anything, mock.Anything, fixture.teamID, fixture.actor.ID, false).
				Return(marked, nil).
				Once()
			fixture.guides.On("GetMarkedForPurge", mock.Anything, mock.Anything, fixture.teamID, fixture.actor.ID, false).
				Return(append([]uuid.UUID{fixture.secondID}, marked...), nil).
				NotBefore(mark).
				Once()

			// WHEN
			count, err := fixture.service.BulkPermanentlyDelete(context.Background(), fixture.bulkInput, hookTestTeamID, fixture.actor.ID, false)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantCount, count)
			assert.Equal(t, tc.wantNames, fixture.recorder.Names())
			assert.Equal(t, wantQueued, fixture.queuedPurges(t))
		})
	}
}

func TestGuidesService_BulkPermanentlyDelete_QueuesNothingWhenMarkingFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesLifecycleFixture(t)
	fixture.guides.On("BulkPermanentlyDelete", mock.Anything, mock.Anything, fixture.teamID, fixture.actor.ID, false).
		Return(nil, assert.AnError).
		Once()

	// WHEN
	count, err := fixture.service.BulkPermanentlyDelete(context.Background(), fixture.bulkInput, hookTestTeamID, fixture.actor.ID, false)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Zero(t, count)
	assert.Empty(t, fixture.recorder.Events())
	assert.Empty(t, fixture.queuedPurges(t))
}

func (f *guidesLifecycleFixture) queuedPurges(t *testing.T) []string {
	t.Helper()

	entries, err := f.redis.XRange(context.Background(), events.TopicGuides, "-", "+").Result()
	require.NoError(t, err)

	guideIDs := make([]string, 0, len(entries))
	for _, entry := range entries {
		raw, ok := entry.Values["payload"].(string)
		require.True(t, ok)
		event, err := events.ReadEvent([]byte(raw))
		require.NoError(t, err)
		var payload events.GuidePurgePayload
		require.NoError(t, event.UnmarshalPayload(&payload))
		guideIDs = append(guideIDs, payload.GuideID)
	}
	return guideIDs
}

func TestGuidesService_BulkRestore_EmitsRestoredSnapshots(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesLifecycleFixture(t)
	fixture.guides.On("LockOrganizationForUpdate", mock.Anything, fixture.teamID).Return(nil).Once()
	fixture.guides.On("BulkRestore", mock.Anything, mock.Anything, fixture.teamID, fixture.actor.ID, false).
		Return([]*models.Guide{fixture.guide}, nil).
		Once()

	// WHEN
	count, err := fixture.service.BulkRestore(context.Background(), fixture.bulkInput, hookTestTeamID, fixture.actor, false)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	recorded := fixture.recorder.Events()
	require.Len(t, recorded, 1)
	assert.Equal(t, fixture.change(), recorded[0].Change)
	restored, ok := recorded[0].Payload.([]types.GuideSnapshot)
	require.True(t, ok)
	require.Len(t, restored, 1)
	assert.Equal(t, fixture.guide.ID, restored[0].ID)
}

func TestGuidesService_Update_Hooks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		req       *types.UpdateGuideRequest
		updateErr error
		hookErr   error
		wantNames []events.HookEvent
		wantErr   error
	}{
		{name: "emits the committed guide", req: &types.UpdateGuideRequest{Title: new("New")}, wantNames: []events.HookEvent{events.HookGuideUpdated}},
		{name: "succeeds when the observer fails", req: &types.UpdateGuideRequest{Title: new("New")}, hookErr: assert.AnError, wantNames: []events.HookEvent{events.HookGuideUpdated}},
		{name: "does not emit when the request changes nothing", req: &types.UpdateGuideRequest{}, wantNames: []events.HookEvent{}},
		{name: "does not emit when the write fails", req: &types.UpdateGuideRequest{Title: new("New")}, updateErr: assert.AnError, wantNames: []events.HookEvent{}, wantErr: assert.AnError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesLifecycleFixture(t)
			fixture.recorder.Err = tc.hookErr
			fixture.expectGetByID(fixture.guide)
			call := fixture.guides.On("Update", mock.Anything, mock.Anything).Once()
			if tc.updateErr != nil {
				call.Return(nil, tc.updateErr)
			} else {
				call.Return(fixture.guide, nil)
			}

			// WHEN
			_, err := fixture.service.Update(context.Background(), fixture.actor, fixture.guide.ID.String(), tc.req)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantNames, fixture.recorder.Names())
		})
	}
}

func TestGuidesService_CreateDemoGuide_EmitsGuideAndStepEvents(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesLifecycleFixture(t)
	step := &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, SortOrder: "a0"}
	fixture.guides.On("LockOrganizationForUpdate", mock.Anything, fixture.teamID).Return(nil).Once()
	fixture.guides.On("Create", mock.Anything, mock.Anything).Return(fixture.guide, nil).Once()
	fixture.guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil).Times(5)
	fixture.steps.On("Create", mock.Anything, mock.Anything).Return(step, nil).Times(5)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return([]*models.Step{step}, nil).Once()
	fixture.guides.On("UpdateDuration", mock.Anything, fixture.guide.ID.String(), mock.Anything).Return(fixture.guide, nil).Once()

	// WHEN
	guideID, err := fixture.service.CreateDemoGuide(context.Background(), fixture.actor, hookTestTeamID)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, fixture.guide.ID.String(), guideID)
	assert.Equal(t, []events.HookEvent{events.HookGuideCreated, events.HookStepCreated, events.HookStepCreated, events.HookStepCreated, events.HookStepCreated, events.HookStepCreated}, fixture.recorder.Names())
	for _, event := range fixture.recorder.Events() {
		assert.Equal(t, fixture.change(), event.Change)
	}
}

func TestGuidesService_Create_RetryEmitsNothing(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesLifecycleFixture(t)
	clientID := uuid.NewString()
	fixture.guide.CreatorID = &fixture.actor.ID
	fixture.guides.On("GetByClientID", mock.Anything, clientID).Return(fixture.guide, nil).Once()

	// WHEN
	guide, err := fixture.service.Create(context.Background(), fixture.actor, hookTestTeamID, &types.CreateGuideRequest{
		Title: fixture.guide.Title, ClientGuideID: &clientID,
	})

	// THEN
	require.NoError(t, err)
	assert.Same(t, fixture.guide, guide)
	assert.Empty(t, fixture.recorder.Events())
}
