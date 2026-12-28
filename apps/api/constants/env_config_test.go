package constants

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVisionOverride(t *testing.T) {
	testCases := []struct {
		name  string
		value *string
		want  *bool
	}{
		{name: "unset means nil", value: nil, want: nil},
		{name: "empty means nil", value: new(""), want: nil},
		{name: "true", value: new("true"), want: new(true)},
		{name: "false", value: new("false"), want: new(false)},
		{name: "invalid value means nil", value: new("yes"), want: nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.value == nil {
				previous, existed := os.LookupEnv("AI_MODEL_SUPPORTS_VISION")
				require.NoError(t, os.Unsetenv("AI_MODEL_SUPPORTS_VISION"))
				t.Cleanup(func() {
					if existed {
						_ = os.Setenv("AI_MODEL_SUPPORTS_VISION", previous)
					} else {
						_ = os.Unsetenv("AI_MODEL_SUPPORTS_VISION")
					}
				})
			} else {
				t.Setenv("AI_MODEL_SUPPORTS_VISION", *tc.value)
			}

			// WHEN
			got := parseVisionOverride()

			// THEN
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestParseAIRequestTimeout(t *testing.T) {
	testCases := []struct {
		name  string
		value string
		want  time.Duration
	}{
		{name: "empty defaults to 60s", value: "", want: 60 * time.Second},
		{name: "invalid defaults to 60s", value: "bogus", want: 60 * time.Second},
		{name: "custom value parses", value: "5s", want: 5 * time.Second},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AI_REQUEST_TIMEOUT", tc.value)

			// WHEN
			got := parseAIRequestTimeout()

			// THEN
			require.Equal(t, tc.want, got)
		})
	}
}

func TestLoadEnvConfig_AIConfig(t *testing.T) {
	// GIVEN
	t.Setenv("GO_ENV", "test")
	t.Setenv("OPENAI_BASE_URL", "https://example.com/v1")
	t.Setenv("OPENAI_API_KEY", "test-key")
	t.Setenv("OPENAI_MODEL", "gpt-test")
	t.Setenv("AI_MODEL_SUPPORTS_VISION", "true")
	t.Setenv("AI_REQUEST_TIMEOUT", "45s")

	// WHEN
	got := LoadEnvConfig()

	// THEN
	assert.Equal(t, "https://example.com/v1", got.OpenAIBaseURL)
	assert.Equal(t, "test-key", got.OpenAIAPIKey)
	assert.Equal(t, "gpt-test", got.OpenAIModel)
	require.NotNil(t, got.AIModelSupportsVision)
	assert.True(t, *got.AIModelSupportsVision)
	assert.Equal(t, 45*time.Second, got.AIRequestTimeout)
}
