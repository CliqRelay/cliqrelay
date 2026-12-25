package lifecycle

import (
	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

func NewChangeContext(actor *authulamodels.Actor, teamID uuid.UUID) types.ChangeContext {
	change := types.ChangeContext{TeamID: teamID}
	if actor != nil {
		change.ActorID = actor.ID
	}
	return change
}

func GuideRef(guide *models.Guide) types.GuideRef {
	return types.GuideRef{ID: guide.ID, Title: guide.Title}
}

func GuideSnapshot(guide *models.Guide) types.GuideSnapshot {
	return types.GuideSnapshot{
		ID:              guide.ID,
		TeamID:          guide.TeamID,
		CreatorID:       guide.CreatorID,
		Title:           guide.Title,
		Description:     guide.Description,
		Status:          guide.Status,
		Visibility:      guide.Visibility,
		DurationSeconds: guide.DurationSeconds,
		Metadata:        guide.Metadata,
		PublishedAt:     guide.PublishedAt,
		ArchivedAt:      guide.ArchivedAt,
		DeletedAt:       guide.DeletedAt,
		RestoredAt:      guide.RestoredAt,
		CreatedAt:       guide.CreatedAt,
		UpdatedAt:       guide.UpdatedAt,
	}
}

func StepSnapshot(step *models.Step) types.StepSnapshot {
	mediaAssets := make([]types.MediaAssetSnapshot, 0, len(step.MediaAssets))
	for _, asset := range step.MediaAssets {
		if asset != nil {
			mediaAssets = append(mediaAssets, MediaAssetSnapshot(asset))
		}
	}

	return types.StepSnapshot{
		ID:            step.ID,
		GuideID:       step.GuideID,
		Type:          step.Type,
		SortOrder:     step.SortOrder,
		Notes:         step.Notes,
		Action:        step.Action,
		ActionText:    step.ActionText,
		URL:           step.URL,
		TargetElement: step.TargetElement,
		CanvasContent: step.CanvasContent,
		MediaAssets:   mediaAssets,
		CreatedAt:     step.CreatedAt,
		UpdatedAt:     step.UpdatedAt,
	}
}

func MediaAssetSnapshot(asset *models.MediaAsset) types.MediaAssetSnapshot {
	return types.MediaAssetSnapshot{
		ID:          asset.ID,
		StepID:      asset.StepID,
		StoragePath: asset.StoragePath,
		MimeType:    asset.MimeType,
		AltText:     asset.AltText,
		Height:      asset.Height,
		Width:       asset.Width,
		ByteSize:    asset.ByteSize,
		CreatedAt:   asset.CreatedAt,
		UpdatedAt:   asset.UpdatedAt,
	}
}

func GuideExportSnapshot(export *models.GuideExport) types.GuideExportSnapshot {
	return types.GuideExportSnapshot{
		ID:           export.ID,
		GuideID:      export.GuideID,
		UserID:       export.UserID,
		Format:       export.Format,
		Status:       export.Status,
		StoragePath:  export.StoragePath,
		ErrorMessage: export.ErrorMessage,
		CreatedAt:    export.CreatedAt,
		UpdatedAt:    export.UpdatedAt,
	}
}
