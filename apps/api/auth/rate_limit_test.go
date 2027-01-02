package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
)

func TestRateLimitPluginConfig_AIEnabled(t *testing.T) {
	t.Parallel()

	// GIVEN
	features := constants.AIFeatures{StepSummarization: true}

	// WHEN
	config := rateLimitPluginConfig(features)

	// THEN
	assert.Equal(t, time.Second, config.Window)
	assert.Equal(t, 10, config.Max)

	summarizeRule, hasSummarize := config.CustomRules["/api/v1/steps/{id}/summarize"]
	require.True(t, hasSummarize)
	assert.Equal(t, time.Minute, summarizeRule.Window)
	assert.Equal(t, 10, summarizeRule.Max)
	assert.False(t, summarizeRule.Disabled)

	exportRule, hasExport := config.CustomRules["/api/v1/guides/{id}/export"]
	require.True(t, hasExport)
	assert.Equal(t, time.Minute, exportRule.Window)
	assert.Equal(t, 10, exportRule.Max)
	assert.False(t, exportRule.Disabled)
}

func TestRateLimitPluginConfig_AIDisabled(t *testing.T) {
	t.Parallel()

	// GIVEN
	features := constants.AIFeatures{}

	// WHEN
	config := rateLimitPluginConfig(features)

	// THEN
	assert.NotContains(t, config.CustomRules, "/api/v1/steps/{id}/summarize")
	assert.Contains(t, config.CustomRules, "/api/v1/guides/{id}/export")
}
