package export

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func (f *exportFixture) expectCreate() {
	f.exports.On("Create", mock.Anything, f.guide.ID, "user-1", models.ExportGuideFormatPDF).Return(f.export, nil).Once()
}

func (f *exportFixture) expectFailingGeneration() {
	f.expectStatus(models.ExportStatusProcessing, "")
	f.expectSteps([]*models.Step{}, assert.AnError)
	f.expectStatus(models.ExportStatusFailed, "fetch steps: "+assert.AnError.Error())
}

func TestExportService_RequestExport_Hooks(t *testing.T) {
	t.Parallel()

	// GIVEN
	redisClient := tests.NewTestRedisClient(t)
	recorder := &tests.HookRecorder{}
	fixture := newExportFixtureWith(t, redisClient, recorder.GuideExportHooks())
	fixture.expectCreate()
	fixture.expectGuide(fixture.guide, nil)

	// WHEN
	exportID, err := fixture.service.RequestExport(context.Background(), "user-1", fixture.guide.ID.String(), models.ExportGuideFormatPDF)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, &fixture.export.ID, exportID)
	queued, err := redisClient.XLen(context.Background(), events.TopicGuideExports).Result()
	require.NoError(t, err)
	assert.Equal(t, int64(1), queued)
	recorded := recorder.Events()
	require.Len(t, recorded, 1)
	assert.Equal(t, events.HookGuideExportRequested, recorded[0].Name)
	assert.Equal(t, types.ChangeContext{ActorID: "user-1", TeamID: fixture.guide.TeamID}, recorded[0].Change)
}

func TestExportService_RequestExport_KeepsTheExportWhenQueueingFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	recorder := &tests.HookRecorder{}
	fixture := newExportFixtureWith(t, tests.NewUnreachableRedis(t), recorder.GuideExportHooks())
	fixture.expectCreate()

	// WHEN
	exportID, err := fixture.service.RequestExport(context.Background(), "user-1", fixture.guide.ID.String(), models.ExportGuideFormatPDF)

	// THEN
	require.ErrorContains(t, err, "publish export event")
	assert.Nil(t, exportID)
	assert.Empty(t, recorder.Events())
}

func TestExportService_GenerateExport_WorkerTransitionsHaveNoActor(t *testing.T) {
	t.Parallel()

	// GIVEN
	recorder := &tests.HookRecorder{}
	fixture := newExportFixtureWith(t, nil, recorder.GuideExportHooks())
	fixture.expectFailingGeneration()
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGuide(fixture.guide, nil)

	// WHEN
	err := fixture.service.GenerateExport(context.Background(), fixture.export.ID, fixture.guide.ID, models.ExportGuideFormatPDF)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []events.HookEvent{events.HookGuideExportProcessing, events.HookGuideExportFailed}, recorder.Names())
	for _, event := range recorder.Events() {
		assert.Equal(t, types.ChangeContext{TeamID: fixture.guide.TeamID}, event.Change)
	}
}

func TestExportService_GenerateExport_StalledHookDoesNotHoldACancelledWorker(t *testing.T) {
	t.Parallel()

	// GIVEN
	hooks := &interfaces.GuideExportHooks{}
	fixture := newExportFixtureWith(t, nil, hooks)
	fixture.expectFailingGeneration()
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectGuide(fixture.guide, nil)
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	hooks.RegisterAfterProcessing(func(context.Context, types.ChangeContext, types.GuideExportEvent) error {
		cancel()
		<-release
		return nil
	})
	done := make(chan error, 1)

	// WHEN
	go func() {
		done <- fixture.service.GenerateExport(ctx, fixture.export.ID, fixture.guide.ID, models.ExportGuideFormatPDF)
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
	recorder := &tests.HookRecorder{}
	fixture := newExportFixtureWith(t, nil, recorder.GuideExportHooks())
	fixture.expectFailingGeneration()
	ctx, cancel := context.WithCancel(context.Background())
	fixture.guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).
		Run(func(args mock.Arguments) {
			cancel()
			lookupCtx, ok := args.Get(0).(context.Context)
			if ok && lookupCtx.Err() == nil {
				<-lookupCtx.Done()
			}
		}).
		Return(nil, context.Canceled).
		Once()
	// Not Once: the cancelled caller may stop waiting before the failed event looks the guide up.
	fixture.guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil)
	done := make(chan error, 1)

	// WHEN
	go func() {
		done <- fixture.service.GenerateExport(ctx, fixture.export.ID, fixture.guide.ID, models.ExportGuideFormatPDF)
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
	hooks := &interfaces.GuideExportHooks{}
	fixture := newExportFixtureWith(t, tests.NewTestRedisClient(t), hooks)
	fixture.expectCreate()
	fixture.expectGuide(fixture.guide, nil)
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	hookCtxErr := make(chan error, 1)
	hooks.RegisterAfterRequested(func(hookCtx context.Context, _ types.ChangeContext, _ types.GuideExportEvent) error {
		cancel()
		hookCtxErr <- hookCtx.Err()
		<-release
		return nil
	})
	fixture.service.hookWait = 50 * time.Millisecond
	type result struct {
		exportID *uuid.UUID
		err      error
	}
	done := make(chan result, 1)

	// WHEN
	go func() {
		exportID, err := fixture.service.RequestExport(ctx, "user-1", fixture.guide.ID.String(), models.ExportGuideFormatPDF)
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

	testCases := []struct {
		name      string
		previous  models.ExportStatus
		wantNames []events.HookEvent
	}{
		{name: "announces a first attempt", previous: models.ExportStatusPending, wantNames: []events.HookEvent{events.HookGuideExportProcessing, events.HookGuideExportFailed}},
		{name: "announces a retry of a failed export", previous: models.ExportStatusFailed, wantNames: []events.HookEvent{events.HookGuideExportProcessing, events.HookGuideExportFailed}},
		{name: "stays quiet when the export is already processing", previous: models.ExportStatusProcessing, wantNames: []events.HookEvent{events.HookGuideExportFailed}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			recorder := &tests.HookRecorder{}
			fixture := newExportFixtureWith(t, nil, recorder.GuideExportHooks())
			processing, failed := *fixture.export, *fixture.export
			processing.PreviousStatus = tc.previous
			processing.Status = models.ExportStatusProcessing
			failed.PreviousStatus = models.ExportStatusProcessing
			failed.Status = models.ExportStatusFailed
			fixture.exports.On("UpdateStatus", mock.Anything, fixture.export.ID, models.ExportStatusProcessing, "", "").Return(&processing, nil).Once()
			fixture.expectSteps([]*models.Step{}, assert.AnError)
			fixture.exports.On("UpdateStatus", mock.Anything, fixture.export.ID, models.ExportStatusFailed, "", "fetch steps: "+assert.AnError.Error()).Return(&failed, nil).Once()
			fixture.expectGuide(fixture.guide, nil)
			for range tc.wantNames {
				fixture.expectGuide(fixture.guide, nil)
			}

			// WHEN
			err := fixture.service.GenerateExport(context.Background(), fixture.export.ID, fixture.guide.ID, models.ExportGuideFormatPDF)

			// THEN
			require.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, tc.wantNames, recorder.Names())
		})
	}
}
