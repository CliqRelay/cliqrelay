package steps_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
	"testing"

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
	f.steps.On("GetNeighbors", mock.Anything, f.guide.ID.String(), step.SortOrder).Return(previous, next, nil).Once()
}

func TestStepsService_SummarizeStep(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name              string
		vision            bool
		actionText        string
		mimeType          string
		fileSuffix        string
		imageData         []byte
		storageErr        bool
		expectFetch       bool
		previousText      string
		nextText          string
		wantVisionUsed    bool
		wantImageData     []byte
		wantImageMimeType string
	}{
		{
			name:              "vision model attaches screenshot",
			vision:            true,
			actionText:        "Click the save button",
			mimeType:          "image/png",
			imageData:         pngScreenshotBytes(),
			expectFetch:       true,
			previousText:      "Open settings",
			nextText:          "Confirm the change",
			wantVisionUsed:    true,
			wantImageData:     pngScreenshotBytes(),
			wantImageMimeType: "image/png",
		},
		{
			name:        "declared image with html bytes falls back to text only",
			vision:      true,
			mimeType:    "image/png",
			imageData:   []byte("<html><body>not an image</body></html>"),
			expectFetch: true,
		},
		{
			name:              "generic declared mime uses extension and sniffed webp",
			vision:            true,
			mimeType:          "application/octet-stream",
			imageData:         webpScreenshotBytes(),
			expectFetch:       true,
			wantVisionUsed:    true,
			wantImageData:     webpScreenshotBytes(),
			wantImageMimeType: "image/webp",
		},
		{
			name:     "text only model never fetches image",
			vision:   false,
			mimeType: "image/png",
		},
		{
			name:        "falls back to text only when fetch fails",
			vision:      true,
			mimeType:    "image/png",
			storageErr:  true,
			expectFetch: true,
		},
		{
			name:        "falls back to text only when image is oversized",
			vision:      true,
			mimeType:    "image/png",
			imageData:   bytes.Repeat([]byte("x"), (8<<20)+1),
			expectFetch: true,
		},
		{
			name:       "rejects unsupported mime type without fetch",
			vision:     true,
			mimeType:   "image/svg+xml",
			fileSuffix: ".svg",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			fixture.summarizer.Vision = tc.vision
			step := *fixture.step
			if tc.actionText != "" {
				step.ActionText = new(tc.actionText)
			}
			asset := fixture.mediaAsset("screenshot")
			asset.MimeType = new(tc.mimeType)
			if tc.fileSuffix != "" {
				asset.StoragePath = strings.Replace(asset.StoragePath, ".webp", tc.fileSuffix, 1)
			}
			asset.StepID = step.ID
			step.MediaAssets = []*models.MediaAsset{asset}

			var previous, next *models.Step
			if tc.previousText != "" {
				previous = &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a-", ActionText: new(tc.previousText)}
			}
			if tc.nextText != "" {
				next = &models.Step{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction, SortOrder: "a1", ActionText: new(tc.nextText)}
			}
			fixture.expectSummarizeLoads(&step, previous, next)
			if tc.expectFetch {
				var fetchErr error
				if tc.storageErr {
					fetchErr = assert.AnError
				}
				fixture.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).
					Return(io.NopCloser(bytes.NewReader(tc.imageData)), fetchErr).Once()
			}

			// WHEN
			result, err := fixture.service.SummarizeStep(context.Background(), &step, fixture.guide.Title)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantVisionUsed, result.VisionUsed)
			assert.Equal(t, "Click save", result.Output.Title)
			fixture.steps.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)

			inputs := fixture.summarizer.CapturedInputs()
			require.Len(t, inputs, 1)
			assert.Equal(t, fixture.guide.Title, inputs[0].GuideTitle)
			assert.Equal(t, tc.previousText, inputs[0].PreviousLine)
			assert.Equal(t, tc.nextText, inputs[0].NextLine)
			assert.Equal(t, tc.wantImageMimeType, inputs[0].ImageMimeType)
			if len(tc.wantImageData) == 0 {
				assert.Empty(t, inputs[0].ImageData)
			} else {
				assert.Equal(t, tc.wantImageData, inputs[0].ImageData)
			}
			if tc.actionText != "" {
				require.NotNil(t, inputs[0].ActionText)
				assert.Equal(t, tc.actionText, *inputs[0].ActionText)
			}
		})
	}
}

func TestStepsService_SummarizeStep_DisabledSummarizerFailsBeforeWork(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	fixture.summarizer.IsEnabled = false

	// WHEN
	_, err := fixture.service.SummarizeStep(context.Background(), fixture.step, fixture.guide.Title)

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
	result, err := fixture.service.SummarizeStep(context.Background(), &step, fixture.guide.Title)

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
	result, err := fixture.service.SummarizeStep(context.Background(), &step, fixture.guide.Title)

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
	result, err := fixture.service.SummarizeStep(context.Background(), &step, fixture.guide.Title)

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationFailed)
	assert.Nil(t, result)
}

func TestStepsService_SummarizeStep_NeighborLookupFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	step := *fixture.step
	fixture.steps.On("GetNeighbors", mock.Anything, fixture.guide.ID.String(), step.SortOrder).Return(nil, nil, assert.AnError).Once()

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), &step, fixture.guide.Title)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, result)
	assert.Empty(t, fixture.summarizer.CapturedInputs())
}

func TestStepsService_SummarizeStep_NilStep(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)

	// WHEN
	result, err := fixture.service.SummarizeStep(context.Background(), nil, fixture.guide.Title)

	// THEN
	require.ErrorIs(t, err, constants.ErrStepNotFound)
	assert.Nil(t, result)
	assert.Empty(t, fixture.summarizer.CapturedInputs())
}

type blockingReadCloser struct {
	closed chan struct{}
	once   sync.Once
}

func newBlockingReadCloser() *blockingReadCloser {
	return &blockingReadCloser{closed: make(chan struct{})}
}

func (r *blockingReadCloser) Read([]byte) (int, error) {
	<-r.closed
	return 0, io.EOF
}

func (r *blockingReadCloser) Close() error {
	r.once.Do(func() { close(r.closed) })
	return nil
}

func (r *blockingReadCloser) isClosed() bool {
	select {
	case <-r.closed:
		return true
	default:
		return false
	}
}

func TestStepsService_SummarizeStep_ImageReadStopsWhenContextIsDone(t *testing.T) {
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
	reader := newBlockingReadCloser()
	fixture.storage.On("GetObject", mock.Anything, "test-bucket", asset.StoragePath).Return(reader, nil).Once()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// WHEN
	result, err := fixture.service.SummarizeStep(ctx, &step, fixture.guide.Title)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "Click save", result.Output.Title)
	assert.True(t, reader.isClosed())
	inputs := fixture.summarizer.CapturedInputs()
	require.Len(t, inputs, 1)
	assert.Empty(t, inputs[0].ImageData)
}
