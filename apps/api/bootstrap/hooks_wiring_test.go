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

func TestBuildServices_OneRegistrationCoversDirectAndCascadedChanges(t *testing.T) {
	t.Parallel()

	// GIVEN
	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New()}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	asset := &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: "uploads/1.webp"}

	guides := new(tests.MockGuidesRepository)
	guides.On("GetByID", mock.Anything, guide.ID.String()).Return(guide, nil)
	steps := new(tests.MockStepsRepository)
	steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil)
	steps.On("Delete", mock.Anything, step.ID.String()).Return(nil)
	tests.StubGuideDurationRecalculation(steps, guides)
	media := new(tests.MockMediaAssetsRepository)
	media.On("GetByID", mock.Anything, asset.ID.String()).Return(asset, nil)
	media.On("Delete", mock.Anything, asset.ID.String()).Return(asset, nil)
	media.On("GetByStepID", mock.Anything, step.ID.String()).Return([]*models.MediaAsset{asset}, nil)

	recorder := &tests.HookRecorder{}
	o := defaultOptions()
	o.apply(
		WithInfra(&infra.Infrastructure{S3Client: s3.New(s3.Options{Region: "local"}), RedisClient: tests.NewTestRedisClient(t)}),
		WithMediaAssetHooks(recorder.MediaAssetHooks()),
	)
	services := buildServices(o, &interfaces.Repositories{Guides: guides, Steps: steps, MediaAssets: media}).Domain

	// WHEN
	_, deleteAssetErr := services.MediaAssetsService.Delete(context.Background(), nil, asset.ID.String())
	deleteStepErr := services.StepsService.Delete(context.Background(), nil, step.ID.String())

	// THEN
	require.NoError(t, deleteAssetErr)
	require.NoError(t, deleteStepErr)
	assert.Equal(t, []events.HookEvent{events.HookMediaAssetDeleted, events.HookMediaAssetDeleted}, recorder.Names())
}
