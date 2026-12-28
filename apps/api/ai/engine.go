package ai

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	genkitaipb "github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai"
)

const defaultBaseURL = "https://api.openai.com/v1"
const defaultRequestTimeout = 60 * time.Second

type generateFunc func(ctx context.Context, e *Engine, req GenerationRequest) (*genkitaipb.ModelResponse, error)

type Engine struct {
	g        *genkit.Genkit
	spec     ModelSpec
	modelRef string
	timeout  time.Duration
	logger   *slog.Logger
	generate generateFunc
}

func NewEngine(cfg Config) (*Engine, error) {
	timeout := cfg.RequestTimeout
	if timeout <= 0 {
		timeout = defaultRequestTimeout
	}

	engine := &Engine{
		spec:    ResolveModelSpec(cfg.Model, cfg.VisionOverride),
		timeout: timeout,
		logger:  slog.Default(),
	}

	if strings.TrimSpace(cfg.Model) == "" {
		return engine, nil
	}

	baseURL := cfg.BaseURL
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultBaseURL
	}

	apiKey := resolveAPIKey(cfg.APIKey, baseURL, os.Getenv("OPENAI_API_KEY"))

	engine.modelRef = "openai/" + engine.spec.ID
	engine.g = genkit.Init(context.Background(),
		genkit.WithExperimental(),
		genkit.WithPlugins(
			&compat_oai.OpenAICompatible{
				Provider: "openai",
				APIKey:   apiKey,
				BaseURL:  baseURL,
			},
		),
	)

	return engine, nil
}

func resolveAPIKey(cfgAPIKey, baseURL, envAPIKey string) string {
	if cfgAPIKey != "" {
		return cfgAPIKey
	}
	if envAPIKey != "" {
		return envAPIKey
	}
	if isLoopbackBaseURL(baseURL) {
		return "local"
	}
	return ""
}

func isLoopbackBaseURL(baseURL string) bool {
	trimmed := strings.TrimSpace(baseURL)
	host := ""
	if parsed, err := url.Parse(trimmed); err == nil {
		host = parsed.Hostname()
	}
	if host == "" {
		if parsed, err := url.Parse("//" + trimmed); err == nil {
			host = parsed.Hostname()
		}
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (e *Engine) Enabled() bool {
	return e != nil && e.spec.ID != ""
}

func (e *Engine) Model() ModelSpec {
	if e == nil {
		return ModelSpec{}
	}
	return e.spec
}

func (e *Engine) ModelRef() string {
	if e == nil {
		return ""
	}
	return e.modelRef
}

func (e *Engine) RequestTimeout() time.Duration {
	if e == nil {
		return 0
	}
	return e.timeout
}

func (e *Engine) SupportsVision() bool {
	return e != nil && e.spec.SupportsVision
}

func (e *Engine) Genkit() *genkit.Genkit {
	if e == nil {
		return nil
	}
	return e.g
}

func generateOptions(e *Engine, req GenerationRequest) []genkitaipb.GenerateOption {
	opts := []genkitaipb.GenerateOption{
		genkitaipb.WithModelName(e.modelRef),
	}

	if req.System != "" {
		opts = append(opts, genkitaipb.WithSystem(req.System))
	}

	parts := make([]*genkitaipb.Part, 0, len(req.Media)+1)
	parts = append(parts, genkitaipb.NewTextPart(req.Prompt))
	for _, media := range req.Media {
		dataURL := "data:" + media.MimeType + ";base64," + base64.StdEncoding.EncodeToString(media.Data)
		parts = append(parts, genkitaipb.NewMediaPart(media.MimeType, dataURL))
	}
	opts = append(opts, genkitaipb.WithPromptParts(parts...))

	return opts
}

func runGenerateText(ctx context.Context, e *Engine, req GenerationRequest) (*genkitaipb.ModelResponse, error) {
	return genkit.Generate(ctx, e.g, generateOptions(e, req)...)
}

func runGenerateData[Out any](ctx context.Context, e *Engine, req GenerationRequest) (*Out, *genkitaipb.ModelResponse, error) {
	return genkit.GenerateData[Out](ctx, e.g, generateOptions(e, req)...)
}
