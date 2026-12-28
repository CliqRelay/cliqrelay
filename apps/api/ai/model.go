package ai

import "strings"

type ModelSpec struct {
	ID             string
	SupportsVision bool
}

var visionModelPrefixes = []string{
	"gpt-6-luna",
	"gpt-4.1",
	"claude-",
	"gemini-",
	"llava",
}

func ResolveModelSpec(model string, override *bool) ModelSpec {
	id := strings.TrimSpace(model)
	if len(id) >= len("openai/") && strings.EqualFold(id[:len("openai/")], "openai/") {
		id = id[len("openai/"):]
	}

	spec := ModelSpec{ID: id}
	if override != nil {
		spec.SupportsVision = *override
		return spec
	}

	lower := strings.ToLower(id)
	candidates := []string{lower}
	if index := strings.LastIndex(lower, "/"); index >= 0 && index+1 < len(lower) {
		candidates = append(candidates, lower[index+1:])
	}
	for _, candidate := range candidates {
		for _, prefix := range visionModelPrefixes {
			if strings.HasPrefix(candidate, prefix) {
				spec.SupportsVision = true
				return spec
			}
		}
	}
	spec.SupportsVision = strings.Contains(lower, "-vision")
	return spec
}
