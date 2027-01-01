package bootstrap

import (
	"log/slog"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/config"
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/routes"
)

func buildRoutes(o *options, useCases *interfaces.DomainUseCases, svcs *builtServices) ([]authulamodels.Route, error) {
	var aiFeatures constants.AIFeatures
	if o.envConfig != nil {
		aiFeatures = o.envConfig.AIFeatures
	}
	var logger *slog.Logger
	if o.infraCfg != nil {
		logger = o.infraCfg.Logger
	}

	httpConfig := &config.HTTPConfig{
		AuthulaInstance: o.authulaInstance,
		OpenAPIService:  o.openAPIService,
		BasePath:        o.basePath,
		Logger:          logger,
		AIFeatures:      aiFeatures,
	}

	return routes.InitRoutes(httpConfig, useCases, svcs.Domain, o.extraRoutes), nil
}
