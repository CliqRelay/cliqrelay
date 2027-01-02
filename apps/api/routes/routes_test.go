package routes

import (
	"slices"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/stretchr/testify/assert"

	"github.com/CliqRelay/cliqrelay/config"
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
)

func TestBuildAppRoutes_AIFeatureFlag(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		features   constants.AIFeatures
		wantExists bool
	}{
		{name: "disabled omits summarize route", features: constants.AIFeatures{}, wantExists: false},
		{name: "enabled registers summarize route", features: constants.AIFeatures{StepSummarization: true}, wantExists: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			cfg := &config.HTTPConfig{BasePath: "/api/v1", AIFeatures: tc.features}
			useCases := &interfaces.DomainUseCases{}

			// WHEN
			routes := buildAppRoutes(cfg, useCases)

			// THEN
			exists := slices.ContainsFunc(routes, func(route authulamodels.Route) bool {
				return route.Method == "POST" && route.Path == "/api/v1/steps/{id}/summarize"
			})
			assert.Equal(t, tc.wantExists, exists)
		})
	}
}
