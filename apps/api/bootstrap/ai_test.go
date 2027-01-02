package bootstrap

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CliqRelay/cliqrelay/constants"
)

func TestBuildStepSummarizer_AIFeatureFlag(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		envConfig   *constants.EnvConfig
		wantEnabled bool
	}{
		{
			name:        "nil config stays disabled",
			envConfig:   nil,
			wantEnabled: false,
		},
		{
			name: "flag off ignores OpenAI configuration",
			envConfig: &constants.EnvConfig{
				OpenAIModel: "gpt-test",
				AIFeatures:  constants.AIFeatures{},
			},
			wantEnabled: false,
		},
		{
			name: "flag on with model enables summarizer",
			envConfig: &constants.EnvConfig{
				OpenAIModel: "gpt-test",
				AIFeatures:  constants.AIFeatures{StepSummarization: true},
			},
			wantEnabled: true,
		},
		{
			name: "flag on without model stays disabled",
			envConfig: &constants.EnvConfig{
				AIFeatures: constants.AIFeatures{StepSummarization: true},
			},
			wantEnabled: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			envConfig := tc.envConfig
			logger := slog.New(slog.DiscardHandler)

			// WHEN
			summarizer := buildStepSummarizer(envConfig, logger)

			// THEN
			assert.Equal(t, tc.wantEnabled, summarizer.Enabled())
		})
	}
}
