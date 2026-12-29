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

func TestSummarizer_Summarize(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name                    string
		input                   types.StepSummaryInput
		withImageData           bool
		disabled                bool
		structuredOutputs       []types.StepSummaryOutput
		structuredErrs          []error
		structuredVision        []bool
		textModel               string
		textErr                 error
		wantOutput              types.StepSummaryOutput
		wantVisionUsed          bool
		wantErr                 error
		wantStructuredWithImage []bool
		wantStructuredCalls     int
		wantTextCalls           int
	}{
		{
			name:                    "returns structured output from primary attempt with image",
			input:                   testInput(),
			withImageData:           true,
			structuredOutputs:       []types.StepSummaryOutput{{Title: " Click save ", Summary: " Saves the form. "}},
			structuredVision:        []bool{true},
			wantOutput:              types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."},
			wantVisionUsed:          true,
			wantStructuredWithImage: []bool{true},
			wantStructuredCalls:     1,
		},
		{
			name:                    "retries structured without image after malformed primary output",
			input:                   testInput(),
			structuredOutputs:       []types.StepSummaryOutput{{Title: "", Summary: "Has no title."}, {Title: "Click save", Summary: "Saves the form."}},
			structuredVision:        []bool{true, true},
			wantOutput:              types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."},
			wantStructuredWithImage: []bool{false, false},
			wantStructuredCalls:     2,
		},
		{
			name:                    "retries structured without image after primary model failure",
			input:                   testInput(),
			structuredErrs:          []error{ai.ErrModelFailure},
			wantOutput:              types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."},
			wantStructuredWithImage: []bool{false, false},
			wantStructuredCalls:     2,
		},
		{
			name:                    "falls back to text after both structured attempts fail",
			input:                   testInput(),
			structuredErrs:          []error{ai.ErrInvalidOutput, ai.ErrModelFailure},
			textModel:               "  Clicks the save button\nand submits the form. ",
			wantOutput:              types.StepSummaryOutput{Title: "Click the save button", Summary: "Clicks the save button and submits the form."},
			wantStructuredWithImage: []bool{false, false},
			wantStructuredCalls:     2,
			wantTextCalls:           1,
		},
		{
			name:                "text fallback title uses action text",
			input:               types.StepSummaryInput{Type: models.StepTypeInteraction, ActionText: new("Open settings")},
			structuredErrs:      []error{ai.ErrModelFailure, ai.ErrModelFailure},
			textModel:           "A short summary.",
			wantOutput:          types.StepSummaryOutput{Title: "Open settings", Summary: "A short summary."},
			wantStructuredCalls: 2,
			wantTextCalls:       1,
		},
		{
			name:                "text fallback title uses canvas heading",
			input:               types.StepSummaryInput{Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout, HeadingText: new("Heads up")}},
			structuredErrs:      []error{ai.ErrModelFailure, ai.ErrModelFailure},
			textModel:           "A short summary.",
			wantOutput:          types.StepSummaryOutput{Title: "Heads up", Summary: "A short summary."},
			wantStructuredCalls: 2,
			wantTextCalls:       1,
		},
		{
			name:                "text fallback title uses code caption",
			input:               types.StepSummaryInput{Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCode, Caption: new("install.sh")}},
			structuredErrs:      []error{ai.ErrModelFailure, ai.ErrModelFailure},
			textModel:           "A short summary.",
			wantOutput:          types.StepSummaryOutput{Title: "install.sh", Summary: "A short summary."},
			wantStructuredCalls: 2,
			wantTextCalls:       1,
		},
		{
			name:                "text fallback title defaults to untitled step",
			input:               types.StepSummaryInput{Type: models.StepTypeCanvas, CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout}},
			structuredErrs:      []error{ai.ErrModelFailure, ai.ErrModelFailure},
			textModel:           "A short summary.",
			wantOutput:          types.StepSummaryOutput{Title: "Untitled step", Summary: "A short summary."},
			wantStructuredCalls: 2,
			wantTextCalls:       1,
		},
		{
			name:                "fails when fallback text is empty",
			input:               testInput(),
			structuredErrs:      []error{ai.ErrModelFailure, ai.ErrModelFailure},
			textModel:           "   ",
			wantErr:             constants.ErrAISummarizationFailed,
			wantStructuredCalls: 2,
			wantTextCalls:       1,
		},
		{
			name:                "fails when fallback model errors",
			input:               testInput(),
			structuredErrs:      []error{ai.ErrModelFailure, ai.ErrModelFailure},
			textErr:             errors.New("provider exploded with detail"),
			wantErr:             constants.ErrAISummarizationFailed,
			wantStructuredCalls: 2,
			wantTextCalls:       1,
		},
		{
			name:                "returns not configured when model is not configured",
			input:               testInput(),
			structuredErrs:      []error{ai.ErrNotConfigured, ai.ErrNotConfigured},
			textErr:             ai.ErrNotConfigured,
			wantErr:             constants.ErrAISummarizationNotConfigured,
			wantStructuredCalls: 2,
			wantTextCalls:       1,
		},
		{
			name:                "truncates structured output to title and summary limits",
			input:               testInput(),
			structuredOutputs:   []types.StepSummaryOutput{{Title: strings.Repeat("t", 200), Summary: strings.Repeat("s", 600)}},
			wantOutput:          types.StepSummaryOutput{Title: strings.Repeat("t", 120), Summary: strings.Repeat("s", 500)},
			wantStructuredCalls: 1,
		},
		{
			name:                    "structured attempt is text only when input has no image data",
			input:                   testInput(),
			wantOutput:              types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."},
			wantStructuredWithImage: []bool{false},
			wantStructuredCalls:     1,
		},
		{
			name:                "rejects empty structured summary then succeeds on retry",
			input:               testInput(),
			structuredOutputs:   []types.StepSummaryOutput{{Title: "Has title", Summary: "  "}, {Title: "Click save", Summary: "Saves the form."}},
			wantOutput:          types.StepSummaryOutput{Title: "Click save", Summary: "Saves the form."},
			wantStructuredCalls: 2,
		},
		{
			name:     "returns not configured when summarizer is disabled",
			input:    testInput(),
			disabled: true,
			wantErr:  constants.ErrAISummarizationNotConfigured,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			port := &fakeGenerationPort{
				structuredOutputs: tc.structuredOutputs,
				structuredErrs:    tc.structuredErrs,
				structuredVision:  tc.structuredVision,
				textModel:         tc.textModel,
				textErr:           tc.textErr,
			}
			summarizer := newTestSummarizer(port)
			if tc.disabled {
				summarizer.enabled = false
			}
			input := tc.input
			if tc.withImageData {
				input.ImageData = []byte("png-bytes")
				input.ImageMimeType = "image/png"
			}

			// WHEN
			result, err := summarizer.Summarize(context.Background(), input)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.NotContains(t, err.Error(), "provider exploded")
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.wantOutput, result.Output)
				assert.Equal(t, tc.wantVisionUsed, result.VisionUsed)
			}
			assert.Len(t, port.structuredInputs, tc.wantStructuredCalls)
			assert.Len(t, port.textInputs, tc.wantTextCalls)
			if tc.wantStructuredWithImage != nil {
				assert.Equal(t, tc.wantStructuredWithImage, port.structuredWithImage)
			}
		})
	}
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

	testCases := []struct {
		name             string
		baseURL          string
		model            string
		nilEngine        bool
		wantEnabled      bool
		wantVision       bool
		wantSummarizeErr error
	}{
		{name: "vision model engine is enabled and supports vision", baseURL: "http://localhost:11434/v1", model: "gpt-6-luna", wantEnabled: true, wantVision: true},
		{name: "empty config engine is disabled", wantSummarizeErr: constants.ErrAISummarizationNotConfigured},
		{name: "nil engine is disabled", nilEngine: true, wantSummarizeErr: constants.ErrAISummarizationNotConfigured},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			var engine *ai.Engine
			logger := slog.New(slog.DiscardHandler)
			if tc.nilEngine {
				logger = nil
			} else {
				var err error
				engine, err = ai.NewEngine(ai.Config{BaseURL: tc.baseURL, Model: tc.model})
				require.NoError(t, err)
			}
			summarizer := NewStepSummarizer(engine, logger)

			// THEN
			assert.Equal(t, tc.wantEnabled, summarizer.Enabled())
			assert.Equal(t, tc.wantVision, summarizer.SupportsVision())
			if tc.wantSummarizeErr != nil {
				_, err := summarizer.Summarize(context.Background(), testInput())
				require.ErrorIs(t, err, tc.wantSummarizeErr)
			}
		})
	}
}
