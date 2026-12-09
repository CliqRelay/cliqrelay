package usecases

import (
	"context"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

type RedactionsUseCase struct {
	authzService       interfaces.AuthorizationService
	redactionsService  interfaces.RedactionsService
	mediaAssetsService interfaces.MediaAssetsService
	stepsService       interfaces.StepsService
	guidesService      interfaces.GuidesService
}

func NewRedactionsUseCase(
	authzService interfaces.AuthorizationService,
	redactionsService interfaces.RedactionsService,
	mediaAssetsService interfaces.MediaAssetsService,
	stepsService interfaces.StepsService,
	guidesService interfaces.GuidesService,
) *RedactionsUseCase {
	return &RedactionsUseCase{
		authzService:       authzService,
		redactionsService:  redactionsService,
		mediaAssetsService: mediaAssetsService,
		stepsService:       stepsService,
		guidesService:      guidesService,
	}
}

func (uc *RedactionsUseCase) Apply(
	ctx context.Context,
	actor *authulamodels.Actor,
	mediaAssetID string,
	req *types.ApplyRedactionsRequest,
) (*models.MediaAsset, error) {
	mediaAsset, err := uc.mediaAssetsService.GetByID(ctx, mediaAssetID)
	if err != nil {
		return nil, err
	}

	step, err := uc.stepsService.GetByID(ctx, mediaAsset.StepID.String())
	if err != nil {
		return nil, err
	}
	if step == nil {
		return nil, constants.ErrStepNotFound
	}

	guide, err := uc.guidesService.GetByID(ctx, step.GuideID.String())
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	if err := uc.authzService.CanEditGuide(ctx, actor, guide.TeamID.String(), guide); err != nil {
		return nil, err
	}

	return uc.redactionsService.Apply(ctx, mediaAssetID, req, actor.ID)
}
