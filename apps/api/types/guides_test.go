package types_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/types"
)

var validLogoMetadataCases = map[string]map[string]any{
	"no metadata":             nil,
	"metadata without a logo": {"source": "extension"},
	"url logo":                {"logo": map[string]any{"url": "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true"}},
	"url logo with port":      {"logo": map[string]any{"url": "https://example.com:8080/logo.png"}},
	"icon logo":               {"logo": map[string]any{"icon": "Rocket", "background_color": "#abc123"}},
}

var invalidLogoMetadataCases = map[string]map[string]any{
	"mixed logo":            {"logo": map[string]any{"url": "https://example.com/f.png", "icon": "Rocket", "background_color": "#abc123"}},
	"logo is not an object": {"logo": "Rocket"},
	"extra keys":            {"logo": map[string]any{"url": "https://example.com/f.png", "extra": true}},
	"missing url":           {"logo": map[string]any{"url": ""}},
	"relative url":          {"logo": map[string]any{"url": "/favicon.png"}},
	"missing slash url":     {"logo": map[string]any{"url": "https:/example.com/logo.png"}},
	"triple slash url":      {"logo": map[string]any{"url": "https:///example.com/logo.png"}},
	"backslash host url":    {"logo": map[string]any{"url": "https://\\example.com/logo.png"}},
	"whitespace padded url": {"logo": map[string]any{"url": " https://example.com/logo.png "}},
	"empty hostname url":    {"logo": map[string]any{"url": "https://:443/logo.png"}},
	"out of range port url": {"logo": map[string]any{"url": "https://example.com:65536/logo.png"}},
	"zero port url":         {"logo": map[string]any{"url": "https://example.com:0/logo.png"}},
	"non-http url":          {"logo": map[string]any{"url": "ftp://example.com/f.png"}},
	"icon without colour":   {"logo": map[string]any{"icon": "Rocket"}},
	"colour without icon":   {"logo": map[string]any{"background_color": "#abc123"}},
	"empty icon":            {"logo": map[string]any{"icon": "  ", "background_color": "#abc123"}},
	"short hex colour":      {"logo": map[string]any{"icon": "Rocket", "background_color": "#abc"}},
	"named colour":          {"logo": map[string]any{"icon": "Rocket", "background_color": "red"}},
	"camelCase colour key":  {"logo": map[string]any{"icon": "Rocket", "backgroundColor": "#abc123"}},
}

func TestCreateGuideRequestValidateGuideLogo(t *testing.T) {
	t.Parallel()

	for name, metadata := range validLogoMetadataCases {
		t.Run("accepts "+name, func(t *testing.T) {
			t.Parallel()

			request := types.CreateGuideRequest{TeamID: uuid.New(), Title: "Guide", Metadata: metadata}
			require.NoError(t, request.Validate())
		})
	}

	for name, metadata := range invalidLogoMetadataCases {
		t.Run("rejects "+name, func(t *testing.T) {
			t.Parallel()

			request := types.CreateGuideRequest{TeamID: uuid.New(), Title: "Guide", Metadata: metadata}
			assert.ErrorContains(t, request.Validate(), "invalid metadata.logo")
		})
	}
}

var validGuideDomainMetadataCases = map[string]map[string]any{
	"no metadata":        nil,
	"manual domains":     {"domains": []any{"react.dev", "angular.dev"}},
	"excluded domains":   {"excluded_domains": []any{"vuejs.org"}},
	"empty domain lists": {"domains": []any{}, "excluded_domains": []any{}},
	"subdomain":          {"domains": []any{"docs.react.dev"}},
	"logo with domains":  {"logo": map[string]any{"url": "https://example.com/f.png"}, "domains": []any{"react.dev"}},
}

var invalidGuideDomainMetadataCases = map[string]map[string]any{
	"domains is not an array":  {"domains": "react.dev"},
	"excluded is not an array": {"excluded_domains": "vuejs.org"},
	"non-string domain":        {"domains": []any{42}},
	"single label":             {"domains": []any{"localhost"}},
	"uppercase domain":         {"domains": []any{"React.dev"}},
	"www domain":               {"domains": []any{"www.react.dev"}},
	"short tld":                {"domains": []any{"example.c"}},
	"numeric tld":              {"domains": []any{"127.0.0.1"}},
	"url as domain":            {"domains": []any{"https://react.dev/docs"}},
	"duplicate domain":         {"domains": []any{"react.dev", "react.dev"}},
	"invalid excluded domain":  {"excluded_domains": []any{"not a domain"}},
	"camelCase excluded key":   {"excludedDomains": []any{"vuejs.org"}},
}

func TestGuideRequestValidateGuideDomains(t *testing.T) {
	t.Parallel()

	for name, metadata := range validGuideDomainMetadataCases {
		t.Run("create accepts "+name, func(t *testing.T) {
			t.Parallel()

			request := types.CreateGuideRequest{TeamID: uuid.New(), Title: "Guide", Metadata: metadata}
			require.NoError(t, request.Validate())
		})
		t.Run("update accepts "+name, func(t *testing.T) {
			t.Parallel()

			request := types.UpdateGuideRequest{Metadata: metadata}
			require.NoError(t, request.Validate())
		})
	}

	for name, metadata := range invalidGuideDomainMetadataCases {
		t.Run("create rejects "+name, func(t *testing.T) {
			t.Parallel()

			request := types.CreateGuideRequest{TeamID: uuid.New(), Title: "Guide", Metadata: metadata}
			assert.ErrorContains(t, request.Validate(), "invalid metadata.")
		})
		t.Run("update rejects "+name, func(t *testing.T) {
			t.Parallel()

			request := types.UpdateGuideRequest{Metadata: metadata}
			assert.ErrorContains(t, request.Validate(), "invalid metadata.")
		})
	}

	t.Run("rejects more than 100 domains", func(t *testing.T) {
		t.Parallel()

		domains := make([]any, 0, 101)
		for i := range 101 {
			domains = append(domains, "host"+string(rune('a'+i%26))+string(rune('a'+i/26))+".dev")
		}
		request := types.UpdateGuideRequest{Metadata: map[string]any{"domains": domains}}
		assert.ErrorContains(t, request.Validate(), "invalid metadata.domains")
	})
}

func TestUpdateGuideRequestValidateGuideLogo(t *testing.T) {
	t.Parallel()

	for name, metadata := range validLogoMetadataCases {
		t.Run("accepts "+name, func(t *testing.T) {
			t.Parallel()

			request := types.UpdateGuideRequest{Metadata: metadata}
			require.NoError(t, request.Validate())
		})
	}

	for name, metadata := range invalidLogoMetadataCases {
		t.Run("rejects "+name, func(t *testing.T) {
			t.Parallel()

			request := types.UpdateGuideRequest{Metadata: metadata}
			assert.ErrorContains(t, request.Validate(), "invalid metadata.logo")
		})
	}
}
