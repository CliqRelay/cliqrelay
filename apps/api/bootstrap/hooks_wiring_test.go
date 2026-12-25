package bootstrap

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/infra"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
)

type hooksWiringFixture struct {
	services *interfaces.DomainServices
	guides   *tests.MockGuidesRepository
	steps    *tests.MockStepsRepository
	media    *tests.MockMediaAssetsRepository
	recorder *tests.HookRecorder
	guide    *models.Guide
	step     *models.Step
	asset    *models.MediaAsset
}

func newHooksWiringFixture(t *testing.T) *hooksWiringFixture {
	t.Helper()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New()}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	fixture := &hooksWiringFixture{
		guides:   new(tests.MockGuidesRepository),
		steps:    new(tests.MockStepsRepository),
		media:    new(tests.MockMediaAssetsRepository),
		recorder: &tests.HookRecorder{},
		guide:    guide,
		step:     step,
		asset:    &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: "uploads/1.webp"},
	}
	o := defaultOptions()
	o.apply(
		WithInfra(&infra.Infrastructure{S3Client: s3.New(s3.Options{Region: "local"}), RedisClient: tests.NewTestRedisClient(t)}),
		WithMediaAssetHooks(fixture.recorder.MediaAssetHooks()),
	)
	fixture.services = buildServices(o, &interfaces.Repositories{Guides: fixture.guides, Steps: fixture.steps, MediaAssets: fixture.media}).Domain
	t.Cleanup(func() {
		fixture.guides.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
		fixture.media.AssertExpectations(t)
	})

	return fixture
}

// expectEventContext registers the lookups that resolve the team of a deleted media asset.
func (f *hooksWiringFixture) expectEventContext() {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(f.guide, nil).Once()
}

func (f *hooksWiringFixture) expectMediaAssetDelete() {
	f.media.On("GetByID", mock.Anything, f.asset.ID.String()).Return(f.asset, nil).Once()
	f.media.On("Delete", mock.Anything, f.asset.ID.String()).Return(f.asset, nil).Once()
	f.steps.On("GetByID", mock.Anything, f.step.ID.String()).Return(f.step, nil).Once()
	f.expectEventContext()
}

func (f *hooksWiringFixture) expectStepDelete() {
	f.steps.On("GetByID", mock.Anything, f.step.ID.String()).Return(f.step, nil).Once()
	f.media.On("GetByStepID", mock.Anything, f.step.ID.String()).Return([]*models.MediaAsset{f.asset}, nil).Once()
	f.steps.On("Delete", mock.Anything, f.step.ID.String()).Return(nil).Once()
	f.steps.On("GetByGuideID", mock.Anything, f.guide.ID.String()).Return([]*models.Step{}, nil).Once()
	f.guides.On("UpdateDuration", mock.Anything, f.guide.ID.String(), models.CalculateSyntheticDuration(nil)).Return(f.guide, nil).Once()
	f.expectEventContext()
}

func TestBuildServices_OneRegistrationCoversDirectAndCascadedChanges(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newHooksWiringFixture(t)
	fixture.expectMediaAssetDelete()
	fixture.expectStepDelete()

	// WHEN
	_, deleteAssetErr := fixture.services.MediaAssetsService.Delete(context.Background(), nil, fixture.asset.ID.String())
	deleteStepErr := fixture.services.StepsService.Delete(context.Background(), nil, fixture.step.ID.String())

	// THEN
	require.NoError(t, deleteAssetErr)
	require.NoError(t, deleteStepErr)
	assert.Equal(t, []events.HookEvent{events.HookMediaAssetDeleted, events.HookMediaAssetDeleted}, fixture.recorder.Names())
}
