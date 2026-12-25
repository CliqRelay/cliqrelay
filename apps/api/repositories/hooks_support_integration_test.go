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

func TestBunGuidesRepository_GetMarkedForPurge(t *testing.T) {
	t.Parallel()

	// GIVEN
	ctx := context.Background()
	tx, err := guidesDB.Begin()
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	repo := guides.NewBunGuidesRepository(tx)
	userID := insertTestUser(ctx, tx, t)
	guide := seedGuide(t, tx, userID, "Pending purge")
	requested := []uuid.UUID{guide.ID, uuid.New()}
	_, deleteErr := repo.BulkDelete(ctx, requested, guide.TeamID, userID, false)

	// WHEN
	beforeMark, beforeMarkErr := repo.GetMarkedForPurge(ctx, requested, guide.TeamID, userID, false)
	_, markErr := repo.BulkPermanentlyDelete(ctx, requested, guide.TeamID, userID, false)
	marked, markedErr := repo.GetMarkedForPurge(ctx, requested, guide.TeamID, userID, false)
	otherUser, otherUserErr := repo.GetMarkedForPurge(ctx, requested, guide.TeamID, uuid.NewString(), false)
	otherTeam, otherTeamErr := repo.GetMarkedForPurge(ctx, requested, uuid.New(), userID, false)

	// THEN
	require.NoError(t, deleteErr)
	require.NoError(t, beforeMarkErr)
	require.NoError(t, markErr)
	require.NoError(t, markedErr)
	require.NoError(t, otherUserErr)
	require.NoError(t, otherTeamErr)
	assert.Empty(t, beforeMark)
	assert.Equal(t, []uuid.UUID{guide.ID}, marked)
	assert.Empty(t, otherUser)
	assert.Empty(t, otherTeam)
}

func TestBunStepsRepository_Reorder_ReturnsMedia(t *testing.T) {
	t.Parallel()

	// GIVEN
	ctx := context.Background()
	tx, err := stepsDB.Begin()
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	repo := steps.NewBunStepsRepository(tx)
	guide := seedGuide(t, tx, "", "Guide")
	first, err := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Type: models.StepTypeInteraction})
	require.NoError(t, err)
	second, err := repo.Create(ctx, &types.CreateStepDTO{
		ID: uuid.New(), GuideID: guide.ID, Type: models.StepTypeInteraction,
		MediaAssets: []*types.CreateMediaAssetDTO{{StoragePath: "uploads/reorder/a.webp"}},
	})
	require.NoError(t, err)

	// WHEN
	reordered, err := repo.Reorder(ctx, guide.ID.String(), second.ID.String(), nil, new(first.ID.String()))

	// THEN
	require.NoError(t, err)
	require.Len(t, reordered, 2)
	assert.Equal(t, second.ID, reordered[0].ID)
	require.Len(t, reordered[0].MediaAssets, 1)
	assert.Equal(t, "uploads/reorder/a.webp", reordered[0].MediaAssets[0].StoragePath)
	assert.Empty(t, reordered[1].MediaAssets)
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

func TestBunGuideExportsRepository_UpdateStatus(t *testing.T) {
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
	missing, missingErr := repo.UpdateStatus(ctx, uuid.New(), models.ExportStatusFailed, "", "boom")

	// THEN
	require.NoError(t, updateErr)
	require.NotNil(t, updated)
	assert.Equal(t, guide.ID, updated.GuideID)
	assert.Equal(t, userID, updated.UserID)
	assert.Equal(t, models.ExportStatusCompleted, updated.Status)
	require.NotNil(t, updated.StoragePath)
	assert.Equal(t, "exports/a.pdf", *updated.StoragePath)
	require.NoError(t, missingErr)
	assert.Nil(t, missing)
}

func TestBunGuideExportsRepository_UpdateStatus_CompletedIsTerminal(t *testing.T) {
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
	_, err = repo.UpdateStatus(ctx, export.ID, models.ExportStatusCompleted, "exports/a.pdf", "")
	require.NoError(t, err)

	// WHEN
	reprocessed, updateErr := repo.UpdateStatus(ctx, export.ID, models.ExportStatusProcessing, "", "")
	stored, getErr := repo.GetByID(ctx, export.ID, userID)

	// THEN
	require.NoError(t, updateErr)
	require.NoError(t, getErr)
	assert.Nil(t, reprocessed)
	require.NotNil(t, stored)
	assert.Equal(t, models.ExportStatusCompleted, stored.Status)
	require.NotNil(t, stored.StoragePath)
	assert.Equal(t, "exports/a.pdf", *stored.StoragePath)
}
