package types

import (
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/validator"
)

type PresignUploadRequest struct {
	GuideID string `json:"guide_id" validate:"required,uuid" required:"true"`
	StepID  string `json:"step_id"  validate:"required,uuid" required:"true"`
}

func (r *PresignUploadRequest) Validate() error {
	return validator.Validate.Struct(r)
}

type PresignUploadResponse struct {
	PresignedURL string `json:"presigned_url" required:"true"`
	StoragePath  string `json:"storage_path"  required:"true"`
}

type PresignUploadBatchRequest struct {
	GuideID string   `json:"guide_id" validate:"required,uuid" required:"true"`
	StepIDs []string `json:"step_ids" validate:"required,min=1,max=100,dive,uuid" required:"true"`
}

func (r *PresignUploadBatchRequest) Validate() error {
	return validator.Validate.Struct(r)
}

type PresignUploadBatchItem struct {
	StepID       string `json:"step_id" required:"true"`
	PresignedURL string `json:"presigned_url" required:"true"`
	StoragePath  string `json:"storage_path" required:"true"`
}

type PresignUploadBatchResponse struct {
	Uploads []*PresignUploadBatchItem `json:"uploads" required:"true" nullable:"false"`
}

type PresignedURLResult struct {
	URL         string
	StoragePath string
}

type ReplaceUploadRequest struct {
	StepID      string  `json:"step_id"       validate:"required,uuid" required:"true"`
	StoragePath string  `json:"storage_path"  validate:"required"      required:"true"`
	FileSize    *int    `json:"file_size,omitempty"`
	MimeType    *string `json:"mime_type,omitempty"`
	Thumbnail   *string `json:"thumbnail,omitempty"`
	Width       *int    `json:"width,omitempty"`
	Height      *int    `json:"height,omitempty"`
}

func (r *ReplaceUploadRequest) Validate() error {
	return validator.Validate.Struct(r)
}

type ReplaceUploadDTO struct {
	StepID      string
	StoragePath string
	FileSize    *int
	MimeType    *string
	Thumbnail   *string
	Width       *int
	Height      *int
}

type ReplaceUploadResponse struct {
	URL         string             `json:"url"          required:"true"`
	StoragePath string             `json:"storage_path" required:"true"`
	MediaAsset  *models.MediaAsset `json:"media_asset"  required:"true" nullable:"false"`
}
