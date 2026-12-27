package bootstrap

import (
	"log/slog"

	"github.com/CliqRelay/cliqrelay/ai"
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	aisummarize "github.com/CliqRelay/cliqrelay/services/aisummarize"
)

func buildAIEngine(envConfig *constants.EnvConfig, logger *slog.Logger) (*ai.Engine, interfaces.StepSummarizer) {
	if envConfig == nil {
		engine, _ := ai.NewEngine(ai.Config{})
		return engine, aisummarize.NewSummarizer(engine, logger)
	}

	engine, err := ai.NewEngine(ai.Config{
		BaseURL:        envConfig.OpenAIBaseURL,
		APIKey:         envConfig.OpenAIAPIKey,
		Model:          envConfig.OpenAIModel,
		VisionOverride: envConfig.AIModelSupportsVision,
		RequestTimeout: envConfig.AIRequestTimeout,
	})
	if err != nil {
		engine, _ = ai.NewEngine(ai.Config{})
	}

	return engine, aisummarize.NewSummarizer(engine, logger)
}
