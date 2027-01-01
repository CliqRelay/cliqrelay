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

func TestStepsUseCase_SummarizeStep(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		malformedID  bool
		stepErr      error
		guideErr     error
		authzErr     error
		guideDeleted bool
		wantErr      error
	}{
		{name: "denies before summarizer call when actor cannot edit guide", authzErr: constants.ErrGuideEditDenied, wantErr: constants.ErrGuideEditDenied},
		{name: "rejects malformed id before db", malformedID: true, wantErr: constants.ErrInvalidStepID},
		{name: "returns step lookup error", stepErr: assert.AnError, wantErr: assert.AnError},
		{name: "returns guide lookup error", guideErr: assert.AnError, wantErr: assert.AnError},
		{name: "returns error for deleted guide", guideDeleted: true, wantErr: constants.ErrGuideDeleted},
		{name: "returns error for missing step", stepErr: constants.ErrStepNotFound, wantErr: constants.ErrStepNotFound},
		{name: "delegates to service when allowed"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsUseCaseFixture(t)
			guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
			if tc.guideDeleted {
				guide.DeletedAt = new(time.Now())
			}
			step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
			stepID := step.ID.String()
			expected := &types.SummarizeStepResult{VisionUsed: false, Output: types.StepSummaryOutput{Title: "T", Summary: "S"}}
			if tc.malformedID {
				stepID = "not-a-uuid"
			} else if tc.stepErr != nil {
				fixture.steps.On("GetByIDWithoutMedia", mock.Anything, stepID).Return(nil, tc.stepErr).Once()
			} else {
				fixture.steps.On("GetByIDWithoutMedia", mock.Anything, stepID).Return(step, nil).Once()
				if tc.guideErr != nil {
					fixture.guides.On("GetByIDUnfiltered", mock.Anything, guide.ID.String()).Return(nil, tc.guideErr).Once()
				} else {
					fixture.expectEditAccess(guide, tc.authzErr)
					if tc.wantErr == nil {
						fixture.steps.On("SummarizeStep", mock.Anything, step, guide.Title).Return(expected, nil).Once()
					}
				}
			}

			// WHEN
			result, err := fixture.useCase.SummarizeStep(context.Background(), tests.NewTestActor(), stepID)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, result)
				return
			}
			require.NoError(t, err)
			assert.Same(t, expected, result)
		})
	}
}
