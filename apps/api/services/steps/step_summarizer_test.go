package steps

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/ai"
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type fakeGenerationPort struct {
	blockOnCtx          bool
	vision              bool
	structuredOutputs   []types.StepSummaryOutput
	structuredErrs      []error
	structuredVision    []bool
	structuredInputs    []types.StepSummaryInput
	structuredWithImage []bool

	textModel  string
	textErr    error
	textInputs []types.StepSummaryInput
}

func (f *fakeGenerationPort) SupportsVision() bool {
	return f.vision
}

func (f *fakeGenerationPort) GenerateStructured(ctx context.Context, input types.StepSummaryInput, withImage bool) (ai.Result[types.StepSummaryOutput], error) {
	index := len(f.structuredInputs)
	f.structuredInputs = append(f.structuredInputs, input)
	f.structuredWithImage = append(f.structuredWithImage, withImage)
	if f.blockOnCtx {
		<-ctx.Done()
		return ai.Result[types.StepSummaryOutput]{}, ctx.Err()
	}
	if index < len(f.structuredErrs) && f.structuredErrs[index] != nil {
		return ai.Result[types.StepSummaryOutput]{}, f.structuredErrs[index]
	}
	output := types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."}
	if index < len(f.structuredOutputs) {
		output = f.structuredOutputs[index]
	}
	vision := false
	if index < len(f.structuredVision) {
		vision = f.structuredVision[index]
	}
	return ai.Result[types.StepSummaryOutput]{Output: output, VisionUsed: vision, ModelID: "test-model"}, nil
}

func (f *fakeGenerationPort) GenerateText(_ context.Context, input types.StepSummaryInput) (ai.Result[string], error) {
	f.textInputs = append(f.textInputs, input)
	if f.textErr != nil {
		return ai.Result[string]{}, f.textErr
	}
	return ai.Result[string]{Output: f.textModel, Text: f.textModel, ModelID: "test-model"}, nil
}

func newTestSummarizer(port generationPort) *stepSummarizer {
	if fake, ok := port.(*fakeGenerationPort); ok {
		fake.vision = true
	}
	return &stepSummarizer{
		port:    port,
		enabled: true,
		logger:  slog.New(slog.DiscardHandler),
	}
}

func TestImageEligible(t *testing.T) {
	t.Parallel()

	withImage := testInput()
	withImage.ImageData = []byte("png-bytes")
	withImage.ImageMimeType = "image/png"

	noData := testInput()
	noData.ImageMimeType = "image/png"

	noMime := testInput()
	noMime.ImageData = []byte("png-bytes")

	testCases := []struct {
		name           string
		withImage      bool
		supportsVision bool
		input          types.StepSummaryInput
		want           bool
	}{
		{name: "image attached when every condition holds", withImage: true, supportsVision: true, input: withImage, want: true},
		{name: "image skipped when the attempt is text only", withImage: false, supportsVision: true, input: withImage, want: false},
		{name: "image skipped when the model has no vision", withImage: true, supportsVision: false, input: withImage, want: false},
		{name: "image skipped without image data", withImage: true, supportsVision: true, input: noData, want: false},
		{name: "image skipped without a mime type", withImage: true, supportsVision: true, input: noMime, want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// WHEN
			got := imageEligible(tc.withImage, tc.supportsVision, tc.input)

			// THEN
			assert.Equal(t, tc.want, got)
		})
	}
}

func testInput() types.StepSummaryInput {
	return types.StepSummaryInput{
		Type:       models.StepTypeInteraction,
		ActionText: new("Click the save button"),
	}
}

func TestSummarizer_Summarize_StructuredPrimary(t *testing.T) {
	t.Parallel()

	// GIVEN
	port := &fakeGenerationPort{
		structuredOutputs: []types.StepSummaryOutput{{Title: " Click save ", Summary: " Saves the form. "}},
		structuredVision:  []bool{true},
	}
	summarizer := newTestSummarizer(port)
	input := testInput()
	input.ImageData = []byte("png-bytes")
	input.ImageMimeType = "image/png"

	// WHEN
	result, err := summarizer.Summarize(context.Background(), input)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."}, result.Output)
	assert.True(t, result.VisionUsed)
	require.Len(t, port.structuredInputs, 1)
	require.Len(t, port.structuredWithImage, 1)
	assert.True(t, port.structuredWithImage[0])
	assert.Equal(t, "image/png", port.structuredInputs[0].ImageMimeType)
	assert.Empty(t, port.textInputs)
}

func TestSummarizer_Summarize_Disabled(t *testing.T) {
	t.Parallel()

	// GIVEN
	port := &fakeGenerationPort{}
	summarizer := newTestSummarizer(port)
	summarizer.enabled = false

	// WHEN
	_, err := summarizer.Summarize(context.Background(), testInput())

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationNotConfigured)
	assert.Empty(t, port.structuredInputs)
	assert.Empty(t, port.textInputs)
}

func TestSummarizer_Summarize_StructuredRetryWithoutMedia(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		port *fakeGenerationPort
	}{
		{
			name: "malformed primary output retries structured text-only",
			port: &fakeGenerationPort{
				structuredOutputs: []types.StepSummaryOutput{
					{Title: "", Summary: "Has no title."},
					{Title: "Click save", Summary: "Saves the form."},
				},
				structuredVision: []bool{true, true},
			},
		},
		{
			name: "primary model failure retries structured text-only",
			port: &fakeGenerationPort{
				structuredErrs: []error{ai.ErrModelFailure},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			summarizer := newTestSummarizer(tc.port)
			input := testInput()
			input.ImageData = []byte("png-bytes")
			input.ImageMimeType = "image/png"

			// WHEN
			result, err := summarizer.Summarize(context.Background(), input)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, "Click save", result.Output.Title)
			assert.False(t, result.VisionUsed)
			require.Len(t, tc.port.structuredInputs, 2)
			require.Len(t, tc.port.structuredWithImage, 2)
			assert.False(t, tc.port.structuredWithImage[1])
			assert.Empty(t, tc.port.textInputs)
		})
	}
}

func TestSummarizer_Summarize_TextFallbackAfterBothStructuredAttempts(t *testing.T) {
	t.Parallel()

	// GIVEN
	port := &fakeGenerationPort{
		structuredErrs: []error{ai.ErrInvalidOutput, ai.ErrModelFailure},
		textModel:      "  Clicks the save button\nand submits the form. ",
	}
	summarizer := newTestSummarizer(port)

	// WHEN
	result, err := summarizer.Summarize(context.Background(), testInput())

	// THEN
	require.NoError(t, err)
	require.Len(t, port.structuredInputs, 2)
	require.Len(t, port.textInputs, 1)
	assert.Equal(t, "Click the save button", result.Output.Title)
	assert.Equal(t, "Clicks the save button and submits the form.", result.Output.Summary)
	assert.False(t, result.VisionUsed)
}

func TestSummarizer_Summarize_TextFallbackTitleChain(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		input     types.StepSummaryInput
		wantTitle string
	}{
		{
			name:      "uses action text",
			input:     types.StepSummaryInput{Type: models.StepTypeInteraction, ActionText: new("Open settings")},
			wantTitle: "Open settings",
		},
		{
			name:      "uses canvas heading",
			input:     types.StepSummaryInput{Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout, HeadingText: new("Heads up")}},
			wantTitle: "Heads up",
		},
		{
			name:      "uses code caption",
			input:     types.StepSummaryInput{Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCode, Caption: new("install.sh")}},
			wantTitle: "install.sh",
		},
		{
			name:      "falls back to untitled step",
			input:     types.StepSummaryInput{Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout}},
			wantTitle: "Untitled step",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			port := &fakeGenerationPort{
				structuredErrs: []error{ai.ErrModelFailure, ai.ErrModelFailure},
				textModel:      "A short summary.",
			}
			summarizer := newTestSummarizer(port)

			// WHEN
			result, err := summarizer.Summarize(context.Background(), tc.input)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantTitle, result.Output.Title)
		})
	}
}

func TestSummarizer_Summarize_Failures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		port    *fakeGenerationPort
		wantErr error
	}{
		{
			name: "empty fallback text fails with failed sentinel",
			port: &fakeGenerationPort{
				structuredErrs: []error{ai.ErrModelFailure, ai.ErrModelFailure},
				textModel:      "   ",
			},
			wantErr: constants.ErrAISummarizationFailed,
		},
		{
			name: "fallback model error fails with failed sentinel",
			port: &fakeGenerationPort{
				structuredErrs: []error{ai.ErrModelFailure, ai.ErrModelFailure},
				textErr:        errors.New("provider exploded with detail"),
			},
			wantErr: constants.ErrAISummarizationFailed,
		},
		{
			name: "not configured maps to not configured sentinel",
			port: &fakeGenerationPort{
				structuredErrs: []error{ai.ErrNotConfigured, ai.ErrNotConfigured},
				textErr:        ai.ErrNotConfigured,
			},
			wantErr: constants.ErrAISummarizationNotConfigured,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			summarizer := newTestSummarizer(tc.port)

			// WHEN
			_, err := summarizer.Summarize(context.Background(), testInput())

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.NotContains(t, err.Error(), "provider exploded")
		})
	}
}

func TestSummarizer_Summarize_TruncatesOutput(t *testing.T) {
	t.Parallel()

	// GIVEN
	port := &fakeGenerationPort{
		structuredOutputs: []types.StepSummaryOutput{{
			Title:   strings.Repeat("t", 200),
			Summary: strings.Repeat("s", 600),
		}},
	}
	summarizer := newTestSummarizer(port)

	// WHEN
	result, err := summarizer.Summarize(context.Background(), testInput())

	// THEN
	require.NoError(t, err)
	assert.Len(t, []rune(result.Output.Title), 120)
	assert.Len(t, []rune(result.Output.Summary), 500)
}

func TestSummarizer_Summarize_NoImageAttemptWithoutImageData(t *testing.T) {
	t.Parallel()

	// GIVEN
	port := &fakeGenerationPort{}
	summarizer := newTestSummarizer(port)

	// WHEN
	_, err := summarizer.Summarize(context.Background(), testInput())

	// THEN
	require.NoError(t, err)
	require.Len(t, port.structuredWithImage, 1)
	assert.False(t, port.structuredWithImage[0])
}

func TestSummarizer_Summarize_CancelledContextStopsRetries(t *testing.T) {
	t.Parallel()

	// GIVEN
	port := &fakeGenerationPort{
		structuredErrs: []error{ai.ErrModelFailure, ai.ErrModelFailure},
		textModel:      "Should never be reached.",
	}
	summarizer := newTestSummarizer(port)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// WHEN
	_, err := summarizer.Summarize(ctx, testInput())

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationFailed)
	assert.LessOrEqual(t, len(port.structuredInputs), 1)
	assert.Empty(t, port.textInputs)
}

func TestSummarizer_Summarize_TotalDeadlineStopsRetries(t *testing.T) {
	t.Parallel()

	// GIVEN a port that stays busy until its context is done, and a short total budget
	port := &fakeGenerationPort{blockOnCtx: true}
	summarizer := newTestSummarizer(port)
	summarizer.timeout = 30 * time.Millisecond

	// WHEN
	startedAt := time.Now()
	_, err := summarizer.Summarize(context.Background(), testInput())
	elapsed := time.Since(startedAt)

	// THEN the total deadline ends the first attempt and no retry runs
	require.ErrorIs(t, err, constants.ErrAISummarizationFailed)
	assert.Less(t, elapsed, 5*time.Second)
	require.Len(t, port.structuredInputs, 1)
	assert.Empty(t, port.textInputs)
}

func TestSummarizer_Summarize_InvalidStructuredOutputLogsWarningWithoutModelText(t *testing.T) {
	t.Parallel()

	// GIVEN both structured attempts return invalid output, then the text fallback succeeds
	var buf bytes.Buffer
	port := &fakeGenerationPort{
		structuredOutputs: []types.StepSummaryOutput{
			{Title: "SECRET_TITLE", Summary: "  "},
			{Title: "  ", Summary: "SECRET_SUMMARY"},
		},
		textModel: "A short summary.",
	}
	summarizer := newTestSummarizer(port)
	summarizer.logger = slog.New(slog.NewTextHandler(&buf, nil))
	input := testInput()
	input.ImageData = []byte("png-bytes")
	input.ImageMimeType = "image/png"

	// WHEN
	result, err := summarizer.Summarize(context.Background(), input)

	// THEN the fallback succeeds and each invalid attempt logs a warning without the model text
	require.NoError(t, err)
	assert.Equal(t, "A short summary.", result.Output.Summary)
	assert.Contains(t, buf.String(), "ai step summarization structured output invalid")
	assert.Contains(t, buf.String(), "with_image=true")
	assert.Contains(t, buf.String(), "with_image=false")
	assert.Contains(t, buf.String(), "reason=empty_summary")
	assert.Contains(t, buf.String(), "reason=empty_title")
	assert.NotContains(t, buf.String(), "SECRET_TITLE")
	assert.NotContains(t, buf.String(), "SECRET_SUMMARY")
}

func TestSummarizer_Summarize_LogsDoNotContainModelOutput(t *testing.T) {
	t.Parallel()

	// GIVEN
	var buf bytes.Buffer
	port := &fakeGenerationPort{
		structuredErrs: []error{
			fmt.Errorf("%w: SECRET_MODEL_OUTPUT", ai.ErrInvalidOutput),
			fmt.Errorf("%w: SECRET_MODEL_OUTPUT", ai.ErrInvalidOutput),
		},
		textErr: fmt.Errorf("%w: SECRET_PROVIDER_DETAIL", ai.ErrModelFailure),
	}
	summarizer := newTestSummarizer(port)
	summarizer.logger = slog.New(slog.NewTextHandler(&buf, nil))

	// WHEN
	_, err := summarizer.Summarize(context.Background(), testInput())

	// THEN
	require.ErrorIs(t, err, constants.ErrAISummarizationFailed)
	assert.NotContains(t, buf.String(), "SECRET_MODEL_OUTPUT")
	assert.NotContains(t, buf.String(), "SECRET_PROVIDER_DETAIL")
	assert.Contains(t, buf.String(), "invalid_output")
}

func TestSummarizer_Summarize_RejectsEmptyStructuredFields(t *testing.T) {
	t.Parallel()

	// GIVEN
	port := &fakeGenerationPort{
		structuredOutputs: []types.StepSummaryOutput{
			{Title: "Has title", Summary: "  "},
			{Title: "Click save", Summary: "Saves the form."},
		},
	}
	summarizer := newTestSummarizer(port)

	// WHEN
	result, err := summarizer.Summarize(context.Background(), testInput())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "Click save", result.Output.Title)
	require.Len(t, port.structuredInputs, 2)
}

func TestNewStepSummarizer_AgainstOpenAIStub(t *testing.T) {
	t.Parallel()

	// GIVEN an OpenAI-compatible stub serving a structured completion.
	var mu sync.Mutex
	var capturedBody []byte
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read stub request body: %v", err)
		}
		mu.Lock()
		capturedBody = body
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		response := map[string]any{
			"id":      "chatcmpl-test",
			"object":  "chat.completion",
			"created": 1,
			"model":   "gpt-6-luna",
			"choices": []map[string]any{
				{
					"index":         0,
					"message":       map[string]any{"role": "assistant", "content": `{"title":"Click save","summary":"Saves the form."}`},
					"finish_reason": "stop",
				},
			},
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("write stub response: %v", err)
		}
	}))
	t.Cleanup(stub.Close)

	engine, err := ai.NewEngine(ai.Config{BaseURL: stub.URL, APIKey: "sk-test", Model: "gpt-6-luna"})
	require.NoError(t, err)
	summarizer := NewStepSummarizer(engine, slog.New(slog.DiscardHandler))
	imageData := []byte("png-bytes")
	input := testInput()
	input.ImageData = imageData
	input.ImageMimeType = "image/png"

	// WHEN
	result, err := summarizer.Summarize(context.Background(), input)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."}, result.Output)
	assert.True(t, result.VisionUsed)

	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, capturedBody)
	var captured struct {
		Model string `json:"model"`
	}
	require.NoError(t, json.Unmarshal(capturedBody, &captured))
	assert.Equal(t, "gpt-6-luna", captured.Model)
	assert.Contains(t, string(capturedBody), "Click the save button")
	assert.Contains(t, string(capturedBody), "data:image/png;base64,"+base64.StdEncoding.EncodeToString(imageData))
}

func TestFormatStepFields_OversizedNotesAndCodeAreCapped(t *testing.T) {
	t.Parallel()

	// GIVEN
	oversized := strings.Repeat("x", 20000)
	input := types.StepSummaryInput{
		Type:       models.StepTypeCanvas,
		GuideTitle: oversized,
		Notes:      new(oversized),
		CanvasContent: &models.StepCanvasContent{
			Type:     models.StepCanvasTypeCode,
			BodyText: new(oversized),
			Code:     new(oversized),
		},
		PreviousLine: oversized,
		NextLine:     oversized,
	}

	// WHEN
	fields := formatStepFields(input)

	// THEN
	assert.LessOrEqual(t, len([]rune(fields)), maxStepFieldsChars)
	assert.NotContains(t, fields, oversized)
	assert.Contains(t, fields, "Notes:")
	assert.Contains(t, fields, "Canvas code:")
}

func TestNewStepSummarizer_EnabledAndVisionFromEngine(t *testing.T) {
	t.Parallel()

	// GIVEN
	visionEngine, err := ai.NewEngine(ai.Config{BaseURL: "http://localhost:11434/v1", Model: "gpt-6-luna"})
	require.NoError(t, err)
	disabledEngine, err := ai.NewEngine(ai.Config{})
	require.NoError(t, err)

	// WHEN / THEN
	summarizer := NewStepSummarizer(visionEngine, slog.New(slog.DiscardHandler))
	assert.True(t, summarizer.Enabled())
	assert.True(t, summarizer.SupportsVision())

	summarizer = NewStepSummarizer(disabledEngine, slog.New(slog.DiscardHandler))
	assert.False(t, summarizer.Enabled())
	assert.False(t, summarizer.SupportsVision())

	summarizer = NewStepSummarizer(nil, nil)
	assert.False(t, summarizer.Enabled())
	_, err = summarizer.Summarize(context.Background(), testInput())
	require.ErrorIs(t, err, constants.ErrAISummarizationNotConfigured)
}
