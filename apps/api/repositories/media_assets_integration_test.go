package repositories_test

import (
	"context"
	"fmt"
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
	"github.com/CliqRelay/cliqrelay/types"
)

func seedSimpleStep(t *testing.T, db bun.IDB) (uuid.UUID, uuid.UUID) {
	t.Helper()

	userID := insertTestUser(context.Background(), db, t)
	orgID := createTestOrganization(context.Background(), db, t)
	teamID := uuid.MustParse(insertTestTeam(context.Background(), db, t, orgID, "Test Team", nil))

	guide := &models.Guide{
		ID:        uuid.New(),
		TeamID:    teamID,
		CreatorID: &userID,
		Title:     "test guide",
		Status:    models.StatusDraft,
	}
	_, err := db.NewInsert().Model(guide).Exec(context.Background())
	require.NoError(t, err)

	step := &models.Step{
		ID:        uuid.New(),
		GuideID:   guide.ID,
		Type:      models.StepTypeInteraction,
		SortOrder: "a0",
	}
	_, err = db.NewInsert().Model(step).Exec(context.Background())
	require.NoError(t, err)

	return step.ID, teamID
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
	if len(want.Redactions) == 0 {
		assert.Empty(t, got.Redactions)
	} else {
		assert.Equal(t, want.Redactions, got.Redactions)
	}
}

func storagePaths(assets []*models.MediaAsset) []string {
	paths := make([]string, 0, len(assets))
	for _, asset := range assets {
		paths = append(paths, asset.StoragePath)
	}
	return paths
}

func TestBunMediaAssetsRepository_Create(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(*testing.T, *bun.DB) *types.CreateMediaAssetDTO
		want    *models.MediaAsset
		wantErr error
	}{
		{
			name: "creates media asset with given fields",
			setup: func(t *testing.T, db *bun.DB) *types.CreateMediaAssetDTO {
				stepID, _ := seedSimpleStep(t, db)
				return &types.CreateMediaAssetDTO{
					StepID:      stepID,
					StoragePath: "/uploads/test.png",
					MimeType:    new("image/png"),
					AltText:     new("Test image"),
					Height:      new(200),
					Width:       new(400),
					ByteSize:    new(1024),
				}
			},
			want: &models.MediaAsset{
				StoragePath: "/uploads/test.png",
				MimeType:    new("image/png"),
				AltText:     new("Test image"),
				Height:      new(200),
				Width:       new(400),
				ByteSize:    new(1024),
			},
		},
		{
			name: "returns ErrStoragePathInUse when another step holds the path",
			setup: func(t *testing.T, db *bun.DB) *types.CreateMediaAssetDTO {
				stepID, _ := seedSimpleStep(t, db)
				otherStepID, _ := seedSimpleStep(t, db)
				seedMediaAsset(t, db, otherStepID, "/uploads/unique.png")
				return &types.CreateMediaAssetDTO{
					StepID:      stepID,
					StoragePath: "/uploads/unique.png",
				}
			},
			wantErr: constants.ErrStoragePathInUse,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			ctx := context.Background()

			dto := tt.setup(t, db)

			mediaAsset, err := repo.Create(ctx, dto)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, mediaAsset)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, mediaAsset)
			require.NotNil(t, tt.want)
			assert.NotEqual(t, uuid.Nil, mediaAsset.ID)
			assert.Equal(t, dto.StepID, mediaAsset.StepID)
			assertMediaAssetFields(t, tt.want, mediaAsset)
			assert.NotZero(t, mediaAsset.CreatedAt)
			assert.NotZero(t, mediaAsset.UpdatedAt)
		})
	}
}

func TestBunMediaAssetsRepository_GetByID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		setup           func(*testing.T, *bun.DB) string
		wantStoragePath string
		wantNil         bool
	}{
		{
			name: "returns media asset by ID",
			setup: func(t *testing.T, db *bun.DB) string {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/get-by-id.png")
				return asset.ID.String()
			},
			wantStoragePath: "/uploads/get-by-id.png",
		},
		{
			name: "returns nil for non-existent",
			setup: func(*testing.T, *bun.DB) string {
				return uuid.New().String()
			},
			wantNil: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			targetID := tt.setup(t, db)
			ctx := context.Background()

			found, err := repo.GetByID(ctx, targetID)

			require.NoError(t, err)
			if tt.wantNil {
				assert.Nil(t, found)
				return
			}
			require.NotNil(t, found)
			assert.Equal(t, targetID, found.ID.String())
			assert.Equal(t, tt.wantStoragePath, found.StoragePath)
		})
	}
}

func TestBunMediaAssetsRepository_GetByStepID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		setup     func(*testing.T, *bun.DB) string
		wantPaths []string
	}{
		{
			name: "returns all media assets for a step",
			setup: func(t *testing.T, db *bun.DB) string {
				stepID, _ := seedSimpleStep(t, db)
				seedMediaAsset(t, db, stepID, "/uploads/first.png")
				seedMediaAsset(t, db, stepID, "/uploads/second.png")
				return stepID.String()
			},
			wantPaths: []string{"/uploads/first.png", "/uploads/second.png"},
		},
		{
			name: "only returns assets for the given step",
			setup: func(t *testing.T, db *bun.DB) string {
				stepID1, _ := seedSimpleStep(t, db)
				stepID2, _ := seedSimpleStep(t, db)
				seedMediaAsset(t, db, stepID1, "/uploads/step1.png")
				seedMediaAsset(t, db, stepID2, "/uploads/step2.png")
				return stepID1.String()
			},
			wantPaths: []string{"/uploads/step1.png"},
		},
		{
			name: "returns empty slice for no assets",
			setup: func(*testing.T, *bun.DB) string {
				return uuid.New().String()
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			stepID := tt.setup(t, db)
			ctx := context.Background()

			assets, err := repo.GetByStepID(ctx, stepID)

			require.NoError(t, err)
			assert.ElementsMatch(t, tt.wantPaths, storagePaths(assets))
		})
	}
}

func TestBunMediaAssetsRepository_Update(t *testing.T) {
	t.Parallel()

	applied := []models.RedactionBox{{
		X:         0.1,
		Y:         0.2,
		Width:     0.3,
		Height:    0.4,
		Mode:      models.MaskModeBlur,
		AppliedAt: time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC),
		AppliedBy: uuid.MustParse("123e4567-e89b-12d3-a456-426614174000"),
	}}

	cases := []struct {
		name                   string
		setup                  func(*testing.T, *bun.DB) (*types.UpdateMediaAssetDTO, time.Time)
		want                   *models.MediaAsset
		wantUpdatedAtUnchanged bool
	}{
		{
			name: "updates alt_text",
			setup: func(t *testing.T, db *bun.DB) (*types.UpdateMediaAssetDTO, time.Time) {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/alt-text.png")
				return &types.UpdateMediaAssetDTO{
					ID:      asset.ID,
					AltText: new("Updated alt text"),
				}, time.Time{}
			},
			want: &models.MediaAsset{
				StoragePath: "/uploads/alt-text.png",
				AltText:     new("Updated alt text"),
			},
		},
		{
			name: "updates mime_type",
			setup: func(t *testing.T, db *bun.DB) (*types.UpdateMediaAssetDTO, time.Time) {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/mime-type.png")
				return &types.UpdateMediaAssetDTO{
					ID:       asset.ID,
					MimeType: new("image/webp"),
				}, time.Time{}
			},
			want: &models.MediaAsset{
				StoragePath: "/uploads/mime-type.png",
				MimeType:    new("image/webp"),
			},
		},
		{
			name: "updates multiple fields",
			setup: func(t *testing.T, db *bun.DB) (*types.UpdateMediaAssetDTO, time.Time) {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/multi.png")
				return &types.UpdateMediaAssetDTO{
					ID:       asset.ID,
					AltText:  new("Multi alt"),
					MimeType: new("image/jpeg"),
					Height:   new(300),
					Width:    new(600),
					ByteSize: new(2048),
				}, time.Time{}
			},
			want: &models.MediaAsset{
				StoragePath: "/uploads/multi.png",
				AltText:     new("Multi alt"),
				MimeType:    new("image/jpeg"),
				Height:      new(300),
				Width:       new(600),
				ByteSize:    new(2048),
			},
		},
		{
			name: "leaves other columns untouched when updating one field",
			setup: func(t *testing.T, db *bun.DB) (*types.UpdateMediaAssetDTO, time.Time) {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/partial.png")
				asset.MimeType = new("image/png")
				asset.AltText = new("Seeded alt")
				_, err := db.NewUpdate().Model(asset).Column("mime_type", "alt_text").WherePK().Exec(context.Background())
				require.NoError(t, err)
				return &types.UpdateMediaAssetDTO{
					ID:     asset.ID,
					Height: new(120),
				}, time.Time{}
			},
			want: &models.MediaAsset{
				StoragePath: "/uploads/partial.png",
				MimeType:    new("image/png"),
				AltText:     new("Seeded alt"),
				Height:      new(120),
			},
		},
		{
			name: "returns the asset unchanged without bumping updated_at when no fields are set",
			setup: func(t *testing.T, db *bun.DB) (*types.UpdateMediaAssetDTO, time.Time) {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/unchanged.png")
				seeded := &models.MediaAsset{ID: asset.ID}
				require.NoError(t, db.NewSelect().Model(seeded).WherePK().Scan(context.Background()))
				return &types.UpdateMediaAssetDTO{ID: asset.ID}, seeded.UpdatedAt
			},
			want: &models.MediaAsset{
				StoragePath: "/uploads/unchanged.png",
			},
			wantUpdatedAtUnchanged: true,
		},
		{
			name: "updates redactions thumbnail and byte size",
			setup: func(t *testing.T, db *bun.DB) (*types.UpdateMediaAssetDTO, time.Time) {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/redactions.webp")
				return &types.UpdateMediaAssetDTO{
					ID:         asset.ID,
					Thumbnail:  new("data:image/webp;base64,abc"),
					ByteSize:   new(1234),
					Redactions: applied,
				}, time.Time{}
			},
			want: &models.MediaAsset{
				StoragePath: "/uploads/redactions.webp",
				Thumbnail:   new("data:image/webp;base64,abc"),
				ByteSize:    new(1234),
				Redactions:  applied,
			},
		},
		{
			name: "returns nil for non-existent",
			setup: func(*testing.T, *bun.DB) (*types.UpdateMediaAssetDTO, time.Time) {
				return &types.UpdateMediaAssetDTO{
					ID:      uuid.New(),
					AltText: new("Should not exist"),
				}, time.Time{}
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			dto, seededUpdatedAt := tt.setup(t, db)
			ctx := context.Background()

			updated, err := repo.Update(ctx, dto)

			require.NoError(t, err)
			if tt.want == nil {
				assert.Nil(t, updated)
				return
			}

			require.NotNil(t, updated)
			assert.Equal(t, dto.ID, updated.ID)
			assertMediaAssetFields(t, tt.want, updated)
			if tt.wantUpdatedAtUnchanged {
				assert.True(t, updated.UpdatedAt.Equal(seededUpdatedAt), "updated_at moved from %v to %v", seededUpdatedAt, updated.UpdatedAt)
			}

			reloaded, err := repo.GetByID(ctx, dto.ID.String())
			require.NoError(t, err)
			require.NotNil(t, reloaded)
			assertMediaAssetFields(t, tt.want, reloaded)
		})
	}
}

func TestBunMediaAssetsRepository_Delete(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		setup           func(*testing.T, *bun.DB) string
		wantStoragePath string
		wantNil         bool
	}{
		{
			name: "hard deletes a media asset",
			setup: func(t *testing.T, db *bun.DB) string {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/to-delete.png")
				return asset.ID.String()
			},
			wantStoragePath: "/uploads/to-delete.png",
		},
		{
			name: "returns nil for non-existent",
			setup: func(*testing.T, *bun.DB) string {
				return uuid.New().String()
			},
			wantNil: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			targetID := tt.setup(t, db)
			ctx := context.Background()

			deleted, err := repo.Delete(ctx, targetID)

			require.NoError(t, err)
			if tt.wantNil {
				assert.Nil(t, deleted)
				return
			}

			require.NotNil(t, deleted)
			assert.Equal(t, targetID, deleted.ID.String())
			assert.Equal(t, tt.wantStoragePath, deleted.StoragePath)

			found, err := repo.GetByID(ctx, targetID)
			require.NoError(t, err)
			assert.Nil(t, found)
		})
	}
}

func TestBunMediaAssetsRepository_DeleteByStepID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		setup     func(*testing.T, *bun.DB) uuid.UUID
		wantPaths []string
	}{
		{
			name: "returns the deleted rows",
			setup: func(t *testing.T, db *bun.DB) uuid.UUID {
				stepID, _ := seedSimpleStep(t, db)
				seedMediaAsset(t, db, stepID, "/uploads/delete-by-step-1.png")
				seedMediaAsset(t, db, stepID, "/uploads/delete-by-step-2.png")
				return stepID
			},
			wantPaths: []string{"/uploads/delete-by-step-1.png", "/uploads/delete-by-step-2.png"},
		},
		{
			name: "returns empty slice when nothing to delete",
			setup: func(t *testing.T, db *bun.DB) uuid.UUID {
				stepID, _ := seedSimpleStep(t, db)
				return stepID
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			ctx := context.Background()
			stepID := tt.setup(t, db)

			removed, err := repo.DeleteByStepID(ctx, stepID.String())

			require.NoError(t, err)
			assert.NotNil(t, removed)
			assert.ElementsMatch(t, tt.wantPaths, storagePaths(removed))
			remaining, err := repo.GetByStepID(ctx, stepID.String())
			require.NoError(t, err)
			assert.Empty(t, remaining)
		})
	}
}

func TestBunMediaAssetsRepository_LockStepForUpdate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(*testing.T, *bun.DB) uuid.UUID
		wantErr error
	}{
		{
			name: "locks an existing step",
			setup: func(t *testing.T, db *bun.DB) uuid.UUID {
				stepID, _ := seedSimpleStep(t, db)
				return stepID
			},
		},
		{
			name: "returns not found for a missing step",
			setup: func(*testing.T, *bun.DB) uuid.UUID {
				return uuid.New()
			},
			wantErr: constants.ErrStepNotFound,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			stepID := tt.setup(t, db)

			err := repo.Tx(context.Background(), func(ctx context.Context, txRepo interfaces.MediaAssetsRepository) error {
				return txRepo.LockStepForUpdate(ctx, stepID)
			})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestBunMediaAssetsRepository_ReplaceConcurrent_StepLock(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		setup func(*testing.T, *bun.DB) uuid.UUID
	}{
		{
			name: "step with no asset ends with exactly one row",
			setup: func(t *testing.T, db *bun.DB) uuid.UUID {
				stepID, _ := seedSimpleStep(t, db)
				return stepID
			},
		},
		{
			name: "step with an existing asset ends with exactly one row",
			setup: func(t *testing.T, db *bun.DB) uuid.UUID {
				stepID, _ := seedSimpleStep(t, db)
				seedMediaAsset(t, db, stepID, fmt.Sprintf("/uploads/concurrent-%s-old.png", stepID))
				return stepID
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			ctx := context.Background()
			stepID := tt.setup(t, db)

			const workers = 5
			var wg sync.WaitGroup
			errs := make(chan error, workers)
			for i := range workers {
				path := fmt.Sprintf("/uploads/concurrent-%s-%d.png", stepID, i)
				wg.Go(func() {
					errs <- repo.Tx(ctx, func(ctx context.Context, txRepo interfaces.MediaAssetsRepository) error {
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

			for err := range errs {
				require.NoError(t, err)
			}
			assets, err := repo.GetByStepID(ctx, stepID.String())
			require.NoError(t, err)
			assert.Len(t, assets, 1, "step row lock must serialize concurrent replaces")
		})
	}
}

func TestBunMediaAssetsRepository_Tx(t *testing.T) {
	t.Parallel()

	const oldPath = "/uploads/tx-old.png"
	const newPath = "/uploads/tx-new.png"

	cases := []struct {
		name        string
		setup       func(*testing.T, *bun.DB) uuid.UUID
		callbackErr error
		wantPath    string
	}{
		{
			name: "commits delete and create together",
			setup: func(t *testing.T, db *bun.DB) uuid.UUID {
				stepID, _ := seedSimpleStep(t, db)
				seedMediaAsset(t, db, stepID, fmt.Sprintf("%s-%s", oldPath, stepID))
				return stepID
			},
			wantPath: newPath,
		},
		{
			name: "rolls back when callback fails",
			setup: func(t *testing.T, db *bun.DB) uuid.UUID {
				stepID, _ := seedSimpleStep(t, db)
				seedMediaAsset(t, db, stepID, fmt.Sprintf("%s-%s", oldPath, stepID))
				return stepID
			},
			callbackErr: assert.AnError,
			wantPath:    oldPath,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			ctx := context.Background()
			stepID := tt.setup(t, db)

			err := repo.Tx(ctx, func(ctx context.Context, txRepo interfaces.MediaAssetsRepository) error {
				if _, err := txRepo.DeleteByStepID(ctx, stepID.String()); err != nil {
					return err
				}
				if _, err := txRepo.Create(ctx, &types.CreateMediaAssetDTO{StepID: stepID, StoragePath: fmt.Sprintf("%s-%s", newPath, stepID)}); err != nil {
					return err
				}
				return tt.callbackErr
			})

			if tt.callbackErr != nil {
				require.ErrorIs(t, err, tt.callbackErr)
			} else {
				require.NoError(t, err)
			}
			assets, err := repo.GetByStepID(ctx, stepID.String())
			require.NoError(t, err)
			require.Len(t, assets, 1)
			assert.Equal(t, fmt.Sprintf("%s-%s", tt.wantPath, stepID), assets[0].StoragePath)
		})
	}
}

func TestBunMediaAssetsRepository_LockByIDForUpdate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		setup           func(*testing.T, *bun.DB) uuid.UUID
		wantStoragePath string
		wantErr         error
	}{
		{
			name: "locks an existing media asset",
			setup: func(t *testing.T, db *bun.DB) uuid.UUID {
				stepID, _ := seedSimpleStep(t, db)
				asset := seedMediaAsset(t, db, stepID, "/uploads/lock.webp")
				return asset.ID
			},
			wantStoragePath: "/uploads/lock.webp",
		},
		{
			name: "returns not found for a missing media asset",
			setup: func(*testing.T, *bun.DB) uuid.UUID {
				return uuid.New()
			},
			wantErr: constants.ErrMediaAssetNotFound,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			assetID := tt.setup(t, db)

			var locked *models.MediaAsset
			err := repo.Tx(context.Background(), func(ctx context.Context, txRepo interfaces.MediaAssetsRepository) error {
				var lockErr error
				locked, lockErr = txRepo.LockByIDForUpdate(ctx, assetID)
				return lockErr
			})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, locked)
			assert.Equal(t, assetID, locked.ID)
			assert.Equal(t, tt.wantStoragePath, locked.StoragePath)
		})
	}
}

func TestBunMediaAssetsRepository_ExistingStoragePaths(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		setup func(*testing.T, *bun.DB) (input []string, want []string)
	}{
		{
			name: "returns only the paths that have a row",
			setup: func(t *testing.T, db *bun.DB) ([]string, []string) {
				stepID, _ := seedSimpleStep(t, db)
				kept := "uploads/guides/g/steps/" + stepID.String() + "/1.webp"
				alsoKept := "uploads/guides/g/steps/" + stepID.String() + "/2.webp"
				seedMediaAsset(t, db, stepID, kept)
				seedMediaAsset(t, db, stepID, alsoKept)
				return []string{kept, "uploads/guides/g/steps/x/orphan.webp", alsoKept}, []string{kept, alsoKept}
			},
		},
		{
			name: "returns empty slice for empty input",
			setup: func(*testing.T, *bun.DB) ([]string, []string) {
				return nil, []string{}
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := mediaAssetsDB
			repo := mediaassetsrepositories.NewBunMediaAssetsRepository(db)
			input, want := tt.setup(t, db)

			existing, err := repo.ExistingStoragePaths(context.Background(), input)

			require.NoError(t, err)
			assert.ElementsMatch(t, want, existing)
		})
	}
}
