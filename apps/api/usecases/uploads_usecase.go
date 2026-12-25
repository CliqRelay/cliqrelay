package usecases

import (
	"context"
	"strings"

	authulamodels "github.com/Authula/authula/models"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/types"
)

type UploadsUseCase struct {
	authzService   interfaces.AuthorizationService
	uploadsService interfaces.UploadsService
	guidesService  interfaces.GuidesService
	stepsService   interfaces.StepsService
}

func NewUploadsUseCase(
	authzService interfaces.AuthorizationService,
	uploadsService interfaces.UploadsService,
	guidesService interfaces.GuidesService,
	stepsService interfaces.StepsService,
) *UploadsUseCase {
	return &UploadsUseCase{
		authzService:   authzService,
		uploadsService: uploadsService,
		guidesService:  guidesService,
		stepsService:   stepsService,
	}
}

func (uc *UploadsUseCase) PresignUpload(ctx context.Context, actor *authulamodels.Actor, req *types.PresignUploadRequest) (*types.PresignUploadResponse, error) {
	if strings.TrimSpace(req.GuideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}
	if strings.TrimSpace(req.StepID) == "" {
		return nil, constants.ErrInvalidStepID
	}

	step, err := uc.stepsService.GetByID(ctx, req.StepID)
	if err != nil {
		return nil, err
	}
	if step == nil {
		return nil, constants.ErrStepNotFound
	}
	if step.GuideID.String() != req.GuideID {
		return nil, constants.ErrStepNotInGuide
	}
	if !step.SupportsMedia() {
		return nil, constants.ErrStepMediaNotSupported
	}

	guide, err := uc.guidesService.GetByID(ctx, req.GuideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	teamID := guide.TeamID.String()
	if err := uc.authzService.CanEditGuide(ctx, actor, teamID, guide); err != nil {
		return nil, err
	}

	result, err := uc.uploadsService.GeneratePresignedPutURL(ctx, req.GuideID, req.StepID)
	if err != nil {
		return nil, err
	}

	return &types.PresignUploadResponse{
		PresignedURL: result.URL,
		StoragePath:  result.StoragePath,
	}, nil
}

func (uc *UploadsUseCase) PresignUploadBatch(ctx context.Context, actor *authulamodels.Actor, req *types.PresignUploadBatchRequest) (*types.PresignUploadBatchResponse, error) {
	if strings.TrimSpace(req.GuideID) == "" {
		return nil, constants.ErrInvalidGuideID
	}

	guide, err := uc.guidesService.GetByID(ctx, req.GuideID)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	teamID := guide.TeamID.String()
	if err := uc.authzService.CanEditGuide(ctx, actor, teamID, guide); err != nil {
		return nil, err
	}

	uploads := make([]*types.PresignUploadBatchItem, 0, len(req.StepIDs))
	for _, stepID := range req.StepIDs {
		if strings.TrimSpace(stepID) == "" {
			return nil, constants.ErrInvalidStepID
		}

		step, err := uc.stepsService.GetByID(ctx, stepID)
		if err != nil {
			return nil, err
		}
		if step == nil {
			return nil, constants.ErrStepNotFound
		}
		if step.GuideID.String() != req.GuideID {
			return nil, constants.ErrStepNotInGuide
		}
		if !step.SupportsMedia() {
			return nil, constants.ErrStepMediaNotSupported
		}

		result, err := uc.uploadsService.GeneratePresignedPutURL(ctx, req.GuideID, stepID)
		if err != nil {
			return nil, err
		}

		uploads = append(uploads, &types.PresignUploadBatchItem{
			StepID:       stepID,
			PresignedURL: result.URL,
			StoragePath:  result.StoragePath,
		})
	}

	return &types.PresignUploadBatchResponse{Uploads: uploads}, nil
}

func (uc *UploadsUseCase) ReplaceUpload(ctx context.Context, actor *authulamodels.Actor, req *types.ReplaceUploadRequest) (*types.ReplaceUploadResponse, error) {
	if strings.TrimSpace(req.StepID) == "" {
		return nil, constants.ErrInvalidStepID
	}

	step, err := uc.stepsService.GetByID(ctx, req.StepID)
	if err != nil {
		return nil, err
	}
	if step == nil {
		return nil, constants.ErrStepNotFound
	}
	if !step.SupportsMedia() {
		return nil, constants.ErrStepMediaNotSupported
	}

	guide, err := uc.guidesService.GetByID(ctx, step.GuideID.String())
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, constants.ErrGuideNotFound
	}

	teamID := guide.TeamID.String()
	if err := uc.authzService.CanEditGuide(ctx, actor, teamID, guide); err != nil {
		return nil, err
	}

	return uc.uploadsService.ReplaceUpload(ctx, actor, &types.ReplaceUploadDTO{
		StepID:      req.StepID,
		StoragePath: req.StoragePath,
		FileSize:    req.FileSize,
		MimeType:    req.MimeType,
		Thumbnail:   req.Thumbnail,
		Width:       req.Width,
		Height:      req.Height,
	})
}
