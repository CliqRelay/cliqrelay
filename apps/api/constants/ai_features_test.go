package constants

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAIFeatures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name            string
		raw             string
		want            AIFeatures
		wantErrContains string
	}{
		{name: "empty disables all features", raw: "", want: AIFeatures{}},
		{name: "whitespace disables all features", raw: "   ", want: AIFeatures{}},
		{name: "empty object disables all features", raw: "{}", want: AIFeatures{}},
		{name: "step summarization enabled", raw: `{"step_summarization":true}`, want: AIFeatures{StepSummarization: true}},
		{name: "step summarization disabled", raw: `{"step_summarization":false}`, want: AIFeatures{}},
		{name: "surrounding whitespace is ignored", raw: `  {"step_summarization":true}  `, want: AIFeatures{StepSummarization: true}},
		{name: "invalid JSON", raw: `{"step_summarization":`, wantErrContains: "parse AI_FEATURES"},
		{name: "unknown key", raw: `{"summarize":true}`, wantErrContains: `unknown field "summarize"`},
		{name: "wrong value type", raw: `{"step_summarization":"yes"}`, wantErrContains: "cannot unmarshal string"},
		{name: "array instead of object", raw: `[]`, wantErrContains: "must be a JSON object"},
		{name: "null instead of object", raw: `null`, wantErrContains: "must be a JSON object"},
		{name: "trailing JSON value", raw: `{} {}`, wantErrContains: "single JSON object"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			raw := tc.raw

			// WHEN
			got, err := ParseAIFeatures(raw)

			// THEN
			if tc.wantErrContains != "" {
				require.ErrorContains(t, err, tc.wantErrContains)
				assert.Equal(t, AIFeatures{}, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLoadEnvConfig_AIFeatures(t *testing.T) {
	testCases := []struct {
		name string
		raw  string
		want AIFeatures
	}{
		{name: "unset defaults to disabled", raw: "", want: AIFeatures{}},
		{name: "valid object enables feature", raw: `{"step_summarization":true}`, want: AIFeatures{StepSummarization: true}},
		{name: "invalid object fails closed", raw: `{"step_summarization":true} extra`, want: AIFeatures{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// GIVEN
			t.Setenv("GO_ENV", "test")
			t.Setenv("AI_FEATURES", tc.raw)

			// WHEN
			got := LoadEnvConfig()

			// THEN
			assert.Equal(t, tc.want, got.AIFeatures)
		})
	}
}
