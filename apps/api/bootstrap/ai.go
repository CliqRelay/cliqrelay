package bootstrap

import (
	"log/slog"

	"github.com/CliqRelay/cliqrelay/ai"
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	stepsservice "github.com/CliqRelay/cliqrelay/services/steps"
)

func buildStepSummarizer(envConfig *constants.EnvConfig, logger *slog.Logger) interfaces.StepSummarizer {
	if envConfig == nil || !envConfig.AIFeatures.StepSummarization {
		return stepsservice.NewStepSummarizer(nil, logger)
	}

	cfg := ai.Config{
		BaseURL:        envConfig.OpenAIBaseURL,
		APIKey:         envConfig.OpenAIAPIKey,
		Model:          envConfig.OpenAIModel,
		VisionOverride: envConfig.AIModelSupportsVision,
		RequestTimeout: envConfig.AIRequestTimeout,
	}

	engine, err := ai.NewEngine(cfg)
	if err != nil {
		if logger != nil {
			logger.Error("failed to build AI engine for step summarizer", slog.String("err", err.Error()))
		}
		engine = nil
	}

	return stepsservice.NewStepSummarizer(engine, logger)
}
