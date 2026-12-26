package media_assets_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
	"github.com/CliqRelay/cliqrelay/utils"
)

func TestMediaAssetsService_Create(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newMediaAssetsFixture(t)
	request := &types.CreateMediaAssetRequest{
		StepID:      fixture.step.ID,
		StoragePath: fixture.uploadPath(),
		MimeType:    new("image/png"),
		AltText:     new("alt text"),
		Thumbnail:   new("thumbnail"),
		Height:      new(100),
		Width:       new(200),
		ByteSize:    new(5000),
	}
	fixture.expectGetStep(fixture.step, nil)
	fixture.assets.On("Create", mock.Anything, &types.CreateMediaAssetDTO{
		StepID:      request.StepID,
		StoragePath: request.StoragePath,
		MimeType:    request.MimeType,
		AltText:     request.AltText,
		Thumbnail:   request.Thumbnail,
		Height:      request.Height,
		Width:       request.Width,
		ByteSize:    request.ByteSize,
	}).Return(fixture.asset, nil).Once()

	// WHEN
	mediaAsset, err := fixture.service.Create(context.Background(), fixture.actor, request)

	// THEN
	require.NoError(t, err)
	assert.Same(t, fixture.asset, mediaAsset)
}

func TestMediaAssetsService_Create_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		stepMissing bool
		stepErr     error
		createErr   error
		wantErr     error
	}{
		{name: "reports a missing step", stepMissing: true, wantErr: constants.ErrStepNotFound},
		{name: "propagates a step lookup failure", stepErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a repository failure", createErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetsFixture(t)
			step := fixture.step
			if tc.stepMissing || tc.stepErr != nil {
				step = nil
			}
			fixture.expectGetStep(step, tc.stepErr)
			if tc.createErr != nil {
				fixture.assets.On("Create", mock.Anything, &types.CreateMediaAssetDTO{StepID: fixture.step.ID, StoragePath: fixture.uploadPath()}).Return(nil, tc.createErr).Once()
			}

			// WHEN
			mediaAsset, err := fixture.service.Create(context.Background(), fixture.actor, &types.CreateMediaAssetRequest{StepID: fixture.step.ID, StoragePath: fixture.uploadPath()})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, mediaAsset)
		})
	}
}

func TestMediaAssetsService_Create_InvalidStoragePath(t *testing.T) {
	t.Parallel()

	guideID, stepID := uuid.NewString(), uuid.NewString()
	testCases := []struct {
		name string
		path func(guideID, stepID string) string
	}{
		{name: "rejects another step's upload folder", path: func(g, _ string) string { return utils.StepUploadPrefix(g, stepID) + "1.webp" }},
		{name: "rejects another guide's upload folder", path: func(_, s string) string { return utils.StepUploadPrefix(guideID, s) + "1.webp" }},
		{name: "rejects a path outside the guide uploads", path: func(g, _ string) string { return utils.GuideExportsPrefix(g) + "guide.pdf" }},
		{name: "rejects the folder without a file", path: utils.StepUploadPrefix},
		{name: "rejects dot segments that leave the folder", path: func(g, s string) string { return utils.StepUploadPrefix(g, s) + "../" + stepID + "/1.webp" }},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetsFixture(t)
			fixture.expectGetStep(fixture.step, nil)
			request := &types.CreateMediaAssetRequest{
				StepID:      fixture.step.ID,
				StoragePath: tc.path(fixture.guide.ID.String(), fixture.step.ID.String()),
			}

			// WHEN
			mediaAsset, err := fixture.service.Create(context.Background(), fixture.actor, request)

			// THEN
			require.ErrorIs(t, err, constants.ErrInvalidStoragePath)
			assert.Nil(t, mediaAsset)
		})
	}
}

func TestMediaAssetsService_GetByID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		emptyID bool
		missing bool
		repoErr error
		wantErr error
	}{
		{name: "returns the media asset"},
		{name: "rejects an empty id", emptyID: true, wantErr: constants.ErrInvalidMediaAssetID},
		{name: "reports a missing media asset", missing: true, wantErr: constants.ErrMediaAssetNotFound},
		{name: "propagates a repository failure", repoErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetsFixture(t)
			mediaAssetID, want := "", (*models.MediaAsset)(nil)
			if !tc.emptyID {
				mediaAssetID = fixture.asset.ID.String()
				if !tc.missing && tc.repoErr == nil {
					want = fixture.asset
				}
				fixture.expectGetAsset(want, tc.repoErr)
			}

			// WHEN
			mediaAsset, err := fixture.service.GetByID(context.Background(), mediaAssetID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, want, mediaAsset)
		})
	}
}

func TestMediaAssetsService_GetByStepID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		emptyID bool
		repoErr error
		wantErr error
	}{
		{name: "returns the step's media assets"},
		{name: "rejects an empty step id", emptyID: true, wantErr: constants.ErrInvalidStepID},
		{name: "propagates a repository failure", repoErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetsFixture(t)
			stepID, want := "", []*models.MediaAsset(nil)
			if !tc.emptyID {
				stepID = fixture.step.ID.String()
				if tc.repoErr == nil {
					want = []*models.MediaAsset{fixture.asset, {ID: uuid.New(), StepID: fixture.step.ID}}
				}
				fixture.assets.On("GetByStepID", mock.Anything, stepID).Return(want, tc.repoErr).Once()
			}

			// WHEN
			mediaAssets, err := fixture.service.GetByStepID(context.Background(), stepID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, want, mediaAssets)
		})
	}
}

func TestMediaAssetsService_Update(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newMediaAssetsFixture(t)
	request := &types.UpdateMediaAssetRequest{
		AltText:  new("updated alt text"),
		MimeType: new("image/jpeg"),
		Height:   new(300),
		Width:    new(400),
		ByteSize: new(10000),
	}
	updated := &models.MediaAsset{ID: fixture.asset.ID, StepID: fixture.step.ID, MimeType: request.MimeType}
	fixture.expectGetAsset(fixture.asset, nil)
	fixture.assets.On("Update", mock.Anything, &types.UpdateMediaAssetDTO{
		ID:       fixture.asset.ID,
		AltText:  request.AltText,
		MimeType: request.MimeType,
		Height:   request.Height,
		Width:    request.Width,
		ByteSize: request.ByteSize,
	}).Return(updated, nil).Once()

	// WHEN
	mediaAsset, err := fixture.service.Update(context.Background(), fixture.actor, fixture.asset.ID.String(), request)

	// THEN
	require.NoError(t, err)
	assert.Same(t, updated, mediaAsset)
}

func TestMediaAssetsService_Update_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		id        string
		missing   bool
		lookupErr error
		writeErr  error
		wantErr   error
	}{
		{name: "rejects a blank id", id: " ", wantErr: constants.ErrInvalidMediaAssetID},
		{name: "rejects an id that is not a uuid", id: "not-a-uuid", wantErr: constants.ErrInvalidMediaAssetID},
		{name: "reports a missing media asset", missing: true, wantErr: constants.ErrMediaAssetNotFound},
		{name: "propagates a lookup failure", lookupErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a repository failure", writeErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports a media asset removed before the write", wantErr: constants.ErrMediaAssetNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetsFixture(t)
			mediaAssetID := tc.id
			if mediaAssetID == "" {
				mediaAssetID = fixture.asset.ID.String()
				if tc.missing || tc.lookupErr != nil {
					fixture.expectGetAsset(nil, tc.lookupErr)
				} else {
					fixture.expectGetAsset(fixture.asset, nil)
					fixture.assets.On("Update", mock.Anything, &types.UpdateMediaAssetDTO{ID: fixture.asset.ID}).Return(nil, tc.writeErr).Once()
				}
			}

			// WHEN
			mediaAsset, err := fixture.service.Update(context.Background(), fixture.actor, mediaAssetID, &types.UpdateMediaAssetRequest{})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, mediaAsset)
		})
	}
}
