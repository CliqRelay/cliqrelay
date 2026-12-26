package steps_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

// batch returns a request with one step per client step id.
func (f *stepsFixture) batch(clientStepIDs ...string) *types.CreateStepsRequest {
	request := &types.CreateStepsRequest{GuideID: f.guide.ID}
	for _, clientStepID := range clientStepIDs {
		request.Steps = append(request.Steps, types.CreateStepRequest{GuideID: f.guide.ID, Type: models.StepTypeInteraction, ClientStepID: new(clientStepID)})
	}

	return request
}

func (f *stepsFixture) storedStep(sortOrder string) *models.Step {
	return &models.Step{ID: uuid.New(), GuideID: f.guide.ID, Type: models.StepTypeInteraction, SortOrder: sortOrder}
}

func (f *stepsFixture) pendingSteps(clientStepIDs ...string) []*types.CreateStepDTO {
	pending := make([]*types.CreateStepDTO, 0, len(clientStepIDs))
	for _, clientStepID := range clientStepIDs {
		pending = append(pending, &types.CreateStepDTO{GuideID: f.guide.ID, Type: models.StepTypeInteraction, ClientStepID: new(clientStepID)})
	}

	return pending
}

func TestStepsService_CreateBatch(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		exists []bool
	}{
		{name: "creates new steps in request order", exists: []bool{false, false}},
		{name: "reuses every step already created", exists: []bool{true, true}},
		{name: "creates only the steps that do not exist yet", exists: []bool{true, false}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			clientIDs := []string{uuid.NewString(), uuid.NewString()}
			fixture.expectGuide(fixture.guide, nil)
			want := []*models.Step{fixture.storedStep("a0"), fixture.storedStep("a1")}
			var newIDs []string
			var created []*models.Step
			for index, exists := range tc.exists {
				if exists {
					fixture.expectGetByClientID(clientIDs[index], want[index], nil)
					continue
				}
				fixture.expectGetByClientID(clientIDs[index], nil, nil)
				newIDs = append(newIDs, clientIDs[index])
				created = append(created, want[index])
			}
			if len(created) > 0 {
				fixture.steps.On("CreateBatch", mock.Anything, fixture.pendingSteps(newIDs...)).Return(created, nil).Once()
				fixture.expectDurationRecalculation()
			}

			// WHEN
			steps, err := fixture.service.CreateBatch(context.Background(), fixture.actor, fixture.batch(clientIDs...))

			// THEN
			require.NoError(t, err)
			assert.Equal(t, want, steps)
		})
	}
}

func TestStepsService_CreateBatch_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		guideMissing bool
		guideErr     error
		createErr    error
		wantErr      error
	}{
		{name: "reports a missing guide", guideMissing: true, wantErr: constants.ErrGuideNotFound},
		{name: "propagates a guide lookup failure", guideErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a repository failure", createErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			clientID := uuid.NewString()
			if tc.guideMissing || tc.guideErr != nil {
				fixture.expectGuide(nil, tc.guideErr)
			} else {
				fixture.expectGuide(fixture.guide, nil)
				fixture.expectGetByClientID(clientID, nil, nil)
				fixture.steps.On("CreateBatch", mock.Anything, fixture.pendingSteps(clientID)).Return(nil, tc.createErr).Once()
			}

			// WHEN
			steps, err := fixture.service.CreateBatch(context.Background(), fixture.actor, fixture.batch(clientID))

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, steps)
		})
	}
}

func TestStepsService_CreateBatch_LostRace(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		secondWon bool
		wantErr   error
	}{
		{name: "returns the steps created concurrently", secondWon: true},
		{name: "conflicts when a step cannot be read back", wantErr: constants.ErrClientIDConflict},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			clientIDs := []string{uuid.NewString(), uuid.NewString()}
			first, second := fixture.storedStep("a0"), fixture.storedStep("a1")
			if !tc.secondWon {
				second = nil
			}
			fixture.expectGuide(fixture.guide, nil)
			fixture.expectGetByClientID(clientIDs[0], nil, nil)
			fixture.expectGetByClientID(clientIDs[1], nil, nil)
			fixture.steps.On("CreateBatch", mock.Anything, fixture.pendingSteps(clientIDs...)).Return(nil, constants.ErrDuplicateClientID).Once()
			fixture.expectGetByClientID(clientIDs[0], first, nil)
			fixture.expectGetByClientID(clientIDs[1], second, nil)

			// WHEN
			steps, err := fixture.service.CreateBatch(context.Background(), fixture.actor, fixture.batch(clientIDs...))

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			if tc.wantErr != nil {
				assert.Nil(t, steps)
				return
			}
			assert.Equal(t, []*models.Step{first, second}, steps)
		})
	}
}
