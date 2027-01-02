package config

import (
	"log/slog"

	"github.com/Authula/authula"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/openapi"
)

type HTTPConfig struct {
	AuthulaInstance *authula.Auth
	OpenAPIService  openapi.OpenAPIService
	BasePath        string
	Logger          *slog.Logger
	AIFeatures      constants.AIFeatures
}
