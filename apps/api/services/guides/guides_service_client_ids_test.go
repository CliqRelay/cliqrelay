package guides_test

import (
	"cmp"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

func (f *guidesFixture) clientRequest(clientGuideID string) *types.CreateGuideRequest {
	return &types.CreateGuideRequest{
		TeamID:        f.teamID,
		Title:         "Recorded Guide",
		Description:   new("Captured from the extension"),
		ClientGuideID: &clientGuideID,
		Metadata:      map[string]any{"source": "extension"},
	}
}

func (f *guidesFixture) guideCreatedFrom(request *types.CreateGuideRequest) *models.Guide {
	return &models.Guide{
		ID:            uuid.New(),
		TeamID:        f.teamID,
		CreatorID:     new(f.actor.ID),
		Title:         request.Title,
		Description:   request.Description,
		ClientGuideID: request.ClientGuideID,
		Status:        models.StatusDraft,
		Metadata:      request.Metadata,
	}
}

func (f *guidesFixture) expectGetByClientID(clientGuideID string, guide *models.Guide, err error) {
	f.guides.On("GetByClientID", mock.Anything, clientGuideID).Return(guide, err).Once()
}

func TestGuidesService_CreateWithClientGuideID_ExistingGuide(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		title     string
		creator   string
		metadata  map[string]any
		deletedAt *time.Time
		wantErrs  []error
	}{
		{name: "replays the existing guide without emitting"},
		{name: "conflicts when the title changed", title: "Different title", wantErrs: []error{constants.ErrClientIDConflict}},
		{name: "conflicts when the metadata changed", metadata: map[string]any{"source": "web"}, wantErrs: []error{constants.ErrClientIDConflict}},
		{name: "replays when only the logo changed after create", metadata: map[string]any{"source": "extension", "logo": map[string]any{"url": "https://example.com/f.png"}}},
		{name: "conflicts when the client id belongs to another user", creator: "another-user", wantErrs: []error{constants.ErrClientIDConflict}},
		{name: "reports a deleted guide", deletedAt: new(time.Now()), wantErrs: []error{constants.ErrClientIDConflict, constants.ErrGuideDeleted}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			clientID := uuid.NewString()
			request := fixture.clientRequest(clientID)
			existing := fixture.guideCreatedFrom(request)
			existing.Title = cmp.Or(tc.title, existing.Title)
			existing.CreatorID = new(cmp.Or(tc.creator, fixture.actor.ID))
			existing.DeletedAt = tc.deletedAt
			if tc.metadata != nil {
				existing.Metadata = tc.metadata
			}
			fixture.expectGetByClientID(clientID, existing, nil)

			// WHEN
			guide, err := fixture.service.Create(context.Background(), fixture.actor, testTeamID, request)

			// THEN
			assert.Empty(t, fixture.recorder.Events())
			if tc.wantErrs != nil {
				for _, wantErr := range tc.wantErrs {
					assert.ErrorIs(t, err, wantErr)
				}
				assert.Nil(t, guide)
				return
			}
			require.NoError(t, err)
			assert.Same(t, existing, guide)
		})
	}
}

func TestGuidesService_CreateWithClientGuideID_LostRace(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		winner  bool
		readErr error
		wantErr error
	}{
		{name: "returns the winner", winner: true},
		{name: "conflicts when the winner cannot be read back", wantErr: constants.ErrClientIDConflict},
		{name: "propagates a failure reading the winner", readErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			clientID := uuid.NewString()
			request := fixture.clientRequest(clientID)
			var winner *models.Guide
			if tc.winner {
				winner = fixture.guideCreatedFrom(request)
			}
			fixture.expectGetByClientID(clientID, nil, nil)
			fixture.expectLock(nil)
			fixture.guides.On("Create", mock.Anything, &types.CreateGuideDTO{
				TeamID:        fixture.teamID,
				CreatorID:     new(fixture.actor.ID),
				Title:         request.Title,
				Description:   request.Description,
				ClientGuideID: request.ClientGuideID,
				Metadata:      request.Metadata,
			}).Return(nil, constants.ErrDuplicateClientID).Once()
			fixture.expectGetByClientID(clientID, winner, tc.readErr)

			// WHEN
			guide, err := fixture.service.Create(context.Background(), fixture.actor, testTeamID, request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, winner, guide)
			assert.Empty(t, fixture.recorder.Events())
		})
	}
}
