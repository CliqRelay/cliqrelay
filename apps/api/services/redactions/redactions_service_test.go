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
	"github.com/CliqRelay/cliqrelay/interfaces"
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

func encodeTestWebP(t *testing.T, img image.Image) []byte {
	t.Helper()

	var buffer bytes.Buffer
	require.NoError(t, webp.Encode(&buffer, img, &webp.Options{Lossless: true, Quality: 100}))
	return buffer.Bytes()
}

func decodeTestWebP(t *testing.T, payload []byte) image.Image {
	t.Helper()

	img, err := webp.Decode(bytes.NewReader(payload))
	require.NoError(t, err)
	return img
}

func newTestMediaAsset(mimeType string) *models.MediaAsset {
	return &models.MediaAsset{
		ID:          uuid.New(),
		StepID:      uuid.New(),
		StoragePath: "uploads/guides/guide/steps/step/1.webp",
		MimeType:    new(mimeType),
	}
}

type redactionsServiceFixture struct {
	service  *RedactionsService
	repo     *tests.MockMediaAssetsRepository
	steps    *tests.MockStepsRepository
	guides   *tests.MockGuidesRepository
	storage  *tests.MockStorageService
	presign  *tests.MockPresignService
	asset    *models.MediaAsset
	original []byte
	written  []byte
	captured *types.UpdateMediaAssetDTO
	readErr  error
}

func newRedactionsServiceFixture(t *testing.T) *redactionsServiceFixture {
	t.Helper()

	return newRedactionsServiceFixtureWith(t, nil)
}

func newRedactionsServiceFixtureWith(t *testing.T, hooks *interfaces.MediaAssetHooks) *redactionsServiceFixture {
	t.Helper()

	repo := new(tests.MockMediaAssetsRepository)
	storage := new(tests.MockStorageService)
	presign := new(tests.MockPresignService)

	fixture := &redactionsServiceFixture{
		repo:     repo,
		steps:    new(tests.MockStepsRepository),
		guides:   new(tests.MockGuidesRepository),
		storage:  storage,
		presign:  presign,
		asset:    newTestMediaAsset("image/webp"),
		original: encodeTestWebP(t, checkerImage()),
	}
	fixture.service = NewRedactionsService(repo, fixture.steps, fixture.guides, storage, presign, testBucket, nil, hooks)

	t.Cleanup(func() {
		fixture.repo.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
		fixture.storage.AssertExpectations(t)
		fixture.presign.AssertExpectations(t)
	})

	return fixture
}

func (f *redactionsServiceFixture) expectGetByID() {
	f.repo.On("GetByID", mock.Anything, f.asset.ID.String()).
		Return(f.asset, nil).
		Once()
}

func (f *redactionsServiceFixture) expectGetByIDNotFound() {
	f.repo.On("GetByID", mock.Anything, f.asset.ID.String()).
		Return(nil, nil).
		Once()
}

func (f *redactionsServiceFixture) expectGetByIDFailure(err error) {
	f.repo.On("GetByID", mock.Anything, f.asset.ID.String()).
		Return(nil, err).
		Once()
}

func (f *redactionsServiceFixture) expectLockByIDForUpdate() {
	f.repo.On("LockByIDForUpdate", mock.Anything, f.asset.ID).
		Return(f.asset, nil).
		Once()
}

func (f *redactionsServiceFixture) expectLockByIDFailure(err error) {
	f.repo.On("LockByIDForUpdate", mock.Anything, f.asset.ID).
		Return(nil, err).
		Once()
}

func (f *redactionsServiceFixture) expectGetObject() {
	f.storage.On("GetObject", mock.Anything, testBucket, f.asset.StoragePath).
		Return(io.NopCloser(bytes.NewReader(f.original)), nil).
		Once()
}

func (f *redactionsServiceFixture) expectGetObjectFailure(err error) {
	f.storage.On("GetObject", mock.Anything, testBucket, f.asset.StoragePath).
		Return(io.NopCloser(bytes.NewReader(nil)), err).
		Once()
}

func (f *redactionsServiceFixture) expectPresignedURL() {
	f.presign.On("GetURL", mock.Anything, testBucket, f.asset.StoragePath).
		Return("https://example.test/asset.webp", nil).
		Once()
}

func (f *redactionsServiceFixture) expectPresignedURLFailure(err error) {
	f.presign.On("GetURL", mock.Anything, testBucket, f.asset.StoragePath).
		Return("", err).
		Once()
}

func (f *redactionsServiceFixture) expectWrite() {
	f.storage.On(
		"PutObjectWithCacheControl",
		mock.Anything, testBucket, f.asset.StoragePath, mock.AnythingOfType("*bytes.Reader"), "image/webp", "no-store",
	).Run(func(args mock.Arguments) {
		written, err := io.ReadAll(args.Get(3).(io.Reader))
		if err != nil {
			f.readErr = err
			return
		}
		f.written = written
	}).Return(nil).Once()
}

func (f *redactionsServiceFixture) expectUpdate() {
	f.repo.On("Update", mock.Anything, mock.AnythingOfType("*types.UpdateMediaAssetDTO")).
		Run(func(args mock.Arguments) {
			f.captured = args.Get(1).(*types.UpdateMediaAssetDTO)
		}).
		Return(f.asset, nil).
		Once()
}

func (f *redactionsServiceFixture) expectUpdateFailure(err error) {
	f.repo.On("Update", mock.Anything, mock.AnythingOfType("*types.UpdateMediaAssetDTO")).
		Run(func(args mock.Arguments) {
			f.captured = args.Get(1).(*types.UpdateMediaAssetDTO)
		}).
		Return(nil, err).
		Once()
}

func (f *redactionsServiceFixture) expectSuccessfulApply() {
	f.expectGetByID()
	f.expectLockByIDForUpdate()
	f.expectGetObject()
	f.expectPresignedURL()
	f.expectWrite()
	f.expectUpdate()
}

func TestRedactionsService_Apply(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name                string
		boxes               []models.RedactionBox
		wantChangedPoints   []image.Point
		wantUnchangedPoints []image.Point
		wantSolidPoints     []image.Point
	}{
		{
			name: "applies solid and blur masks inside their boxes",
			boxes: []models.RedactionBox{
				{X: 0, Y: 0, Width: 0.25, Height: 0.25, Mode: models.MaskModeSolid},
				{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5, Mode: models.MaskModeBlur},
			},
			wantChangedPoints:   []image.Point{{X: 32, Y: 32}},
			wantUnchangedPoints: []image.Point{{X: 60, Y: 60}},
			wantSolidPoints:     []image.Point{{X: 8, Y: 8}},
		},
		{
			name:                "defaults an unspecified mask mode to blur",
			boxes:               []models.RedactionBox{{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}},
			wantChangedPoints:   []image.Point{{X: 32, Y: 32}},
			wantUnchangedPoints: []image.Point{{X: 2, Y: 2}},
		},
		{
			name:                "blurs only inside the box",
			boxes:               []models.RedactionBox{{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5, Mode: models.MaskModeBlur}},
			wantChangedPoints:   []image.Point{{X: 32, Y: 32}},
			wantUnchangedPoints: []image.Point{{X: 2, Y: 2}},
		},
		{
			name: "applies overlapping boxes",
			boxes: []models.RedactionBox{
				{X: 0.1, Y: 0.1, Width: 0.3, Height: 0.3, Mode: models.MaskModeBlur},
				{X: 0.2, Y: 0.2, Width: 0.3, Height: 0.3, Mode: models.MaskModeSolid},
			},
			wantChangedPoints:   []image.Point{{X: 12, Y: 12}},
			wantUnchangedPoints: []image.Point{{X: 60, Y: 60}},
			wantSolidPoints:     []image.Point{{X: 28, Y: 28}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newRedactionsServiceFixture(t)
			fixture.expectSuccessfulApply()

			request := &types.ApplyRedactionsRequest{Boxes: tc.boxes}

			// WHEN
			asset, err := fixture.service.Apply(context.Background(), nil, fixture.asset.ID.String(), request)

			// THEN
			require.NoError(t, err)
			require.NotNil(t, asset)
			assert.Equal(t, fixture.asset.ID, asset.ID)

			require.NotNil(t, asset.URL)
			assert.Equal(t, "https://example.test/asset.webp", *asset.URL)

			require.NoError(t, fixture.readErr)
			require.NotEmpty(t, fixture.written)

			require.NotNil(t, fixture.captured)
			assert.Equal(t, fixture.asset.ID, fixture.captured.ID)
			require.NotNil(t, fixture.captured.Thumbnail)
			assert.Contains(t, *fixture.captured.Thumbnail, "data:image/webp;base64,")
			require.NotNil(t, fixture.captured.ByteSize)
			assert.Positive(t, *fixture.captured.ByteSize)

			original := decodeTestWebP(t, fixture.original)
			result := decodeTestWebP(t, fixture.written)

			for _, point := range tc.wantChangedPoints {
				assert.NotEqual(t, original.At(point.X, point.Y), result.At(point.X, point.Y))
			}
			for _, point := range tc.wantUnchangedPoints {
				assert.Equal(t, original.At(point.X, point.Y), result.At(point.X, point.Y))
			}
			for _, point := range tc.wantSolidPoints {
				assert.Equal(t, color.NRGBA{A: 255}, color.NRGBAModel.Convert(result.At(point.X, point.Y)).(color.NRGBA))
			}
		})
	}
}

func TestRedactionsService_Apply_InvalidRequest(t *testing.T) {
	t.Parallel()

	validBoxes := []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}

	testCases := []struct {
		name         string
		mediaAssetID string
		boxes        []models.RedactionBox
		wantErr      error
	}{
		{
			name:         "rejects empty media asset ID",
			mediaAssetID: "",
			boxes:        validBoxes,
			wantErr:      constants.ErrInvalidMediaAssetID,
		},
		{
			name:         "rejects malformed media asset ID",
			mediaAssetID: "not-a-uuid",
			boxes:        validBoxes,
			wantErr:      constants.ErrInvalidMediaAssetID,
		},
		{
			name:         "rejects boxes exceeding image bounds",
			mediaAssetID: "11111111-1111-4111-8111-111111111111",
			boxes:        []models.RedactionBox{{X: 0.9, Y: 0.1, Width: 0.3, Height: 0.3, Mode: models.MaskModeBlur}},
			wantErr:      constants.ErrInvalidRedaction,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newRedactionsServiceFixture(t)
			request := &types.ApplyRedactionsRequest{Boxes: tc.boxes}

			// WHEN
			asset, err := fixture.service.Apply(context.Background(), nil, tc.mediaAssetID, request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, asset)
			assert.Empty(t, fixture.written)
			assert.Nil(t, fixture.captured)
		})
	}
}

func TestRedactionsService_Apply_UnsupportedMedia(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsServiceFixture(t)
	fixture.asset.MimeType = new("image/png")
	fixture.expectGetByID()

	request := &types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}}

	// WHEN
	asset, err := fixture.service.Apply(context.Background(), nil, fixture.asset.ID.String(), request)

	// THEN
	require.ErrorIs(t, err, constants.ErrRedactionUnsupported)
	assert.Nil(t, asset)
	assert.Empty(t, fixture.written)
	assert.Nil(t, fixture.captured)
}

func TestRedactionsService_Apply_AssetNotFound(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsServiceFixture(t)
	fixture.expectGetByIDNotFound()

	request := &types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}}

	// WHEN
	asset, err := fixture.service.Apply(context.Background(), nil, fixture.asset.ID.String(), request)

	// THEN
	require.ErrorIs(t, err, constants.ErrMediaAssetNotFound)
	assert.Nil(t, asset)
	assert.Empty(t, fixture.written)
	assert.Nil(t, fixture.captured)
}

func TestRedactionsService_Apply_GetByIDFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsServiceFixture(t)
	fixture.expectGetByIDFailure(assert.AnError)

	request := &types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}}

	// WHEN
	asset, err := fixture.service.Apply(context.Background(), nil, fixture.asset.ID.String(), request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	assert.Empty(t, fixture.written)
	assert.Nil(t, fixture.captured)
}

func TestRedactionsService_Apply_LockByIDFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsServiceFixture(t)
	fixture.expectGetByID()
	fixture.expectLockByIDFailure(assert.AnError)

	request := &types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}}

	// WHEN
	asset, err := fixture.service.Apply(context.Background(), nil, fixture.asset.ID.String(), request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	assert.Empty(t, fixture.written)
	assert.Nil(t, fixture.captured)
}

func TestRedactionsService_Apply_GetObjectFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsServiceFixture(t)
	fixture.expectGetByID()
	fixture.expectLockByIDForUpdate()
	fixture.expectGetObjectFailure(assert.AnError)

	request := &types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}}

	// WHEN
	asset, err := fixture.service.Apply(context.Background(), nil, fixture.asset.ID.String(), request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	assert.Empty(t, fixture.written)
	assert.Nil(t, fixture.captured)
}

func TestRedactionsService_Apply_UpdateFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsServiceFixture(t)
	fixture.expectGetByID()
	fixture.expectLockByIDForUpdate()
	fixture.expectGetObject()
	fixture.expectWrite()
	fixture.expectUpdateFailure(assert.AnError)

	request := &types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}}

	// WHEN
	asset, err := fixture.service.Apply(context.Background(), nil, fixture.asset.ID.String(), request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	require.NoError(t, fixture.readErr)
	require.NotEmpty(t, fixture.written)
	require.NotNil(t, fixture.captured)
}

func TestRedactionsService_Apply_PresignFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newRedactionsServiceFixture(t)
	fixture.expectGetByID()
	fixture.expectLockByIDForUpdate()
	fixture.expectGetObject()
	fixture.expectWrite()
	fixture.expectUpdate()
	fixture.expectPresignedURLFailure(assert.AnError)

	request := &types.ApplyRedactionsRequest{Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}}

	// WHEN
	asset, err := fixture.service.Apply(context.Background(), nil, fixture.asset.ID.String(), request)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, asset)
	require.NotNil(t, fixture.captured)
	assert.Contains(t, *fixture.captured.Thumbnail, "data:image/webp;base64,")
}

func TestValidateRedactionSource(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		data    []byte
		wantErr error
	}{
		{
			name: "accepts valid webp within limits",
			data: encodeTestWebP(t, checkerImage()),
		},
		{
			name:    "rejects data over the byte limit",
			data:    make([]byte, constants.StepUploadMaxBytes+1),
			wantErr: constants.ErrInvalidFileSize,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			data := tc.data

			// WHEN
			err := validateRedactionSource(data)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestValidateRedactionSource_UndecodableData(t *testing.T) {
	t.Parallel()

	// GIVEN
	data := []byte("not a webp")

	// WHEN
	err := validateRedactionSource(data)

	// THEN
	require.Error(t, err)
}

func TestValidateSourceConfig(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		config  image.Config
		wantErr error
	}{
		{name: "accepts config within pixel cap", config: image.Config{Width: 8000, Height: 6000}},
		{name: "rejects config over pixel cap", config: image.Config{Width: 10000, Height: 6000}, wantErr: constants.ErrInvalidFileSize},
		{name: "rejects zero width", config: image.Config{Width: 0, Height: 100}, wantErr: constants.ErrInvalidFileSize},
		{name: "rejects negative height", config: image.Config{Width: 100, Height: -1}, wantErr: constants.ErrInvalidFileSize},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			config := tc.config

			// WHEN
			err := validateSourceConfig(config)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
		})
	}
}
