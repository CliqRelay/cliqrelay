package repositories_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	guideexports "github.com/CliqRelay/cliqrelay/repositories/guide_exports"
	"github.com/CliqRelay/cliqrelay/repositories/guides"
	"github.com/CliqRelay/cliqrelay/repositories/steps"
	"github.com/CliqRelay/cliqrelay/types"
)

type bulkGuidesFixture struct {
	*guidesRepositoryFixture
	userID    string
	guide     *models.Guide
	requested []uuid.UUID
}

func newBulkGuidesFixture(t *testing.T) *bulkGuidesFixture {
	t.Helper()

	base := newGuidesRepositoryFixture(t)
	userID := insertTestUser(context.Background(), base.tx, t)
	guide := seedGuide(t, base.tx, userID, "Affected")

	return &bulkGuidesFixture{guidesRepositoryFixture: base, userID: userID, guide: guide, requested: []uuid.UUID{guide.ID, uuid.New()}}
}

func (f *bulkGuidesFixture) trash(t *testing.T) {
	t.Helper()

	_, err := f.repo.BulkDelete(context.Background(), f.requested, f.guide.TeamID, f.userID, false)
	require.NoError(t, err)
}

func (f *bulkGuidesFixture) markForPurge(t *testing.T) {
	t.Helper()

	_, err := f.repo.BulkPermanentlyDelete(context.Background(), f.requested, f.guide.TeamID, f.userID, false)
	require.NoError(t, err)
}

func TestBunGuidesRepository_BulkDelete_ReturnsAffectedGuides(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name           string
		alreadyTrashed bool
		wantAffected   bool
	}{
		{name: "returns the guides it deleted", wantAffected: true},
		{name: "returns nothing for a guide already in the trash", alreadyTrashed: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBulkGuidesFixture(t)
			if tc.alreadyTrashed {
				fixture.trash(t)
			}

			// WHEN
			deleted, err := fixture.repo.BulkDelete(context.Background(), fixture.requested, fixture.guide.TeamID, fixture.userID, false)

			// THEN
			require.NoError(t, err)
			if !tc.wantAffected {
				assert.Empty(t, deleted)
				return
			}
			assert.Equal(t, []uuid.UUID{fixture.guide.ID}, deleted)
		})
	}
}

func TestBunGuidesRepository_BulkRestore_ReturnsRestoredGuides(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newBulkGuidesFixture(t)
	fixture.trash(t)

	// WHEN
	restored, err := fixture.repo.BulkRestore(context.Background(), fixture.requested, fixture.guide.TeamID, fixture.userID, false)

	// THEN
	require.NoError(t, err)
	require.Len(t, restored, 1)
	assert.Equal(t, fixture.guide.ID, restored[0].ID)
	assert.Equal(t, fixture.guide.TeamID, restored[0].TeamID)
	assert.Equal(t, "Affected", restored[0].Title)
	assert.Equal(t, models.StatusDraft, restored[0].Status)
}

func TestBunGuidesRepository_BulkPermanentlyDelete_ReturnsNewlyMarkedGuides(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		alreadyMarked bool
		wantMarked    bool
	}{
		{name: "returns the guides it marked", wantMarked: true},
		{name: "returns nothing for a guide already marked", alreadyMarked: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBulkGuidesFixture(t)
			fixture.trash(t)
			if tc.alreadyMarked {
				fixture.markForPurge(t)
			}

			// WHEN
			marked, err := fixture.repo.BulkPermanentlyDelete(context.Background(), fixture.requested, fixture.guide.TeamID, fixture.userID, false)

			// THEN
			require.NoError(t, err)
			if !tc.wantMarked {
				assert.Empty(t, marked)
				return
			}
			assert.Equal(t, []uuid.UUID{fixture.guide.ID}, marked)
		})
	}
}

func TestBunGuidesRepository_GetMarkedForPurge(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		marked    bool
		otherUser bool
		otherTeam bool
		wantFound bool
	}{
		{name: "returns the marked guides", marked: true, wantFound: true},
		{name: "ignores a trashed guide that is not marked"},
		{name: "hides another user's guides", marked: true, otherUser: true},
		{name: "hides another team's guides", marked: true, otherTeam: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newBulkGuidesFixture(t)
			fixture.trash(t)
			if tc.marked {
				fixture.markForPurge(t)
			}
			teamID, userID := fixture.guide.TeamID, fixture.userID
			if tc.otherUser {
				userID = uuid.NewString()
			}
			if tc.otherTeam {
				teamID = uuid.New()
			}

			// WHEN
			found, err := fixture.repo.GetMarkedForPurge(context.Background(), fixture.requested, teamID, userID, false)

			// THEN
			require.NoError(t, err)
			if !tc.wantFound {
				assert.Empty(t, found)
				return
			}
			assert.Equal(t, []uuid.UUID{fixture.guide.ID}, found)
		})
	}
}

type stepsRepositoryFixture struct {
	tx    bun.Tx
	repo  *steps.BunStepsRepository
	guide *models.Guide
}

func newStepsRepositoryFixture(t *testing.T) *stepsRepositoryFixture {
	t.Helper()

	tx, err := stepsDB.Begin()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, tx.Rollback()) })

	return &stepsRepositoryFixture{tx: tx, repo: steps.NewBunStepsRepository(tx), guide: seedGuide(t, tx, "", "Guide")}
}

func (f *stepsRepositoryFixture) stepWithMedia(stepID uuid.UUID, storagePaths ...string) *types.CreateStepDTO {
	media := make([]*types.CreateMediaAssetDTO, len(storagePaths))
	for index, path := range storagePaths {
		media[index] = &types.CreateMediaAssetDTO{StoragePath: path}
	}
	return &types.CreateStepDTO{ID: stepID, GuideID: f.guide.ID, Type: models.StepTypeInteraction, MediaAssets: media}
}

func storagePaths(assets []*models.MediaAsset) []string {
	paths := make([]string, len(assets))
	for index, asset := range assets {
		paths[index] = asset.StoragePath
	}
	return paths
}

func TestBunStepsRepository_Reorder_ReturnsMedia(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsRepositoryFixture(t)
	first, err := fixture.repo.Create(context.Background(), fixture.stepWithMedia(uuid.New()))
	require.NoError(t, err)
	second, err := fixture.repo.Create(context.Background(), fixture.stepWithMedia(uuid.New(), "uploads/reorder/a.webp"))
	require.NoError(t, err)

	// WHEN
	reordered, err := fixture.repo.Reorder(context.Background(), fixture.guide.ID.String(), second.ID.String(), nil, new(first.ID.String()))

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

	// GIVEN
	fixture := newStepsRepositoryFixture(t)
	stepID := uuid.New()
	paths := []string{"uploads/atomic/a.webp", "uploads/atomic/b.webp"}

	// WHEN
	created, err := fixture.repo.Create(context.Background(), fixture.stepWithMedia(stepID, paths...))

	// THEN
	require.NoError(t, err)
	assert.Equal(t, stepID, created.ID)
	assert.ElementsMatch(t, paths, storagePaths(created.MediaAssets))
	stored, err := fixture.repo.GetByID(context.Background(), stepID.String())
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.ElementsMatch(t, paths, storagePaths(stored.MediaAssets))
}

func TestBunStepsRepository_Create_PersistsNothingWhenAMediaInsertFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsRepositoryFixture(t)
	stepID := uuid.New()

	// WHEN
	created, err := fixture.repo.Create(context.Background(), fixture.stepWithMedia(stepID, "uploads/atomic/dup.webp", "uploads/atomic/dup.webp"))

	// THEN
	require.ErrorContains(t, err, "duplicate key")
	assert.NotErrorIs(t, err, constants.ErrDuplicateClientID)
	assert.NotErrorIs(t, err, constants.ErrCommitOutcomeUnknown)
	assert.Nil(t, created)
	stored, err := fixture.repo.GetByID(context.Background(), stepID.String())
	require.NoError(t, err)
	assert.Nil(t, stored)
}

type guideExportsRepositoryFixture struct {
	repo   *guideexports.BunGuideExportsRepository
	userID string
	guide  *models.Guide
	export *models.GuideExport
}

func newGuideExportsRepositoryFixture(t *testing.T) *guideExportsRepositoryFixture {
	t.Helper()

	tx, err := guidesDB.Begin()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, tx.Rollback()) })
	repo := guideexports.NewBunGuideExportsRepository(tx)
	userID := insertTestUser(context.Background(), tx, t)
	guide := seedGuide(t, tx, userID, "Exported")
	export, err := repo.Create(context.Background(), guide.ID, userID, models.ExportGuideFormatPDF)
	require.NoError(t, err)

	return &guideExportsRepositoryFixture{repo: repo, userID: userID, guide: guide, export: export}
}

func (f *guideExportsRepositoryFixture) setStatus(t *testing.T, status models.ExportStatus, storagePath string) {
	t.Helper()

	_, err := f.repo.UpdateStatus(context.Background(), f.export.ID, status, storagePath, "")
	require.NoError(t, err)
}

func TestBunGuideExportsRepository_UpdateStatus(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuideExportsRepositoryFixture(t)

	// WHEN
	updated, err := fixture.repo.UpdateStatus(context.Background(), fixture.export.ID, models.ExportStatusCompleted, "exports/a.pdf", "")

	// THEN
	require.NoError(t, err)
	require.NotNil(t, updated)
	assert.Equal(t, fixture.guide.ID, updated.GuideID)
	assert.Equal(t, fixture.userID, updated.UserID)
	assert.Equal(t, models.ExportStatusCompleted, updated.Status)
	assert.Equal(t, new("exports/a.pdf"), updated.StoragePath)
}

func TestBunGuideExportsRepository_UpdateStatus_MissingExport(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuideExportsRepositoryFixture(t)

	// WHEN
	updated, err := fixture.repo.UpdateStatus(context.Background(), uuid.New(), models.ExportStatusFailed, "", "boom")

	// THEN
	require.NoError(t, err)
	assert.Nil(t, updated)
}

func TestBunGuideExportsRepository_UpdateStatus_CompletedIsTerminal(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuideExportsRepositoryFixture(t)
	fixture.setStatus(t, models.ExportStatusCompleted, "exports/a.pdf")

	// WHEN
	reprocessed, err := fixture.repo.UpdateStatus(context.Background(), fixture.export.ID, models.ExportStatusProcessing, "", "")

	// THEN
	require.NoError(t, err)
	assert.Nil(t, reprocessed)
	stored, err := fixture.repo.GetByID(context.Background(), fixture.export.ID, fixture.userID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, models.ExportStatusCompleted, stored.Status)
	assert.Equal(t, new("exports/a.pdf"), stored.StoragePath)
}

func TestBunGuideExportsRepository_UpdateStatus_ReportsThePreviousStatus(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		processing bool
		want       models.ExportStatus
	}{
		{name: "reports pending on the first attempt", want: models.ExportStatusPending},
		{name: "reports processing when the status does not change", processing: true, want: models.ExportStatusProcessing},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuideExportsRepositoryFixture(t)
			if tc.processing {
				fixture.setStatus(t, models.ExportStatusProcessing, "")
			}

			// WHEN
			updated, err := fixture.repo.UpdateStatus(context.Background(), fixture.export.ID, models.ExportStatusProcessing, "", "")

			// THEN
			require.NoError(t, err)
			require.NotNil(t, updated)
			assert.Equal(t, tc.want, updated.PreviousStatus)
		})
	}
}

func TestBunGuidesRepository_PermanentlyDelete_MarksOnlyOnce(t *testing.T) {
	t.Parallel()

	// GIVEN
	ctx := context.Background()
	guide := seedGuide(t, guidesDB, "", "Purged concurrently")
	t.Cleanup(func() {
		_, err := guidesDB.NewRaw("DELETE FROM guides WHERE id = ?", guide.ID).Exec(ctx)
		assert.NoError(t, err)
	})
	repo := guides.NewBunGuidesRepository(guidesDB)
	_, err := repo.Delete(ctx, guide.ID.String())
	require.NoError(t, err)

	const callers = 5
	var wg sync.WaitGroup
	results := make(chan bool, callers)
	errs := make(chan error, callers)

	// WHEN
	for range callers {
		wg.Go(func() {
			_, marked, err := repo.PermanentlyDelete(ctx, guide.ID.String())
			results <- marked
			errs <- err
		})
	}
	wg.Wait()
	close(results)
	close(errs)

	// THEN
	for err := range errs {
		require.NoError(t, err)
	}
	firstMarks := 0
	for marked := range results {
		if marked {
			firstMarks++
		}
	}
	assert.Equal(t, 1, firstMarks)
}

type purgeFixture struct {
	*bulkGuidesFixture
}

func newMarkedForPurgeFixture(t *testing.T) *purgeFixture {
	t.Helper()

	fixture := &purgeFixture{bulkGuidesFixture: newBulkGuidesFixture(t)}
	fixture.trash(t)
	fixture.markForPurge(t)

	return fixture
}

func TestBunGuidesRepository_Restore_RefusesAGuideMarkedForPurge(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newMarkedForPurgeFixture(t)

	// WHEN
	restored, err := fixture.repo.Restore(context.Background(), fixture.guide.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Nil(t, restored)
}

func TestBunGuidesRepository_BulkRestore_SkipsAGuideMarkedForPurge(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newMarkedForPurgeFixture(t)

	// WHEN
	restored, err := fixture.repo.BulkRestore(context.Background(), fixture.requested, fixture.guide.TeamID, fixture.userID, false)

	// THEN
	require.NoError(t, err)
	assert.Empty(t, restored)
}

func TestBunGuidesRepository_GetPendingPurge_SkipsRestoredGuides(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newMarkedForPurgeFixture(t)
	restoredWhileMarked := seedGuide(t, fixture.tx, fixture.userID, "Restored while marked")
	fixture.setColumn(t, restoredWhileMarked.ID, "purge_requested_at", time.Now())

	// WHEN
	pending, err := fixture.repo.GetPendingPurge(context.Background())

	// THEN
	require.NoError(t, err)
	assert.Contains(t, pending, fixture.guide.ID)
	assert.NotContains(t, pending, restoredWhileMarked.ID)
}

type cancelAfterMediaInsert struct{ cancel context.CancelFunc }

func (h cancelAfterMediaInsert) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context {
	return ctx
}

func (h cancelAfterMediaInsert) AfterQuery(_ context.Context, event *bun.QueryEvent) {
	if strings.HasPrefix(event.Query, `INSERT INTO "media_assets"`) {
		h.cancel()
	}
}

func TestBunStepsRepository_Create_ReportsAnUnknownCommitOutcome(t *testing.T) {
	t.Parallel()

	// GIVEN
	guide := seedGuide(t, stepsDB, "", "Commit fails")
	t.Cleanup(func() {
		_, err := stepsDB.NewRaw("DELETE FROM guides WHERE id = ?", guide.ID).Exec(context.Background())
		assert.NoError(t, err)
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	db := bun.NewDB(stepsDB.DB, pgdialect.New())
	db.AddQueryHook(cancelAfterMediaInsert{cancel: cancel})
	repo := steps.NewBunStepsRepository(db)

	// WHEN
	created, err := repo.Create(ctx, &types.CreateStepDTO{
		GuideID: guide.ID, Type: models.StepTypeInteraction,
		MediaAssets: []*types.CreateMediaAssetDTO{{StoragePath: "uploads/unknown/" + uuid.NewString() + ".webp"}},
	})

	// THEN
	require.ErrorIs(t, err, constants.ErrCommitOutcomeUnknown)
	assert.Nil(t, created)
}
