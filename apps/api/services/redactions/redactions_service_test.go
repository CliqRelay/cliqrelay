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
		MimeType:    new(mimeType),
	}
}

func decode(t *testing.T, payload []byte) image.Image {
	t.Helper()
	img, err := webp.Decode(bytes.NewReader(payload))
	require.NoError(t, err)
	return img
}

type applyFixture struct {
	service  *RedactionsService
	repo     *tests.MockMediaAssetsRepository
	storage  *tests.MockStorageService
	presign  *tests.MockPresignService
	asset    *models.MediaAsset
	original []byte
	written  *[]byte
	captured **types.UpdateMediaAssetDTO
}

func newApplyFixture(t *testing.T) *applyFixture {
	t.Helper()

	repo := new(tests.MockMediaAssetsRepository)
	storage := new(tests.MockStorageService)
	presign := new(tests.MockPresignService)

	return &applyFixture{
		service:  NewRedactionsService(repo, storage, presign, testBucket, nil),
		repo:     repo,
		storage:  storage,
		presign:  presign,
		asset:    newAsset("image/webp"),
		original: encodeFixture(t, checkerImage()),
		written:  new([]byte),
		captured: new(*types.UpdateMediaAssetDTO),
	}
}

func (f *applyFixture) expectGetByID() {
	f.repo.On("GetByID", mock.Anything, f.asset.ID.String()).Return(f.asset, nil).Once()
}

func (f *applyFixture) expectPresignedURL() {
	f.presign.On("GetURL", mock.Anything, testBucket, f.asset.StoragePath).
		Return("https://example.test/asset.webp", nil).Once()
}

func (f *applyFixture) expectWrite(t *testing.T) {
	t.Helper()

	f.storage.On(
		"PutObjectWithCacheControl",
		mock.Anything, testBucket, f.asset.StoragePath, mock.Anything, "image/webp", "no-store",
	).Run(func(args mock.Arguments) {
		*f.written, _ = io.ReadAll(args.Get(3).(io.Reader))
	}).Return(nil).Once()
}

func (f *applyFixture) expectUpdate(t *testing.T) {
	t.Helper()

	f.repo.On("Update", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			*f.captured = args.Get(1).(*types.UpdateMediaAssetDTO)
		}).
		Return(f.asset, nil).Once()
}

func (f *applyFixture) expectRedaction(t *testing.T) {
	t.Helper()

	f.expectGetByID()
	f.repo.On("LockByIDForUpdate", mock.Anything, f.asset.ID).Return(f.asset, nil).Once()
	f.storage.On("GetObject", mock.Anything, testBucket, f.asset.StoragePath).
		Return(io.NopCloser(bytes.NewReader(f.original)), nil).Once()
	f.expectPresignedURL()
	f.expectWrite(t)
	f.expectUpdate(t)
}

func TestRedactionsService_Apply(t *testing.T) {
	t.Parallel()

	blurBox := models.RedactionBox{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5, Mode: models.MaskModeBlur}

	cases := []struct {
		name    string
		boxes   []models.RedactionBox
		mime    string
		setup   func(*testing.T, *applyFixture)
		wantErr error
		check   func(*testing.T, *applyFixture, *models.MediaAsset)
	}{
		{
			name: "applies solid and blur masks inside their boxes",
			boxes: []models.RedactionBox{
				{X: 0, Y: 0, Width: 0.25, Height: 0.25, Mode: models.MaskModeSolid},
				blurBox,
			},
			setup: func(t *testing.T, f *applyFixture) {
				f.expectRedaction(t)
			},
			check: func(t *testing.T, f *applyFixture, _ *models.MediaAsset) {
				original := decode(t, f.original)
				result := decode(t, *f.written)

				solid := color.NRGBAModel.Convert(result.At(8, 8)).(color.NRGBA)
				assert.Equal(t, color.NRGBA{A: 255}, solid)

				assert.NotEqual(t, original.At(32, 32), result.At(32, 32))
				assert.Equal(t, original.At(60, 60), result.At(60, 60))

				require.NotNil(t, *f.captured)
				assert.NotEmpty(t, (*f.captured).Thumbnail)
				assert.Contains(t, *(*f.captured).Thumbnail, "data:image/webp;base64,")
			},
		},
		{
			name:  "defaults an unspecified mask mode to blur",
			boxes: []models.RedactionBox{{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}},
			setup: func(t *testing.T, f *applyFixture) {
				f.expectRedaction(t)
			},
			check: func(t *testing.T, f *applyFixture, _ *models.MediaAsset) {
				require.NotNil(t, *f.captured)
				assert.NotEmpty(t, (*f.captured).Thumbnail)
				original := decode(t, f.original)
				result := decode(t, *f.written)
				assert.NotEqual(t, original.At(32, 32), result.At(32, 32))
			},
		},
		{
			name:  "blurs only inside the box",
			boxes: []models.RedactionBox{blurBox},
			setup: func(t *testing.T, f *applyFixture) {
				f.expectRedaction(t)
			},
			check: func(t *testing.T, f *applyFixture, _ *models.MediaAsset) {
				original := decode(t, f.original)
				result := decode(t, *f.written)
				assert.NotEqual(t, original.At(32, 32), result.At(32, 32))
				assert.Equal(t, original.At(2, 2), result.At(2, 2))
			},
		},
		{
			name:  "rejects unsupported media",
			boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}},
			mime:  "image/png",
			setup: func(t *testing.T, f *applyFixture) {
				f.expectGetByID()
			},
			wantErr: constants.ErrRedactionUnsupported,
		},
		{
			name: "applies overlapping boxes",
			boxes: []models.RedactionBox{
				{X: 0.1, Y: 0.1, Width: 0.3, Height: 0.3, Mode: models.MaskModeBlur},
				{X: 0.2, Y: 0.2, Width: 0.3, Height: 0.3, Mode: models.MaskModeSolid},
			},
			setup: func(t *testing.T, f *applyFixture) {
				f.expectRedaction(t)
			},
			check: func(t *testing.T, f *applyFixture, _ *models.MediaAsset) {
				require.NotNil(t, *f.captured)
				assert.NotEmpty(t, (*f.captured).Thumbnail)
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fixture := newApplyFixture(t)
			if tt.mime != "" {
				fixture.asset.MimeType = new(tt.mime)
			}
			if tt.setup != nil {
				tt.setup(t, fixture)
			}

			asset, err := fixture.service.Apply(
				context.Background(),
				fixture.asset.ID.String(),
				&types.ApplyRedactionsRequest{Boxes: tt.boxes},
			)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			if tt.check != nil {
				tt.check(t, fixture, asset)
			}

			fixture.repo.AssertExpectations(t)
			fixture.storage.AssertExpectations(t)
			fixture.presign.AssertExpectations(t)
		})
	}
}

func TestValidateRedactionSource(t *testing.T) {
	t.Parallel()

	t.Run("accepts a valid webp within limits", func(t *testing.T) {
		t.Parallel()
		data := encodeFixture(t, checkerImage())
		assert.NoError(t, validateRedactionSource(data))
	})

	t.Run("rejects data over the byte limit", func(t *testing.T) {
		t.Parallel()
		data := make([]byte, constants.StepUploadMaxBytes+1)
		assert.ErrorIs(t, validateRedactionSource(data), constants.ErrInvalidFileSize)
	})

	t.Run("rejects undecodable data", func(t *testing.T) {
		t.Parallel()
		assert.Error(t, validateRedactionSource([]byte("not a webp")))
	})
}

func TestValidateSourceConfig(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		config  image.Config
		wantErr bool
	}{
		{name: "within pixel cap", config: image.Config{Width: 8000, Height: 6000}},
		{name: "over pixel cap", config: image.Config{Width: 10000, Height: 6000}, wantErr: true},
		{name: "zero width", config: image.Config{Width: 0, Height: 100}, wantErr: true},
		{name: "negative height", config: image.Config{Width: 100, Height: -1}, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateSourceConfig(tc.config)
			if tc.wantErr {
				assert.ErrorIs(t, err, constants.ErrInvalidFileSize)
				return
			}
			assert.NoError(t, err)
		})
	}
}
