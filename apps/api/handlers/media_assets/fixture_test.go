package media_assets_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/usecases"
)

type mediaAssetHandlerFixture struct {
	useCase interfaces.MediaAssetsUseCase
	assets  *tests.MockMediaAssetsService
	steps   *tests.MockStepsService
	guides  *tests.MockGuidesService
	authz   *tests.MockAuthorizationService
}

func newMediaAssetHandlerFixture(t *testing.T) *mediaAssetHandlerFixture {
	t.Helper()

	fixture := &mediaAssetHandlerFixture{
		assets: new(tests.MockMediaAssetsService),
		steps:  new(tests.MockStepsService),
		guides: new(tests.MockGuidesService),
		authz:  new(tests.MockAuthorizationService),
	}
	fixture.useCase = usecases.NewMediaAssetsUseCase(fixture.authz, fixture.assets, fixture.steps, fixture.guides)
	t.Cleanup(func() {
		fixture.assets.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
		fixture.authz.AssertExpectations(t)
	})

	return fixture
}

type mediaAssetTarget struct {
	asset *models.MediaAsset
	step  *models.Step
	guide *models.Guide
}

func newTestMediaAssetTarget() mediaAssetTarget {
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), CreatorID: new(tests.NewTestActor().ID), Title: "Test Guide", Status: models.StatusDraft}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID, SortOrder: "a0"}
	asset := &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: "uploads/" + step.ID.String() + ".png"}

	return mediaAssetTarget{asset: asset, step: step, guide: guide}
}

// expectParentLookup registers the step, guide and permission checks the use case
// runs before touching an asset, stopping at the first one that fails.
func (f *mediaAssetHandlerFixture) expectParentLookup(target mediaAssetTarget, permission string, stepErr, guideErr, authzErr error) {
	stepCall := f.steps.On("GetByID", mock.Anything, target.step.ID.String())
	if stepErr != nil {
		stepCall.Return(nil, stepErr).Once()
		return
	}
	stepCall.Return(target.step, nil).Once()

	guideCall := f.guides.On("GetByID", mock.Anything, target.guide.ID.String())
	if guideErr != nil {
		guideCall.Return(nil, guideErr).Once()
		return
	}
	guideCall.Return(target.guide, nil).Once()

	f.authz.On(permission, mock.Anything, tests.NewTestActor(), target.guide.TeamID.String(), target.guide).Return(authzErr).Once()
}

func (f *mediaAssetHandlerFixture) expectGetAsset(asset *models.MediaAsset, err error) {
	call := f.assets.On("GetByID", mock.Anything, asset.ID.String())
	if err != nil {
		call.Return(nil, err).Once()
		return
	}
	call.Return(asset, nil).Once()
}
