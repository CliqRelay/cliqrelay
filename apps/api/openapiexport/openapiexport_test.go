package openapiexport

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
)

func TestGenerateService_AIFeatureFlag(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		features constants.AIFeatures
		wantAI   bool
	}{
		{name: "disabled excludes AI endpoint", features: constants.AIFeatures{}, wantAI: false},
		{name: "enabled includes AI endpoint", features: constants.AIFeatures{StepSummarization: true}, wantAI: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			features := tc.features

			// WHEN
			svc, err := GenerateService("Test API", "1.0.0", "", "http://localhost:8080", "/api/v1", features, nil)
			require.NoError(t, err)
			spec, err := svc.SpecJSON()
			require.NoError(t, err)

			// THEN
			hasAI := strings.Contains(string(spec), `"/api/v1/steps/{id}/summarize"`)
			assert.Equal(t, tc.wantAI, hasAI)
		})
	}
}
