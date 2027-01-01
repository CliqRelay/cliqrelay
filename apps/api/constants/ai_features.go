package constants

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

type AIFeatures struct {
	StepSummarization bool `json:"step_summarization"`
}

func ParseAIFeatures(raw string) (AIFeatures, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return AIFeatures{}, nil
	}
	if !strings.HasPrefix(trimmed, "{") {
		return AIFeatures{}, errors.New("AI_FEATURES must be a JSON object")
	}

	var features AIFeatures
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&features); err != nil {
		return AIFeatures{}, fmt.Errorf("parse AI_FEATURES: %w", err)
	}

	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return AIFeatures{}, errors.New("AI_FEATURES must contain a single JSON object")
	}

	return features, nil
}
