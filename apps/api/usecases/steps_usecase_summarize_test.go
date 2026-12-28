package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/usecases"
)

type stepsUseCaseFixture struct {
	useCase *usecases.StepsUseCase
	steps   *tests.MockStepsService
	guides  *tests.MockGuidesService
	authz   *tests.MockAuthorizationService
}

func newStepsUseCaseFixture(t *testing.T) *stepsUseCaseFixture {
	t.Helper()

	fixture := &stepsUseCaseFixture{
		steps:  new(tests.MockStepsService),
		guides: new(tests.MockGuidesService),
		authz:  new(tests.MockAuthorizationService),
	}
	fixture.useCase = usecases.NewStepsUseCase(fixture.authz, fixture.steps, fixture.guides)
	t.Cleanup(func() {
		fixture.steps.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
		fixture.authz.AssertExpectations(t)
	})
	return fixture
}

func (f *stepsUseCaseFixture) expectEditAccess(guide *models.Guide, authzErr error) {
	f.guides.On("GetByIDUnfiltered", mock.Anything, guide.ID.String()).Return(guide, nil).Once()
	f.authz.On("CanEditGuide", mock.Anything, tests.NewTestActor(), guide.TeamID.String(), guide).Return(authzErr).Once()
}

func TestStepsUseCase_SummarizeStep_DeniedBeforeSummarizerCall(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	fixture.steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil).Once()
	fixture.expectEditAccess(guide, constants.ErrGuideEditDenied)

	// WHEN
	result, err := fixture.useCase.SummarizeStep(context.Background(), tests.NewTestActor(), step.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideEditDenied)
	assert.Nil(t, result)
	// No SummarizeStep expectation is registered: any call would panic the mock.
}

func TestStepsUseCase_SummarizeStep_MalformedIDRejectedBeforeDB(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	// No mock expectations are registered: any DB or service call would panic.

	// WHEN
	_, err := fixture.useCase.SummarizeStep(context.Background(), tests.NewTestActor(), "not-a-uuid")

	// THEN
	require.ErrorIs(t, err, constants.ErrInvalidStepID)
}

func TestStepsUseCase_SummarizeAllSteps_MalformedIDRejectedBeforeDB(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)

	// WHEN
	_, err := fixture.useCase.SummarizeAllSteps(context.Background(), tests.NewTestActor(), "not-a-uuid")

	// THEN
	require.ErrorIs(t, err, constants.ErrInvalidGuideID)
}

func TestStepsUseCase_SummarizeStep_DeletedGuide(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide", DeletedAt: new(time.Now())}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	fixture.steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil).Once()
	fixture.expectEditAccess(guide, nil)

	// WHEN
	_, err := fixture.useCase.SummarizeStep(context.Background(), tests.NewTestActor(), step.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideDeleted)
}

func TestStepsUseCase_SummarizeStep_MissingStep(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	stepID := uuid.New().String()
	fixture.steps.On("GetByID", mock.Anything, stepID).Return(nil, constants.ErrStepNotFound).Once()

	// WHEN
	_, err := fixture.useCase.SummarizeStep(context.Background(), tests.NewTestActor(), stepID)

	// THEN
	require.ErrorIs(t, err, constants.ErrStepNotFound)
}

func TestStepsUseCase_SummarizeAllSteps_DeniedBeforeSummarizerCall(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
	fixture.expectEditAccess(guide, constants.ErrGuideEditDenied)

	// WHEN
	result, err := fixture.useCase.SummarizeAllSteps(context.Background(), tests.NewTestActor(), guide.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideEditDenied)
	assert.Nil(t, result)
}

func TestStepsUseCase_SummarizeAllSteps_DeletedGuide(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide", DeletedAt: new(time.Now())}
	fixture.expectEditAccess(guide, nil)

	// WHEN
	_, err := fixture.useCase.SummarizeAllSteps(context.Background(), tests.NewTestActor(), guide.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideDeleted)
}

func TestStepsUseCase_SummarizeAllSteps_AllowedDelegatesToService(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
	expected := &types.SummarizeAllStepsResult{
		GuideID:        guide.ID.String(),
		Results:        []*types.StepSummarizeResult{},
		SucceededCount: 0,
		FailedCount:    0,
	}
	fixture.expectEditAccess(guide, nil)
	fixture.steps.On("SummarizeAllSteps", mock.Anything, tests.NewTestActor(), guide.ID.String()).Return(expected, nil).Once()

	// WHEN
	result, err := fixture.useCase.SummarizeAllSteps(context.Background(), tests.NewTestActor(), guide.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Same(t, expected, result)
}

func TestStepsUseCase_SummarizeAllSteps_MissingGuide(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	guideID := uuid.New().String()
	fixture.guides.On("GetByIDUnfiltered", mock.Anything, guideID).Return(nil, constants.ErrGuideNotFound).Once()

	// WHEN
	_, err := fixture.useCase.SummarizeAllSteps(context.Background(), tests.NewTestActor(), guideID)

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideNotFound)
}

func TestStepsUseCase_SummarizeStep_AllowedDelegatesToService(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsUseCaseFixture(t)
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	expected := &types.SummarizeStepResult{VisionUsed: false, Output: types.StepSummaryOutput{Title: "T", Summary: "S"}}
	fixture.steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil).Once()
	fixture.expectEditAccess(guide, nil)
	fixture.steps.On("SummarizeStep", mock.Anything, tests.NewTestActor(), step.ID.String()).Return(expected, nil).Once()

	// WHEN
	result, err := fixture.useCase.SummarizeStep(context.Background(), tests.NewTestActor(), step.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Same(t, expected, result)
}
