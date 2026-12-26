package guides_test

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
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

const testTeamID = "00000000-0000-0000-0000-000000000001"

type guidesFixture struct {
	service  *guidesservice.GuidesService
	guides   *tests.MockGuidesRepository
	steps    *tests.MockStepsRepository
	recorder *tests.HookRecorder
	hooks    *interfaces.GuideHooks
	redis    *redis.Client
	actor    *authulamodels.Actor
	teamID   uuid.UUID
	guide    *models.Guide
	secondID uuid.UUID
}

func newGuidesFixture(t *testing.T) *guidesFixture {
	t.Helper()

	teamID := uuid.MustParse(testTeamID)
	recorder := &tests.HookRecorder{}
	fixture := &guidesFixture{
		guides:   new(tests.MockGuidesRepository),
		steps:    new(tests.MockStepsRepository),
		recorder: recorder,
		hooks:    recorder.GuideHooks(),
		redis:    tests.NewTestRedisClient(t),
		actor:    tests.NewTestActor(),
		teamID:   teamID,
		guide:    &models.Guide{ID: uuid.New(), TeamID: teamID, Title: "Guide", Status: models.StatusDraft},
		secondID: uuid.New(),
	}
	fixture.service = guidesservice.NewGuidesService(fixture.guides, nil, fixture.steps, fixture.redis, fixture.hooks, recorder.StepHooks())
	t.Cleanup(func() {
		fixture.guides.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
	})

	return fixture
}

func (f *guidesFixture) expectGetByID(guide *models.Guide, err error) {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(guide, err).Once()
}

func (f *guidesFixture) expectLock(err error) *mock.Call {
	return f.guides.On("LockOrganizationForUpdate", mock.Anything, f.teamID).Return(err).Once()
}

func (f *guidesFixture) expectDurationRecalculation(steps []*models.Step) {
	f.steps.On("GetByGuideID", mock.Anything, f.guide.ID.String()).Return(steps, nil).Once()
	f.guides.On("UpdateDuration", mock.Anything, f.guide.ID.String(), models.CalculateSyntheticDuration(steps)).Return(f.guide, nil).Once()
}

func (f *guidesFixture) bulkInput() []string {
	return []string{f.guide.ID.String(), f.secondID.String()}
}

func (f *guidesFixture) bulkIDs() []uuid.UUID {
	return []uuid.UUID{f.guide.ID, f.secondID}
}

func (f *guidesFixture) change() types.ChangeContext {
	return types.ChangeContext{ActorID: f.actor.ID, TeamID: f.teamID}
}

func (f *guidesFixture) deletedEvent() types.GuideDeletedEvent {
	return types.GuideDeletedEvent{GuideID: f.guide.ID, TeamID: f.teamID}
}

func (f *guidesFixture) queuedPurges(t *testing.T) []string {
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
