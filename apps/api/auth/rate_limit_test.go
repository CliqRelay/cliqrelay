package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func TestRateLimitPluginConfig_SummarizeRuleMatchesParameterizedRoute(t *testing.T) {
	t.Parallel()

	// GIVEN
	config := rateLimitPluginConfig()
	const pattern = "/api/v1/steps/{id}/summarize"

	// THEN
	rule, ok := config.CustomRules[pattern]
	require.True(t, ok, "summarize endpoint must have a custom rate-limit rule")
	assert.Equal(t, time.Minute, rule.Window)
	assert.Equal(t, 10, rule.Max)
	assert.False(t, rule.Disabled)

	assert.Equal(t, time.Second, config.Window)
	assert.Equal(t, 10, config.Max)

	testCases := []struct {
		name        string
		path        string
		wantMatches bool
	}{
		{name: "concrete step id matches", path: "/api/v1/steps/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/summarize", wantMatches: true},
		{name: "missing summarize segment does not match", path: "/api/v1/steps/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d", wantMatches: false},
		{name: "extra segment does not match", path: "/api/v1/steps/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/summarize/extra", wantMatches: false},
		{name: "wrong literal segment does not match", path: "/api/v1/stepss/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/summarize", wantMatches: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// WHEN
			got := routeSegmentsMatch(pattern, tc.path)

			// THEN
			assert.Equal(t, tc.wantMatches, got)
		})
	}
}

func TestRateLimitPluginConfig_ExportRuleMatchesParameterizedRoute(t *testing.T) {
	t.Parallel()

	// GIVEN
	config := rateLimitPluginConfig()
	const pattern = "/api/v1/guides/{id}/export"

	// THEN
	rule, ok := config.CustomRules[pattern]
	require.True(t, ok, "export endpoint must have a custom rate-limit rule")
	assert.Equal(t, time.Minute, rule.Window)
	assert.Equal(t, 10, rule.Max)
	assert.False(t, rule.Disabled)

	assert.Equal(t, time.Second, config.Window)
	assert.Equal(t, 10, config.Max)

	testCases := []struct {
		name        string
		path        string
		wantMatches bool
	}{
		{name: "concrete guide id matches", path: "/api/v1/guides/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/export", wantMatches: true},
		{name: "missing export segment does not match", path: "/api/v1/guides/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d", wantMatches: false},
		{name: "extra segment does not match", path: "/api/v1/guides/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/export/extra", wantMatches: false},
		{name: "wrong literal segment does not match", path: "/api/v1/guidesx/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/export", wantMatches: false},
		{name: "summarize path does not match export pattern", path: "/api/v1/steps/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d/summarize", wantMatches: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// WHEN
			got := routeSegmentsMatch(pattern, tc.path)

			// THEN
			assert.Equal(t, tc.wantMatches, got)
		})
	}
}
