package routes

import (
	"fmt"
	"net/http"

	authulamiddleware "github.com/Authula/authula/middleware"
	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/config"
	"github.com/CliqRelay/cliqrelay/handlers/steps"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/openapi"
	"github.com/CliqRelay/cliqrelay/types"
)

func StepsRoutes(cfg *config.HTTPConfig, stepsUseCase interfaces.StepsUseCase) []authulamodels.Route {
	createHandler := steps.NewCreateStepHandler(stepsUseCase)
	createBatchHandler := steps.NewCreateStepsHandler(stepsUseCase)
	getAllHandler := steps.NewGetAllStepsHandler(stepsUseCase)
	getByIDHandler := steps.NewGetStepByIDHandler(stepsUseCase)
	updateHandler := steps.NewUpdateStepHandler(stepsUseCase)
	deleteHandler := steps.NewDeleteStepHandler(stepsUseCase)
	reorderHandler := steps.NewReorderStepsHandler(stepsUseCase)
	duplicateHandler := steps.NewDuplicateStepHandler(stepsUseCase)

	authMiddleware := []func(http.Handler) http.Handler{
		authulamiddleware.RequireActor(authulamodels.ActorUser),
	}

	// Public guides can be read by signed-out visitors; the use case enforces
	// visibility for everything else.
	publicReadMiddleware := []func(http.Handler) http.Handler{
		authulamiddleware.RequirePublicOrUserActor(),
	}

	base := cfg.BasePath

	return []authulamodels.Route{
		{
			Method:     "POST",
			Path:       fmt.Sprintf("%s/steps", base),
			Middleware: authMiddleware,
			Handler:    createHandler.Handle(),
		},
		{
			Method:     "POST",
			Path:       fmt.Sprintf("%s/steps/batch", base),
			Middleware: authMiddleware,
			Handler:    createBatchHandler.Handle(),
		},
		{
			Method:     "GET",
			Path:       fmt.Sprintf("%s/steps", base),
			Middleware: publicReadMiddleware,
			Handler:    getAllHandler.Handle(),
		},
		{
			Method:     "POST",
			Path:       fmt.Sprintf("%s/steps/reorder", base),
			Middleware: authMiddleware,
			Handler:    reorderHandler.Handle(),
		},
		{
			Method:     "GET",
			Path:       fmt.Sprintf("%s/steps/{id}", base),
			Middleware: authMiddleware,
			Handler:    getByIDHandler.Handle(),
		},
		{
			Method:     "PATCH",
			Path:       fmt.Sprintf("%s/steps/{id}", base),
			Middleware: authMiddleware,
			Handler:    updateHandler.Handle(),
		},
		{
			Method:     "DELETE",
			Path:       fmt.Sprintf("%s/steps/{id}", base),
			Middleware: authMiddleware,
			Handler:    deleteHandler.Handle(),
		},
		{
			Method:     "POST",
			Path:       fmt.Sprintf("%s/steps/{id}/duplicate", base),
			Middleware: authMiddleware,
			Handler:    duplicateHandler.Handle(),
		},
	}
}

func StepsAIRoutes(cfg *config.HTTPConfig, stepsUseCase interfaces.StepsUseCase) []authulamodels.Route {
	if !cfg.AIFeatures.StepSummarization {
		return nil
	}

	summarizeHandler := steps.NewSummarizeStepHandler(stepsUseCase, cfg.Logger)

	return []authulamodels.Route{
		{
			Method:     "POST",
			Path:       fmt.Sprintf("%s/steps/{id}/summarize", cfg.BasePath),
			Middleware: []func(http.Handler) http.Handler{authulamiddleware.RequireActor(authulamodels.ActorUser)},
			Handler:    summarizeHandler.Handle(),
		},
	}
}

func RegisterStepsOpenAPIDocs(svc openapi.OpenAPIService, basePath string) {
	_ = svc.AddOperation(
		http.MethodPost,
		fmt.Sprintf("%s/steps", basePath),
		openapi.WithOperationID("createStep"),
		openapi.WithSummary("Create step"),
		openapi.WithDescription("Creates a new step within a guide"),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.CreateStepRequest{}),
		openapi.WithResponseStatus(http.StatusCreated, &types.CreateStepResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodPost,
		fmt.Sprintf("%s/steps/batch", basePath),
		openapi.WithOperationID("createStepsBatch"),
		openapi.WithSummary("Create steps in a batch"),
		openapi.WithDescription("Creates multiple steps within one guide in a single request"),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.CreateStepsRequest{}),
		openapi.WithResponseStatus(http.StatusCreated, &types.CreateStepsResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodGet,
		fmt.Sprintf("%s/steps", basePath),
		openapi.WithOperationID("getAllStepsByGuideId"),
		openapi.WithSummary("Get all steps by guide ID"),
		openapi.WithDescription("Retrieves a page of steps for a guide ordered by sort_order. Pass the previous page's next_cursor to continue."),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.StepsByGuideIDQuery{}),
		openapi.WithResponseStatus(http.StatusOK, &types.GetAllStepsResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodGet,
		fmt.Sprintf("%s/steps/{id}", basePath),
		openapi.WithOperationID("getStepById"),
		openapi.WithSummary("Get step by ID"),
		openapi.WithDescription("Retrieves a single step by its ID"),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.StepID{}),
		openapi.WithResponseStatus(http.StatusOK, &types.GetStepByIDResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodPatch,
		fmt.Sprintf("%s/steps/{id}", basePath),
		openapi.WithOperationID("updateStep"),
		openapi.WithSummary("Update step"),
		openapi.WithDescription("Updates an existing step"),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.StepID{}),
		openapi.WithRequest(&types.UpdateStepRequest{}),
		openapi.WithResponseStatus(http.StatusOK, &types.UpdateStepResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodDelete,
		fmt.Sprintf("%s/steps/{id}", basePath),
		openapi.WithOperationID("deleteStep"),
		openapi.WithSummary("Delete step"),
		openapi.WithDescription("Hard-deletes a step"),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.StepID{}),
		openapi.WithResponseStatus(http.StatusOK, &types.DeleteStepResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodPost,
		fmt.Sprintf("%s/steps/{id}/duplicate", basePath),
		openapi.WithOperationID("duplicateStep"),
		openapi.WithSummary("Duplicate step"),
		openapi.WithDescription("Duplicates a step including its media assets"),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.StepID{}),
		openapi.WithRequest(&types.DuplicateStepRequest{}),
		openapi.WithResponseStatus(http.StatusCreated, &types.DuplicateStepResponse{}),
	)

	_ = svc.AddOperation(
		http.MethodPost,
		fmt.Sprintf("%s/steps/reorder", basePath),
		openapi.WithOperationID("reorderSteps"),
		openapi.WithSummary("Reorder steps"),
		openapi.WithDescription("Reorders steps within a guide"),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.ReorderStepsRequest{}),
		openapi.WithResponseStatus(http.StatusOK, &types.ReorderStepsResponse{}),
	)
}

func RegisterStepsAIOpenAPIDocs(svc openapi.OpenAPIService, basePath string) {
	_ = svc.AddOperation(
		http.MethodPost,
		fmt.Sprintf("%s/steps/{id}/summarize", basePath),
		openapi.WithOperationID("summarizeStep"),
		openapi.WithSummary("Summarize step"),
		openapi.WithDescription("Generates and returns an AI title and summary for a step"),
		openapi.WithTags("Steps"),
		openapi.WithRequest(&types.StepID{}),
		openapi.WithResponseStatus(http.StatusOK, &types.SummarizeStepResponse{}),
	)
}
