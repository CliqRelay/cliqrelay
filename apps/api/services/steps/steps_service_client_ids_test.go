package steps_test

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

func (f *stepsFixture) clientRequest(clientStepID string) *types.CreateStepRequest {
	return &types.CreateStepRequest{
		GuideID:           f.guide.ID,
		Type:              models.StepTypeInteraction,
		Action:            new(models.StepActionClick),
		ActionText:        new("Click Save"),
		URL:               new("https://example.test/settings"),
		InsertAfterStepID: new(uuid.NewString()),
		ClientStepID:      new(clientStepID),
	}
}

func (f *stepsFixture) stepCreatedFrom(request *types.CreateStepRequest) *models.Step {
	return &models.Step{
		ID:           uuid.New(),
		GuideID:      request.GuideID,
		Type:         request.Type,
		Action:       request.Action,
		ActionText:   request.ActionText,
		URL:          request.URL,
		ClientStepID: request.ClientStepID,
		SortOrder:    "a0",
	}
}

func TestStepsService_CreateWithClientStepID_ExistingStep(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		actionText string
		otherGuide bool
		wantErr    error
	}{
		{name: "replays the existing step ignoring the insert anchor"},
		{name: "conflicts when the payload changed", actionText: "Click Cancel", wantErr: constants.ErrClientIDConflict},
		{name: "conflicts when the client id belongs to another guide", otherGuide: true, wantErr: constants.ErrClientIDConflict},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			clientID := uuid.NewString()
			request := fixture.clientRequest(clientID)
			existing := fixture.stepCreatedFrom(request)
			existing.ActionText = new(cmp.Or(tc.actionText, *request.ActionText))
			if tc.otherGuide {
				existing.GuideID = uuid.New()
			}
			fixture.expectGuide(fixture.guide, nil)
			fixture.expectGetByClientID(clientID, existing, nil)

			// WHEN
			step, err := fixture.service.Create(context.Background(), fixture.actor, request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			if tc.wantErr != nil {
				assert.Nil(t, step)
				return
			}
			assert.Same(t, existing, step)
		})
	}
}

func TestStepsService_CreateWithClientStepID_LostRace(t *testing.T) {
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
			fixture := newStepsFixture(t)
			clientID := uuid.NewString()
			request := fixture.clientRequest(clientID)
			var winner *models.Step
			if tc.winner {
				winner = fixture.stepCreatedFrom(request)
			}
			fixture.expectGuide(fixture.guide, nil)
			fixture.expectGetByClientID(clientID, nil, nil)
			fixture.steps.On("Create", mock.Anything, &types.CreateStepDTO{
				GuideID:           fixture.guide.ID,
				Type:              request.Type,
				Action:            request.Action,
				ActionText:        request.ActionText,
				URL:               request.URL,
				InsertAfterStepID: request.InsertAfterStepID,
				ClientStepID:      request.ClientStepID,
			}).Return(nil, constants.ErrDuplicateClientID).Once()
			fixture.expectGetByClientID(clientID, winner, tc.readErr)

			// WHEN
			step, err := fixture.service.Create(context.Background(), fixture.actor, request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, winner, step)
		})
	}
}

func TestStepsService_CreateWithClientStepID_RejectsDeletedGuide(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.guide.DeletedAt = new(time.Now())
	fixture.expectGuide(fixture.guide, nil)

	// WHEN
	step, err := fixture.service.Create(context.Background(), fixture.actor, fixture.clientRequest(uuid.NewString()))

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideDeleted)
	assert.Nil(t, step)
}
