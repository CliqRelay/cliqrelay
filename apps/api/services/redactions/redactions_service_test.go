package redactions

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/deepteams/webp"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

const testBucket = "bucket"

func stringPtr(value string) *string {
	return &value
}

func checkerImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x >= 16 && x < 48 && y >= 16 && y < 48 && (x+y)%2 == 0 {
				img.Set(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
				continue
			}
			img.Set(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	return img
}

func encodeFixture(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buffer bytes.Buffer
	require.NoError(t, webp.Encode(&buffer, img, &webp.Options{Lossless: true, Quality: 100}))
	return buffer.Bytes()
}

func newAsset(mimeType string) *models.MediaAsset {
	return &models.MediaAsset{
		ID:          uuid.New(),
		StepID:      uuid.New(),
		StoragePath: "uploads/guides/guide/steps/step/1.webp",
		MimeType:    stringPtr(mimeType),
	}
}

type applyFixture struct {
	service  *RedactionsService
	repo     *tests.MockMediaAssetsRepository
	storage  *tests.MockStorageService
	presign  *tests.MockPresignService
	asset    *models.MediaAsset
	original []byte
}

func newApplyFixture(t *testing.T) *applyFixture {
	t.Helper()

	repo := new(tests.MockMediaAssetsRepository)
	storage := new(tests.MockStorageService)
	presign := new(tests.MockPresignService)
	asset := newAsset("image/webp")
	original := encodeFixture(t, checkerImage())

	repo.On("GetByID", mock.Anything, asset.ID.String()).Return(asset, nil)
	repo.On("LockByIDForUpdate", mock.Anything, asset.ID).Return(asset, nil)
	storage.On("GetObject", mock.Anything, testBucket, asset.StoragePath).
		Return(io.NopCloser(bytes.NewReader(original)), nil)
	presign.On("GetURL", mock.Anything, testBucket, asset.StoragePath).
		Return("https://example.test/asset.webp", nil)

	return &applyFixture{
		service:  NewRedactionsService(repo, storage, presign, testBucket, nil),
		repo:     repo,
		storage:  storage,
		presign:  presign,
		asset:    asset,
		original: original,
	}
}

func (f *applyFixture) expectWrite(t *testing.T) *[]byte {
	t.Helper()

	written := new([]byte)
	f.storage.On(
		"PutObjectWithCacheControl",
		mock.Anything, testBucket, f.asset.StoragePath, mock.Anything, "image/webp", "no-store",
	).Run(func(args mock.Arguments) {
		*written, _ = io.ReadAll(args.Get(3).(io.Reader))
	}).Return(nil)
	return written
}

func (f *applyFixture) expectUpdate(t *testing.T) **types.UpdateMediaAssetDTO {
	t.Helper()

	captured := new(*types.UpdateMediaAssetDTO)
	f.repo.On("Update", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			*captured = args.Get(1).(*types.UpdateMediaAssetDTO)
		}).
		Return(f.asset, nil)
	return captured
}

func decode(t *testing.T, payload []byte) image.Image {
	t.Helper()
	img, err := webp.Decode(bytes.NewReader(payload))
	require.NoError(t, err)
	return img
}

func TestApplySolidMask(t *testing.T) {
	t.Parallel()

	fixture := newApplyFixture(t)
	written := fixture.expectWrite(t)
	captured := fixture.expectUpdate(t)

	boxes := []models.RedactionBox{{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}}
	_, err := fixture.service.Apply(
		context.Background(),
		fixture.asset.ID.String(),
		&types.ApplyRedactionsRequest{Boxes: boxes, Mode: models.MaskModeSolid},
		"user-1",
	)
	require.NoError(t, err)

	result := decode(t, *written)
	inside := color.NRGBAModel.Convert(result.At(32, 32)).(color.NRGBA)
	outside := color.NRGBAModel.Convert(result.At(2, 2)).(color.NRGBA)
	assert.Equal(t, color.NRGBA{A: 255}, inside)
	assert.Equal(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, outside)

	require.NotNil(t, *captured)
	require.NotNil(t, (*captured).Redactions)
	assert.Equal(t, "user-1", (*captured).Redactions.AppliedBy)
	assert.Equal(t, models.MaskModeSolid, (*captured).Redactions.Mode)
	assert.NotEmpty(t, (*captured).Thumbnail)
	assert.Contains(t, *(*captured).Thumbnail, "data:image/webp;base64,")
}

func TestApplyBlurMaskChangesOnlyInsideBox(t *testing.T) {
	t.Parallel()

	fixture := newApplyFixture(t)
	written := fixture.expectWrite(t)
	fixture.expectUpdate(t)

	original := decode(t, fixture.original)
	boxes := []models.RedactionBox{{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}}
	_, err := fixture.service.Apply(
		context.Background(),
		fixture.asset.ID.String(),
		&types.ApplyRedactionsRequest{Boxes: boxes, Mode: models.MaskModeBlur},
		"user-1",
	)
	require.NoError(t, err)

	result := decode(t, *written)
	assert.NotEqual(t, original.At(32, 32), result.At(32, 32))
	assert.Equal(t, original.At(2, 2), result.At(2, 2))
}

func TestApplyIsIdempotentForSameBoxes(t *testing.T) {
	t.Parallel()

	fixture := newApplyFixture(t)
	boxes := []models.RedactionBox{{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}}
	fixture.asset.Redactions = &models.AppliedRedactions{
		Boxes: boxes,
		Mode:  models.MaskModeBlur,
	}

	asset, err := fixture.service.Apply(
		context.Background(),
		fixture.asset.ID.String(),
		&types.ApplyRedactionsRequest{Boxes: boxes, Mode: models.MaskModeBlur},
		"user-1",
	)
	require.NoError(t, err)
	assert.Equal(t, "https://example.test/asset.webp", *asset.URL)
	fixture.storage.AssertNotCalled(t, "GetObject", mock.Anything, mock.Anything, mock.Anything)
	fixture.repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestApplyRejectsUnsupportedMedia(t *testing.T) {
	t.Parallel()

	fixture := newApplyFixture(t)
	fixture.asset.MimeType = stringPtr("image/png")

	_, err := fixture.service.Apply(
		context.Background(),
		fixture.asset.ID.String(),
		&types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2}}},
		"user-1",
	)
	assert.ErrorIs(t, err, constants.ErrRedactionUnsupported)
}

func TestApplyRejectsOverlappingBoxesBeforeLoadingAsset(t *testing.T) {
	t.Parallel()

	fixture := newApplyFixture(t)

	_, err := fixture.service.Apply(
		context.Background(),
		fixture.asset.ID.String(),
		&types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{
			{X: 0.1, Y: 0.1, Width: 0.3, Height: 0.3},
			{X: 0.2, Y: 0.2, Width: 0.3, Height: 0.3},
		}},
		"user-1",
	)
	assert.ErrorIs(t, err, constants.ErrInvalidRedaction)
	fixture.repo.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
}
