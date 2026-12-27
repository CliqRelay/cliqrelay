package constants

import (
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
		{name: "true", value: new("true"), want: new(true)},
		{name: "false", value: new("false"), want: new(false)},
		{name: "invalid value means nil", value: new("yes"), want: nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.value == nil {
				t.Setenv("AI_MODEL_SUPPORTS_VISION", "")
				// t.Setenv always sets; clear via empty handled as unset-equivalent below.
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
