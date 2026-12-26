package guides_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestGuidesService_Delete_EmitsIdentifiers(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)
	fixture.expectGetByID(fixture.guide, nil)
	fixture.guides.On("Delete", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil).Once()

	// WHEN
	_, err := fixture.service.Delete(context.Background(), fixture.actor, fixture.guide.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, []tests.HookEvent{{Name: events.HookGuideDeleted, Change: fixture.change(), Payload: fixture.deletedEvent()}}, fixture.recorder.Events())
}

func TestGuidesService_PermanentlyDelete_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		marked    bool
		wantNames []events.HookEvent
	}{
		{name: "emits when this request marks the guide", marked: true, wantNames: []events.HookEvent{events.HookGuidePermanentlyDeleted}},
		{name: "does not emit when the guide was already marked", wantNames: []events.HookEvent{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			fixture.expectGetByID(fixture.guide, nil)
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

	testCases := []struct {
		name       string
		method     string
		eventName  events.HookEvent
		affected   bool
		wantResult int64
	}{
		{name: "bulk delete", method: "BulkDelete", eventName: events.HookGuideBulkDeleted, affected: true, wantResult: 1},
		{name: "bulk permanent delete", method: "BulkPermanentlyDelete", eventName: events.HookGuideBulkPermanentlyDeleted, affected: true, wantResult: 1},
		{name: "bulk delete with nothing affected", method: "BulkDelete"},
		{name: "bulk permanent delete with nothing affected", method: "BulkPermanentlyDelete"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			affected := []uuid.UUID{}
			want := []tests.HookEvent(nil)
			if tc.affected {
				affected = append(affected, fixture.guide.ID)
				want = []tests.HookEvent{{Name: tc.eventName, Change: fixture.change(), Payload: []types.GuideDeletedEvent{fixture.deletedEvent()}}}
			}
			if tc.method == "BulkPermanentlyDelete" {
				fixture.guides.On("GetMarkedForPurge", mock.Anything, fixture.bulkIDs(), fixture.teamID, fixture.actor.ID, false).Return([]uuid.UUID{}, nil).Once()
			}
			fixture.guides.On(tc.method, mock.Anything, fixture.bulkIDs(), fixture.teamID, fixture.actor.ID, false).Return(affected, nil).Once()
			bulkMethod := map[string]func(context.Context, []string, string, string, bool) (int64, error){
				"BulkDelete":            fixture.service.BulkDelete,
				"BulkPermanentlyDelete": fixture.service.BulkPermanentlyDelete,
			}[tc.method]

			// WHEN
			count, err := bulkMethod(context.Background(), fixture.bulkInput(), testTeamID, fixture.actor.ID, false)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantResult, count)
			assert.Equal(t, want, fixture.recorder.Events())
		})
	}
}

func TestGuidesService_BulkPermanentlyDelete_RequeuesPendingPurges(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		newlyAffected bool
		wantCount     int64
		wantNames     []events.HookEvent
	}{
		{name: "requeues a pending purge without counting it again", wantNames: []events.HookEvent{}},
		{name: "queues pending and newly marked guides", newlyAffected: true, wantCount: 1, wantNames: []events.HookEvent{events.HookGuideBulkPermanentlyDeleted}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			marked := []uuid.UUID{}
			wantQueued := []string{fixture.secondID.String()}
			if tc.newlyAffected {
				marked = append(marked, fixture.guide.ID)
				wantQueued = append(wantQueued, fixture.guide.ID.String())
			}
			mark := fixture.guides.On("BulkPermanentlyDelete", mock.Anything, fixture.bulkIDs(), fixture.teamID, fixture.actor.ID, false).
				Return(marked, nil).
				Once()
			fixture.guides.On("GetMarkedForPurge", mock.Anything, fixture.bulkIDs(), fixture.teamID, fixture.actor.ID, false).
				Return(append([]uuid.UUID{fixture.secondID}, marked...), nil).
				NotBefore(mark).
				Once()

			// WHEN
			count, err := fixture.service.BulkPermanentlyDelete(context.Background(), fixture.bulkInput(), testTeamID, fixture.actor.ID, false)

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
	fixture := newGuidesFixture(t)
	fixture.guides.On("BulkPermanentlyDelete", mock.Anything, fixture.bulkIDs(), fixture.teamID, fixture.actor.ID, false).
		Return(nil, assert.AnError).
		Once()

	// WHEN
	count, err := fixture.service.BulkPermanentlyDelete(context.Background(), fixture.bulkInput(), testTeamID, fixture.actor.ID, false)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Zero(t, count)
	assert.Empty(t, fixture.recorder.Events())
	assert.Empty(t, fixture.queuedPurges(t))
}

func TestGuidesService_BulkRestore_EmitsRestoredSnapshots(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)
	fixture.guides.On("LockOrganizationForUpdate", mock.Anything, fixture.teamID).Return(nil).Once()
	fixture.guides.On("BulkRestore", mock.Anything, fixture.bulkIDs(), fixture.teamID, fixture.actor.ID, false).
		Return([]*models.Guide{fixture.guide}, nil).
		Once()

	// WHEN
	count, err := fixture.service.BulkRestore(context.Background(), fixture.bulkInput(), testTeamID, fixture.actor, false)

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

	testCases := []struct {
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

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			fixture.recorder.Err = tc.hookErr
			fixture.expectGetByID(fixture.guide, nil)
			call := fixture.guides.On("Update", mock.Anything, &types.UpdateGuideDTO{ID: fixture.guide.ID, TeamID: fixture.teamID, Title: tc.req.Title}).Once()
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
	fixture := newGuidesFixture(t)
	step := &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, SortOrder: "a0"}
	fixture.guides.On("LockOrganizationForUpdate", mock.Anything, fixture.teamID).Return(nil).Once()
	fixture.guides.On("Create", mock.Anything, &types.CreateGuideDTO{
		TeamID:      fixture.teamID,
		CreatorID:   new(fixture.actor.ID),
		Title:       "Getting Started with CliqRelay",
		Description: new("A sample guide to show you how CliqRelay works"),
	}).Return(fixture.guide, nil).Once()
	fixture.guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil).Times(5)
	belongsToGuide := mock.MatchedBy(func(dto *types.CreateStepDTO) bool { return dto.GuideID == fixture.guide.ID })
	fixture.steps.On("Create", mock.Anything, belongsToGuide).Return(step, nil).Times(5)
	fixture.expectDurationRecalculation([]*models.Step{step})

	// WHEN
	guideID, err := fixture.service.CreateDemoGuide(context.Background(), fixture.actor, testTeamID)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, fixture.guide.ID.String(), guideID)
	assert.Equal(t, []events.HookEvent{events.HookGuideCreated, events.HookStepCreated, events.HookStepCreated, events.HookStepCreated, events.HookStepCreated, events.HookStepCreated}, fixture.recorder.Names())
	for _, event := range fixture.recorder.Events() {
		assert.Equal(t, fixture.change(), event.Change)
	}
}
