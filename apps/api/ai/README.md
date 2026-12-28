# apps/api/ai

Domain-agnostic AI module. Genkit is the sole AI engine for the backend: every model call goes through Genkit APIs (generate, structured output, media parts, plugins). Do not add a second model client or hand-roll an HTTP model client.

The module owns one shared `*genkit.Genkit` instance, created once in bootstrap. That instance is the intended base for future Genkit tools (`genkit.DefineTool`), flows, the experimental Genkit Go Agents API, and an MCP server (`github.com/firebase/genkit/go/plugins/mcp`). Build none of those here; keep the single instance and this seam so they can be added without restructuring.

## Using the module from a feature

1. Define an output struct with JSON tags. Add `jsonschema_description` tags for field descriptions. Genkit derives the output schema from the type.
2. Build an `ai.Request` with `Name`, `System`, `Prompt`, and optional `Media` parts (`ai.MediaPart{Data, MimeType}`).
3. Call `ai.GenerateData[YourOutput](ctx, engine, req)` for structured output, or `ai.GenerateText(ctx, engine, req)` for plain text.
4. Define a small feature port interface around those calls for unit tests, and replace the port with a fake in tests. Do not exercise a live model in unit tests.
5. Handle `ai.ErrInvalidOutput` (includes the raw model text when available) for feature-specific fallback or retry policy. `ai.ErrModelFailure` means the model call failed. `ai.ErrNotConfigured` means no model is configured (`OPENAI_MODEL` empty); the engine is disabled and Genkit is not initialised.

Media parts are attached only when the model supports vision. A non-vision model never receives media, defensively, even if the request carries it. `Result.VisionUsed` is true only when a media part was actually attached to the accepted call.

Calls log one metadata line per call: request name, model ID, duration, vision flag, and error class. Prompts, media bytes, and API keys are never logged.

## Provider configuration

One OpenAI-compatible plugin serves every endpoint selected by `OPENAI_BASE_URL`, including Ollama's `/v1` endpoint. Set `OPENAI_MODEL` to enable the engine. `AI_MODEL_SUPPORTS_VISION` (`true`/`false`) overrides the built-in model capability registry when set. `AI_REQUEST_TIMEOUT` bounds one model call (default `60s`).
