package ai

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveModelSpec(t *testing.T) {
	t.Parallel()

	trueValue := true
	falseValue := false

	testCases := []struct {
		name     string
		model    string
		override *bool
		want     ModelSpec
	}{
		{name: "gpt-6-luna supports vision", model: "gpt-6-luna", want: ModelSpec{ID: "gpt-6-luna", SupportsVision: true}},
		{name: "gpt-6-luna supports vision case-insensitively", model: "GPT-6-LUNA", want: ModelSpec{ID: "GPT-6-LUNA", SupportsVision: true}},
		{name: "claude supports vision", model: "claude-sonnet-5-5", want: ModelSpec{ID: "claude-sonnet-5-5", SupportsVision: true}},
		{name: "gemini supports vision", model: "gemini-4-argon", want: ModelSpec{ID: "gemini-4-argon", SupportsVision: true}},
		{name: "llava supports vision", model: "llava:34b", want: ModelSpec{ID: "llava:34b", SupportsVision: true}},
		{name: "name containing -vision supports vision", model: "my-vision-model", want: ModelSpec{ID: "my-vision-model", SupportsVision: true}},
		{name: "openai prefix is stripped", model: "openai/gpt-6-luna", want: ModelSpec{ID: "gpt-6-luna", SupportsVision: true}},
		{name: "openai prefix is stripped case-insensitively", model: "OPENAI/gpt-6-luna", want: ModelSpec{ID: "gpt-6-luna", SupportsVision: true}},
		{name: "provider-prefixed claude supports vision", model: "anthropic/claude-opus-5-5", want: ModelSpec{ID: "anthropic/claude-opus-5-5", SupportsVision: true}},
		{name: "local gemma is text-only", model: "gemma4:e2b", want: ModelSpec{ID: "gemma4:e2b", SupportsVision: false}},
		{name: "deepseek is text-only", model: "deepseek-v4.1-flash", want: ModelSpec{ID: "deepseek-v4.1-flash", SupportsVision: false}},
		{name: "empty model is text-only", model: "", want: ModelSpec{ID: "", SupportsVision: false}},
		{name: "override true wins for text model", model: "gemma4:e2b", override: &trueValue, want: ModelSpec{ID: "gemma4:e2b", SupportsVision: true}},
		{name: "override false wins for vision model", model: "gpt-6-luna", override: &falseValue, want: ModelSpec{ID: "gpt-6-luna", SupportsVision: false}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// WHEN
			got := ResolveModelSpec(tc.model, tc.override)

			// THEN
			assert.Equal(t, tc.want, got)
		})
	}
}
