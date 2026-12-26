package guides_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/usecases"
)

type guideHandlerFixture struct {
	useCase interfaces.GuidesUseCase
	guides  *tests.MockGuidesService
	starred *tests.MockStarredGuidesService
	authz   *tests.MockAuthorizationService
}

func newGuideHandlerFixture(t *testing.T) *guideHandlerFixture {
	t.Helper()

	fixture := &guideHandlerFixture{
		guides:  new(tests.MockGuidesService),
		starred: new(tests.MockStarredGuidesService),
		authz:   new(tests.MockAuthorizationService),
	}
	fixture.useCase = usecases.NewGuidesUseCase(fixture.authz, fixture.guides, fixture.starred, nil)
	t.Cleanup(func() {
		fixture.guides.AssertExpectations(t)
		fixture.starred.AssertExpectations(t)
		fixture.authz.AssertExpectations(t)
	})

	return fixture
}

func newTestGuide(title string, status models.GuideStatus) *models.Guide {
	return &models.Guide{
		ID:        uuid.New(),
		TeamID:    uuid.New(),
		CreatorID: new(tests.NewTestActor().ID),
		Title:     title,
		Status:    status,
	}
}

func (f *guideHandlerFixture) expectGetGuide(guide *models.Guide, err error) {
	call := f.guides.On("GetByID", mock.Anything, guide.ID.String())
	if err != nil {
		call.Return(nil, err).Once()
		return
	}
	call.Return(guide, nil).Once()
}

func (f *guideHandlerFixture) expectGetUnfilteredGuide(guide *models.Guide, err error) {
	call := f.guides.On("GetByIDUnfiltered", mock.Anything, guide.ID.String())
	if err != nil {
		call.Return(nil, err).Once()
		return
	}
	call.Return(guide, nil).Once()
}

func (f *guideHandlerFixture) expectAuthorization(method string, guide *models.Guide, err error) {
	f.authz.On(method, mock.Anything, tests.NewTestActor(), guide.TeamID.String(), guide).Return(err).Once()
}
