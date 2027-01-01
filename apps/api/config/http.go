package config

import (
	"github.com/Authula/authula"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/openapi"
)

type HTTPConfig struct {
	AuthulaInstance *authula.Auth
	OpenAPIService  openapi.OpenAPIService
	BasePath        string
	AIFeatures      constants.AIFeatures
}
