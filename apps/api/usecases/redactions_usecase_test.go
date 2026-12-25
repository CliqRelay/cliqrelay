package usecases_test

import (
	"context"
	"testing"

	authulamodels "github.com/Authula/authula/models"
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

type redactionsUseCaseFixture struct {
	useCase     *usecases.RedactionsUseCase
	authz       *tests.MockAuthorizationService
	redactions  *tests.MockRedactionsService
	mediaAssets *tests.MockMediaAssetsService
	steps       *tests.MockStepsService
	guides      *tests.MockGuidesService
	actor       *authulamodels.Actor
	request     *types.ApplyRedactionsRequest
	mediaAsset  *models.MediaAsset
	step        *models.Step
	guide       *models.Guide
}

func newRedactionsUseCaseFixture(t *testing.T) *redactionsUseCaseFixture {
	t.Helper()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New()}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	fixture := &redactionsUseCaseFixture{
		authz:       new(tests.MockAuthorizationService),
		redactions:  new(tests.MockRedactionsService),
		mediaAssets: new(tests.MockMediaAssetsService),
		steps:       new(tests.MockStepsService),
		guides:      new(tests.MockGuidesService),
		actor:       tests.NewTestActor(),
		request: &types.ApplyRedactionsRequest{
			Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}},
		},
		mediaAsset: &models.MediaAsset{ID: uuid.New(), StepID: step.ID},
		step:       step,
		guide:      guide,
	}
	fixture.useCase = usecases.NewRedactionsUseCase(fixture.authz, fixture.redactions, fixture.mediaAssets, fixture.steps, fixture.guides)
	t.Cleanup(func() {
		fixture.authz.AssertExpectations(t)
		fixture.redactions.AssertExpectations(t)
		fixture.mediaAssets.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
	})

	return fixture
}

func (f *redactionsUseCaseFixture) expectMediaAsset(mediaAsset *models.MediaAsset, err error) {
	f.mediaAssets.On("GetByID", mock.Anything, f.mediaAsset.ID.String()).Return(mediaAsset, err).Once()
}

func (f *redactionsUseCaseFixture) expectStep(step *models.Step, err error) {
	f.steps.On("GetByID", mock.Anything, f.step.ID.String()).Return(step, err).Once()
}

func (f *redactionsUseCaseFixture) expectGuide(guide *models.Guide, err error) {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(guide, err).Once()
}

func (f *redactionsUseCaseFixture) expectCanEditGuide(err error) {
	f.authz.On("CanEditGuide", mock.Anything, f.actor, f.guide.TeamID.String(), f.guide).Return(err).Once()
}

func (f *redactionsUseCaseFixture) expectAuthorizedMediaAsset() {
	f.expectMediaAsset(f.mediaAsset, nil)
	f.expectStep(f.step, nil)
	f.expectGuide(f.guide, nil)
	f.expectCanEditGuide(nil)
}

func (f *redactionsUseCaseFixture) expectApply(mediaAsset *models.MediaAsset, err error) {
	f.redactions.On("Apply", mock.Anything, f.actor, f.mediaAsset.ID.String(), f.request).Return(mediaAsset, err).Once()
}

func TestRedactionsUseCase_Apply(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	updated := &models.MediaAsset{ID: fixture.mediaAsset.ID, StepID: fixture.step.ID, URL: new("https://example.test/asset.webp")}
	fixture.expectAuthorizedMediaAsset()
	fixture.expectApply(updated, nil)

	// WHEN
	mediaAsset, err := fixture.useCase.Apply(context.Background(), fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.NoError(t, err)
	assert.Same(t, updated, mediaAsset)
}

func TestRedactionsUseCase_Apply_LookupFails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		mediaAssetErr error
		stepMissing   bool
		stepErr       error
		guideMissing  bool
		guideErr      error
		wantErr       error
	}{
		{name: "propagates a media asset lookup failure", mediaAssetErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a step lookup failure", stepErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports a missing step", stepMissing: true, wantErr: constants.ErrStepNotFound},
		{name: "propagates a guide lookup failure", guideErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports a missing guide", guideMissing: true, wantErr: constants.ErrGuideNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newRedactionsUseCaseFixture(t)
			switch {
			case tc.mediaAssetErr != nil:
				fixture.expectMediaAsset(nil, tc.mediaAssetErr)
			case tc.stepMissing || tc.stepErr != nil:
				fixture.expectMediaAsset(fixture.mediaAsset, nil)
				fixture.expectStep(nil, tc.stepErr)
			default:
				fixture.expectMediaAsset(fixture.mediaAsset, nil)
				fixture.expectStep(fixture.step, nil)
				fixture.expectGuide(nil, tc.guideErr)
			}

			// WHEN
			mediaAsset, err := fixture.useCase.Apply(context.Background(), fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, mediaAsset)
		})
	}
}

func TestRedactionsUseCase_Apply_EditForbidden(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectMediaAsset(fixture.mediaAsset, nil)
	fixture.expectStep(fixture.step, nil)
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectCanEditGuide(constants.ErrGuideEditDenied)

	// WHEN
	mediaAsset, err := fixture.useCase.Apply(context.Background(), fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideEditDenied)
	assert.Nil(t, mediaAsset)
}

func TestRedactionsUseCase_Apply_RedactionFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectAuthorizedMediaAsset()
	fixture.expectApply(nil, assert.AnError)

	// WHEN
	mediaAsset, err := fixture.useCase.Apply(context.Background(), fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, mediaAsset)
}
