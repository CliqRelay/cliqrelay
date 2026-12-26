package steps_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/usecases"
)

type stepHandlerFixture struct {
	useCase interfaces.StepsUseCase
	steps   *tests.MockStepsService
	guides  *tests.MockGuidesService
	authz   *tests.MockAuthorizationService
}

func newStepHandlerFixture(t *testing.T) *stepHandlerFixture {
	t.Helper()

	fixture := &stepHandlerFixture{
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

func newTestGuide() *models.Guide {
	return &models.Guide{ID: uuid.New(), TeamID: uuid.New(), CreatorID: new(tests.NewTestActor().ID), Title: "Test Guide", Status: models.StatusDraft}
}

func newTestStep(guideID uuid.UUID) *models.Step {
	return &models.Step{ID: uuid.New(), GuideID: guideID, SortOrder: "a0", Type: models.StepTypeInteraction, Action: new(models.StepActionClick)}
}

// expectGuideAccess registers the guide lookup (method is GetByID or GetByIDUnfiltered)
// and the permission check that follows it.
func (f *stepHandlerFixture) expectGuideAccess(method, permission string, guide *models.Guide, guideErr, authzErr error) {
	call := f.guides.On(method, mock.Anything, guide.ID.String())
	if guideErr != nil {
		call.Return(nil, guideErr).Once()
		return
	}
	call.Return(guide, nil).Once()

	f.authz.On(permission, mock.Anything, tests.NewTestActor(), guide.TeamID.String(), guide).Return(authzErr).Once()
}

// expectStepAccess is expectGuideAccess for handlers addressed by step id.
func (f *stepHandlerFixture) expectStepAccess(permission string, step *models.Step, guide *models.Guide, stepErr, authzErr error) {
	call := f.steps.On("GetByID", mock.Anything, step.ID.String())
	if stepErr != nil {
		call.Return(nil, stepErr).Once()
		return
	}
	call.Return(step, nil).Once()

	f.expectGuideAccess("GetByID", permission, guide, nil, authzErr)
}
