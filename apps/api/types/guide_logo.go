package types

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const guideLogoBackgroundColorKey = "background_color"

var guideLogoBackgroundColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func validateGuideLogo(metadata map[string]any) error {
	raw, ok := metadata["logo"]
	if !ok {
		return nil
	}

	logo, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("invalid metadata.logo: must be an object")
	}

	switch {
	case len(logo) == 1:
		rawURL, ok := logo["url"]
		if !ok {
			return fmt.Errorf("invalid metadata.logo: url mode requires only url")
		}
		value, ok := rawURL.(string)
		if !ok {
			return fmt.Errorf("invalid metadata.logo: url must be a string")
		}
		separator := strings.Index(value, "://")
		if value != strings.TrimSpace(value) || separator < 0 ||
			(separator+3 < len(value) && (value[separator+3] == '/' || value[separator+3] == '\\')) {
			return fmt.Errorf("invalid metadata.logo: url must be an absolute http or https URL")
		}
		parsed, err := url.Parse(value)
		if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return fmt.Errorf("invalid metadata.logo: url must be an absolute http or https URL")
		}
		if port := parsed.Port(); port != "" {
			portNumber, portErr := strconv.Atoi(port)
			if portErr != nil || portNumber < 1 || portNumber > 65535 {
				return fmt.Errorf("invalid metadata.logo: url must be an absolute http or https URL")
			}
		}
		return nil
	case len(logo) == 2:
		rawIcon, hasIcon := logo["icon"]
		rawColor, hasColor := logo[guideLogoBackgroundColorKey]
		if !hasIcon || !hasColor {
			return fmt.Errorf("invalid metadata.logo: icon mode requires icon and background_color")
		}
		icon, ok := rawIcon.(string)
		if !ok || strings.TrimSpace(icon) == "" {
			return fmt.Errorf("invalid metadata.logo: icon must be a non-empty string")
		}
		color, ok := rawColor.(string)
		if !ok || !guideLogoBackgroundColorPattern.MatchString(color) {
			return fmt.Errorf("invalid metadata.logo: background_color must be a six-digit hex colour")
		}
		return nil
	default:
		return fmt.Errorf("invalid metadata.logo: must contain either url or icon and background_color")
	}
}
