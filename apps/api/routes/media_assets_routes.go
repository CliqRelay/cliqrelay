package routes

import (
	"fmt"
	"net/http"

	authulamiddleware "github.com/Authula/authula/middleware"
	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/config"
	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/openapi"
	"github.com/CliqRelay/cliqrelay/types"
)

func MediaAssetsRoutes(cfg *config.HTTPConfig, mediaUseCase interfaces.MediaAssetsUseCase, redactionsUseCase interfaces.RedactionsUseCase) []authulamodels.Route {
	createHandler := handlersmediaassets.NewCreateMediaAssetHandler(mediaUseCase)
	createBatchHandler := handlersmediaassets.NewCreateMediaAssetsHandler(mediaUseCase)
	getAllHandler := handlersmediaassets.NewGetAllMediaAssetsHandler(mediaUseCase)
	getByIDHandler := handlersmediaassets.NewGetMediaAssetByIDHandler(mediaUseCase)
	updateHandler := handlersmediaassets.NewUpdateMediaAssetHandler(mediaUseCase)
	deleteHandler := handlersmediaassets.NewDeleteMediaAssetHandler(mediaUseCase)
	applyRedactionsHandler := handlersmediaassets.NewApplyRedactionsHandler(redactionsUseCase)

	authMiddleware := []func(http.Handler) http.Handler{
		authulamiddleware.RequireActor(authulamodels.ActorUser),
	}

	base := cfg.BasePath

	return []authulamodels.Route{
		{
			Method:     "POST",
			Path:       fmt.Sprintf("%s/media-assets", base),
			Middleware: authMiddleware,
			Handler:    createHandler.Handle(),
		},
		{
			Method:     "POST",
			Path:       fmt.Sprintf("%s/media-assets/batch", base),
			Middleware: authMiddleware,
			Handler:    createBatchHandler.Handle(),
		},
		{
			Method:     "GET",
			Path:       fmt.Sprintf("%s/media-assets", base),
			Middleware: authMiddleware,
			Handler:    getAllHandler.Handle(),
		},
		{
			Method:     "GET",
			Path:       fmt.Sprintf("%s/media-assets/{id}", base),
			Middleware: authMiddleware,
			Handler:    getByIDHandler.Handle(),
		},
		{
			Method:     "PATCH",
			Path:       fmt.Sprintf("%s/media-assets/{id}", base),
			Middleware: authMiddleware,
			Handler:    updateHandler.Handle(),
		},
		{
			Method:     "POST",
			Path:       fmt.Sprintf("%s/media-assets/{id}/redactions/apply", base),
			Middleware: authMiddleware,
			Handler:    applyRedactionsHandler.Handle(),
		},
		{
			Method:     "DELETE",
			Path:       fmt.Sprintf("%s/media-assets/{id}", base),
			Middleware: authMiddleware,
			Handler:    deleteHandler.Handle(),
		},
	}
}

func RegisterMediaAssetsOpenAPIDocs(svc openapi.OpenAPIService, basePath string) {
	_ = svc.AddOperation(
		http.MethodPost,
		fmt.Sprintf("%s/media-assets", basePath),
		openapi.WithOperationID("createMediaAsset"),
		openapi.WithSummary("Create media asset"),
		openapi.WithDescription("Creates a new media asset associated with a step"),
		openapi.WithTags("Media Assets"),
		openapi.WithRequest(&types.CreateMediaAssetRequest{}),
		openapi.WithResponseStatus(http.StatusCreated, &types.CreateMediaAssetResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodPost,
		fmt.Sprintf("%s/media-assets/batch", basePath),
		openapi.WithOperationID("createMediaAssetsBatch"),
		openapi.WithSummary("Create media assets in a batch"),
		openapi.WithDescription("Creates multiple media assets and reports a result for each item"),
		openapi.WithTags("Media Assets"),
		openapi.WithRequest(&types.CreateMediaAssetsRequest{}),
		openapi.WithResponseStatus(http.StatusCreated, &types.CreateMediaAssetsResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodGet,
		fmt.Sprintf("%s/media-assets", basePath),
		openapi.WithOperationID("getAllMediaAssetsByStepId"),
		openapi.WithSummary("Get all media assets by step ID"),
		openapi.WithDescription("Retrieves all media assets for a given step"),
		openapi.WithTags("Media Assets"),
		openapi.WithRequest(&types.GetAllMediaAssetsQuery{}),
		openapi.WithResponseStatus(http.StatusOK, &types.GetAllMediaAssetsResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodGet,
		fmt.Sprintf("%s/media-assets/{id}", basePath),
		openapi.WithOperationID("getMediaAssetById"),
		openapi.WithSummary("Get media asset by ID"),
		openapi.WithDescription("Retrieves a single media asset by its ID"),
		openapi.WithTags("Media Assets"),
		openapi.WithRequest(&types.MediaAssetID{}),
		openapi.WithResponseStatus(http.StatusOK, &types.GetMediaAssetByIDResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodPatch,
		fmt.Sprintf("%s/media-assets/{id}", basePath),
		openapi.WithOperationID("updateMediaAsset"),
		openapi.WithSummary("Update media asset"),
		openapi.WithDescription("Updates an existing media asset's metadata"),
		openapi.WithTags("Media Assets"),
		openapi.WithRequest(&types.MediaAssetID{}),
		openapi.WithRequest(&types.UpdateMediaAssetRequest{}),
		openapi.WithResponseStatus(http.StatusOK, &types.UpdateMediaAssetResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodPost,
		fmt.Sprintf("%s/media-assets/{id}/redactions/apply", basePath),
		openapi.WithOperationID("applyMediaAssetRedactions"),
		openapi.WithSummary("Apply redactions to a media asset"),
		openapi.WithDescription("Destructively bakes the supplied mask boxes into the stored image"),
		openapi.WithTags("Media Assets"),
		openapi.WithRequest(&types.MediaAssetID{}),
		openapi.WithRequest(&types.ApplyRedactionsRequest{}),
		openapi.WithResponseStatus(http.StatusOK, &types.ApplyRedactionsResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodDelete,
		fmt.Sprintf("%s/media-assets/{id}", basePath),
		openapi.WithOperationID("deleteMediaAsset"),
		openapi.WithSummary("Delete media asset"),
		openapi.WithDescription("Hard-deletes a media asset"),
		openapi.WithTags("Media Assets"),
		openapi.WithRequest(&types.MediaAssetID{}),
		openapi.WithResponseStatus(http.StatusOK, &types.DeleteMediaAssetResponse{}),
	)
}
