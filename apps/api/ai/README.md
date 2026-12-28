# apps/api/ai

Domain-agnostic AI module. Genkit is the sole AI engine for the backend: every model call goes through Genkit APIs (generate, structured output, media parts, plugins). Do not add a second model client or hand-roll an HTTP model client.

The module owns one shared `*genkit.Genkit` instance, created once in bootstrap. Features register their Genkit prompts and flows on that instance (see `services/aisummarize` for the `summarizeStep` flow), so future Genkit tools (`genkit.DefineTool`), the experimental Genkit Go Agents API, and an MCP server (`github.com/firebase/genkit/go/plugins/mcp`) can reuse the same instance without restructuring generation.

## Using the module from a feature

1. Define an output struct with JSON tags. Add `jsonschema:"description=..."` tags for field descriptions. Genkit derives the output schema from the type.
2. Build an `ai.GenerationRequest` with `Name`, `System`, `Prompt`, and optional `Media` parts (`ai.MediaPart{Data, MimeType}`).
3. Call `ai.GenerateData[YourOutput](ctx, engine, req)` for structured output, or `ai.GenerateText(ctx, engine, req)` for plain text. Structured output goes through `genkit.GenerateData`, which handles blocked finishes and response parsing.
4. If the feature has prompts worth tracing, register them on the shared instance with `genkit.DefineDataPrompt` (via `engine.Genkit()`), wrap execution in a `genkit.DefineFlow` on the same instance, and run the flow from the feature port instead of calling generate directly. Pass formatted prompt inputs (for example a pre-formatted step-fields block and a `withImage` flag) as the template input. The engine still owns the model reference, request timeout, vision gating, logging, and error mapping for those calls via `engine.ModelRef()`, `engine.RequestTimeout()`, and `ai.MapModelError`.
5. Define a small feature port interface around those calls for unit tests, and replace the port with a fake in tests. Do not exercise a live model in unit tests.
6. Handle `ai.ErrInvalidOutput` (includes the raw model text when available) for feature-specific fallback or retry policy. `ai.ErrModelFailure` means the model call failed. `ai.ErrNotConfigured` means no model is configured (`OPENAI_MODEL` empty); the engine is disabled and Genkit is not initialised.

Media parts are attached only when the model supports vision. A non-vision model never receives media, defensively, even if the request carries it. `Result.VisionUsed` is true only when a media part was actually attached to the accepted call.

Calls log one metadata line per call: request name, model ID, duration, vision flag, and error class. Prompts, media bytes, and API keys are never logged.

## Provider configuration

One OpenAI-compatible plugin serves every endpoint selected by `OPENAI_BASE_URL`, including Ollama's `/v1` endpoint. Set `OPENAI_MODEL` to enable the engine. `AI_MODEL_SUPPORTS_VISION` (`true`/`false`) overrides the built-in model capability registry when set. `AI_REQUEST_TIMEOUT` bounds one model call (default `60s`).

Credentials: the configured API key wins, then the `OPENAI_API_KEY` environment variable. When neither is set, a loopback endpoint (for example Ollama on `localhost`) falls back to a placeholder `"local"` key; any hosted or remote endpoint requires a real key from config or `OPENAI_API_KEY`, otherwise requests are sent without credentials and the provider will reject them.
