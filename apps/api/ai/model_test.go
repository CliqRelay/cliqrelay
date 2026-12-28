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
		{name: "gpt-4o supports vision", model: "gpt-4o", want: ModelSpec{ID: "gpt-4o", SupportsVision: true}},
		{name: "gpt-4o-mini supports vision", model: "gpt-4o-mini", want: ModelSpec{ID: "gpt-4o-mini", SupportsVision: true}},
		{name: "gpt-4.1 supports vision case-insensitively", model: "GPT-4.1", want: ModelSpec{ID: "GPT-4.1", SupportsVision: true}},
		{name: "claude supports vision", model: "claude-3-5-sonnet", want: ModelSpec{ID: "claude-3-5-sonnet", SupportsVision: true}},
		{name: "gemini supports vision", model: "gemini-1.5-flash", want: ModelSpec{ID: "gemini-1.5-flash", SupportsVision: true}},
		{name: "llava supports vision", model: "llava:13b", want: ModelSpec{ID: "llava:13b", SupportsVision: true}},
		{name: "name containing -vision supports vision", model: "my-vision-model", want: ModelSpec{ID: "my-vision-model", SupportsVision: true}},
		{name: "openai prefix is stripped", model: "openai/gpt-4o", want: ModelSpec{ID: "gpt-4o", SupportsVision: true}},
		{name: "openai prefix is stripped case-insensitively", model: "OPENAI/gpt-4o", want: ModelSpec{ID: "gpt-4o", SupportsVision: true}},
		{name: "provider-prefixed claude supports vision", model: "anthropic/claude-3.5-sonnet", want: ModelSpec{ID: "anthropic/claude-3.5-sonnet", SupportsVision: true}},
		{name: "local llama is text-only", model: "llama3.2:latest", want: ModelSpec{ID: "llama3.2:latest", SupportsVision: false}},
		{name: "deepseek is text-only", model: "deepseek-chat", want: ModelSpec{ID: "deepseek-chat", SupportsVision: false}},
		{name: "empty model is text-only", model: "", want: ModelSpec{ID: "", SupportsVision: false}},
		{name: "override true wins for text model", model: "llama3.2", override: &trueValue, want: ModelSpec{ID: "llama3.2", SupportsVision: true}},
		{name: "override false wins for vision model", model: "gpt-4o", override: &falseValue, want: ModelSpec{ID: "gpt-4o", SupportsVision: false}},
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
