package routes_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/config"
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/openapi"
	"github.com/CliqRelay/cliqrelay/routes"
)

func TestStepsAIRoutes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		features constants.AIFeatures
		want     int
	}{
		{name: "disabled omits summarize route", features: constants.AIFeatures{}, want: 0},
		{name: "enabled registers summarize route", features: constants.AIFeatures{StepSummarization: true}, want: 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			cfg := &config.HTTPConfig{BasePath: "/api/v1", AIFeatures: tc.features}

			// WHEN
			got := routes.StepsAIRoutes(cfg, nil)

			// THEN
			require.Len(t, got, tc.want)
			if tc.want == 0 {
				return
			}
			assert.Equal(t, "POST", got[0].Method)
			assert.Equal(t, "/api/v1/steps/{id}/summarize", got[0].Path)
		})
	}
}

func TestRegisterAllOpenAPIDocs_AIFeatureFlag(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		features constants.AIFeatures
		wantAI   bool
	}{
		{name: "disabled omits summarize operation and schemas", features: constants.AIFeatures{}, wantAI: false},
		{name: "enabled includes summarize operation and schemas", features: constants.AIFeatures{StepSummarization: true}, wantAI: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			svc, err := openapi.NewOpenAPIService("Test API", "1.0.0", "", "http://localhost:8080")
			require.NoError(t, err)

			// WHEN
			routes.RegisterAllOpenAPIDocs(svc, "/api/v1", tc.features)
			spec, err := svc.SpecJSON()
			require.NoError(t, err)

			// THEN
			var document struct {
				Paths      map[string]any `json:"paths"`
				Components struct {
					Schemas map[string]any `json:"schemas"`
				} `json:"components"`
			}
			require.NoError(t, json.Unmarshal(spec, &document))

			summarizePath, hasPath := document.Paths["/api/v1/steps/{id}/summarize"]
			if tc.wantAI {
				require.True(t, hasPath)
				pathJSON, err := json.Marshal(summarizePath)
				require.NoError(t, err)
				assert.Contains(t, string(pathJSON), "summarizeStep")
				assert.Contains(t, string(spec), "SummarizeStepResponse")
				assert.Contains(t, string(spec), "StepSummaryOutput")
				return
			}

			assert.False(t, hasPath)
			for name := range document.Components.Schemas {
				assert.NotContains(t, name, "SummarizeStep")
				assert.NotContains(t, name, "StepSummary")
			}
			assert.False(t, strings.Contains(string(spec), "summarizeStep"))
		})
	}
}
