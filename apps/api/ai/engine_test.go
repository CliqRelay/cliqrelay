package ai

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	genkitaipb "github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core/status"
)

type testOutput struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

type ctxKey string

func textResponse(text string) *genkitaipb.ModelResponse {
	return &genkitaipb.ModelResponse{
		Message: &genkitaipb.Message{
			Role:    genkitaipb.RoleModel,
			Content: []*genkitaipb.Part{genkitaipb.NewTextPart(text)},
		},
	}
}

func newFakeEngine(spec ModelSpec, gen generateFunc) *Engine {
	return &Engine{
		spec:     spec,
		modelRef: "openai/" + spec.ID,
		timeout:  time.Minute,
		logger:   slog.New(slog.DiscardHandler),
		generate: gen,
	}
}

func TestNewEngine_DisabledWithoutModel(t *testing.T) {
	t.Parallel()

	// GIVEN
	engine, err := NewEngine(Config{})
	require.NoError(t, err)

	// WHEN
	result, genErr := GenerateData[testOutput](context.Background(), engine, Request{Name: "test", Prompt: "hello"})

	// THEN
	require.ErrorIs(t, genErr, ErrNotConfigured)
	assert.False(t, engine.Enabled())
	assert.False(t, engine.SupportsVision())
	assert.Empty(t, result.Output.Title)
}

func TestNewEngine_EnabledWithVisionModel(t *testing.T) {
	t.Parallel()

	// GIVEN
	engine, err := NewEngine(Config{
		BaseURL: "http://localhost:11434/v1",
		Model:   "gpt-4o",
	})

	// THEN
	require.NoError(t, err)
	assert.True(t, engine.Enabled())
	assert.True(t, engine.SupportsVision())
	assert.Equal(t, ModelSpec{ID: "gpt-4o", SupportsVision: true}, engine.Model())
}

func TestGenerateData_DecodesStructuredOutput(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		text         string
		finishReason genkitaipb.FinishReason
		generateErr  error
		wantErr      error
		wantTitle    string
	}{
		{name: "valid json decodes", text: `{"title":"Click save","summary":"Saves the form."}`, wantTitle: "Click save"},
		{name: "invalid json is invalid output", text: "not json at all", wantErr: ErrInvalidOutput},
		{name: "empty text is invalid output", text: "", wantErr: ErrInvalidOutput},
		{name: "whitespace text is invalid output", text: "   ", wantErr: ErrInvalidOutput},
		{name: "transport error is model failure", generateErr: errors.New("connection refused"), wantErr: ErrModelFailure},
		{name: "blocked finish is model failure", text: `{"title":"Click save","summary":"Saves the form."}`, finishReason: genkitaipb.FinishReasonBlocked, wantErr: ErrModelFailure},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			engine := newFakeEngine(ModelSpec{ID: "gpt-4o", SupportsVision: true}, func(context.Context, *Engine, Request) (*genkitaipb.ModelResponse, error) {
				resp := textResponse(tc.text)
				resp.FinishReason = tc.finishReason
				return resp, tc.generateErr
			})

			// WHEN
			result, err := GenerateData[testOutput](context.Background(), engine, Request{Name: "test", Prompt: "prompt"})

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				if errors.Is(tc.wantErr, ErrInvalidOutput) && tc.text != "" {
					assert.Contains(t, err.Error(), tc.text)
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantTitle, result.Output.Title)
			assert.Equal(t, "gpt-4o", result.ModelID)
			assert.False(t, result.VisionUsed)
		})
	}
}

func TestGenerateData_GenkitInvalidOutputMapsToInvalidOutput(t *testing.T) {
	t.Parallel()

	// GIVEN
	engine := newFakeEngine(ModelSpec{ID: "gpt-4o", SupportsVision: true}, func(context.Context, *Engine, Request) (*genkitaipb.ModelResponse, error) {
		return nil, status.Errorf(status.ErrInvalidOutput, "model failed to generate output matching expected schema")
	})

	// WHEN
	_, err := GenerateData[testOutput](context.Background(), engine, Request{Name: "test", Prompt: "prompt"})

	// THEN
	require.ErrorIs(t, err, ErrInvalidOutput)
	assert.NotErrorIs(t, err, ErrModelFailure)
}

func TestNewEngine_GenkitAccessor(t *testing.T) {
	t.Parallel()

	// GIVEN
	enabled, err := NewEngine(Config{BaseURL: "http://localhost:11434/v1", Model: "llama3.2"})
	require.NoError(t, err)
	disabled, err := NewEngine(Config{})
	require.NoError(t, err)

	// THEN
	assert.NotNil(t, enabled.Genkit())
	assert.Nil(t, disabled.Genkit())
}

func TestGenerateData_MediaAttachments(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		spec        ModelSpec
		wantMedia   int
		wantVision  bool
		promptMedia []MediaPart
	}{
		{name: "vision model attaches media", spec: ModelSpec{ID: "gpt-4o", SupportsVision: true}, promptMedia: []MediaPart{{Data: []byte("png-bytes"), MimeType: "image/png"}}, wantMedia: 1, wantVision: true},
		{name: "non-vision model strips media", spec: ModelSpec{ID: "llama3.2", SupportsVision: false}, promptMedia: []MediaPart{{Data: []byte("png-bytes"), MimeType: "image/png"}}, wantMedia: 0, wantVision: false},
		{name: "text request sends no media", spec: ModelSpec{ID: "gpt-4o", SupportsVision: true}, wantMedia: 0, wantVision: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			var capturedMedia int
			engine := newFakeEngine(tc.spec, func(_ context.Context, _ *Engine, req Request) (*genkitaipb.ModelResponse, error) {
				capturedMedia = len(req.Media)
				return textResponse(`{"title":"T","summary":"S"}`), nil
			})

			// WHEN
			result, err := GenerateData[testOutput](context.Background(), engine, Request{Name: "test", Prompt: "p", Media: tc.promptMedia})

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantMedia, capturedMedia)
			assert.Equal(t, tc.wantVision, result.VisionUsed)
		})
	}
}

func TestGenerateText_ReturnsText(t *testing.T) {
	t.Parallel()

	// GIVEN
	engine := newFakeEngine(ModelSpec{ID: "llama3.2"}, func(context.Context, *Engine, Request) (*genkitaipb.ModelResponse, error) {
		return textResponse("plain text result"), nil
	})

	// WHEN
	result, err := GenerateText(context.Background(), engine, Request{Name: "test", Prompt: "p"})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "plain text result", result.Output)
	assert.Equal(t, "plain text result", result.Text)
	assert.False(t, result.VisionUsed)
}

func TestGenerate_ForwardsCallerContextWithTimeout(t *testing.T) {
	t.Parallel()

	// GIVEN
	var capturedCtx context.Context
	engine := newFakeEngine(ModelSpec{ID: "gpt-4o", SupportsVision: true}, func(ctx context.Context, _ *Engine, _ Request) (*genkitaipb.ModelResponse, error) {
		capturedCtx = ctx
		return textResponse("ok"), nil
	})
	parent := context.WithValue(context.Background(), ctxKey("k"), "v")

	// WHEN
	_, err := GenerateText(parent, engine, Request{Name: "test", Prompt: "p"})

	// THEN
	require.NoError(t, err)
	require.NotNil(t, capturedCtx)
	assert.Equal(t, "v", capturedCtx.Value(ctxKey("k")))
	deadline, ok := capturedCtx.Deadline()
	assert.True(t, ok)
	assert.True(t, time.Until(deadline) > 0)
}

func TestGenerate_CancelledContextWrapsContextError(t *testing.T) {
	t.Parallel()

	// GIVEN
	engine := newFakeEngine(ModelSpec{ID: "gpt-4o", SupportsVision: true}, func(ctx context.Context, _ *Engine, _ Request) (*genkitaipb.ModelResponse, error) {
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// WHEN
	_, err := GenerateText(ctx, engine, Request{Name: "test", Prompt: "p"})

	// THEN
	require.ErrorIs(t, err, ErrModelFailure)
	require.ErrorIs(t, err, context.Canceled)
}

func TestGenerate_LogsMetadataWithoutSecrets(t *testing.T) {
	t.Parallel()

	// GIVEN
	var buf bytes.Buffer
	engine := newFakeEngine(ModelSpec{ID: "gpt-4o", SupportsVision: true}, func(context.Context, *Engine, Request) (*genkitaipb.ModelResponse, error) {
		return textResponse(`{"title":"T","summary":"S"}`), nil
	})
	engine.logger = slog.New(slog.NewTextHandler(&buf, nil))

	// WHEN
	_, err := GenerateData[testOutput](context.Background(), engine, Request{
		Name:   "summarize-step",
		Prompt: "SECRET_PROMPT_TEXT",
		Media:  []MediaPart{{Data: []byte("SECRET_MEDIA_BYTES"), MimeType: "image/png"}},
	})

	// THEN
	require.NoError(t, err)
	output := buf.String()
	assert.Contains(t, output, "summarize-step")
	assert.Contains(t, output, "gpt-4o")
	assert.Contains(t, output, "vision_used=true")
	assert.NotContains(t, output, "SECRET_PROMPT_TEXT")
	assert.NotContains(t, output, "SECRET_MEDIA_BYTES")
	assert.False(t, strings.Contains(output, "sk-secret"))
}
