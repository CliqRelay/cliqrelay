package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
)

func routeSegmentsMatch(pattern, path string) bool {
	patternSegments := strings.FieldsFunc(pattern, func(r rune) bool { return r == '/' })
	pathSegments := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	if len(patternSegments) != len(pathSegments) {
		return false
	}
	for i, segment := range patternSegments {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			if pathSegments[i] == "" {
				return false
			}
			continue
		}
		if segment != pathSegments[i] {
			return false
		}
	}
	return true
}

func TestRateLimitPluginConfig_CustomRulesMatchParameterizedRoutes(t *testing.T) {
	t.Parallel()

	// GIVEN
	config := rateLimitPluginConfig(constants.AIFeatures{StepSummarization: true})

	// THEN the default limits stay tight for every other route
	assert.Equal(t, time.Second, config.Window)
	assert.Equal(t, 10, config.Max)

	testCases := []struct {
		name       string
		pattern    string
		wantWindow time.Duration
		wantMax    int
		matches    []string
		notMatches []string
	}{
		{
			name:       "summarize rule matches parameterized step route",
			pattern:    "/api/v1/steps/{id}/summarize",
			wantWindow: time.Minute,
			wantMax:    10,
			matches:    []string{"/api/v1/steps/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/summarize"},
			notMatches: []string{
				"/api/v1/steps/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d",
				"/api/v1/steps/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/summarize/extra",
				"/api/v1/stepss/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/summarize",
			},
		},
		{
			name:       "export rule matches parameterized guide route",
			pattern:    "/api/v1/guides/{id}/export",
			wantWindow: time.Minute,
			wantMax:    10,
			matches:    []string{"/api/v1/guides/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/export"},
			notMatches: []string{
				"/api/v1/guides/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d",
				"/api/v1/guides/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/export/extra",
				"/api/v1/guidesx/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/export",
				"/api/v1/steps/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/summarize",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			config := rateLimitPluginConfig(constants.AIFeatures{StepSummarization: true})
			rule, ok := config.CustomRules[tc.pattern]

			// THEN
			require.True(t, ok, "%s must have a custom rate-limit rule", tc.pattern)
			assert.Equal(t, tc.wantWindow, rule.Window)
			assert.Equal(t, tc.wantMax, rule.Max)
			assert.False(t, rule.Disabled)

			for _, path := range tc.matches {
				assert.True(t, routeSegmentsMatch(tc.pattern, path), "%s should match %s", path, tc.pattern)
			}
			for _, path := range tc.notMatches {
				assert.False(t, routeSegmentsMatch(tc.pattern, path), "%s should not match %s", path, tc.pattern)
			}
		})
	}
}

func TestRateLimitPluginConfig_DisabledAIExcludesSummarizeRule(t *testing.T) {
	t.Parallel()

	config := rateLimitPluginConfig(constants.AIFeatures{})

	_, hasSummarize := config.CustomRules["/api/v1/steps/{id}/summarize"]
	_, hasExport := config.CustomRules["/api/v1/guides/{id}/export"]
	assert.False(t, hasSummarize)
	assert.True(t, hasExport)
}
