package ai

import "strings"

type ModelSpec struct {
	ID             string
	SupportsVision bool
}

var visionModelPrefixes = []string{
	"gpt-4o",
	"gpt-4.1",
	"claude-",
	"gemini-",
	"llava",
}

func ResolveModelSpec(model string, override *bool) ModelSpec {
	id := strings.TrimSpace(model)
	id = strings.TrimPrefix(id, "openai/")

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
