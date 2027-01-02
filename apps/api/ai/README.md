# apps/api/ai

This package wraps Genkit and is where model calls are made. It creates an
`Engine` for a configured model and provides text and structured generation,
with vision gating, a per-call timeout, metadata logging, and error mapping.
All model calls go through Genkit; this package adds no other AI client.

## Usage

```go
engine, err := ai.NewEngine(ai.Config{
	Model:  "gpt-6-luna",
	APIKey: "...", // optional, see Configuration
})

text, err := ai.GenerateText(ctx, engine, ai.GenerationRequest{
	Name:   "example",
	System: "You are concise.",
	Prompt: "Say hello.",
})

type MyOutput struct {
	Title string `json:"title"`
}

data, err := ai.GenerateData[MyOutput](ctx, engine, ai.GenerationRequest{
	Name:   "example-structured",
	Prompt: "Return a title.",
})
```

Both functions return a `Result[T]` with `Output`, `Text`, `VisionUsed`, and
`ModelID`. For structured output, Genkit derives the schema from `T`'s JSON
tags; add `jsonschema:"description=..."` tags for field descriptions.

`GenerationRequest` fields:

- `Name` — label used in logs.
- `System` — system prompt, optional.
- `Prompt` — prompt text.
- `Media` — optional `[]MediaPart{Data, MimeType}` image parts.

## Errors

- `ErrNotConfigured` — no model configured (`Config.Model` empty). The engine
  is disabled and Genkit is not initialised.
- `ErrInvalidOutput` — the model output did not match the expected result.
  The raw model text is included in the error when available.
- `ErrModelFailure` — the model call itself failed.

`ErrorClass(err)` returns the log label for an error: `not_configured`,
`invalid_output`, or `model_failure`.

## Vision

Whether a model supports vision is resolved by `ResolveModelSpec` from known
model prefixes (`gpt-6-luna`, `claude-`, `gemini-`, `llava`) or
`-vision` anywhere in the model name. A leading `openai/` prefix on the model ID
is stripped. `Config.VisionOverride` replaces this detection when set.

Media parts are only sent when the model supports vision; otherwise they are
dropped. `Result.VisionUsed` is true only when media was actually attached to
the call.

## Configuration

`NewEngine` takes a `Config`:

- `Model` — model ID, e.g. `gpt-6-luna`. Empty disables the engine.
- `BaseURL` — OpenAI-compatible endpoint. Defaults to
  `https://api.openai.com/v1`.
- `APIKey` — API key for the endpoint. Falls back to the `OPENAI_API_KEY`
  environment variable, then to a `"local"` placeholder when the endpoint is
  a loopback address (e.g. a local Ollama server).
- `VisionOverride` — optional `*bool` overriding vision detection.
- `RequestTimeout` — bounds one model call. Defaults to `60s`.

## Logging

Each call logs one metadata line: request name, model ID, duration, whether
vision media was used, and error class. Prompts, media bytes, and API keys
are never logged.

## Feature flags

AI features are disabled by default. Enable them with `AI_FEATURES`, for
example `AI_FEATURES={"step_summarization":true}`. The flag gates the route and
OpenAPI docs. `OPENAI_MODEL` must also be set for summarization calls to work.
