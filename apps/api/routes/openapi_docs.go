package routes

import (
	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/openapi"
)

type OpenAPIDocFunc func(svc openapi.OpenAPIService, basePath string)

func RegisterAllOpenAPIDocs(svc openapi.OpenAPIService, basePath string, aiFeatures constants.AIFeatures, extra ...OpenAPIDocFunc) {
	RegisterHealthOpenAPIDocs(svc, basePath)
	RegisterOrganizationsOpenAPIDocs(svc, basePath)
	RegisterTeamsOpenAPIDocs(svc, basePath)
	RegisterGuidesOpenAPIDocs(svc, basePath)
	RegisterStepsOpenAPIDocs(svc, basePath)
	if aiFeatures.StepSummarization {
		RegisterStepsAIOpenAPIDocs(svc, basePath)
	}
	RegisterMediaAssetsOpenAPIDocs(svc, basePath)
	RegisterUploadsOpenAPIDocs(svc, basePath)

	for _, fn := range extra {
		fn(svc, basePath)
	}
}
