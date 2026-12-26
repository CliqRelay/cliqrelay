package repositories_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/repositories/guides"
	"github.com/CliqRelay/cliqrelay/types"
)

func seedGuide(t *testing.T, db bun.IDB, userID, title string) *models.Guide {
	t.Helper()

	if userID == "" {
		userID = insertTestUser(context.Background(), db, t)
	}

	orgID := createTestOrganization(context.Background(), db, t)
	teamID := uuid.MustParse(insertTestTeam(context.Background(), db, t, orgID, "Test Team", nil))

	guide := &models.Guide{
		ID:         uuid.New(),
		TeamID:     teamID,
		CreatorID:  &userID,
		Title:      title,
		Status:     models.StatusDraft,
		Visibility: models.VisibilityPrivate,
	}

	_, err := db.NewInsert().Model(guide).Exec(context.Background())
	require.NoError(t, err)

	return guide
}

func createOrgWithTeams(t *testing.T, db bun.IDB, numTeams int) (string, []uuid.UUID) {
	t.Helper()

	orgID := createTestOrganization(context.Background(), db, t)

	teams := make([]uuid.UUID, 0, numTeams)
	for i := range numTeams {
		teamID := uuid.MustParse(insertTestTeam(context.Background(), db, t, orgID, fmt.Sprintf("Team %d", i+1), nil))
		teams = append(teams, teamID)
	}

	return orgID, teams
}

func seedGuideForTeam(t *testing.T, db bun.IDB, userID, title string, teamID uuid.UUID) *models.Guide {
	t.Helper()

	guide := &models.Guide{
		ID:        uuid.New(),
		TeamID:    teamID,
		CreatorID: new(userID),
		Title:     title,
		Status:    models.StatusDraft,
	}

	_, err := db.NewInsert().Model(guide).Exec(context.Background())
	require.NoError(t, err)

	return guide
}

func softDeleteGuide(t *testing.T, db bun.IDB, guideID uuid.UUID) {
	t.Helper()

	_, err := db.NewUpdate().
		Model((*models.Guide)(nil)).
		Set("deleted_at = CURRENT_TIMESTAMP").
		Set("status = 'deleted'").
		Where("id = ?", guideID).
		Exec(context.Background())
	require.NoError(t, err)
}

func publishGuide(t *testing.T, db bun.IDB, guideID uuid.UUID) {
	t.Helper()

	_, err := db.NewUpdate().
		Model((*models.Guide)(nil)).
		Set("status = 'published'").
		Set("visibility = 'team'").
		Set("published_at = CURRENT_TIMESTAMP").
		Where("id = ?", guideID).
		Exec(context.Background())
	require.NoError(t, err)
}

func archiveGuide(t *testing.T, db bun.IDB, guideID uuid.UUID) {
	t.Helper()

	_, err := db.NewUpdate().
		Model((*models.Guide)(nil)).
		Set("status = 'archived'").
		Set("archived_at = CURRENT_TIMESTAMP").
		Where("id = ?", guideID).
		Exec(context.Background())
	require.NoError(t, err)
}

func permanentlyDeleteGuide(t *testing.T, db bun.IDB, guideID uuid.UUID) {
	t.Helper()

	_, err := db.NewUpdate().
		Model((*models.Guide)(nil)).
		Where("id = ?", guideID).
		Set("purge_requested_at = CURRENT_TIMESTAMP").
		Exec(context.Background())
	require.NoError(t, err)
}

type guidesRepositoryFixture struct {
	tx   bun.Tx
	repo *guides.BunGuidesRepository
}

func newGuidesRepositoryFixture(t *testing.T) *guidesRepositoryFixture {
	t.Helper()

	tx, err := guidesDB.Begin()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, tx.Rollback()) })

	return &guidesRepositoryFixture{tx: tx, repo: guides.NewBunGuidesRepository(tx)}
}

type guideState int

const (
	guideMissing guideState = iota
	guideDraft
	guidePublished
	guideArchived
	guideTrashed
	guideMarkedForPurge
	guideDeletedStatusWithoutTimestamp
)

// seedGuideIn returns the id of a guide in the given state. A missing guide gets an unused id.
func (f *guidesRepositoryFixture) seedGuideIn(t *testing.T, ownerID, title string, state guideState) uuid.UUID {
	t.Helper()

	if state == guideMissing {
		return uuid.New()
	}

	guide := seedGuide(t, f.tx, ownerID, title)
	switch state {
	case guidePublished:
		publishGuide(t, f.tx, guide.ID)
	case guideArchived:
		archiveGuide(t, f.tx, guide.ID)
	case guideTrashed:
		softDeleteGuide(t, f.tx, guide.ID)
	case guideMarkedForPurge:
		softDeleteGuide(t, f.tx, guide.ID)
		permanentlyDeleteGuide(t, f.tx, guide.ID)
	case guideDeletedStatusWithoutTimestamp:
		_, err := f.tx.NewUpdate().Model((*models.Guide)(nil)).Set("status = 'deleted'").Where("id = ?", guide.ID).Exec(context.Background())
		require.NoError(t, err)
	}

	return guide.ID
}

func (f *guidesRepositoryFixture) setColumn(t *testing.T, guideID uuid.UUID, column string, value any) {
	t.Helper()

	_, err := f.tx.NewUpdate().Model((*models.Guide)(nil)).Set("? = ?", bun.Ident(column), value).Where("id = ?", guideID).Exec(context.Background())
	require.NoError(t, err)
}

func (f *guidesRepositoryFixture) stored(t *testing.T, guideID uuid.UUID) *models.Guide {
	t.Helper()

	guide, err := f.repo.GetByID(context.Background(), guideID.String())
	require.NoError(t, err)
	require.NotNil(t, guide)

	return guide
}

func TestBunGuidesRepository_Create(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		title       string
		description *string
		metadata    map[string]any
	}{
		{name: "creates guide with full details", title: "Test Guide", description: new("A test description")},
		{name: "creates guide without description", title: "No Description Guide"},
		{name: "creates guide with metadata", title: "Metadata Guide", metadata: map[string]any{"source": "extension", "browser": "chrome"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			userID := insertTestUser(context.Background(), fixture.tx, t)
			teamID, _ := createTestOrgTeam(context.Background(), fixture.tx, t)

			// WHEN
			guide, err := fixture.repo.Create(context.Background(), &types.CreateGuideDTO{
				TeamID:      teamID,
				CreatorID:   &userID,
				Title:       tc.title,
				Description: tc.description,
				Metadata:    tc.metadata,
			})

			// THEN
			require.NoError(t, err)
			require.NotNil(t, guide)
			assert.NotEqual(t, uuid.Nil, guide.ID)
			assert.Equal(t, &userID, guide.CreatorID)
			assert.Equal(t, teamID, guide.TeamID)
			assert.Equal(t, tc.title, guide.Title)
			assert.Equal(t, tc.description, guide.Description)
			assert.Equal(t, tc.metadata, guide.Metadata)
			assert.Equal(t, models.StatusDraft, guide.Status)
			assert.Equal(t, models.VisibilityPrivate, guide.Visibility)
			assert.NotZero(t, guide.CreatedAt)
			assert.NotZero(t, guide.UpdatedAt)
			assert.Nil(t, guide.DeletedAt)
			assert.Equal(t, tc.title, fixture.stored(t, guide.ID).Title)
		})
	}
}

type listedGuide struct {
	state       guideState
	byOtherUser bool
	listed      bool
}

func (f *guidesRepositoryFixture) seedListing(t *testing.T, viewerID string, seeds []listedGuide) []uuid.UUID {
	t.Helper()

	want := []uuid.UUID{}
	for index, seed := range seeds {
		ownerID := viewerID
		if seed.byOtherUser {
			ownerID = ""
		}
		guideID := f.seedGuideIn(t, ownerID, fmt.Sprintf("Guide %d", index), seed.state)
		if seed.listed {
			want = append(want, guideID)
		}
	}

	return want
}

func listedIDs(listed []*models.Guide) []uuid.UUID {
	ids := make([]uuid.UUID, len(listed))
	for index, guide := range listed {
		ids[index] = guide.ID
	}
	return ids
}

func TestBunGuidesRepository_GetAll(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		seeds []listedGuide
	}{
		{name: "returns all guides for user", seeds: []listedGuide{{state: guideDraft, listed: true}, {state: guideDraft, listed: true}}},
		{name: "returns empty slice when no guides exist"},
		{name: "does not return other users guides", seeds: []listedGuide{{state: guideDraft, byOtherUser: true}}},
		{name: "does not return deleted guides", seeds: []listedGuide{{state: guideTrashed}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			viewerID := insertTestUser(context.Background(), fixture.tx, t)
			want := fixture.seedListing(t, viewerID, tc.seeds)

			// WHEN
			result, total, err := fixture.repo.GetAll(context.Background(), &types.GuideFilter{ViewerUserID: &viewerID, AccessibleOnly: true})

			// THEN
			require.NoError(t, err)
			assert.ElementsMatch(t, want, listedIDs(result))
			assert.Equal(t, len(want), total)
		})
	}
}

func TestBunGuidesRepository_GetAllByStatus(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		status models.GuideStatus
		seeds  []listedGuide
	}{
		{name: "returns archived guides", status: models.StatusArchived, seeds: []listedGuide{{state: guideArchived, listed: true}, {state: guideDraft}}},
		{name: "returns draft guides", status: models.StatusDraft, seeds: []listedGuide{{state: guideDraft, listed: true}, {state: guidePublished}}},
		{name: "returns published guides", status: models.StatusPublished, seeds: []listedGuide{{state: guidePublished, listed: true}, {state: guideDraft}}},
		{name: "returns empty for a user without guides", status: models.StatusDraft, seeds: []listedGuide{{state: guideDraft, byOtherUser: true}}},
		{name: "excludes trashed guides when filtering by draft", status: models.StatusDraft, seeds: []listedGuide{{state: guideTrashed}, {state: guideDraft, listed: true}}},
		{name: "returns only trashed guides when filtering by deleted", status: models.StatusDeleted, seeds: []listedGuide{{state: guideTrashed, listed: true}, {state: guideDraft}}},
		{name: "filters out guides marked for purge", status: models.StatusDeleted, seeds: []listedGuide{{state: guideMarkedForPurge}, {state: guideTrashed, listed: true}}},
		{name: "excludes guides with deleted status but null deleted_at when filtering by deleted", status: models.StatusDeleted, seeds: []listedGuide{{state: guideTrashed, listed: true}, {state: guideDeletedStatusWithoutTimestamp}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			viewerID := insertTestUser(context.Background(), fixture.tx, t)
			want := fixture.seedListing(t, viewerID, tc.seeds)

			// WHEN
			result, total, err := fixture.repo.GetAll(context.Background(), &types.GuideFilter{ViewerUserID: &viewerID, AccessibleOnly: true, Status: &tc.status})

			// THEN
			require.NoError(t, err)
			assert.ElementsMatch(t, want, listedIDs(result))
			assert.Equal(t, len(want), total)
		})
	}
}

func TestBunGuidesRepository_GetByID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		state     guideState
		wantFound bool
	}{
		{name: "returns guide by ID", state: guideDraft, wantFound: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "returns deleted guide (service layer filters status)", state: guideTrashed, wantFound: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "Find Me", tc.state)

			// WHEN
			found, err := fixture.repo.GetByID(context.Background(), guideID.String())

			// THEN
			require.NoError(t, err)
			if !tc.wantFound {
				assert.Nil(t, found)
				return
			}
			require.NotNil(t, found)
			assert.Equal(t, guideID, found.ID)
			assert.Equal(t, "Find Me", found.Title)
		})
	}
}

func TestBunGuidesRepository_Update(t *testing.T) {
	t.Parallel()

	extension := map[string]any{"source": "extension"}

	testCases := []struct {
		name             string
		state            guideState
		existingMetadata map[string]any
		title            *string
		description      *string
		metadata         map[string]any
		wantTitle        string
		wantDescription  *string
		wantMetadata     map[string]any
		wantUpdated      bool
	}{
		{name: "updates guide title", state: guideDraft, title: new("Updated Title"), wantTitle: "Updated Title", wantUpdated: true},
		{name: "updates guide description", state: guideDraft, description: new("Updated Description"), wantTitle: "Original", wantDescription: new("Updated Description"), wantUpdated: true},
		{name: "updates guide metadata", state: guideDraft, metadata: extension, wantTitle: "Original", wantMetadata: extension, wantUpdated: true},
		{name: "clears guide metadata with an empty map", state: guideDraft, existingMetadata: extension, metadata: map[string]any{}, wantTitle: "Original", wantUpdated: true},
		{name: "leaves metadata unchanged when not provided", state: guideDraft, existingMetadata: extension, title: new("Updated Title"), wantTitle: "Updated Title", wantMetadata: extension, wantUpdated: true},
		{name: "updates multiple fields at once", state: guideDraft, title: new("New Title"), description: new("New Desc"), wantTitle: "New Title", wantDescription: new("New Desc"), wantUpdated: true},
		{name: "returns the guide unchanged when no fields are set", state: guideDraft, wantTitle: "Original", wantUpdated: true},
		{name: "returns nil for non-existent guide", state: guideMissing, title: new("Nope")},
		{name: "returns nil for soft-deleted guide", state: guideTrashed, title: new("Nope"), wantTitle: "Original"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "Original", tc.state)
			if tc.existingMetadata != nil {
				fixture.setColumn(t, guideID, "metadata", tc.existingMetadata)
			}
			dto := &types.UpdateGuideDTO{ID: guideID, Title: tc.title, Description: tc.description, Metadata: tc.metadata}
			if tc.state != guideMissing {
				dto.TeamID = fixture.stored(t, guideID).TeamID
			}

			// WHEN
			updated, err := fixture.repo.Update(context.Background(), dto)

			// THEN
			require.NoError(t, err)
			if !tc.wantUpdated {
				assert.Nil(t, updated)
				if tc.state != guideMissing {
					assert.Equal(t, tc.wantTitle, fixture.stored(t, guideID).Title)
				}
				return
			}
			require.NotNil(t, updated)
			assert.Equal(t, guideID, updated.ID)
			for _, guide := range []*models.Guide{updated, fixture.stored(t, guideID)} {
				assert.Equal(t, tc.wantTitle, guide.Title)
				assert.Equal(t, tc.wantDescription, guide.Description)
				if len(tc.wantMetadata) == 0 {
					assert.Empty(t, guide.Metadata)
					continue
				}
				assert.Equal(t, tc.wantMetadata, guide.Metadata)
			}
		})
	}
}

func TestBunGuidesRepository_Delete(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		state       guideState
		wantDeleted bool
	}{
		{name: "soft deletes a guide", state: guideDraft, wantDeleted: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "is idempotent on already deleted guide", state: guideTrashed},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "To Delete", tc.state)

			// WHEN
			deleted, err := fixture.repo.Delete(context.Background(), guideID.String())

			// THEN
			require.NoError(t, err)
			if !tc.wantDeleted {
				assert.Nil(t, deleted)
				return
			}
			require.NotNil(t, deleted)
			assert.Equal(t, guideID, deleted.ID)
			for _, guide := range []*models.Guide{deleted, fixture.stored(t, guideID)} {
				assert.NotNil(t, guide.DeletedAt)
				assert.Equal(t, models.StatusDeleted, guide.Status)
			}
		})
	}
}

func TestBunGuidesRepository_RestoreGuide(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		state        guideState
		wantRestored bool
	}{
		{name: "restores a previously deleted guide", state: guideTrashed, wantRestored: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "returns nil for non-deleted guide", state: guideDraft},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "To Restore", tc.state)

			// WHEN
			restored, err := fixture.repo.Restore(context.Background(), guideID.String())

			// THEN
			require.NoError(t, err)
			if !tc.wantRestored {
				assert.Nil(t, restored)
				return
			}
			require.NotNil(t, restored)
			assert.Equal(t, guideID, restored.ID)
			for _, guide := range []*models.Guide{restored, fixture.stored(t, guideID)} {
				assert.Equal(t, models.StatusDraft, guide.Status)
				assert.NotNil(t, guide.RestoredAt)
				assert.Nil(t, guide.DeletedAt)
			}
		})
	}
}

func TestBunGuidesRepository_PublishGuide(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name           string
		state          guideState
		visibility     models.Visibility
		wantVisibility models.Visibility
		wantPublished  bool
	}{
		{name: "publishes a draft guide to the team", state: guideDraft, wantVisibility: models.VisibilityTeam, wantPublished: true},
		{name: "keeps a public guide public", state: guideDraft, visibility: models.VisibilityPublic, wantVisibility: models.VisibilityPublic, wantPublished: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "returns nil for deleted guide", state: guideTrashed},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "To Publish", tc.state)
			if tc.visibility != "" {
				fixture.setColumn(t, guideID, "visibility", tc.visibility)
			}

			// WHEN
			published, err := fixture.repo.Publish(context.Background(), guideID.String())

			// THEN
			require.NoError(t, err)
			if !tc.wantPublished {
				assert.Nil(t, published)
				return
			}
			require.NotNil(t, published)
			assert.Equal(t, guideID, published.ID)
			for _, guide := range []*models.Guide{published, fixture.stored(t, guideID)} {
				assert.Equal(t, models.StatusPublished, guide.Status)
				assert.Equal(t, tc.wantVisibility, guide.Visibility)
				assert.NotNil(t, guide.PublishedAt)
				assert.Nil(t, guide.ArchivedAt)
				assert.Nil(t, guide.DeletedAt)
			}
		})
	}
}

func TestBunGuidesRepository_UnpublishGuide(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name            string
		state           guideState
		wantUnpublished bool
	}{
		{name: "unpublishes a published guide", state: guidePublished, wantUnpublished: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "returns nil for deleted guide", state: guideTrashed},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "To Unpublish", tc.state)

			// WHEN
			unpublished, err := fixture.repo.Unpublish(context.Background(), guideID.String())

			// THEN
			require.NoError(t, err)
			if !tc.wantUnpublished {
				assert.Nil(t, unpublished)
				return
			}
			require.NotNil(t, unpublished)
			assert.Equal(t, guideID, unpublished.ID)
			for _, guide := range []*models.Guide{unpublished, fixture.stored(t, guideID)} {
				assert.Equal(t, models.StatusDraft, guide.Status)
				assert.Nil(t, guide.PublishedAt)
				assert.Nil(t, guide.ArchivedAt)
			}
		})
	}
}

func TestBunGuidesRepository_ArchiveGuide(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		state        guideState
		wantArchived bool
	}{
		{name: "archives a draft guide", state: guideDraft, wantArchived: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "returns nil for deleted guide", state: guideTrashed},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "To Archive", tc.state)

			// WHEN
			archived, err := fixture.repo.Archive(context.Background(), guideID.String())

			// THEN
			require.NoError(t, err)
			if !tc.wantArchived {
				assert.Nil(t, archived)
				return
			}
			require.NotNil(t, archived)
			assert.Equal(t, guideID, archived.ID)
			for _, guide := range []*models.Guide{archived, fixture.stored(t, guideID)} {
				assert.Equal(t, models.StatusArchived, guide.Status)
				assert.NotNil(t, guide.ArchivedAt)
			}
		})
	}
}

func TestBunGuidesRepository_UnarchiveGuide(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name           string
		state          guideState
		wantUnarchived bool
	}{
		{name: "unarchives an archived guide", state: guideArchived, wantUnarchived: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "returns nil for deleted guide", state: guideTrashed},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "To Unarchive", tc.state)

			// WHEN
			unarchived, err := fixture.repo.Unarchive(context.Background(), guideID.String())

			// THEN
			require.NoError(t, err)
			if !tc.wantUnarchived {
				assert.Nil(t, unarchived)
				return
			}
			require.NotNil(t, unarchived)
			assert.Equal(t, guideID, unarchived.ID)
			for _, guide := range []*models.Guide{unarchived, fixture.stored(t, guideID)} {
				assert.Equal(t, models.StatusDraft, guide.Status)
				assert.Nil(t, guide.ArchivedAt)
				assert.NotNil(t, guide.RestoredAt)
			}
		})
	}
}

func TestBunGuidesRepository_UpdateDuration(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		state       guideState
		wantUpdated bool
	}{
		{name: "updates duration of a live guide", state: guideDraft, wantUpdated: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "returns nil for soft-deleted guide", state: guideTrashed},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "Timed", tc.state)

			// WHEN
			updated, err := fixture.repo.UpdateDuration(context.Background(), guideID.String(), 90)

			// THEN
			require.NoError(t, err)
			if !tc.wantUpdated {
				assert.Nil(t, updated)
				return
			}
			require.NotNil(t, updated)
			assert.Equal(t, guideID, updated.ID)
			assert.Equal(t, "Timed", updated.Title)
			assert.Equal(t, 90, updated.DurationSeconds)
			assert.Equal(t, 90, fixture.stored(t, guideID).DurationSeconds)
		})
	}
}

func TestBunGuidesRepository_PermanentlyDelete(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		state      guideState
		wantMarked bool
		wantFound  bool
	}{
		{name: "marks a soft-deleted guide for purge", state: guideTrashed, wantMarked: true, wantFound: true},
		{name: "returns a guide already marked for purge without reporting it as newly marked", state: guideMarkedForPurge, wantFound: true},
		{name: "returns nil for non-existent guide", state: guideMissing},
		{name: "returns nil for guide that is not soft-deleted", state: guideDraft},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			guideID := fixture.seedGuideIn(t, "", "To Purge", tc.state)

			// WHEN
			deleted, marked, err := fixture.repo.PermanentlyDelete(context.Background(), guideID.String())

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantMarked, marked)
			if !tc.wantFound {
				assert.Nil(t, deleted)
				return
			}
			require.NotNil(t, deleted)
			assert.Equal(t, guideID, deleted.ID)
			assert.NotNil(t, deleted.PurgeRequestedAt)
			assert.NotNil(t, deleted.DeletedAt)
		})
	}
}

type countedGuide struct {
	team                int
	inOtherOrganization bool
	byOtherUser         bool
	visibility          models.Visibility
	trashed             bool
}

func TestBunGuidesRepository_GetCountByOrganization(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		seeds     []countedGuide
		asViewer  bool
		wantCount int
	}{
		{name: "counts guides across all teams in organization", seeds: []countedGuide{{team: 0}, {team: 1}}, wantCount: 2},
		{name: "excludes guides from other organizations", seeds: []countedGuide{{}, {inOtherOrganization: true}}, wantCount: 1},
		{name: "excludes deleted guides", seeds: []countedGuide{{trashed: true}, {}}, wantCount: 1},
		{
			name: "respects accessibility filter for viewer",
			seeds: []countedGuide{
				{},
				{byOtherUser: true, visibility: models.VisibilityPrivate},
				{byOtherUser: true, visibility: models.VisibilityPublic},
			},
			asViewer:  true,
			wantCount: 2,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			orgID, teams := createOrgWithTeams(t, fixture.tx, 2)
			_, otherTeams := createOrgWithTeams(t, fixture.tx, 1)
			viewerID := insertTestUser(context.Background(), fixture.tx, t)
			otherID := insertTestUser(context.Background(), fixture.tx, t)
			for _, seed := range tc.seeds {
				teamID, ownerID := teams[seed.team], viewerID
				if seed.inOtherOrganization {
					teamID = otherTeams[0]
				}
				if seed.byOtherUser {
					ownerID = otherID
				}
				guide := seedGuideForTeam(t, fixture.tx, ownerID, "Counted", teamID)
				if seed.visibility != "" {
					fixture.setColumn(t, guide.ID, "visibility", seed.visibility)
				}
				if seed.trashed {
					softDeleteGuide(t, fixture.tx, guide.ID)
				}
			}
			parsedOrgID, err := uuid.Parse(orgID)
			require.NoError(t, err)
			filter := &types.GuideFilter{OrganizationID: &parsedOrgID}
			if tc.asViewer {
				filter.ViewerUserID = &viewerID
				filter.AccessibleOnly = true
			}

			// WHEN
			count, err := fixture.repo.GetCount(context.Background(), filter)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantCount, count)
		})
	}
}

// committedTeamFixture writes outside a transaction so that concurrent connections see the rows.
type committedTeamFixture struct {
	repo   *guides.BunGuidesRepository
	orgID  uuid.UUID
	teamID uuid.UUID
	userID string
}

func newCommittedTeamFixture(t *testing.T) *committedTeamFixture {
	t.Helper()

	ctx := context.Background()
	orgID := createTestOrganization(ctx, guidesDB, t)
	userID := insertTestUser(ctx, guidesDB, t)
	teamID := uuid.MustParse(insertTestTeam(ctx, guidesDB, t, orgID, "Concurrency Team", nil))
	t.Cleanup(func() {
		for _, step := range []struct {
			query string
			id    any
		}{
			{"DELETE FROM guides WHERE team_id = ?", teamID},
			{"DELETE FROM organization_teams WHERE id = ?", teamID},
			{"DELETE FROM organizations WHERE id = ?", orgID},
			{"DELETE FROM users WHERE id = ?", userID},
		} {
			_, err := guidesDB.NewRaw(step.query, step.id).Exec(ctx)
			assert.NoError(t, err)
		}
	})

	return &committedTeamFixture{repo: guides.NewBunGuidesRepository(guidesDB), orgID: uuid.MustParse(orgID), teamID: teamID, userID: userID}
}

// raceUnderOrganizationLock runs write concurrently, skipping it once the organization holds limit guides.
func (f *committedTeamFixture) raceUnderOrganizationLock(t *testing.T, workers, limit int, write func(context.Context, interfaces.GuidesRepository, int) error) int {
	t.Helper()

	var wg sync.WaitGroup
	written := make(chan bool, workers)
	errs := make(chan error, workers)
	for worker := range workers {
		wg.Go(func() {
			errs <- f.repo.Tx(context.Background(), func(ctx context.Context, txRepo interfaces.GuidesRepository) error {
				if err := txRepo.LockOrganizationForUpdate(ctx, f.teamID); err != nil {
					return err
				}
				count, err := txRepo.GetCount(ctx, &types.GuideFilter{OrganizationID: &f.orgID})
				if err != nil || count >= limit {
					return err
				}
				if err := write(ctx, txRepo, worker); err != nil {
					return err
				}
				written <- true
				return nil
			})
		})
	}
	wg.Wait()
	close(written)
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}

	return len(written)
}

func TestBunGuidesRepository_CreateConcurrent_OrgLock(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newCommittedTeamFixture(t)

	// WHEN
	created := fixture.raceUnderOrganizationLock(t, 5, 1, func(ctx context.Context, txRepo interfaces.GuidesRepository, _ int) error {
		_, err := txRepo.Create(ctx, &types.CreateGuideDTO{TeamID: fixture.teamID, CreatorID: &fixture.userID, Title: "Concurrent Guide"})
		return err
	})

	// THEN
	assert.Equal(t, 1, created, "organization row lock must serialize concurrent creates")
	count, err := fixture.repo.GetCount(context.Background(), &types.GuideFilter{OrganizationID: &fixture.orgID})
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestBunGuidesRepository_RestoreConcurrent_OrgLock(t *testing.T) {
	t.Parallel()

	// GIVEN
	const totalDeleted, limit = 5, 2
	fixture := newCommittedTeamFixture(t)
	guideIDs := make([]uuid.UUID, totalDeleted)
	for i := range guideIDs {
		guide := seedGuideForTeam(t, guidesDB, fixture.userID, "Concurrent Deleted Guide", fixture.teamID)
		softDeleteGuide(t, guidesDB, guide.ID)
		guideIDs[i] = guide.ID
	}

	// WHEN
	restored := fixture.raceUnderOrganizationLock(t, totalDeleted, limit, func(ctx context.Context, txRepo interfaces.GuidesRepository, worker int) error {
		_, err := txRepo.Restore(ctx, guideIDs[worker].String())
		return err
	})

	// THEN
	assert.Equal(t, limit, restored, "organization row lock must serialize concurrent restores")
	count, err := fixture.repo.GetCount(context.Background(), &types.GuideFilter{OrganizationID: &fixture.orgID})
	require.NoError(t, err)
	assert.Equal(t, limit, count)
}

func (f *guidesRepositoryFixture) createWithClientID(ctx context.Context, teamID uuid.UUID, creatorID, clientGuideID string) (*models.Guide, error) {
	return f.repo.Create(ctx, &types.CreateGuideDTO{TeamID: teamID, CreatorID: &creatorID, Title: "Recorded Guide", ClientGuideID: &clientGuideID})
}

func TestBunGuidesRepository_GetByClientID(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesRepositoryFixture(t)
	userID := insertTestUser(context.Background(), fixture.tx, t)
	teamID, _ := createTestOrgTeam(context.Background(), fixture.tx, t)
	clientGuideID := uuid.NewString()
	created, err := fixture.createWithClientID(context.Background(), teamID, userID, clientGuideID)
	require.NoError(t, err)

	// WHEN
	found, err := fixture.repo.GetByClientID(context.Background(), clientGuideID)

	// THEN
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, created.ID, found.ID)
	assert.Equal(t, &clientGuideID, found.ClientGuideID)
}

func TestBunGuidesRepository_Create_ClientGuideID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		sameCreator bool
		wantErr     error
	}{
		{name: "rejects a duplicate client id for the same creator", sameCreator: true, wantErr: constants.ErrDuplicateClientID},
		{name: "allows the same client id for another creator"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesRepositoryFixture(t)
			firstCreatorID := insertTestUser(context.Background(), fixture.tx, t)
			secondCreatorID := firstCreatorID
			if !tc.sameCreator {
				secondCreatorID = insertTestUser(context.Background(), fixture.tx, t)
			}
			teamID, _ := createTestOrgTeam(context.Background(), fixture.tx, t)
			clientGuideID := uuid.NewString()
			first, err := fixture.createWithClientID(context.Background(), teamID, firstCreatorID, clientGuideID)
			require.NoError(t, err)

			// WHEN
			second, err := fixture.createWithClientID(context.Background(), teamID, secondCreatorID, clientGuideID)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, second)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, second)
			assert.NotEqual(t, first.ID, second.ID, "the unique index is scoped to the creator")
			assert.Equal(t, &clientGuideID, second.ClientGuideID)
		})
	}
}
