package steps_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestStepsService_Create_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		hookErr error
		wantErr error
	}{
		{name: "runs the before create hook ahead of the write"},
		{name: "does not create when the before create hook fails", hookErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			hooks := &interfaces.StepHooks{}
			fixture := newStepsFixtureWith(t, tests.NewTestRedisClient(t), hooks, nil)
			request := &types.CreateStepRequest{GuideID: fixture.guide.ID}
			var order []string
			var hooked *types.CreateStepRequest
			hooks.RegisterBeforeCreate(func(_ context.Context, req *types.CreateStepRequest) error {
				order, hooked = append(order, "before"), req
				return tc.hookErr
			})
			fixture.expectGuide(fixture.guide, nil)
			wantOrder := []string{"before"}
			if tc.hookErr == nil {
				wantOrder = append(wantOrder, "create")
				fixture.steps.On("Create", mock.Anything, &types.CreateStepDTO{GuideID: fixture.guide.ID}).
					Run(func(mock.Arguments) { order = append(order, "create") }).
					Return(fixture.step, nil).Once()
				fixture.expectDurationRecalculation()
			}

			// WHEN
			step, err := fixture.service.Create(context.Background(), fixture.actor, request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, wantOrder, order)
			assert.Same(t, request, hooked)
			if tc.wantErr != nil {
				assert.Nil(t, step)
				return
			}
			assert.Same(t, fixture.step, step)
		})
	}
}

func TestStepsService_CreateBatch_BeforeCreateHookFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	hooks := &interfaces.StepHooks{}
	fixture := newStepsFixtureWith(t, tests.NewTestRedisClient(t), hooks, nil)
	hooks.RegisterBeforeCreate(func(context.Context, *types.CreateStepRequest) error {
		return assert.AnError
	})
	clientID := uuid.NewString()
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGetByClientID(clientID, nil, nil)

	// WHEN
	steps, err := fixture.service.CreateBatch(context.Background(), fixture.actor, fixture.batch(clientID))

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, steps)
}

func TestStepsService_CreateBatch_AfterCreateHookFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	hooks := &interfaces.StepHooks{}
	fixture := newStepsFixtureWith(t, tests.NewTestRedisClient(t), hooks, nil)
	afterCreateCalls := 0
	hooks.RegisterAfterCreate(func(context.Context, types.ChangeContext, types.StepEvent) error {
		afterCreateCalls++
		return assert.AnError
	})
	clientID := uuid.NewString()
	created := []*models.Step{fixture.storedStep("a0")}
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGetByClientID(clientID, nil, nil)
	fixture.steps.On("CreateBatch", mock.Anything, fixture.pendingSteps(clientID)).Return(created, nil).Once()
	fixture.expectDurationRecalculation()
	fixture.expectGuide(fixture.guide, nil)

	// WHEN
	steps, err := fixture.service.CreateBatch(context.Background(), fixture.actor, fixture.batch(clientID))

	// THEN
	require.NoError(t, err)
	assert.Equal(t, created, steps)
	assert.Equal(t, 1, afterCreateCalls)
}
