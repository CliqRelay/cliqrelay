package steps_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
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

type fakeStepSummarizer struct {
	enabled bool
	vision  bool
	delay   time.Duration
	err     error
	failFor map[string]bool

	mu      sync.Mutex
	inputs  []types.StepSummaryInput
	current atomic.Int32
	maxSeen atomic.Int32
}

func newFakeStepSummarizer() *fakeStepSummarizer {
	return &fakeStepSummarizer{enabled: true}
}

func (f *fakeStepSummarizer) Enabled() bool { return f.enabled }

func (f *fakeStepSummarizer) SupportsVision() bool { return f.vision }

func (f *fakeStepSummarizer) Summarize(ctx context.Context, input types.StepSummaryInput) (types.StepSummaryResult, error) {
	now := f.current.Add(1)
	for {
		max := f.maxSeen.Load()
		if now <= max || f.maxSeen.CompareAndSwap(max, now) {
			break
		}
	}
	defer f.current.Add(-1)

	f.mu.Lock()
	f.inputs = append(f.inputs, input)
	f.mu.Unlock()

	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return types.StepSummaryResult{}, ctx.Err()
		}
	}

	key := ""
	if input.ActionText != nil {
		key = *input.ActionText
	}
	if f.failFor != nil && f.failFor[key] {
		return types.StepSummaryResult{}, constants.ErrAISummarizationFailed
	}
	if f.err != nil {
		return types.StepSummaryResult{}, f.err
	}

	return types.StepSummaryResult{
		Output:     types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."},
		VisionUsed: len(input.ImageData) > 0,
	}, nil
}

func (f *fakeStepSummarizer) capturedInputs() []types.StepSummaryInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]types.StepSummaryInput(nil), f.inputs...)
}

func (f *stepsFixture) expectSummarizeLoads(step *models.Step, neighbors []*models.Step) {
	f.steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil).Once()
	f.expectGuide(f.guide, nil)
	f.steps.On("GetByGuideID", mock.Anything, f.guide.ID.String()).Return(neighbors, nil).Once()
}

func (f *stepsFixture) expectSummarizeUpdate(step *models.Step) *models.Step {
	updated := *step
	title := "Click save"
	summary := "Saves the form."
	updated.Title = &title
	updated.Summary = &summary
	for _, asset := range step.MediaAssets {
		if asset != nil && asset.StoragePath != "" {
			f.expectPresign(asset.StoragePath, "https://cdn.example.com/"+asset.StoragePath)
		}
	}
	f.steps.On("Update", mock.Anything, mock.MatchedBy(func(dto *types.UpdateStepDTO) bool {
		return dto.ID == step.ID
	})).Return(&updated, nil).Once()
	return &updated
}

func TestStepsService_SummarizeStep_VisionModelAttachesScreenshot(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.vision = true
	step := *fixture.step
	step.ActionText = new("Click the save button")
	asset := fixture.mediaAsset("screenshot")
	asset.MimeType = new("image/png")
	asset.StepID = step.ID
	step.MediaAssets = []*models.MediaAsset{asset}

	previous := &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a-", Title: new("Open settings")}
	next := &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a1", ActionText: new("Confirm the change")}
	fixture.expectSummarizeLoads(&step, []*models.Step{previous, &step, next})
	fixture.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).
		Return(io.NopCloser(bytes.NewReader([]byte("png-bytes"))), nil).Once()
	var capturedDTO *types.UpdateStepDTO
	updated := step
	updated.Title = new("Click save")
	updated.Summary = new("Saves the form.")
	fixture.steps.On("Update", mock.Anything, mock.MatchedBy(func(dto *types.UpdateStepDTO) bool {
		capturedDTO = dto
		return dto.ID == step.ID
	})).Return(&updated, nil).Once()
	fixture.expectPresign(asset.StoragePath, "https://cdn.example.com/shot.png")

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, step.ID.String())

	// THEN
	require.NoError(t, err)
	assert.True(t, result.VisionUsed)
	assert.Equal(t, "Click save", result.Output.Title)
	require.NotNil(t, result.Step.Title)
	assert.Equal(t, "Click save", *result.Step.Title)
	require.NotNil(t, capturedDTO)
	assert.Equal(t, step.ID, capturedDTO.ID)
	require.NotNil(t, capturedDTO.Title)
	assert.Equal(t, "Click save", *capturedDTO.Title)
	require.NotNil(t, capturedDTO.Summary)
	assert.Equal(t, "Saves the form.", *capturedDTO.Summary)
	assert.Nil(t, capturedDTO.ActionText, "summarize must not write action_text")
	assert.Nil(t, capturedDTO.Notes)
	assert.Nil(t, capturedDTO.URL)
	assert.Nil(t, capturedDTO.CanvasContent)

	inputs := fixture.summarizer.capturedInputs()
	require.Len(t, inputs, 1)
	assert.Equal(t, fixture.guide.Title, inputs[0].GuideTitle)
	assert.Equal(t, "Open settings", inputs[0].PreviousLine)
	assert.Equal(t, "Confirm the change", inputs[0].NextLine)
	assert.Equal(t, []byte("png-bytes"), inputs[0].ImageData)
	assert.Equal(t, "image/png", inputs[0].ImageMimeType)
	require.NotNil(t, inputs[0].ActionText)
	assert.Equal(t, "Click the save button", *inputs[0].ActionText)
}

func TestStepsService_SummarizeStep_TextOnlyModelNeverFetchesImage(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.vision = false
	step := *fixture.step
	asset := fixture.mediaAsset("screenshot")
	asset.MimeType = new("image/png")
	asset.StepID = step.ID
	step.MediaAssets = []*models.MediaAsset{asset}
	fixture.expectSummarizeLoads(&step, []*models.Step{&step})
	fixture.expectSummarizeUpdate(&step)

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, step.ID.String())

	// THEN
	require.NoError(t, err)
	assert.False(t, result.VisionUsed)
	inputs := fixture.summarizer.capturedInputs()
	require.Len(t, inputs, 1)
	assert.Empty(t, inputs[0].ImageData)
}

func TestStepsService_SummarizeStep_ImageProblemsFallBackToTextOnly(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		asset func(f *stepsFixture) *models.MediaAsset
		setup func(f *stepsFixture, asset *models.MediaAsset)
	}{
		{
			name: "fetch failure",
			asset: func(f *stepsFixture) *models.MediaAsset {
				a := f.mediaAsset("screenshot")
				a.MimeType = new("image/png")
				return a
			},
			setup: func(f *stepsFixture, asset *models.MediaAsset) {
				f.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).
					Return(io.NopCloser(bytes.NewReader(nil)), assert.AnError).Once()
			},
		},
		{
			name: "oversized image",
			asset: func(f *stepsFixture) *models.MediaAsset {
				a := f.mediaAsset("screenshot")
				a.MimeType = new("image/png")
				return a
			},
			setup: func(f *stepsFixture, asset *models.MediaAsset) {
				oversized := bytes.Repeat([]byte("x"), (8<<20)+1)
				f.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).
					Return(io.NopCloser(bytes.NewReader(oversized)), nil).Once()
			},
		},
		{
			name: "wrong mime type is rejected without fetch",
			asset: func(f *stepsFixture) *models.MediaAsset {
				a := f.mediaAsset("drawing")
				a.MimeType = new("image/svg+xml")
				a.StoragePath = strings.Replace(a.StoragePath, ".webp", ".svg", 1)
				return a
			},
			setup: func(f *stepsFixture, asset *models.MediaAsset) {},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			fixture.summarizer.vision = true
			step := *fixture.step
			asset := tc.asset(fixture)
			asset.StepID = step.ID
			step.MediaAssets = []*models.MediaAsset{asset}
			fixture.expectSummarizeLoads(&step, []*models.Step{&step})
			tc.setup(fixture, asset)
			fixture.expectSummarizeUpdate(&step)

			// WHEN
			result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, step.ID.String())

			// THEN
			require.NoError(t, err)
			assert.False(t, result.VisionUsed)
			inputs := fixture.summarizer.capturedInputs()
			require.Len(t, inputs, 1)
			assert.Empty(t, inputs[0].ImageData)
		})
	}
}

func TestStepsService_SummarizeStep_DisabledSummarizerFailsBeforeWork(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.enabled = false

	// WHEN
	_, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, fixture.step.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationNotConfigured)
	assert.Empty(t, fixture.summarizer.capturedInputs())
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
	fixture.expectSummarizeLoads(&step, []*models.Step{&step})
	fixture.expectSummarizeUpdate(&step)

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, step.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "Click save", result.Output.Title)
	inputs := fixture.summarizer.capturedInputs()
	require.Len(t, inputs, 1)
	require.NotNil(t, inputs[0].CanvasContent)
	assert.Equal(t, models.StepCanvasTypeCallout, inputs[0].CanvasContent.Type)
}

func TestStepsService_SummarizeStep_PublishesUpdatedEventWithoutBeforeUpdateHook(t *testing.T) {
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
	fixture.expectSummarizeLoads(&step, []*models.Step{&step})
	fixture.expectSummarizeUpdate(&step)
	// Event publication resolves the guide a second time.
	fixture.expectGuide(fixture.guide, nil)

	// WHEN
	_, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, step.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, 0, beforeCalls, "before-update hooks take UpdateStepRequest and must not run")
	assert.Equal(t, 1, afterCalls, "updated event must be published once per persisted step")
}

func TestStepsService_SummarizeStep_SummarizerFailurePersistsNothing(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.err = constants.ErrAISummarizationFailed
	step := *fixture.step
	fixture.expectSummarizeLoads(&step, []*models.Step{&step})

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), fixture.actor, step.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationFailed)
	assert.Nil(t, result)
}

func TestStepsService_SummarizeAllSteps_ConcurrencyOrderAndOverwrite(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.delay = 30 * time.Millisecond

	steps := make([]*models.Step, 0, 7)
	for i := 0; i < 7; i++ {
		step := &models.Step{
			ID:         uuid.New(),
			GuideID:    fixture.guide.ID,
			Type:       models.StepTypeInteraction,
			SortOrder:  fmt.Sprintf("a%d", i),
			ActionText: new(fmt.Sprintf("step-%d", i)),
			Title:      new("Old title"),
			Summary:    new("Old summary"),
		}
		steps = append(steps, step)
		updated := *step
		updated.Title = new("Click save")
		updated.Summary = new("Saves the form.")
		stepID := step.ID
		updatedCopy := updated
		fixture.steps.On("Update", mock.Anything, mock.MatchedBy(func(dto *types.UpdateStepDTO) bool {
			return dto.ID == stepID
		})).Return(&updatedCopy, nil).Once()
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
		require.NotNil(t, entry.Step)
		require.NotNil(t, entry.Step.Title)
		assert.Equal(t, "Click save", *entry.Step.Title, "existing titles must be overwritten")
	}
	assert.LessOrEqual(t, fixture.summarizer.maxSeen.Load(), int32(3))
	assert.Equal(t, int32(3), fixture.summarizer.maxSeen.Load(), "workers should saturate the concurrency limit")
}

func TestStepsService_SummarizeAllSteps_PartialFailureKeepsOrderAndCounts(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.failFor = map[string]bool{"bad-step": true}

	steps := []*models.Step{
		{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a0", ActionText: new("good-1"), Title: new("Old 1")},
		{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a1", ActionText: new("bad-step"), Title: new("Keep me")},
		{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeCanvas, SortOrder: "a2", CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader, HeadingText: new("Section")}},
	}
	for _, index := range []int{0, 2} {
		step := steps[index]
		stepID := step.ID
		updated := *step
		updated.Title = new("Click save")
		updated.Summary = new("Saves the form.")
		fixture.steps.On("Update", mock.Anything, mock.MatchedBy(func(dto *types.UpdateStepDTO) bool {
			return dto.ID == stepID
		})).Return(&updated, nil).Once()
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
	assert.Nil(t, result.Results[1].Step)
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
	assert.Empty(t, fixture.summarizer.capturedInputs(), "cancelled context must not dispatch new work")
}

func TestStepsService_SummarizeAllSteps_DisabledFailsBeforeWork(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.enabled = false

	// WHEN
	_, err := fixture.service.SummarizeAllSteps(context.Background(), fixture.actor, fixture.guide.ID.String())

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationNotConfigured)
}
