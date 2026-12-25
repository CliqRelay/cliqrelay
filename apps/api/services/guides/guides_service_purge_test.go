package guides_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	guidesservice "github.com/CliqRelay/cliqrelay/services/guides"
	"github.com/CliqRelay/cliqrelay/tests"
)

func TestGuidesService_BulkPermanentlyDelete_QueuesMarkedGuides(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		newlyMark bool
		readErr   error
		wantCount int64
	}{
		{name: "queues a guide that another request marked first"},
		{name: "queues a guide it marked itself", newlyMark: true, wantCount: 1},
		{name: "queues what it marked when the marked guides cannot be read", newlyMark: true, readErr: assert.AnError, wantCount: 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			repo := new(tests.MockGuidesRepository)
			t.Cleanup(func() { repo.AssertExpectations(t) })
			redisClient := tests.NewTestRedisClient(t)
			service := guidesservice.NewGuidesService(repo, nil, nil, redisClient, nil, nil)
			teamID, guideID, actorID := uuid.New(), uuid.New(), uuid.NewString()
			ids := []uuid.UUID{guideID}
			newlyMarked := []uuid.UUID{}
			if tc.newlyMark {
				newlyMarked = ids
			}
			mark := repo.On("BulkPermanentlyDelete", mock.Anything, ids, teamID, actorID, false).Return(newlyMarked, nil).Once()
			marked := ids
			if tc.readErr != nil {
				marked = nil
			}
			repo.On("GetMarkedForPurge", mock.Anything, ids, teamID, actorID, false).Return(marked, tc.readErr).NotBefore(mark).Once()

			// WHEN
			count, err := service.BulkPermanentlyDelete(context.Background(), []string{guideID.String()}, teamID.String(), actorID, false)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantCount, count)
			assert.Equal(t, []string{guideID.String()}, queuedPurgeIDs(t, redisClient))
		})
	}
}

func queuedPurgeIDs(t *testing.T, redisClient *redis.Client) []string {
	t.Helper()

	entries, err := redisClient.XRange(context.Background(), events.TopicGuides, "-", "+").Result()
	require.NoError(t, err)

	guideIDs := []string{}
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
