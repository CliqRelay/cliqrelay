package types

import (
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/validator"
)

type ApplyRedactionsRequest struct {
	Boxes []models.RedactionBox `json:"boxes" validate:"required,min=1,max=100" required:"true"`
}

func (r *ApplyRedactionsRequest) Validate() error {
	if err := validator.Validate.Struct(r); err != nil {
		return err
	}
	return models.ValidateRedactionBoxes(r.Boxes)
}

type ApplyRedactionsResponse struct {
	MediaAsset *models.MediaAsset `json:"media_asset" required:"true" nullable:"false"`
}
