package bootstrap

import (
	"log/slog"

	"github.com/CliqRelay/cliqrelay/ai"
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
)

func buildStepSummarizer(envConfig *constants.EnvConfig, logger *slog.Logger) interfaces.StepSummarizer {
	if envConfig == nil {
		engine, _ := ai.NewEngine(ai.Config{})
		return stepsservice.NewStepSummarizer(engine, logger)
	}

	engine, _ := ai.NewEngine(ai.Config{
		BaseURL:        envConfig.OpenAIBaseURL,
		APIKey:         envConfig.OpenAIAPIKey,
		Model:          envConfig.OpenAIModel,
		VisionOverride: envConfig.AIModelSupportsVision,
		RequestTimeout: envConfig.AIRequestTimeout,
	})

	return stepsservice.NewStepSummarizer(engine, logger)
}
