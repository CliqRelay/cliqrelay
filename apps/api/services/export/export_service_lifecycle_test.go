package export

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

type exportLifecycleFixture struct {
	service  *ExportService
	exports  *tests.MockGuideExportsRepository
	guides   *tests.MockGuidesRepository
	steps    *tests.MockStepsRepository
	recorder *tests.HookRecorder
	guide    *models.Guide
	export   *models.GuideExport
}

func newExportLifecycleFixture(t *testing.T, redisClient *redis.Client) *exportLifecycleFixture {
	t.Helper()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
	fixture := &exportLifecycleFixture{
		exports:  new(tests.MockGuideExportsRepository),
		guides:   new(tests.MockGuidesRepository),
		steps:    new(tests.MockStepsRepository),
		recorder: &tests.HookRecorder{},
		guide:    guide,
		export:   &models.GuideExport{ID: uuid.New(), GuideID: guide.ID, UserID: "user-1", Format: models.ExportGuideFormatPDF},
	}
	fixture.guides.On("GetByID", mock.Anything, guide.ID.String()).Return(guide, nil).Maybe()
	fixture.service = NewExportService(fixture.exports, fixture.guides, fixture.steps, nil, nil, redisClient, "bucket", fixture.recorder.GuideExportHooks())

	t.Cleanup(func() {
		fixture.exports.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
	})

	return fixture
}

func (f *exportLifecycleFixture) expectCreate() {
	f.exports.On("Create", mock.Anything, f.guide.ID, "user-1", models.ExportGuideFormatPDF).Return(f.export, nil).Once()
}

func (f *exportLifecycleFixture) expectStatus(status models.ExportStatus) {
	f.exports.On("UpdateStatus", mock.Anything, f.export.ID, status, "", mock.Anything).Return(f.export, nil).Once()
}

func TestExportService_RequestExport_Hooks(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExportLifecycleFixture(t, tests.NewTestRedisClient(t))
	fixture.expectCreate()

	// WHEN
	_, err := fixture.service.RequestExport(context.Background(), "user-1", fixture.guide.ID.String(), models.ExportGuideFormatPDF)

	// THEN
	require.NoError(t, err)
	recorded := fixture.recorder.Events()
	require.Len(t, recorded, 1)
	assert.Equal(t, events.HookGuideExportRequested, recorded[0].Name)
	assert.Equal(t, types.ChangeContext{ActorID: "user-1", TeamID: fixture.guide.TeamID}, recorded[0].Change)
}

func TestExportService_RequestExport_KeepsTheExportWhenQueueingFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExportLifecycleFixture(t, tests.NewUnreachableRedis(t))
	fixture.expectCreate()

	// WHEN
	exportID, err := fixture.service.RequestExport(context.Background(), "user-1", fixture.guide.ID.String(), models.ExportGuideFormatPDF)

	// THEN
	require.Error(t, err)
	assert.Nil(t, exportID)
	assert.Empty(t, fixture.recorder.Events())
}

func TestExportService_GenerateExport_WorkerTransitionsHaveNoActor(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExportLifecycleFixture(t, nil)
	fixture.expectStatus(models.ExportStatusProcessing)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return([]*models.Step{}, assert.AnError).Once()
	fixture.expectStatus(models.ExportStatusFailed)

	// WHEN
	err := fixture.service.GenerateExport(context.Background(), fixture.export.ID, fixture.guide.ID, models.ExportGuideFormatPDF)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []events.HookEvent{events.HookGuideExportProcessing, events.HookGuideExportFailed}, fixture.recorder.Names())
	for _, event := range fixture.recorder.Events() {
		assert.Equal(t, types.ChangeContext{TeamID: fixture.guide.TeamID}, event.Change)
	}
}

func TestExportService_GenerateExport_StalledHookDoesNotHoldACancelledWorker(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExportLifecycleFixture(t, nil)
	fixture.expectStatus(models.ExportStatusProcessing)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return([]*models.Step{}, assert.AnError).Once()
	fixture.expectStatus(models.ExportStatusFailed)
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	hooks := &interfaces.GuideExportHooks{}
	hooks.RegisterAfterProcessing(func(context.Context, types.ChangeContext, types.GuideExportEvent) error {
		cancel()
		<-release
		return nil
	})
	service := NewExportService(fixture.exports, fixture.guides, fixture.steps, nil, nil, nil, "bucket", hooks)
	done := make(chan error, 1)

	// WHEN
	go func() {
		done <- service.GenerateExport(ctx, fixture.export.ID, fixture.guide.ID, models.ExportGuideFormatPDF)
	}()

	// THEN
	select {
	case err := <-done:
		require.ErrorIs(t, err, assert.AnError)
	case <-time.After(2 * time.Second):
		t.Fatal("export is still waiting for the stalled hook")
	}
}

func TestExportService_GenerateExport_StalledGuideLookupDoesNotHoldACancelledWorker(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExportLifecycleFixture(t, nil)
	fixture.expectStatus(models.ExportStatusProcessing)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return([]*models.Step{}, assert.AnError).Once()
	fixture.expectStatus(models.ExportStatusFailed)
	ctx, cancel := context.WithCancel(context.Background())
	guides := new(tests.MockGuidesRepository)
	guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).
		Run(func(args mock.Arguments) {
			cancel()
			lookupCtx, ok := args.Get(0).(context.Context)
			if ok && lookupCtx.Err() == nil {
				<-lookupCtx.Done()
			}
		}).
		Return(nil, context.Canceled).
		Once()
	guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil)
	service := NewExportService(fixture.exports, guides, fixture.steps, nil, nil, nil, "bucket", fixture.recorder.GuideExportHooks())
	done := make(chan error, 1)

	// WHEN
	go func() {
		done <- service.GenerateExport(ctx, fixture.export.ID, fixture.guide.ID, models.ExportGuideFormatPDF)
	}()

	// THEN
	select {
	case err := <-done:
		require.ErrorIs(t, err, assert.AnError)
	case <-time.After(2 * time.Second):
		t.Fatal("export is still waiting for the stalled guide lookup")
	}
}

func TestExportService_RequestExport_StalledHookStillReturnsTheExport(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExportLifecycleFixture(t, tests.NewTestRedisClient(t))
	fixture.expectCreate()
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	hookCtxErr := make(chan error, 1)
	hooks := &interfaces.GuideExportHooks{}
	hooks.RegisterAfterRequested(func(hookCtx context.Context, _ types.ChangeContext, _ types.GuideExportEvent) error {
		cancel()
		hookCtxErr <- hookCtx.Err()
		<-release
		return nil
	})
	service := NewExportService(fixture.exports, fixture.guides, fixture.steps, nil, nil, fixture.service.redisClient, "bucket", hooks)
	service.hookWait = 50 * time.Millisecond
	type result struct {
		exportID *uuid.UUID
		err      error
	}
	done := make(chan result, 1)

	// WHEN
	go func() {
		exportID, err := service.RequestExport(ctx, "user-1", fixture.guide.ID.String(), models.ExportGuideFormatPDF)
		done <- result{exportID: exportID, err: err}
	}()

	// THEN
	select {
	case got := <-done:
		require.NoError(t, got.err)
		require.NotNil(t, got.exportID)
		assert.Equal(t, fixture.export.ID, *got.exportID)
		assert.NotErrorIs(t, <-hookCtxErr, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("request is still waiting for the stalled hook")
	}
}

func TestExportService_GenerateExport_EmitsProcessingOnlyWhenTheStatusChanges(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		previous  models.ExportStatus
		wantNames []events.HookEvent
	}{
		{name: "announces a first attempt", previous: models.ExportStatusPending, wantNames: []events.HookEvent{events.HookGuideExportProcessing, events.HookGuideExportFailed}},
		{name: "announces a retry of a failed export", previous: models.ExportStatusFailed, wantNames: []events.HookEvent{events.HookGuideExportProcessing, events.HookGuideExportFailed}},
		{name: "stays quiet when the export is already processing", previous: models.ExportStatusProcessing, wantNames: []events.HookEvent{events.HookGuideExportFailed}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newExportLifecycleFixture(t, nil)
			processing, failed := *fixture.export, *fixture.export
			processing.PreviousStatus = tc.previous
			failed.PreviousStatus = models.ExportStatusProcessing
			fixture.exports.On("UpdateStatus", mock.Anything, fixture.export.ID, models.ExportStatusProcessing, "", "").Return(&processing, nil).Once()
			fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return([]*models.Step{}, assert.AnError).Once()
			fixture.exports.On("UpdateStatus", mock.Anything, fixture.export.ID, models.ExportStatusFailed, "", mock.Anything).
				Run(func(mock.Arguments) { failed.Status = models.ExportStatusFailed }).
				Return(&failed, nil).Once()
			processing.Status = models.ExportStatusProcessing

			// WHEN
			err := fixture.service.GenerateExport(context.Background(), fixture.export.ID, fixture.guide.ID, models.ExportGuideFormatPDF)

			// THEN
			require.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, tc.wantNames, fixture.recorder.Names())
		})
	}
}
