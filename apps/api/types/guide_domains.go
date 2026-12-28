package types

import (
	"fmt"
	"regexp"
	"strings"
)

const maxGuideDomains = 100

var guideDomainLabelPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

func isValidGuideDomain(value string) bool {
	if value != strings.ToLower(value) || strings.HasPrefix(value, "www.") {
		return false
	}
	labels := strings.Split(value, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !guideDomainLabelPattern.MatchString(label) {
			return false
		}
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		return false
	}
	for _, char := range tld {
		if char < 'a' || char > 'z' {
			return false
		}
	}
	return true
}

func validateGuideDomains(metadata map[string]any) error {
	if _, ok := metadata["excludedDomains"]; ok {
		return fmt.Errorf("invalid metadata.excluded_domains: must use the snake_case key excluded_domains")
	}
	for _, key := range []string{"domains", "excluded_domains"} {
		raw, ok := metadata[key]
		if !ok {
			continue
		}
		list, ok := raw.([]any)
		if !ok {
			return fmt.Errorf("invalid metadata.%s: must be an array of hostnames", key)
		}
		if len(list) > maxGuideDomains {
			return fmt.Errorf("invalid metadata.%s: must contain at most %d hostnames", key, maxGuideDomains)
		}
		seen := map[string]bool{}
		for _, entry := range list {
			hostname, ok := entry.(string)
			if !ok || !isValidGuideDomain(hostname) {
				return fmt.Errorf("invalid metadata.%s: must be an array of normalised hostnames", key)
			}
			if seen[hostname] {
				return fmt.Errorf("invalid metadata.%s: must not contain duplicates", key)
			}
			seen[hostname] = true
		}
	}
	return nil
}
