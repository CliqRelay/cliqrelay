package ai

import (
	"context"
	"encoding/base64"
	"log/slog"
	"reflect"
	"strings"
	"time"

	genkitaipb "github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai"
)

const defaultBaseURL = "https://api.openai.com/v1"
const defaultRequestTimeout = 60 * time.Second

type generateFunc func(ctx context.Context, e *Engine, req Request, out any) (string, error)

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
		spec:     ResolveModelSpec(cfg.Model, cfg.VisionOverride),
		timeout:  timeout,
		logger:   slog.Default(),
		generate: runGenerate,
	}

	if strings.TrimSpace(cfg.Model) == "" {
		return engine, nil
	}

	baseURL := cfg.BaseURL
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultBaseURL
	}

	apiKey := cfg.APIKey
	if apiKey == "" && !isOpenAIDefaultBaseURL(baseURL) {
		apiKey = "local"
	}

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

func isOpenAIDefaultBaseURL(baseURL string) bool {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/") == defaultBaseURL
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

func (e *Engine) SupportsVision() bool {
	return e != nil && e.spec.SupportsVision
}

func (e *Engine) Genkit() *genkit.Genkit {
	if e == nil {
		return nil
	}
	return e.g
}

func runGenerate(ctx context.Context, e *Engine, req Request, out any) (string, error) {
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

	if out != nil {
		opts = append(opts, genkitaipb.WithOutputType(zeroValueOf(out)))
	}

	resp, err := genkit.Generate(ctx, e.g, opts...)
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", nil
	}
	return resp.Text(), nil
}

func zeroValueOf(out any) any {
	value := reflect.ValueOf(out)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return out
	}
	return reflect.New(value.Type().Elem()).Elem().Interface()
}
