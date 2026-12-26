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
	useCase        *usecases.RedactionsUseCase
	authz          *tests.MockAuthorizationService
	redactions     *tests.MockRedactionsService
	mediaAssets    *tests.MockMediaAssetsService
	steps          *tests.MockStepsService
	guides         *tests.MockGuidesService
	actor          *authulamodels.Actor
	request        *types.ApplyRedactionsRequest
	mediaAsset     *models.MediaAsset
	step           *models.Step
	guide          *models.Guide
	updatedAsset   *models.MediaAsset
	capturedActor  *authulamodels.Actor
	capturedTeamID string
	capturedGuide  *models.Guide

	capturedApplyActor   *authulamodels.Actor
	capturedMediaAssetID string
	capturedRequest      *types.ApplyRedactionsRequest
}

func newRedactionsUseCaseFixture(t *testing.T) *redactionsUseCaseFixture {
	t.Helper()

	authz := new(tests.MockAuthorizationService)
	redactions := new(tests.MockRedactionsService)
	mediaAssets := new(tests.MockMediaAssetsService)
	steps := new(tests.MockStepsService)
	guides := new(tests.MockGuidesService)

	mediaAssetID := uuid.New()
	stepID := uuid.New()
	guideID := uuid.New()
	teamID := uuid.New()

	fixture := &redactionsUseCaseFixture{
		authz:       authz,
		redactions:  redactions,
		mediaAssets: mediaAssets,
		steps:       steps,
		guides:      guides,
		actor:       &authulamodels.Actor{ID: "test-user-123", Type: authulamodels.ActorUser},
		request: &types.ApplyRedactionsRequest{
			Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}},
		},
		mediaAsset: &models.MediaAsset{
			ID:          mediaAssetID,
			StepID:      stepID,
			StoragePath: "uploads/guides/g/steps/s/1.webp",
			MimeType:    new("image/webp"),
		},
		step: &models.Step{
			ID:      stepID,
			GuideID: guideID,
		},
		guide: &models.Guide{
			ID:     guideID,
			TeamID: teamID,
		},
		updatedAsset: &models.MediaAsset{
			ID:          mediaAssetID,
			StepID:      stepID,
			StoragePath: "uploads/guides/g/steps/s/1.webp",
			MimeType:    new("image/webp"),
			URL:         new("https://example.test/asset.webp"),
		},
	}
	fixture.useCase = usecases.NewRedactionsUseCase(authz, redactions, mediaAssets, steps, guides)

	t.Cleanup(func() {
		fixture.authz.AssertExpectations(t)
		fixture.redactions.AssertExpectations(t)
		fixture.mediaAssets.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
	})

	return fixture
}

func (f *redactionsUseCaseFixture) expectMediaAssetGetByID() {
	f.mediaAssets.On("GetByID", mock.Anything, f.mediaAsset.ID.String()).
		Return(f.mediaAsset, nil).
		Once()
}

func (f *redactionsUseCaseFixture) expectMediaAssetGetByIDFailure(err error) {
	f.mediaAssets.On("GetByID", mock.Anything, f.mediaAsset.ID.String()).
		Return(nil, err).
		Once()
}

func (f *redactionsUseCaseFixture) expectStepGetByID() {
	f.steps.On("GetByID", mock.Anything, f.mediaAsset.StepID.String()).
		Return(f.step, nil).
		Once()
}

func (f *redactionsUseCaseFixture) expectStepGetByIDFailure(err error) {
	f.steps.On("GetByID", mock.Anything, f.mediaAsset.StepID.String()).
		Return(nil, err).
		Once()
}

func (f *redactionsUseCaseFixture) expectStepNotFound() {
	f.steps.On("GetByID", mock.Anything, f.mediaAsset.StepID.String()).
		Return(nil, nil).
		Once()
}

func (f *redactionsUseCaseFixture) expectGuideGetByID() {
	f.guides.On("GetByID", mock.Anything, f.step.GuideID.String()).
		Return(f.guide, nil).
		Once()
}

func (f *redactionsUseCaseFixture) expectGuideGetByIDFailure(err error) {
	f.guides.On("GetByID", mock.Anything, f.step.GuideID.String()).
		Return(nil, err).
		Once()
}

func (f *redactionsUseCaseFixture) expectGuideNotFound() {
	f.guides.On("GetByID", mock.Anything, f.step.GuideID.String()).
		Return(nil, nil).
		Once()
}

func (f *redactionsUseCaseFixture) captureCanEditGuide(args mock.Arguments) {
	f.capturedActor = args.Get(1).(*authulamodels.Actor)
	f.capturedTeamID = args.String(2)
	f.capturedGuide = args.Get(3).(*models.Guide)
}

func (f *redactionsUseCaseFixture) expectCanEditGuide() {
	f.authz.On("CanEditGuide", mock.Anything, f.actor, f.guide.TeamID.String(), f.guide).
		Run(f.captureCanEditGuide).
		Return(nil).
		Once()
}

func (f *redactionsUseCaseFixture) expectCanEditGuideFailure(err error) {
	f.authz.On("CanEditGuide", mock.Anything, f.actor, f.guide.TeamID.String(), f.guide).
		Run(f.captureCanEditGuide).
		Return(err).
		Once()
}

func (f *redactionsUseCaseFixture) captureApply(args mock.Arguments) {
	f.capturedApplyActor = args.Get(1).(*authulamodels.Actor)
	f.capturedMediaAssetID = args.String(2)
	f.capturedRequest = args.Get(3).(*types.ApplyRedactionsRequest)
}

func (f *redactionsUseCaseFixture) expectApplySuccess() {
	f.redactions.On("Apply", mock.Anything, mock.Anything, f.mediaAsset.ID.String(), f.request).
		Run(f.captureApply).
		Return(f.updatedAsset, nil).
		Once()
}

func (f *redactionsUseCaseFixture) expectApplyFailure(err error) {
	f.redactions.On("Apply", mock.Anything, mock.Anything, f.mediaAsset.ID.String(), f.request).
		Run(f.captureApply).
		Return(nil, err).
		Once()
}

func (f *redactionsUseCaseFixture) expectAuthorizedMediaAsset() {
	f.expectMediaAssetGetByID()
	f.expectStepGetByID()
	f.expectGuideGetByID()
	f.expectCanEditGuide()
}

func TestRedactionsUseCase_Apply(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectAuthorizedMediaAsset()
	fixture.expectApplySuccess()
	ctx := context.Background()

	// WHEN
	asset, err := fixture.useCase.Apply(ctx, fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.NoError(t, err)
	require.NotNil(t, asset)
	assert.Same(t, fixture.updatedAsset, asset)
	require.NotNil(t, asset.URL)
	assert.Equal(t, "https://example.test/asset.webp", *asset.URL)

	require.NotNil(t, fixture.capturedActor)
	assert.Same(t, fixture.actor, fixture.capturedActor)
	assert.Equal(t, fixture.guide.TeamID.String(), fixture.capturedTeamID)
	require.NotNil(t, fixture.capturedGuide)
	assert.Same(t, fixture.guide, fixture.capturedGuide)

	assert.Same(t, fixture.actor, fixture.capturedApplyActor)
	assert.Equal(t, fixture.mediaAsset.ID.String(), fixture.capturedMediaAssetID)
	require.NotNil(t, fixture.capturedRequest)
	assert.Same(t, fixture.request, fixture.capturedRequest)
}

func TestRedactionsUseCase_Apply_MediaAssetLookupFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectMediaAssetGetByIDFailure(assert.AnError)
	ctx := context.Background()

	// WHEN
	asset, err := fixture.useCase.Apply(ctx, fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	fixture.steps.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
	fixture.guides.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
	fixture.redactions.AssertNotCalled(t, "Apply", mock.Anything, mock.Anything, mock.Anything)
}

func TestRedactionsUseCase_Apply_StepLookupFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectMediaAssetGetByID()
	fixture.expectStepGetByIDFailure(assert.AnError)
	ctx := context.Background()

	// WHEN
	asset, err := fixture.useCase.Apply(ctx, fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	fixture.guides.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
	fixture.redactions.AssertNotCalled(t, "Apply", mock.Anything, mock.Anything, mock.Anything)
}

func TestRedactionsUseCase_Apply_StepNotFound(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectMediaAssetGetByID()
	fixture.expectStepNotFound()
	ctx := context.Background()

	// WHEN
	asset, err := fixture.useCase.Apply(ctx, fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, constants.ErrStepNotFound)
	assert.Nil(t, asset)
	fixture.guides.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
	fixture.redactions.AssertNotCalled(t, "Apply", mock.Anything, mock.Anything, mock.Anything)
}

func TestRedactionsUseCase_Apply_GuideLookupFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectMediaAssetGetByID()
	fixture.expectStepGetByID()
	fixture.expectGuideGetByIDFailure(assert.AnError)
	ctx := context.Background()

	// WHEN
	asset, err := fixture.useCase.Apply(ctx, fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	fixture.authz.AssertNotCalled(t, "CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	fixture.redactions.AssertNotCalled(t, "Apply", mock.Anything, mock.Anything, mock.Anything)
}

func TestRedactionsUseCase_Apply_GuideNotFound(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectMediaAssetGetByID()
	fixture.expectStepGetByID()
	fixture.expectGuideNotFound()
	ctx := context.Background()

	// WHEN
	asset, err := fixture.useCase.Apply(ctx, fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideNotFound)
	assert.Nil(t, asset)
	fixture.authz.AssertNotCalled(t, "CanEditGuide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	fixture.redactions.AssertNotCalled(t, "Apply", mock.Anything, mock.Anything, mock.Anything)
}

func TestRedactionsUseCase_Apply_EditForbidden(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectMediaAssetGetByID()
	fixture.expectStepGetByID()
	fixture.expectGuideGetByID()
	fixture.expectCanEditGuideFailure(constants.ErrGuideEditDenied)
	ctx := context.Background()

	// WHEN
	asset, err := fixture.useCase.Apply(ctx, fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, constants.ErrGuideEditDenied)
	assert.Nil(t, asset)
	fixture.redactions.AssertNotCalled(t, "Apply", mock.Anything, mock.Anything, mock.Anything)

	require.NotNil(t, fixture.capturedActor)
	assert.Same(t, fixture.actor, fixture.capturedActor)
	assert.Equal(t, fixture.guide.TeamID.String(), fixture.capturedTeamID)
	require.NotNil(t, fixture.capturedGuide)
	assert.Same(t, fixture.guide, fixture.capturedGuide)
}

func TestRedactionsUseCase_Apply_RedactionsFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsUseCaseFixture(t)
	fixture.expectAuthorizedMediaAsset()
	fixture.expectApplyFailure(assert.AnError)
	ctx := context.Background()

	// WHEN
	asset, err := fixture.useCase.Apply(ctx, fixture.actor, fixture.mediaAsset.ID.String(), fixture.request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	assert.Same(t, fixture.actor, fixture.capturedApplyActor)
	assert.Equal(t, fixture.mediaAsset.ID.String(), fixture.capturedMediaAssetID)
	require.NotNil(t, fixture.capturedRequest)
	assert.Same(t, fixture.request, fixture.capturedRequest)
}
