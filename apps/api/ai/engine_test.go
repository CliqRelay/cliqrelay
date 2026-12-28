package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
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

type openAIStub struct {
	server       *httptest.Server
	mu           sync.Mutex
	lastBody     []byte
	lastAuth     string
	content      string
	finishReason string
}

func newOpenAIStub(t *testing.T, content, finishReason string) *openAIStub {
	t.Helper()

	stub := &openAIStub{content: content, finishReason: finishReason}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read stub request body: %v", err)
		}
		stub.mu.Lock()
		stub.lastBody = body
		stub.lastAuth = r.Header.Get("Authorization")
		stub.mu.Unlock()

		finish := stub.finishReason
		if finish == "" {
			finish = "stop"
		}
		response := map[string]any{
			"id":      "chatcmpl-test",
			"object":  "chat.completion",
			"created": 1,
			"model":   "gpt-6-luna",
			"choices": []map[string]any{
				{
					"index":         0,
					"message":       map[string]any{"role": "assistant", "content": stub.content},
					"finish_reason": finish,
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("write stub response: %v", err)
		}
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *openAIStub) captured() ([]byte, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastBody, s.lastAuth
}

type capturedChatRequest struct {
	Model    string                `json:"model"`
	Messages []capturedChatMessage `json:"messages"`
}

type capturedChatMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type capturedContentPart struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	ImageURL *struct {
		URL string `json:"url"`
	} `json:"image_url"`
}

func messageText(t *testing.T, raw json.RawMessage) string {
	t.Helper()

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var parts []capturedContentPart
	require.NoError(t, json.Unmarshal(raw, &parts))
	result := ""
	for _, part := range parts {
		result += part.Text
	}
	return result
}

func messageParts(t *testing.T, raw json.RawMessage) []capturedContentPart {
	t.Helper()

	var parts []capturedContentPart
	require.NoError(t, json.Unmarshal(raw, &parts))
	return parts
}

func TestNewEngine_DisabledWithoutModel(t *testing.T) {
	t.Parallel()

	// GIVEN
	engine, err := NewEngine(Config{})
	require.NoError(t, err)

	// WHEN
	result, genErr := GenerateData[testOutput](context.Background(), engine, GenerationRequest{Name: "test", Prompt: "hello"})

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
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "sk-test",
		Model:   "gpt-6-luna",
	})

	// THEN
	require.NoError(t, err)
	assert.True(t, engine.Enabled())
	assert.True(t, engine.SupportsVision())
	assert.Equal(t, ModelSpec{ID: "gpt-6-luna", SupportsVision: true}, engine.Model())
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
			engine := newFakeEngine(ModelSpec{ID: "gpt-6-luna", SupportsVision: true}, func(context.Context, *Engine, GenerationRequest) (*genkitaipb.ModelResponse, error) {
				resp := textResponse(tc.text)
				resp.FinishReason = tc.finishReason
				return resp, tc.generateErr
			})

			// WHEN
			result, err := GenerateData[testOutput](context.Background(), engine, GenerationRequest{Name: "test", Prompt: "prompt"})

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
			assert.Equal(t, "gpt-6-luna", result.ModelID)
			assert.False(t, result.VisionUsed)
		})
	}
}

func TestGenerateData_GenkitInvalidOutputMapsToInvalidOutput(t *testing.T) {
	t.Parallel()

	// GIVEN
	engine := newFakeEngine(ModelSpec{ID: "gpt-6-luna", SupportsVision: true}, func(context.Context, *Engine, GenerationRequest) (*genkitaipb.ModelResponse, error) {
		return nil, status.Errorf(status.ErrInvalidOutput, "model failed to generate output matching expected schema")
	})

	// WHEN
	_, err := GenerateData[testOutput](context.Background(), engine, GenerationRequest{Name: "test", Prompt: "prompt"})

	// THEN
	require.ErrorIs(t, err, ErrInvalidOutput)
	assert.NotErrorIs(t, err, ErrModelFailure)
}

func TestNewEngine_GenkitAccessor(t *testing.T) {
	t.Parallel()

	// GIVEN
	enabled, err := NewEngine(Config{BaseURL: "http://localhost:11434/v1", Model: "gemma4:e2b"})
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
		{name: "vision model attaches media", spec: ModelSpec{ID: "gpt-6-luna", SupportsVision: true}, promptMedia: []MediaPart{{Data: []byte("png-bytes"), MimeType: "image/png"}}, wantMedia: 1, wantVision: true},
		{name: "non-vision model strips media", spec: ModelSpec{ID: "gemma4:e2b", SupportsVision: false}, promptMedia: []MediaPart{{Data: []byte("png-bytes"), MimeType: "image/png"}}, wantMedia: 0, wantVision: false},
		{name: "text request sends no media", spec: ModelSpec{ID: "gpt-6-luna", SupportsVision: true}, wantMedia: 0, wantVision: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			var capturedMedia int
			engine := newFakeEngine(tc.spec, func(_ context.Context, _ *Engine, req GenerationRequest) (*genkitaipb.ModelResponse, error) {
				capturedMedia = len(req.Media)
				return textResponse(`{"title":"T","summary":"S"}`), nil
			})

			// WHEN
			result, err := GenerateData[testOutput](context.Background(), engine, GenerationRequest{Name: "test", Prompt: "p", Media: tc.promptMedia})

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
	engine := newFakeEngine(ModelSpec{ID: "gemma4:e2b"}, func(context.Context, *Engine, GenerationRequest) (*genkitaipb.ModelResponse, error) {
		return textResponse("plain text result"), nil
	})

	// WHEN
	result, err := GenerateText(context.Background(), engine, GenerationRequest{Name: "test", Prompt: "p"})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "plain text result", result.Output)
	assert.Equal(t, "plain text result", result.Text)
	assert.False(t, result.VisionUsed)
}

func TestGenerateText_AbnormalFinishIsModelFailure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		finishReason genkitaipb.FinishReason
	}{
		{name: "blocked finish is model failure", finishReason: genkitaipb.FinishReasonBlocked},
		{name: "failed finish is model failure", finishReason: genkitaipb.FinishReasonFailed},
		{name: "aborted finish is model failure", finishReason: genkitaipb.FinishReasonAborted},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			engine := newFakeEngine(ModelSpec{ID: "gpt-6-luna", SupportsVision: true}, func(context.Context, *Engine, GenerationRequest) (*genkitaipb.ModelResponse, error) {
				resp := textResponse("")
				resp.FinishReason = tc.finishReason
				return resp, nil
			})

			// WHEN
			result, err := GenerateText(context.Background(), engine, GenerationRequest{Name: "test", Prompt: "p"})

			// THEN
			require.ErrorIs(t, err, ErrModelFailure)
			assert.Empty(t, result.Output)
		})
	}
}

func TestResolveAPIKey(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		cfgAPIKey  string
		baseURL    string
		envAPIKey  string
		wantAPIKey string
	}{
		{name: "configured key wins over env", cfgAPIKey: "sk-config", baseURL: defaultBaseURL, envAPIKey: "sk-env", wantAPIKey: "sk-config"},
		{name: "env key is used for default base url", baseURL: defaultBaseURL, envAPIKey: "sk-env", wantAPIKey: "sk-env"},
		{name: "env key is used for hosted base url", baseURL: "https://api.example.com/v1", envAPIKey: "sk-env", wantAPIKey: "sk-env"},
		{name: "localhost falls back to local placeholder", baseURL: "http://localhost:11434/v1", wantAPIKey: "local"},
		{name: "loopback ip falls back to local placeholder", baseURL: "http://127.0.0.1:11434/v1", wantAPIKey: "local"},
		{name: "ipv6 loopback falls back to local placeholder", baseURL: "http://[::1]:11434/v1", wantAPIKey: "local"},
		{name: "hosted base url without key sends no key", baseURL: "https://api.example.com/v1", wantAPIKey: ""},
		{name: "default base url without key sends no key", baseURL: defaultBaseURL, wantAPIKey: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// WHEN
			got := resolveAPIKey(tc.cfgAPIKey, tc.baseURL, tc.envAPIKey)

			// THEN
			assert.Equal(t, tc.wantAPIKey, got)
		})
	}
}

func TestGenerate_ForwardsCallerContextWithTimeout(t *testing.T) {
	t.Parallel()

	// GIVEN
	var capturedCtx context.Context
	engine := newFakeEngine(ModelSpec{ID: "gpt-6-luna", SupportsVision: true}, func(ctx context.Context, _ *Engine, _ GenerationRequest) (*genkitaipb.ModelResponse, error) {
		capturedCtx = ctx
		return textResponse("ok"), nil
	})
	parent := context.WithValue(context.Background(), ctxKey("k"), "v")

	// WHEN
	_, err := GenerateText(parent, engine, GenerationRequest{Name: "test", Prompt: "p"})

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
	engine := newFakeEngine(ModelSpec{ID: "gpt-6-luna", SupportsVision: true}, func(ctx context.Context, _ *Engine, _ GenerationRequest) (*genkitaipb.ModelResponse, error) {
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// WHEN
	_, err := GenerateText(ctx, engine, GenerationRequest{Name: "test", Prompt: "p"})

	// THEN
	require.ErrorIs(t, err, ErrModelFailure)
	require.ErrorIs(t, err, context.Canceled)
}

func TestGenerateText_RealGenkitPath(t *testing.T) {
	t.Parallel()

	// GIVEN
	stub := newOpenAIStub(t, "plain text result", "")
	engine, err := NewEngine(Config{BaseURL: stub.server.URL, APIKey: "sk-test", Model: "gpt-6-luna"})
	require.NoError(t, err)
	media := []byte("png-bytes")

	// WHEN
	result, err := GenerateText(context.Background(), engine, GenerationRequest{
		Name:   "test",
		System: "You are concise.",
		Prompt: "Say hello",
		Media:  []MediaPart{{Data: media, MimeType: "image/png"}},
	})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "plain text result", result.Output)
	assert.True(t, result.VisionUsed)

	body, _ := stub.captured()
	require.NotEmpty(t, body)
	var captured capturedChatRequest
	require.NoError(t, json.Unmarshal(body, &captured))
	assert.Equal(t, "gpt-6-luna", captured.Model)
	require.Len(t, captured.Messages, 2)
	assert.Equal(t, "system", captured.Messages[0].Role)
	assert.Equal(t, "You are concise.", messageText(t, captured.Messages[0].Content))
	assert.Equal(t, "user", captured.Messages[1].Role)
	parts := messageParts(t, captured.Messages[1].Content)
	require.Len(t, parts, 2)
	assert.Equal(t, "text", parts[0].Type)
	assert.Equal(t, "Say hello", parts[0].Text)
	require.NotNil(t, parts[1].ImageURL)
	assert.Equal(t, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(media), parts[1].ImageURL.URL)
}

func TestGenerateData_RealGenkitPath(t *testing.T) {
	t.Parallel()

	// GIVEN
	stub := newOpenAIStub(t, `{"title":"Click save","summary":"Saves the form."}`, "")
	engine, err := NewEngine(Config{BaseURL: stub.server.URL, APIKey: "sk-test", Model: "gpt-6-luna"})
	require.NoError(t, err)

	// WHEN
	result, err := GenerateData[testOutput](context.Background(), engine, GenerationRequest{
		Name:   "test",
		System: "You are concise.",
		Prompt: "Summarize this step",
	})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "Click save", result.Output.Title)
	assert.Equal(t, "Saves the form.", result.Output.Summary)

	body, _ := stub.captured()
	require.NotEmpty(t, body)
	var captured capturedChatRequest
	require.NoError(t, json.Unmarshal(body, &captured))
	assert.Equal(t, "gpt-6-luna", captured.Model)
	require.NotEmpty(t, captured.Messages)
	assert.Equal(t, "system", captured.Messages[0].Role)
	assert.Contains(t, messageText(t, captured.Messages[0].Content), "You are concise.")
}

func TestGenerateData_RealGenkitPath_InvalidOutputIncludesRawText(t *testing.T) {
	t.Parallel()

	// GIVEN
	stub := newOpenAIStub(t, "not json", "")
	engine, err := NewEngine(Config{BaseURL: stub.server.URL, APIKey: "sk-test", Model: "gpt-6-luna"})
	require.NoError(t, err)

	// WHEN
	_, err = GenerateData[testOutput](context.Background(), engine, GenerationRequest{Name: "test", Prompt: "prompt"})

	// THEN
	require.ErrorIs(t, err, ErrInvalidOutput)
	require.ErrorIs(t, err, status.ErrInvalidOutput)
	assert.Contains(t, err.Error(), "not json")
}

func TestGenerate_LogsMetadataWithoutSecrets(t *testing.T) {
	t.Parallel()

	// GIVEN
	var buf bytes.Buffer
	stub := newOpenAIStub(t, `{"title":"T","summary":"S"}`, "")
	engine, err := NewEngine(Config{BaseURL: stub.server.URL, APIKey: "sk-secret", Model: "gpt-6-luna"})
	require.NoError(t, err)
	engine.logger = slog.New(slog.NewTextHandler(&buf, nil))

	// WHEN
	_, err = GenerateData[testOutput](context.Background(), engine, GenerationRequest{
		Name:   "summarize-step",
		Prompt: "SECRET_PROMPT_TEXT",
		Media:  []MediaPart{{Data: []byte("SECRET_MEDIA_BYTES"), MimeType: "image/png"}},
	})

	// THEN
	require.NoError(t, err)
	_, auth := stub.captured()
	require.Equal(t, "Bearer sk-secret", auth)
	output := buf.String()
	assert.Contains(t, output, "summarize-step")
	assert.Contains(t, output, "gpt-6-luna")
	assert.Contains(t, output, "vision_used=true")
	assert.NotContains(t, output, "SECRET_PROMPT_TEXT")
	assert.NotContains(t, output, "SECRET_MEDIA_BYTES")
	assert.NotContains(t, output, "sk-secret")
}
