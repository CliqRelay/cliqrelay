package steps_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func pngScreenshotBytes() []byte {
	return []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
}

func webpScreenshotBytes() []byte {
	return []byte("RIFF\x00\x00\x00\x00WEBPVP8 ")
}

func (f *stepsFixture) expectSummarizeLoads(step *models.Step, previous *models.Step, next *models.Step) {
	f.expectGuide(f.guide, nil)
	f.steps.On("GetNeighbors", mock.Anything, f.guide.ID.String(), step.SortOrder).Return(previous, next, nil).Once()
}

func TestStepsService_SummarizeStep_VisionModelAttachesScreenshot(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.Vision = true
	step := *fixture.step
	step.ActionText = new("Click the save button")
	asset := fixture.mediaAsset("screenshot")
	asset.MimeType = new("image/png")
	asset.StepID = step.ID
	step.MediaAssets = []*models.MediaAsset{asset}

	previous := &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a-", ActionText: new("Open settings")}
	next := &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a1", ActionText: new("Confirm the change")}
	fixture.expectSummarizeLoads(&step, previous, next)
	fixture.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).
		Return(io.NopCloser(bytes.NewReader(pngScreenshotBytes())), nil).Once()

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

	// THEN
	require.NoError(t, err)
	assert.True(t, result.VisionUsed)
	assert.Equal(t, "Click save", result.Output.Title)
	fixture.steps.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)

	inputs := fixture.summarizer.CapturedInputs()
	require.Len(t, inputs, 1)
	assert.Equal(t, fixture.guide.Title, inputs[0].GuideTitle)
	assert.Equal(t, "Open settings", inputs[0].PreviousLine)
	assert.Equal(t, "Confirm the change", inputs[0].NextLine)
	assert.Equal(t, pngScreenshotBytes(), inputs[0].ImageData)
	assert.Equal(t, "image/png", inputs[0].ImageMimeType)
	require.NotNil(t, inputs[0].ActionText)
	assert.Equal(t, "Click the save button", *inputs[0].ActionText)
}

func TestStepsService_SummarizeStep_DeclaredImageWithHTMLBytesFallsBackToTextOnly(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.Vision = true
	step := *fixture.step
	asset := fixture.mediaAsset("screenshot")
	asset.MimeType = new("image/png")
	asset.StepID = step.ID
	step.MediaAssets = []*models.MediaAsset{asset}
	fixture.expectSummarizeLoads(&step, nil, nil)
	fixture.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).
		Return(io.NopCloser(bytes.NewReader([]byte("<html><body>not an image</body></html>"))), nil).Once()

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

	// THEN
	require.NoError(t, err)
	assert.False(t, result.VisionUsed)
	inputs := fixture.summarizer.CapturedInputs()
	require.Len(t, inputs, 1)
	assert.Empty(t, inputs[0].ImageData)
	assert.Empty(t, inputs[0].ImageMimeType)
}

func TestStepsService_SummarizeStep_GenericDeclaredMimeUsesExtensionAndSniffedWebP(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.Vision = true
	step := *fixture.step
	asset := fixture.mediaAsset("screenshot")
	asset.MimeType = new("application/octet-stream")
	asset.StepID = step.ID
	step.MediaAssets = []*models.MediaAsset{asset}
	fixture.expectSummarizeLoads(&step, nil, nil)
	fixture.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).
		Return(io.NopCloser(bytes.NewReader(webpScreenshotBytes())), nil).Once()

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

	// THEN
	require.NoError(t, err)
	assert.True(t, result.VisionUsed)
	inputs := fixture.summarizer.CapturedInputs()
	require.Len(t, inputs, 1)
	assert.Equal(t, webpScreenshotBytes(), inputs[0].ImageData)
	assert.Equal(t, "image/webp", inputs[0].ImageMimeType)
}

func TestStepsService_SummarizeStep_TextOnlyModelNeverFetchesImage(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.Vision = false
	step := *fixture.step
	asset := fixture.mediaAsset("screenshot")
	asset.MimeType = new("image/png")
	asset.StepID = step.ID
	step.MediaAssets = []*models.MediaAsset{asset}
	fixture.expectSummarizeLoads(&step, nil, nil)

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

	// THEN
	require.NoError(t, err)
	assert.False(t, result.VisionUsed)
	inputs := fixture.summarizer.CapturedInputs()
	require.Len(t, inputs, 1)
	assert.Empty(t, inputs[0].ImageData)
}

func TestStepsService_SummarizeStep_ImageProblemsFallBackToTextOnly(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		mimeType     string
		fileSuffix   string
		getObjectErr bool
		oversized    bool
		expectFetch  bool
	}{
		{name: "fetch failure", mimeType: "image/png", fileSuffix: ".webp", getObjectErr: true, expectFetch: true},
		{name: "oversized image", mimeType: "image/png", fileSuffix: ".webp", oversized: true, expectFetch: true},
		{name: "wrong mime type is rejected without fetch", mimeType: "image/svg+xml", fileSuffix: ".svg", expectFetch: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			fixture.summarizer.Vision = true
			step := *fixture.step
			asset := fixture.mediaAsset("screenshot")
			asset.MimeType = new(tc.mimeType)
			if tc.fileSuffix != ".webp" {
				asset.StoragePath = strings.Replace(asset.StoragePath, ".webp", tc.fileSuffix, 1)
			}
			asset.StepID = step.ID
			step.MediaAssets = []*models.MediaAsset{asset}
			fixture.expectSummarizeLoads(&step, nil, nil)
			if tc.expectFetch {
				data := []byte("png-bytes")
				if tc.oversized {
					data = bytes.Repeat([]byte("x"), (8<<20)+1)
				}
				var fetchErr error
				if tc.getObjectErr {
					data = nil
					fetchErr = assert.AnError
				}
				fixture.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).
					Return(io.NopCloser(bytes.NewReader(data)), fetchErr).Once()
			}

			// WHEN
			result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

			// THEN
			require.NoError(t, err)
			assert.False(t, result.VisionUsed)
			inputs := fixture.summarizer.CapturedInputs()
			require.Len(t, inputs, 1)
			assert.Empty(t, inputs[0].ImageData)
		})
	}
}

func TestStepsService_SummarizeStep_DisabledSummarizerFailsBeforeWork(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.IsEnabled = false

	// WHEN
	_, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, fixture.step)

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationNotConfigured)
	assert.Empty(t, fixture.summarizer.CapturedInputs())
}

func TestStepsService_SummarizeStep_CanvasStepIsSummarized(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	step := *fixture.step
	step.Type = models.StepTypeCanvas
	step.CanvasContent = &models.StepCanvasContent{
		Type:        models.StepCanvasTypeCallout,
		HeadingText: new("Heads up"),
		BodyText:    new("This is important."),
	}
	fixture.expectSummarizeLoads(&step, nil, nil)

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "Click save", result.Output.Title)
	inputs := fixture.summarizer.CapturedInputs()
	require.Len(t, inputs, 1)
	require.NotNil(t, inputs[0].CanvasContent)
	assert.Equal(t, models.StepCanvasTypeCallout, inputs[0].CanvasContent.Type)
}

func TestStepsService_SummarizeStep_DoesNotPersistOrPublishEvents(t *testing.T) {
	t.Parallel()

	// GIVEN
	hooks := &interfaces.StepHooks{}
	fixture := newStepsFixtureWith(t, tests.NewTestRedisClient(t), hooks, nil)
	beforeCalls := 0
	afterCalls := 0
	hooks.RegisterBeforeUpdate(func(context.Context, *types.UpdateStepRequest) error {
		beforeCalls++
		return nil
	})
	hooks.RegisterAfterUpdate(func(context.Context, types.ChangeContext, types.StepEvent) error {
		afterCalls++
		return nil
	})
	step := *fixture.step
	fixture.expectSummarizeLoads(&step, nil, nil)

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "Click save", result.Output.Title)
	assert.Equal(t, 0, beforeCalls, "summarization must not run before-update hooks")
	assert.Equal(t, 0, afterCalls, "summarization must not publish updated events")
	fixture.steps.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestStepsService_SummarizeStep_SummarizerFailurePersistsNothing(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.Err = constants.ErrAISummarizationFailed
	step := *fixture.step
	fixture.expectSummarizeLoads(&step, nil, nil)

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationFailed)
	assert.Nil(t, result)
}

func TestStepsService_SummarizeStep_NeighborLookupFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	step := *fixture.step
	fixture.expectGuide(fixture.guide, nil)
	fixture.steps.On("GetNeighbors", mock.Anything, fixture.guide.ID.String(), step.SortOrder).Return(nil, nil, assert.AnError).Once()

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, &step)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, result)
	assert.Empty(t, fixture.summarizer.CapturedInputs())
}

func TestStepsService_SummarizeAllSteps_ConcurrencyOrderAndNoPersistence(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.Delay = 30 * time.Millisecond

	steps := make([]*models.Step, 0, 7)
	for i := 0; i < 7; i++ {
		step := &models.Step{
			ID:         uuid.New(),
			GuideID:    fixture.guide.ID,
			Type:       models.StepTypeInteraction,
			SortOrder:  fmt.Sprintf("a%d", i),
			ActionText: new(fmt.Sprintf("step-%d", i)),
		}
		steps = append(steps, step)
	}
	fixture.expectGuide(fixture.guide, nil)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return(steps, nil).Once()

	// WHEN
	result, err := fixture.service.SummarizeAllSteps(context.Background(), fixture.actor, fixture.guide.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, 7, result.SucceededCount)
	assert.Equal(t, 0, result.FailedCount)
	require.Len(t, result.Results, 7)
	for i, entry := range result.Results {
		assert.Equal(t, steps[i].ID.String(), entry.StepID, "results must stay in sort_order")
		assert.Equal(t, types.StepSummarizeStatusSucceeded, entry.Status)
		require.NotNil(t, entry.Output)
		assert.Equal(t, "Click save", entry.Output.Title)
		assert.Equal(t, "Saves the form.", entry.Output.Summary)
	}
	fixture.steps.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	assert.LessOrEqual(t, fixture.summarizer.MaxConcurrent(), int32(3))
	assert.Equal(t, int32(3), fixture.summarizer.MaxConcurrent(), "workers should saturate the concurrency limit")
}

func TestStepsService_SummarizeAllSteps_PartialFailureKeepsOrderAndCounts(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.FailFor = map[string]bool{"bad-step": true}

	steps := []*models.Step{
		{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a0", ActionText: new("good-1")},
		{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a1", ActionText: new("bad-step")},
		{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeCanvas, SortOrder: "a2", CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader, HeadingText: new("Section")}},
	}
	fixture.expectGuide(fixture.guide, nil)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return(steps, nil).Once()

	// WHEN
	result, err := fixture.service.SummarizeAllSteps(context.Background(), fixture.actor, fixture.guide.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, 2, result.SucceededCount)
	assert.Equal(t, 1, result.FailedCount)
	require.Len(t, result.Results, 3)
	assert.Equal(t, steps[0].ID.String(), result.Results[0].StepID)
	assert.Equal(t, types.StepSummarizeStatusSucceeded, result.Results[0].Status)
	assert.Equal(t, steps[1].ID.String(), result.Results[1].StepID)
	assert.Equal(t, types.StepSummarizeStatusFailed, result.Results[1].Status)
	assert.Equal(t, "summarization failed", result.Results[1].Error)
	assert.Nil(t, result.Results[1].Output)
	fixture.steps.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	assert.Equal(t, steps[2].ID.String(), result.Results[2].StepID)
	assert.Equal(t, types.StepSummarizeStatusSucceeded, result.Results[2].Status)
}

func TestStepsService_SummarizeAllSteps_CancelledContextMarksEntriesCancelled(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	steps := []*models.Step{
		{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a0", ActionText: new("one")},
		{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a1", ActionText: new("two")},
	}
	fixture.expectGuide(fixture.guide, nil)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return(steps, nil).Once()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// WHEN
	result, err := fixture.service.SummarizeAllSteps(ctx, fixture.actor, fixture.guide.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, 0, result.SucceededCount)
	assert.Equal(t, 2, result.FailedCount)
	require.Len(t, result.Results, 2)
	for _, entry := range result.Results {
		assert.Equal(t, types.StepSummarizeStatusFailed, entry.Status)
		assert.Equal(t, "cancelled", entry.Error)
	}
	assert.Empty(t, fixture.summarizer.CapturedInputs(), "cancelled context must not dispatch new work")
}

func TestStepsService_SummarizeAllSteps_DeadlineMarksRemainingStepsCancelled(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.Delay = 2 * time.Second

	steps := make([]*models.Step, 0, 5)
	for i := 0; i < 5; i++ {
		steps = append(steps, &models.Step{
			ID:         uuid.New(),
			GuideID:    fixture.guide.ID,
			Type:       models.StepTypeInteraction,
			SortOrder:  fmt.Sprintf("a%d", i),
			ActionText: new(fmt.Sprintf("step-%d", i)),
		})
	}
	fixture.expectGuide(fixture.guide, nil)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return(steps, nil).Once()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	// WHEN
	startedAt := time.Now()
	result, err := fixture.service.SummarizeAllSteps(ctx, fixture.actor, fixture.guide.ID.String())
	elapsed := time.Since(startedAt)

	// THEN
	require.NoError(t, err)
	assert.Less(t, elapsed, time.Second, "batch must stop at the deadline instead of waiting for every attempt")
	assert.Equal(t, 0, result.SucceededCount)
	assert.Equal(t, 5, result.FailedCount)
	require.Len(t, result.Results, 5)
	for _, entry := range result.Results {
		assert.Equal(t, types.StepSummarizeStatusFailed, entry.Status)
		assert.Equal(t, "cancelled", entry.Error)
	}
	assert.LessOrEqual(t, len(fixture.summarizer.CapturedInputs()), 3, "steps beyond the workers must not start after the deadline")
}

func TestStepsService_SummarizeAllSteps_TooManyStepsFailsBeforeWork(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	steps := make([]*models.Step, 0, 51)
	for i := 0; i < 51; i++ {
		steps = append(steps, &models.Step{
			ID:         uuid.New(),
			GuideID:    fixture.guide.ID,
			Type:       models.StepTypeInteraction,
			SortOrder:  fmt.Sprintf("a%02d", i),
			ActionText: new(fmt.Sprintf("step-%d", i)),
		})
	}
	fixture.expectGuide(fixture.guide, nil)
	fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return(steps, nil).Once()

	// WHEN
	_, err := fixture.service.SummarizeAllSteps(context.Background(), fixture.actor, fixture.guide.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrTooManyStepsToSummarize)
	assert.Empty(t, fixture.summarizer.CapturedInputs())
}

func TestStepsService_SummarizeAllSteps_DisabledFailsBeforeWork(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.IsEnabled = false

	// WHEN
	_, err := fixture.service.SummarizeAllSteps(context.Background(), fixture.actor, fixture.guide.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationNotConfigured)
}
