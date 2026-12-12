package redactions

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/deepteams/webp"
	"github.com/disintegration/imaging"
	"github.com/google/uuid"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

const (
	thumbnailWidth        = 320
	thumbnailQuality      = 75
	lossyFallbackQuality  = 90
	redactionCacheControl = "no-store"
	webpContentType       = "image/webp"
)

type RedactionsService struct {
	mediaAssetsRepo interfaces.MediaAssetsRepository
	storage         interfaces.StorageService
	presign         interfaces.PresignService
	bucket          string
	logger          *slog.Logger
}

func NewRedactionsService(
	mediaAssetsRepo interfaces.MediaAssetsRepository,
	storage interfaces.StorageService,
	presign interfaces.PresignService,
	bucket string,
	logger *slog.Logger,
) *RedactionsService {
	return &RedactionsService{
		mediaAssetsRepo: mediaAssetsRepo,
		storage:         storage,
		presign:         presign,
		bucket:          bucket,
		logger:          logger,
	}
}

func (s *RedactionsService) Apply(
	ctx context.Context,
	mediaAssetID string,
	req *types.ApplyRedactionsRequest,
	actorID string,
) (*models.MediaAsset, error) {
	if strings.TrimSpace(mediaAssetID) == "" {
		return nil, constants.ErrInvalidMediaAssetID
	}

	id, err := uuid.Parse(mediaAssetID)
	if err != nil {
		return nil, constants.ErrInvalidMediaAssetID
	}

	boxes := normalizeMaskModes(req.Boxes)
	if err := models.ValidateRedactionBoxes(boxes); err != nil {
		return nil, err
	}
	if err := stampRedactionBoxes(boxes, actorID); err != nil {
		return nil, err
	}

	asset, err := s.mediaAssetsRepo.GetByID(ctx, mediaAssetID)
	if err != nil {
		return nil, err
	}
	if asset == nil {
		return nil, constants.ErrMediaAssetNotFound
	}
	if !isWebP(asset) {
		return nil, constants.ErrRedactionUnsupported
	}
	if alreadyApplied(asset, boxes) {
		return s.withURL(ctx, asset)
	}

	var updated *models.MediaAsset
	err = s.mediaAssetsRepo.Tx(ctx, func(ctx context.Context, repo interfaces.MediaAssetsRepository) error {
		locked, err := repo.LockByIDForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if !isWebP(locked) {
			return constants.ErrRedactionUnsupported
		}
		if alreadyApplied(locked, boxes) {
			updated = locked
			return nil
		}

		_, thumbnail, byteSize, err := s.redact(ctx, locked, boxes)
		if err != nil {
			return err
		}

		updated, err = repo.Update(ctx, &types.UpdateMediaAssetDTO{
			ID:         id,
			Thumbnail:  &thumbnail,
			ByteSize:   &byteSize,
			Redactions: boxes,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, constants.ErrMediaAssetNotFound
	}

	return s.withURL(ctx, updated)
}

func (s *RedactionsService) redact(
	ctx context.Context,
	asset *models.MediaAsset,
	boxes []models.RedactionBox,
) (image.Image, string, int, error) {
	object, err := s.storage.GetObject(ctx, s.bucket, asset.StoragePath)
	if err != nil {
		return nil, "", 0, fmt.Errorf("get media object: %w", err)
	}
	defer func() { _ = object.Close() }()

	data, err := io.ReadAll(io.LimitReader(object, int64(constants.StepUploadMaxBytes)*4))
	if err != nil {
		return nil, "", 0, fmt.Errorf("read media object: %w", err)
	}

	src, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", 0, fmt.Errorf("decode webp: %w", err)
	}

	masked := applyMasks(src, boxes)

	payload, err := encodeWithinLimit(masked, constants.StepUploadMaxBytes)
	if err != nil {
		return nil, "", 0, err
	}

	if err := s.storage.PutObjectWithCacheControl(
		ctx, s.bucket, asset.StoragePath, bytes.NewReader(payload), webpContentType, redactionCacheControl,
	); err != nil {
		return nil, "", 0, fmt.Errorf("overwrite redacted object: %w", err)
	}

	thumbnail, err := buildThumbnail(masked)
	if err != nil {
		return nil, "", 0, err
	}

	return masked, thumbnail, len(payload), nil
}

func (s *RedactionsService) withURL(ctx context.Context, asset *models.MediaAsset) (*models.MediaAsset, error) {
	if asset == nil {
		return nil, constants.ErrMediaAssetNotFound
	}
	url, err := s.presign.GetURL(ctx, s.bucket, asset.StoragePath)
	if err != nil {
		return nil, err
	}
	asset.URL = &url
	return asset, nil
}

func isWebP(asset *models.MediaAsset) bool {
	return asset.MimeType != nil && *asset.MimeType == webpContentType
}

func alreadyApplied(asset *models.MediaAsset, boxes []models.RedactionBox) bool {
	applied := asset.Redactions
	if len(applied) != len(boxes) {
		return false
	}
	for i := range boxes {
		if applied[i].Mode != boxes[i].Mode ||
			math.Abs(applied[i].X-boxes[i].X) > 1e-9 ||
			math.Abs(applied[i].Y-boxes[i].Y) > 1e-9 ||
			math.Abs(applied[i].Width-boxes[i].Width) > 1e-9 ||
			math.Abs(applied[i].Height-boxes[i].Height) > 1e-9 {
			return false
		}
	}
	return true
}

func stampRedactionBoxes(boxes []models.RedactionBox, actorID string) error {
	appliedBy, err := uuid.Parse(actorID)
	if err != nil {
		return fmt.Errorf("%w: invalid actor id", constants.ErrInvalidRedaction)
	}

	appliedAt := time.Now().UTC()
	for i := range boxes {
		boxes[i].AppliedAt = appliedAt
		boxes[i].AppliedBy = appliedBy
	}
	return nil
}

func normalizeMaskModes(boxes []models.RedactionBox) []models.RedactionBox {
	normalized := make([]models.RedactionBox, len(boxes))
	for i, box := range boxes {
		if box.Mode == "" {
			box.Mode = models.MaskModeBlur
		}
		normalized[i] = box
	}
	return normalized
}

func applyMasks(src image.Image, boxes []models.RedactionBox) *image.NRGBA {
	bounds := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Src)

	for _, box := range boxes {
		rect := boxToRect(box, dst.Bounds())
		if rect.Empty() {
			continue
		}

		if box.Mode == models.MaskModeSolid {
			draw.Draw(dst, rect, image.NewUniform(color.Black), image.Point{}, draw.Src)
			continue
		}

		blurred := blurRegion(dst, rect)
		dst = imaging.Paste(dst, blurred, rect.Min)
	}

	return dst
}

func boxToRect(box models.RedactionBox, bounds image.Rectangle) image.Rectangle {
	x0 := bounds.Min.X + int(math.Round(box.X*float64(bounds.Dx())))
	y0 := bounds.Min.Y + int(math.Round(box.Y*float64(bounds.Dy())))
	x1 := x0 + int(math.Round(box.Width*float64(bounds.Dx())))
	y1 := y0 + int(math.Round(box.Height*float64(bounds.Dy())))

	rect := image.Rect(x0, y0, x1, y1).Intersect(bounds)
	if rect.Dx() < 2 || rect.Dy() < 2 {
		return image.Rectangle{}
	}
	return rect
}

func blurRegion(src *image.NRGBA, rect image.Rectangle) image.Image {
	cropped := imaging.Crop(src, rect)

	block := int(math.Max(2, math.Min(float64(rect.Dx()), float64(rect.Dy()))/8))
	smallWidth := max(1, rect.Dx()/block)
	smallHeight := max(1, rect.Dy()/block)
	pixelated := imaging.Resize(
		imaging.Resize(cropped, smallWidth, smallHeight, imaging.Box),
		rect.Dx(), rect.Dy(), imaging.NearestNeighbor,
	)

	sigma := math.Max(6, math.Min(float64(rect.Dx()), float64(rect.Dy()))*0.25)
	return imaging.Blur(pixelated, sigma)
}

func buildThumbnail(masked image.Image) (string, error) {
	thumb := imaging.Resize(masked, thumbnailWidth, 0, imaging.Lanczos)
	payload, err := encodeWebP(thumb, false, thumbnailQuality)
	if err != nil {
		return "", fmt.Errorf("encode thumbnail: %w", err)
	}
	return "data:" + webpContentType + ";base64," + base64.StdEncoding.EncodeToString(payload), nil
}

func encodeWithinLimit(img image.Image, maxBytes int) ([]byte, error) {
	lossless, err := encodeWebP(img, true, 100)
	if err != nil {
		return nil, fmt.Errorf("encode lossless webp: %w", err)
	}
	if len(lossless) <= maxBytes {
		return lossless, nil
	}

	for _, quality := range []float32{lossyFallbackQuality, 80, 70} {
		lossy, err := encodeWebP(img, false, quality)
		if err != nil {
			return nil, fmt.Errorf("encode lossy webp: %w", err)
		}
		if len(lossy) <= maxBytes {
			return lossy, nil
		}
	}

	return nil, constants.ErrInvalidFileSize
}

func encodeWebP(img image.Image, lossless bool, quality float32) ([]byte, error) {
	var buffer bytes.Buffer
	options := &webp.Options{Lossless: lossless, Quality: quality, Method: 4}
	if err := webp.Encode(&buffer, img, options); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
