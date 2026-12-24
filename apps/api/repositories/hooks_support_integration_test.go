package repositories_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	guideexports "github.com/CliqRelay/cliqrelay/repositories/guide_exports"
	"github.com/CliqRelay/cliqrelay/repositories/guides"
	"github.com/CliqRelay/cliqrelay/repositories/steps"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestBunGuidesRepository_BulkOperationsReturnAffectedGuides(t *testing.T) {
	t.Parallel()

	// GIVEN
	ctx := context.Background()
	tx, err := guidesDB.Begin()
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	repo := guides.NewBunGuidesRepository(tx)
	userID := insertTestUser(ctx, tx, t)
	guide := seedGuide(t, tx, userID, "Affected")
	requested := []uuid.UUID{guide.ID, uuid.New()}

	// WHEN
	deleted, deleteErr := repo.BulkDelete(ctx, requested, guide.TeamID, userID, false)
	deletedAgain, deleteAgainErr := repo.BulkDelete(ctx, requested, guide.TeamID, userID, false)
	restored, restoreErr := repo.BulkRestore(ctx, requested, guide.TeamID, userID, false)
	_, redeleteErr := repo.BulkDelete(ctx, requested, guide.TeamID, userID, false)
	purged, purgeErr := repo.BulkPermanentlyDelete(ctx, requested, guide.TeamID, userID, false)
	purgedAgain, purgeAgainErr := repo.BulkPermanentlyDelete(ctx, requested, guide.TeamID, userID, false)

	// THEN
	require.NoError(t, deleteErr)
	require.NoError(t, deleteAgainErr)
	require.NoError(t, restoreErr)
	require.NoError(t, redeleteErr)
	require.NoError(t, purgeErr)
	require.NoError(t, purgeAgainErr)
	assert.Equal(t, []uuid.UUID{guide.ID}, deleted)
	assert.Empty(t, deletedAgain)
	require.Len(t, restored, 1)
	assert.Equal(t, guide.ID, restored[0].ID)
	assert.Equal(t, guide.TeamID, restored[0].TeamID)
	assert.Equal(t, "Affected", restored[0].Title)
	assert.Equal(t, models.StatusDraft, restored[0].Status)
	assert.Equal(t, []uuid.UUID{guide.ID}, purged)
	assert.Empty(t, purgedAgain)
}

func TestBunStepsRepository_Create_WithMedia(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		storagePaths []string
		wantErr      bool
	}{
		{name: "inserts the step and its media together", storagePaths: []string{"uploads/atomic/a.webp", "uploads/atomic/b.webp"}},
		{name: "persists nothing when a media insert fails", storagePaths: []string{"uploads/atomic/dup.webp", "uploads/atomic/dup.webp"}, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			ctx := context.Background()
			tx, err := stepsDB.Begin()
			require.NoError(t, err)
			t.Cleanup(func() { _ = tx.Rollback() })
			repo := steps.NewBunStepsRepository(tx)
			guide := seedGuide(t, tx, "", "Guide")
			stepID := uuid.New()
			media := make([]*types.CreateMediaAssetDTO, len(tc.storagePaths))
			for index, path := range tc.storagePaths {
				media[index] = &types.CreateMediaAssetDTO{StoragePath: path}
			}

			// WHEN
			created, createErr := repo.Create(ctx, &types.CreateStepDTO{ID: stepID, GuideID: guide.ID, Type: models.StepTypeInteraction, MediaAssets: media})
			stored, getErr := repo.GetByID(ctx, stepID.String())

			// THEN
			require.NoError(t, getErr)
			if tc.wantErr {
				require.Error(t, createErr)
				assert.NotErrorIs(t, createErr, constants.ErrDuplicateClientID)
				assert.Nil(t, stored)
				return
			}
			require.NoError(t, createErr)
			assert.Equal(t, stepID, created.ID)
			assert.Len(t, created.MediaAssets, 2)
			require.NotNil(t, stored)
			assert.Len(t, stored.MediaAssets, 2)
		})
	}
}

func TestBunGuideExportsRepository_UpdateStatusAndDelete(t *testing.T) {
	t.Parallel()

	// GIVEN
	ctx := context.Background()
	tx, err := guidesDB.Begin()
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	repo := guideexports.NewBunGuideExportsRepository(tx)
	userID := insertTestUser(ctx, tx, t)
	guide := seedGuide(t, tx, userID, "Exported")
	export, err := repo.Create(ctx, guide.ID, userID, models.ExportGuideFormatPDF)
	require.NoError(t, err)

	// WHEN
	updated, updateErr := repo.UpdateStatus(ctx, export.ID, models.ExportStatusCompleted, "exports/a.pdf", "")
	deleteErr := repo.Delete(ctx, export.ID)
	missing, missingErr := repo.UpdateStatus(ctx, export.ID, models.ExportStatusFailed, "", "boom")

	// THEN
	require.NoError(t, updateErr)
	require.NotNil(t, updated)
	assert.Equal(t, guide.ID, updated.GuideID)
	assert.Equal(t, userID, updated.UserID)
	assert.Equal(t, models.ExportStatusCompleted, updated.Status)
	require.NotNil(t, updated.StoragePath)
	assert.Equal(t, "exports/a.pdf", *updated.StoragePath)
	require.NoError(t, deleteErr)
	require.NoError(t, missingErr)
	assert.Nil(t, missing)
}
