package media_assets_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	mediaassetsrepositories "github.com/CliqRelay/cliqrelay/repositories/media_assets"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

var testDB *bun.DB

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	dsn, cleanupContainer, err := tests.StartPostgresContainer(ctx)
	if err != nil {
		println("ERROR: StartPostgresContainer:", err.Error())
		os.Exit(1)
	}

	testDB, _, err = tests.SetupTestSchema("media_assets", dsn)
	if err != nil {
		println("ERROR: SetupTestSchema:", err.Error())
		cleanupContainer()
		os.Exit(1)
	}

	code := m.Run()

	_ = testDB.Close()
	cleanupContainer()

	os.Exit(code)
}

type bunMediaAssetsRepositoryFixture struct {
	db   *bun.DB
	repo *mediaassetsrepositories.BunMediaAssetsRepository
}

func newBunMediaAssetsRepositoryFixture(t *testing.T) *bunMediaAssetsRepositoryFixture {
	t.Helper()

	return &bunMediaAssetsRepositoryFixture{
		db:   testDB,
		repo: mediaassetsrepositories.NewBunMediaAssetsRepository(testDB),
	}
}

func (f *bunMediaAssetsRepositoryFixture) seedStep(t *testing.T) uuid.UUID {
	t.Helper()

	ctx := context.Background()

	userID := uuid.New().String()
	orgID := uuid.New().String()
	teamID := uuid.New()
	guideID := uuid.New()
	stepID := uuid.New()

	_, err := f.db.NewRaw(
		"INSERT INTO users (id, name, email) VALUES (?, ?, ?)",
		userID, "Test User", fmt.Sprintf("user-%s@example.test", userID),
	).Exec(ctx)
	require.NoError(t, err)

	_, err = f.db.NewRaw(
		"INSERT INTO organizations (id, owner_id, name, slug) VALUES (?, ?, ?, ?)",
		orgID, userID, "Test Organization", "org-"+orgID,
	).Exec(ctx)
	require.NoError(t, err)

	_, err = f.db.NewRaw(
		"INSERT INTO organization_teams (id, organization_id, name, slug) VALUES (?, ?, ?, ?)",
		teamID.String(), orgID, "Test Team", "team-"+teamID.String(),
	).Exec(ctx)
	require.NoError(t, err)

	guide := &models.Guide{
		ID:        guideID,
		TeamID:    teamID,
		CreatorID: &userID,
		Title:     "test guide",
		Status:    models.StatusDraft,
	}
	_, err = f.db.NewInsert().Model(guide).Exec(ctx)
	require.NoError(t, err)

	step := &models.Step{
		ID:        stepID,
		GuideID:   guideID,
		Type:      models.StepTypeInteraction,
		SortOrder: "a0",
	}
	_, err = f.db.NewInsert().Model(step).Exec(ctx)
	require.NoError(t, err)

	return stepID
}

func newTestMediaAsset(stepID uuid.UUID) *models.MediaAsset {
	return &models.MediaAsset{
		ID:          uuid.New(),
		StepID:      stepID,
		StoragePath: fmt.Sprintf("uploads/%s/%s.png", stepID, uuid.New().String()),
	}
}

func (f *bunMediaAssetsRepositoryFixture) seedMediaAsset(t *testing.T, asset *models.MediaAsset) *models.MediaAsset {
	t.Helper()

	_, err := f.db.NewInsert().Model(asset).Exec(context.Background())
	require.NoError(t, err)

	return asset
}

func storagePath(stepID uuid.UUID, name string) string {
	return fmt.Sprintf("uploads/%s/%s", stepID, name)
}

func storagePaths(assets []*models.MediaAsset) []string {
	paths := make([]string, 0, len(assets))
	for _, asset := range assets {
		paths = append(paths, asset.StoragePath)
	}

	return paths
}

func assertMediaAssetFields(t *testing.T, want, got *models.MediaAsset) {
	t.Helper()

	assert.Equal(t, want.StoragePath, got.StoragePath)
	assert.Equal(t, want.Thumbnail, got.Thumbnail)
	assert.Equal(t, want.MimeType, got.MimeType)
	assert.Equal(t, want.AltText, got.AltText)
	assert.Equal(t, want.Height, got.Height)
	assert.Equal(t, want.Width, got.Width)
	assert.Equal(t, want.ByteSize, got.ByteSize)
}

func TestBunMediaAssetsRepository_Create(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name            string
		storagePathName string
		mimeType        *string
		altText         *string
		thumbnail       *string
		height          *int
		width           *int
		byteSize        *int
		seedConflict    bool
		wantErr         error
	}{
		{
			name:            "creates asset with given fields",
			storagePathName: "create.png",
			mimeType:        new("image/png"),
			altText:         new("Test image"),
			thumbnail:       new("data:image/png;base64,abc"),
			height:          new(200),
			width:           new(400),
			byteSize:        new(1024),
		},
		{
			name:            "returns storage path in use when path belongs to another step",
			storagePathName: "conflict.png",
			seedConflict:    true,
			wantErr:         constants.ErrStoragePathInUse,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)
			path := storagePath(stepID, tc.storagePathName)

			if tc.seedConflict {
				otherStepID := fixture.seedStep(t)
				conflicting := newTestMediaAsset(otherStepID)
				conflicting.StoragePath = path
				fixture.seedMediaAsset(t, conflicting)
			}

			dto := &types.CreateMediaAssetDTO{
				StepID:      stepID,
				StoragePath: path,
				MimeType:    tc.mimeType,
				AltText:     tc.altText,
				Thumbnail:   tc.thumbnail,
				Height:      tc.height,
				Width:       tc.width,
				ByteSize:    tc.byteSize,
			}

			// WHEN
			created, err := fixture.repo.Create(ctx, dto)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, created)

				assets, getErr := fixture.repo.GetByStepID(ctx, stepID.String())
				require.NoError(t, getErr)
				assert.Empty(t, assets)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, created)
			assert.NotEqual(t, uuid.Nil, created.ID)
			assert.Equal(t, stepID, created.StepID)
			assert.Equal(t, path, created.StoragePath)
			assert.Equal(t, tc.mimeType, created.MimeType)
			assert.Equal(t, tc.altText, created.AltText)
			assert.Equal(t, tc.thumbnail, created.Thumbnail)
			assert.Equal(t, tc.height, created.Height)
			assert.Equal(t, tc.width, created.Width)
			assert.Equal(t, tc.byteSize, created.ByteSize)
			assert.NotZero(t, created.CreatedAt)
			assert.NotZero(t, created.UpdatedAt)

			persisted, getErr := fixture.repo.GetByID(ctx, created.ID.String())
			require.NoError(t, getErr)
			require.NotNil(t, persisted)
			assert.Equal(t, created.ID, persisted.ID)
			assert.Equal(t, created.StepID, persisted.StepID)
			assertMediaAssetFields(t, created, persisted)
		})
	}
}

func TestBunMediaAssetsRepository_GetByID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		seedAsset bool
		wantNil   bool
	}{
		{
			name:      "returns the seeded asset",
			seedAsset: true,
		},
		{
			name:    "returns nil when asset does not exist",
			wantNil: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)
			targetID := uuid.New().String()

			var seeded *models.MediaAsset
			if tc.seedAsset {
				seeded = newTestMediaAsset(stepID)
				seeded.AltText = new("seeded alt")
				seeded.MimeType = new("image/png")
				seeded.Height = new(100)
				seeded.Width = new(200)
				seeded.ByteSize = new(512)
				fixture.seedMediaAsset(t, seeded)
				targetID = seeded.ID.String()
			}

			// WHEN
			found, err := fixture.repo.GetByID(ctx, targetID)

			// THEN
			require.NoError(t, err)

			if tc.wantNil {
				assert.Nil(t, found)
				return
			}

			require.NotNil(t, found)
			assert.Equal(t, seeded.ID, found.ID)
			assert.Equal(t, seeded.StepID, found.StepID)
			assertMediaAssetFields(t, seeded, found)
		})
	}
}

func TestBunMediaAssetsRepository_GetByStepID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name               string
		seedSuffixes       []string
		seedOtherStepAsset bool
		adjustCreatedAt    bool
		wantSuffixes       []string
	}{
		{
			name:            "returns assets newest first",
			seedSuffixes:    []string{"oldest.png", "newest.png"},
			adjustCreatedAt: true,
			wantSuffixes:    []string{"newest.png", "oldest.png"},
		},
		{
			name:               "returns only assets belonging to the given step",
			seedSuffixes:       []string{"mine.png"},
			seedOtherStepAsset: true,
			wantSuffixes:       []string{"mine.png"},
		},
		{
			name:         "returns empty slice when step has no assets",
			seedSuffixes: nil,
			wantSuffixes: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)

			seeded := make([]*models.MediaAsset, 0, len(tc.seedSuffixes))
			for _, suffix := range tc.seedSuffixes {
				asset := newTestMediaAsset(stepID)
				asset.StoragePath = storagePath(stepID, suffix)
				seeded = append(seeded, fixture.seedMediaAsset(t, asset))
			}

			if tc.seedOtherStepAsset {
				otherStepID := fixture.seedStep(t)
				other := newTestMediaAsset(otherStepID)
				other.StoragePath = storagePath(otherStepID, "other.png")
				fixture.seedMediaAsset(t, other)
			}

			if tc.adjustCreatedAt {
				base := time.Now().Add(-time.Hour)
				for i, asset := range seeded {
					createdAt := base.Add(time.Duration(i) * time.Hour)
					_, err := fixture.db.NewUpdate().
						Model((*models.MediaAsset)(nil)).
						Set("created_at = ?", createdAt).
						Where("id = ?", asset.ID).
						Exec(ctx)
					require.NoError(t, err)
				}
			}

			wantPaths := make([]string, 0, len(tc.wantSuffixes))
			for _, suffix := range tc.wantSuffixes {
				wantPaths = append(wantPaths, storagePath(stepID, suffix))
			}

			// WHEN
			assets, err := fixture.repo.GetByStepID(ctx, stepID.String())

			// THEN
			require.NoError(t, err)
			require.NotNil(t, assets)
			assert.Equal(t, wantPaths, storagePaths(assets))
		})
	}
}

func TestBunMediaAssetsRepository_Update(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		seedAsset     bool
		altText       *string
		thumbnail     *string
		mimeType      *string
		height        *int
		width         *int
		byteSize      *int
		wantAltText   *string
		wantThumbnail *string
		wantMimeType  *string
		wantHeight    *int
		wantWidth     *int
		wantByteSize  *int
		wantUnchanged bool
		wantNil       bool
	}{
		{
			name:         "updates alt text and leaves other fields untouched",
			seedAsset:    true,
			altText:      new("Updated alt text"),
			wantAltText:  new("Updated alt text"),
			wantMimeType: new("image/png"),
			wantHeight:   new(120),
			wantWidth:    new(240),
			wantByteSize: new(999),
		},
		{
			name:         "updates mime type and leaves other fields untouched",
			seedAsset:    true,
			mimeType:     new("image/webp"),
			wantAltText:  new("Seeded alt"),
			wantMimeType: new("image/webp"),
			wantHeight:   new(120),
			wantWidth:    new(240),
			wantByteSize: new(999),
		},
		{
			name:          "updates multiple fields at once",
			seedAsset:     true,
			altText:       new("Multi alt"),
			thumbnail:     new("data:image/webp;base64,abc"),
			mimeType:      new("image/jpeg"),
			height:        new(300),
			width:         new(600),
			byteSize:      new(2048),
			wantAltText:   new("Multi alt"),
			wantThumbnail: new("data:image/webp;base64,abc"),
			wantMimeType:  new("image/jpeg"),
			wantHeight:    new(300),
			wantWidth:     new(600),
			wantByteSize:  new(2048),
		},
		{
			name:          "returns asset unchanged when no fields are set",
			seedAsset:     true,
			wantAltText:   new("Seeded alt"),
			wantMimeType:  new("image/png"),
			wantHeight:    new(120),
			wantWidth:     new(240),
			wantByteSize:  new(999),
			wantUnchanged: true,
		},
		{
			name:      "returns nil when asset does not exist",
			seedAsset: false,
			altText:   new("Should not exist"),
			wantNil:   true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)
			targetID := uuid.New()

			var seededUpdatedAt time.Time
			if tc.seedAsset {
				seeded := newTestMediaAsset(stepID)
				seeded.MimeType = new("image/png")
				seeded.AltText = new("Seeded alt")
				seeded.Height = new(120)
				seeded.Width = new(240)
				seeded.ByteSize = new(999)
				fixture.seedMediaAsset(t, seeded)
				targetID = seeded.ID

				stored, err := fixture.repo.GetByID(ctx, targetID.String())
				require.NoError(t, err)
				require.NotNil(t, stored)
				seededUpdatedAt = stored.UpdatedAt
			}

			dto := &types.UpdateMediaAssetDTO{
				ID:        targetID,
				AltText:   tc.altText,
				Thumbnail: tc.thumbnail,
				MimeType:  tc.mimeType,
				Height:    tc.height,
				Width:     tc.width,
				ByteSize:  tc.byteSize,
			}

			// WHEN
			updated, err := fixture.repo.Update(ctx, dto)

			// THEN
			require.NoError(t, err)

			if tc.wantNil {
				assert.Nil(t, updated)
				return
			}

			require.NotNil(t, updated)
			assert.Equal(t, targetID, updated.ID)
			assert.Equal(t, tc.wantAltText, updated.AltText)
			assert.Equal(t, tc.wantThumbnail, updated.Thumbnail)
			assert.Equal(t, tc.wantMimeType, updated.MimeType)
			assert.Equal(t, tc.wantHeight, updated.Height)
			assert.Equal(t, tc.wantWidth, updated.Width)
			assert.Equal(t, tc.wantByteSize, updated.ByteSize)

			if tc.wantUnchanged {
				assert.True(t, updated.UpdatedAt.Equal(seededUpdatedAt), "updated_at moved from %v to %v", seededUpdatedAt, updated.UpdatedAt)
			}

			persisted, getErr := fixture.repo.GetByID(ctx, targetID.String())
			require.NoError(t, getErr)
			require.NotNil(t, persisted)
			assertMediaAssetFields(t, updated, persisted)
		})
	}
}

func TestBunMediaAssetsRepository_Delete(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		seedAsset bool
		wantNil   bool
	}{
		{
			name:      "deletes the asset and returns the deleted row",
			seedAsset: true,
		},
		{
			name:    "returns nil when asset does not exist",
			wantNil: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)
			targetID := uuid.New().String()

			var seeded *models.MediaAsset
			if tc.seedAsset {
				seeded = newTestMediaAsset(stepID)
				seeded.StoragePath = storagePath(stepID, "delete.png")
				seeded.AltText = new("to delete")
				fixture.seedMediaAsset(t, seeded)
				targetID = seeded.ID.String()
			}

			// WHEN
			deleted, err := fixture.repo.Delete(ctx, targetID)

			// THEN
			require.NoError(t, err)

			if tc.wantNil {
				assert.Nil(t, deleted)
				return
			}

			require.NotNil(t, deleted)
			assert.Equal(t, seeded.ID, deleted.ID)
			assert.Equal(t, seeded.StepID, deleted.StepID)
			assertMediaAssetFields(t, seeded, deleted)

			found, getErr := fixture.repo.GetByID(ctx, targetID)
			require.NoError(t, getErr)
			assert.Nil(t, found)
		})
	}
}

func TestBunMediaAssetsRepository_DeleteByStepID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name               string
		seedSuffixes       []string
		seedOtherStepAsset bool
		wantSuffixes       []string
	}{
		{
			name:         "returns deleted rows and removes them",
			seedSuffixes: []string{"one.png", "two.png"},
			wantSuffixes: []string{"one.png", "two.png"},
		},
		{
			name:               "only deletes assets belonging to the given step",
			seedSuffixes:       []string{"mine.png"},
			seedOtherStepAsset: true,
			wantSuffixes:       []string{"mine.png"},
		},
		{
			name:         "returns empty slice when step has no assets",
			seedSuffixes: nil,
			wantSuffixes: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)

			for _, suffix := range tc.seedSuffixes {
				asset := newTestMediaAsset(stepID)
				asset.StoragePath = storagePath(stepID, suffix)
				fixture.seedMediaAsset(t, asset)
			}

			var otherStepID uuid.UUID
			if tc.seedOtherStepAsset {
				otherStepID = fixture.seedStep(t)
				other := newTestMediaAsset(otherStepID)
				other.StoragePath = storagePath(otherStepID, "other.png")
				fixture.seedMediaAsset(t, other)
			}

			wantPaths := make([]string, 0, len(tc.wantSuffixes))
			for _, suffix := range tc.wantSuffixes {
				wantPaths = append(wantPaths, storagePath(stepID, suffix))
			}

			// WHEN
			removed, err := fixture.repo.DeleteByStepID(ctx, stepID.String())

			// THEN
			require.NoError(t, err)
			require.NotNil(t, removed)
			assert.ElementsMatch(t, wantPaths, storagePaths(removed))

			remaining, getErr := fixture.repo.GetByStepID(ctx, stepID.String())
			require.NoError(t, getErr)
			assert.Empty(t, remaining)

			if tc.seedOtherStepAsset {
				others, getErr := fixture.repo.GetByStepID(ctx, otherStepID.String())
				require.NoError(t, getErr)
				assert.Len(t, others, 1)
			}
		})
	}
}

func TestBunMediaAssetsRepository_ExistingStoragePaths(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		seedSuffixes  []string
		inputSuffixes []string
		wantSuffixes  []string
	}{
		{
			name:          "returns only the paths that have a row",
			seedSuffixes:  []string{"kept.png", "also-kept.png"},
			inputSuffixes: []string{"kept.png", "missing.png", "also-kept.png"},
			wantSuffixes:  []string{"kept.png", "also-kept.png"},
		},
		{
			name:          "returns empty slice when no paths exist",
			seedSuffixes:  nil,
			inputSuffixes: []string{"missing.png"},
			wantSuffixes:  nil,
		},
		{
			name:          "returns empty slice for empty input",
			seedSuffixes:  nil,
			inputSuffixes: nil,
			wantSuffixes:  nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)

			for _, suffix := range tc.seedSuffixes {
				asset := newTestMediaAsset(stepID)
				asset.StoragePath = storagePath(stepID, suffix)
				fixture.seedMediaAsset(t, asset)
			}

			inputPaths := make([]string, 0, len(tc.inputSuffixes))
			for _, suffix := range tc.inputSuffixes {
				inputPaths = append(inputPaths, storagePath(stepID, suffix))
			}

			wantPaths := make([]string, 0, len(tc.wantSuffixes))
			for _, suffix := range tc.wantSuffixes {
				wantPaths = append(wantPaths, storagePath(stepID, suffix))
			}

			// WHEN
			existing, err := fixture.repo.ExistingStoragePaths(ctx, inputPaths)

			// THEN
			require.NoError(t, err)
			require.NotNil(t, existing)
			assert.ElementsMatch(t, wantPaths, existing)
		})
	}
}

func TestBunMediaAssetsRepository_LockStepForUpdate(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		seedStep bool
		wantErr  error
	}{
		{
			name:     "locks an existing step",
			seedStep: true,
		},
		{
			name:    "returns not found for a missing step",
			wantErr: constants.ErrStepNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := uuid.New()
			if tc.seedStep {
				stepID = fixture.seedStep(t)
			}

			// WHEN
			err := fixture.repo.Tx(ctx, func(ctx context.Context, txRepo interfaces.MediaAssetsRepository) error {
				return txRepo.LockStepForUpdate(ctx, stepID)
			})

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestBunMediaAssetsRepository_LockByIDForUpdate(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		seedAsset bool
		wantErr   error
	}{
		{
			name:      "locks an existing media asset",
			seedAsset: true,
		},
		{
			name:    "returns not found for a missing media asset",
			wantErr: constants.ErrMediaAssetNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			assetID := uuid.New()

			var seeded *models.MediaAsset
			if tc.seedAsset {
				stepID := fixture.seedStep(t)
				seeded = newTestMediaAsset(stepID)
				seeded.StoragePath = storagePath(stepID, "lock.png")
				fixture.seedMediaAsset(t, seeded)
				assetID = seeded.ID
			}

			// WHEN
			var locked *models.MediaAsset
			err := fixture.repo.Tx(ctx, func(ctx context.Context, txRepo interfaces.MediaAssetsRepository) error {
				var lockErr error
				locked, lockErr = txRepo.LockByIDForUpdate(ctx, assetID)
				return lockErr
			})

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, locked)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, locked)
			assert.Equal(t, assetID, locked.ID)
			assertMediaAssetFields(t, seeded, locked)
		})
	}
}

func TestBunMediaAssetsRepository_Tx(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		callbackErr error
		wantSuffix  string
	}{
		{
			name:       "commits delete and create together",
			wantSuffix: "new.png",
		},
		{
			name:        "rolls back when callback fails",
			callbackErr: assert.AnError,
			wantSuffix:  "old.png",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)
			existing := newTestMediaAsset(stepID)
			existing.StoragePath = storagePath(stepID, "old.png")
			fixture.seedMediaAsset(t, existing)

			// WHEN
			err := fixture.repo.Tx(ctx, func(ctx context.Context, txRepo interfaces.MediaAssetsRepository) error {
				if _, err := txRepo.DeleteByStepID(ctx, stepID.String()); err != nil {
					return err
				}
				if _, err := txRepo.Create(ctx, &types.CreateMediaAssetDTO{
					StepID:      stepID,
					StoragePath: storagePath(stepID, "new.png"),
				}); err != nil {
					return err
				}
				return tc.callbackErr
			})

			// THEN
			if tc.callbackErr != nil {
				require.ErrorIs(t, err, tc.callbackErr)
			} else {
				require.NoError(t, err)
			}

			assets, getErr := fixture.repo.GetByStepID(ctx, stepID.String())
			require.NoError(t, getErr)
			require.Len(t, assets, 1)
			assert.Equal(t, storagePath(stepID, tc.wantSuffix), assets[0].StoragePath)
		})
	}
}

func TestBunMediaAssetsRepository_Tx_ConcurrentReplace(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name              string
		seedExistingAsset bool
	}{
		{
			name: "step with no asset ends with exactly one row",
		},
		{
			name:              "step with existing asset ends with exactly one row",
			seedExistingAsset: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBunMediaAssetsRepositoryFixture(t)
			ctx := context.Background()

			stepID := fixture.seedStep(t)
			if tc.seedExistingAsset {
				existing := newTestMediaAsset(stepID)
				existing.StoragePath = storagePath(stepID, "old.png")
				fixture.seedMediaAsset(t, existing)
			}

			// WHEN
			const workers = 5
			var wg sync.WaitGroup
			errs := make(chan error, workers)

			for i := range workers {
				path := storagePath(stepID, fmt.Sprintf("concurrent-%d.png", i))
				wg.Go(func() {
					errs <- fixture.repo.Tx(ctx, func(ctx context.Context, txRepo interfaces.MediaAssetsRepository) error {
						if err := txRepo.LockStepForUpdate(ctx, stepID); err != nil {
							return err
						}
						if _, err := txRepo.DeleteByStepID(ctx, stepID.String()); err != nil {
							return err
						}
						_, err := txRepo.Create(ctx, &types.CreateMediaAssetDTO{StepID: stepID, StoragePath: path})
						return err
					})
				})
			}

			wg.Wait()
			close(errs)

			// THEN
			for err := range errs {
				require.NoError(t, err)
			}

			assets, err := fixture.repo.GetByStepID(ctx, stepID.String())
			require.NoError(t, err)
			assert.Len(t, assets, 1, "step row lock must serialize concurrent replaces")
		})
	}
}
