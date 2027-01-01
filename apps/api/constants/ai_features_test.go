package constants

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAIFeatures(t *testing.T) {
	testCases := []struct {
		name    string
		raw     string
		want    AIFeatures
		wantErr bool
	}{
		{name: "empty disables all features", raw: "", want: AIFeatures{}},
		{name: "whitespace disables all features", raw: "   ", want: AIFeatures{}},
		{name: "empty object disables all features", raw: "{}", want: AIFeatures{}},
		{name: "step summarization enabled", raw: `{"step_summarization":true}`, want: AIFeatures{StepSummarization: true}},
		{name: "step summarization disabled", raw: `{"step_summarization":false}`, want: AIFeatures{}},
		{name: "surrounding whitespace is ignored", raw: `  {"step_summarization":true}  `, want: AIFeatures{StepSummarization: true}},
		{name: "invalid JSON", raw: `{"step_summarization":`, wantErr: true},
		{name: "unknown key", raw: `{"summarize":true}`, wantErr: true},
		{name: "wrong value type", raw: `{"step_summarization":"yes"}`, wantErr: true},
		{name: "array instead of object", raw: `[]`, wantErr: true},
		{name: "null instead of object", raw: `null`, wantErr: true},
		{name: "trailing JSON value", raw: `{} {}`, wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseAIFeatures(tc.raw)

			if tc.wantErr {
				require.Error(t, err)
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
			t.Setenv("GO_ENV", "test")
			t.Setenv("AI_FEATURES", tc.raw)

			got := LoadEnvConfig()

			assert.Equal(t, tc.want, got.AIFeatures)
		})
	}
}
