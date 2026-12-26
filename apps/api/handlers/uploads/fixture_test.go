package uploads_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/usecases"
)

type uploadHandlerFixture struct {
	useCase interfaces.UploadsUseCase
	uploads *tests.MockUploadsService
	guides  *tests.MockGuidesService
	steps   *tests.MockStepsService
	authz   *tests.MockAuthorizationService
}

func newUploadHandlerFixture(t *testing.T) *uploadHandlerFixture {
	t.Helper()

	fixture := &uploadHandlerFixture{
		uploads: new(tests.MockUploadsService),
		guides:  new(tests.MockGuidesService),
		steps:   new(tests.MockStepsService),
		authz:   new(tests.MockAuthorizationService),
	}
	fixture.useCase = usecases.NewUploadsUseCase(fixture.authz, fixture.uploads, fixture.guides, fixture.steps)
	t.Cleanup(func() {
		fixture.uploads.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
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

func newTestHeaderStep(guideID uuid.UUID) *models.Step {
	return &models.Step{ID: uuid.New(), GuideID: guideID, SortOrder: "a0", Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader}}
}

func (f *uploadHandlerFixture) expectGetStep(stepID string, step *models.Step, err error) {
	f.steps.On("GetByID", mock.Anything, stepID).Return(step, err).Once()
}

func (f *uploadHandlerFixture) expectGuideAccess(guide *models.Guide, guideErr, authzErr error) {
	call := f.guides.On("GetByID", mock.Anything, guide.ID.String())
	if guideErr != nil {
		call.Return(nil, guideErr).Once()
		return
	}
	call.Return(guide, nil).Once()

	f.authz.On("CanEditGuide", mock.Anything, tests.NewTestActor(), guide.TeamID.String(), guide).Return(authzErr).Once()
}
