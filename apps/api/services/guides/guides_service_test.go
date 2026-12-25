package guides_test

import (
	"context"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

func (f *guidesFixture) transition(operation string) func(context.Context, *authulamodels.Actor, string) (*models.Guide, error) {
	return map[string]func(context.Context, *authulamodels.Actor, string) (*models.Guide, error){
		"Publish":   f.service.Publish,
		"Unpublish": f.service.Unpublish,
		"Archive":   f.service.Archive,
		"Unarchive": f.service.Unarchive,
	}[operation]
}

func TestGuidesService_StatusTransition(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		operation string
		from      models.GuideStatus
		wantEvent events.HookEvent
	}{
		{name: "publishes a draft after recalculating its duration", operation: "Publish", from: models.StatusDraft, wantEvent: events.HookGuidePublished},
		{name: "unpublishes a published guide", operation: "Unpublish", from: models.StatusPublished, wantEvent: events.HookGuideUnpublished},
		{name: "archives a draft", operation: "Archive", from: models.StatusDraft, wantEvent: events.HookGuideArchived},
		{name: "archives a published guide", operation: "Archive", from: models.StatusPublished, wantEvent: events.HookGuideArchived},
		{name: "unarchives an archived guide", operation: "Unarchive", from: models.StatusArchived, wantEvent: events.HookGuideUnarchived},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			fixture.guide.Status = tc.from
			changed := &models.Guide{ID: fixture.guide.ID, TeamID: fixture.teamID, Title: "Changed"}
			fixture.expectGetByID(fixture.guide, nil)
			if tc.operation == "Publish" {
				fixture.expectDurationRecalculation([]*models.Step{{ID: uuid.New(), GuideID: fixture.guide.ID, Type: models.StepTypeInteraction}})
			}
			fixture.guides.On(tc.operation, mock.Anything, fixture.guide.ID.String()).Return(changed, nil).Once()

			// WHEN
			guide, err := fixture.transition(tc.operation)(context.Background(), fixture.actor, fixture.guide.ID.String())

			// THEN
			require.NoError(t, err)
			assert.Same(t, changed, guide)
			assert.Equal(t, []events.HookEvent{tc.wantEvent}, fixture.recorder.Names())
		})
	}
}

func TestGuidesService_StatusTransition_WrongStatus(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name           string
		operation      string
		from           models.GuideStatus
		wantErrMessage string
	}{
		{name: "cannot publish a published guide", operation: "Publish", from: models.StatusPublished, wantErrMessage: "only guides in draft status can be published"},
		{name: "cannot unpublish a draft", operation: "Unpublish", from: models.StatusDraft, wantErrMessage: "only guides in published status can be unpublished"},
		{name: "cannot unpublish an archived guide", operation: "Unpublish", from: models.StatusArchived, wantErrMessage: "only guides in published status can be unpublished"},
		{name: "cannot archive an archived guide", operation: "Archive", from: models.StatusArchived, wantErrMessage: "only guides in draft or published status can be archived"},
		{name: "cannot unarchive a draft", operation: "Unarchive", from: models.StatusDraft, wantErrMessage: "only guides in archived status can be unarchived"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			fixture.guide.Status = tc.from
			fixture.expectGetByID(fixture.guide, nil)

			// WHEN
			guide, err := fixture.transition(tc.operation)(context.Background(), fixture.actor, fixture.guide.ID.String())

			// THEN
			require.EqualError(t, err, tc.wantErrMessage)
			assert.Nil(t, guide)
			assert.Empty(t, fixture.recorder.Events())
		})
	}
}

func TestGuidesService_StatusTransition_Failure(t *testing.T) {
	t.Parallel()

	allowedFrom := map[string]models.GuideStatus{
		"Publish":   models.StatusDraft,
		"Unpublish": models.StatusPublished,
		"Archive":   models.StatusDraft,
		"Unarchive": models.StatusArchived,
	}

	for operation, from := range allowedFrom {
		testCases := []struct {
			name     string
			emptyID  bool
			missing  bool
			writeErr error
			wantErr  error
		}{
			{name: "rejects an empty guide id", emptyID: true, wantErr: constants.ErrInvalidGuideID},
			{name: "reports a missing guide", missing: true, wantErr: constants.ErrGuideNotFound},
			{name: "propagates a repository failure", writeErr: assert.AnError, wantErr: assert.AnError},
		}

		for _, tc := range testCases {
			t.Run(operation+" "+tc.name, func(t *testing.T) {
				t.Parallel()

				// GIVEN
				fixture := newGuidesFixture(t)
				fixture.guide.Status = from
				guideID := fixture.guide.ID.String()
				switch {
				case tc.emptyID:
					guideID = ""
				case tc.missing:
					fixture.expectGetByID(nil, nil)
				default:
					fixture.expectGetByID(fixture.guide, nil)
					if operation == "Publish" {
						fixture.expectDurationRecalculation([]*models.Step{})
					}
					fixture.guides.On(operation, mock.Anything, guideID).Return(nil, tc.writeErr).Once()
				}

				// WHEN
				guide, err := fixture.transition(operation)(context.Background(), fixture.actor, guideID)

				// THEN
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, guide)
				assert.Empty(t, fixture.recorder.Events())
			})
		}
	}
}

func TestGuidesService_Restore(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)
	fixture.guide.Status = models.StatusDeleted
	restored := &models.Guide{ID: fixture.guide.ID, TeamID: fixture.teamID, Status: models.StatusDraft}
	fixture.expectGetByID(fixture.guide, nil)
	fixture.expectLock(nil)
	fixture.expectGetByID(fixture.guide, nil)
	fixture.guides.On("Restore", mock.Anything, fixture.guide.ID.String()).Return(restored, nil).Once()

	// WHEN
	guide, err := fixture.service.Restore(context.Background(), fixture.actor, fixture.guide.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Same(t, restored, guide)
	assert.Equal(t, []events.HookEvent{events.HookGuideRestored}, fixture.recorder.Names())
}

func TestGuidesService_Restore_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name            string
		missingAtFirst  bool
		missingOnceLock bool
		lockErr         error
		restoreErr      error
		wantErr         error
	}{
		{name: "reports a missing guide", missingAtFirst: true, wantErr: constants.ErrGuideNotFound},
		{name: "propagates a lock failure", lockErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports a guide gone once the organization is locked", missingOnceLock: true, wantErr: constants.ErrGuideNotFound},
		{name: "reports a guide the repository cannot restore", wantErr: constants.ErrGuideNotFound},
		{name: "propagates a restore failure", restoreErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			switch {
			case tc.missingAtFirst:
				fixture.expectGetByID(nil, nil)
			case tc.lockErr != nil:
				fixture.expectGetByID(fixture.guide, nil)
				fixture.expectLock(tc.lockErr)
			case tc.missingOnceLock:
				fixture.expectGetByID(fixture.guide, nil)
				fixture.expectLock(nil)
				fixture.expectGetByID(nil, nil)
			default:
				fixture.expectGetByID(fixture.guide, nil)
				fixture.expectLock(nil)
				fixture.expectGetByID(fixture.guide, nil)
				fixture.guides.On("Restore", mock.Anything, fixture.guide.ID.String()).Return(nil, tc.restoreErr).Once()
			}

			// WHEN
			guide, err := fixture.service.Restore(context.Background(), fixture.actor, fixture.guide.ID.String())

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, guide)
			assert.Empty(t, fixture.recorder.Events())
		})
	}
}

func TestGuidesService_Restore_EmptyID(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)

	// WHEN
	guide, err := fixture.service.Restore(context.Background(), fixture.actor, "")

	// THEN
	require.ErrorIs(t, err, constants.ErrInvalidGuideID)
	assert.Nil(t, guide)
}

func TestGuidesService_Create(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		createErr error
		wantErr   error
	}{
		{name: "stores every requested field"},
		{name: "propagates a repository failure", createErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			request := &types.CreateGuideRequest{Title: "Test Guide", Description: new("A test description"), Metadata: map[string]any{"source": "extension"}}
			fixture.expectLock(nil)
			call := fixture.guides.On("Create", mock.Anything, &types.CreateGuideDTO{
				TeamID:      fixture.teamID,
				CreatorID:   new(fixture.actor.ID),
				Title:       request.Title,
				Description: request.Description,
				Metadata:    request.Metadata,
			}).Once()
			if tc.createErr != nil {
				call.Return(nil, tc.createErr)
			} else {
				call.Return(fixture.guide, nil)
			}

			// WHEN
			guide, err := fixture.service.Create(context.Background(), fixture.actor, testTeamID, request)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, guide)
				return
			}
			require.NoError(t, err)
			assert.Same(t, fixture.guide, guide)
		})
	}
}

func TestGuidesService_Create_InvalidTeam(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)

	// WHEN
	guide, err := fixture.service.Create(context.Background(), fixture.actor, "not-a-uuid", &types.CreateGuideRequest{Title: "Test Guide"})

	// THEN
	require.ErrorIs(t, err, constants.ErrTeamNotFound)
	assert.Nil(t, guide)
}

func TestGuidesService_Update(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)
	request := &types.UpdateGuideRequest{
		Title:       new("New title"),
		Description: new("New description"),
		Visibility:  new(models.VisibilityPrivate),
		Metadata:    map[string]any{"source": "extension"},
	}
	updated := &models.Guide{ID: fixture.guide.ID, TeamID: fixture.teamID, Title: *request.Title, Metadata: request.Metadata}
	fixture.expectGetByID(fixture.guide, nil)
	fixture.guides.On("Update", mock.Anything, &types.UpdateGuideDTO{
		ID:          fixture.guide.ID,
		TeamID:      fixture.teamID,
		Title:       request.Title,
		Description: request.Description,
		Visibility:  request.Visibility,
		Metadata:    request.Metadata,
	}).Return(updated, nil).Once()

	// WHEN
	guide, err := fixture.service.Update(context.Background(), fixture.actor, fixture.guide.ID.String(), request)

	// THEN
	require.NoError(t, err)
	assert.Same(t, updated, guide)
}

func TestGuidesService_Update_Rejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		guideID string
		wantErr error
	}{
		{name: "rejects an empty guide id", guideID: "", wantErr: constants.ErrInvalidGuideID},
		{name: "rejects a guide id that is not a uuid", guideID: "not-a-uuid", wantErr: constants.ErrInvalidGuideID},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)

			// WHEN
			guide, err := fixture.service.Update(context.Background(), fixture.actor, tc.guideID, &types.UpdateGuideRequest{})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, guide)
		})
	}
}

func TestGuidesService_GetAll(t *testing.T) {
	t.Parallel()

	teamID := uuid.MustParse(testTeamID)
	firstPage := func(filter types.GuideFilter) types.GuideFilter {
		filter.TeamID, filter.Limit = &teamID, 10
		return filter
	}

	testCases := []struct {
		name            string
		status          *string
		viewer          *string
		excludeArchived bool
		page            int
		limit           int
		sortBy          string
		sortDir         string
		wantFilter      types.GuideFilter
	}{
		{name: "lists every status when none is given", page: 1, limit: 10, wantFilter: firstPage(types.GuideFilter{})},
		{name: "filters drafts", status: new(models.StatusDraft.ToString()), page: 1, limit: 10, wantFilter: firstPage(types.GuideFilter{Status: new(models.StatusDraft)})},
		{name: "filters published guides", status: new(models.StatusPublished.ToString()), page: 1, limit: 10, wantFilter: firstPage(types.GuideFilter{Status: new(models.StatusPublished), PublishedOnly: true})},
		{name: "filters archived guides", status: new(models.StatusArchived.ToString()), page: 1, limit: 10, wantFilter: firstPage(types.GuideFilter{Status: new(models.StatusArchived), ArchivedOnly: true})},
		{name: "restricts a viewer to accessible guides", viewer: new("user-1"), excludeArchived: true, page: 1, limit: 10, wantFilter: firstPage(types.GuideFilter{ViewerUserID: new("user-1"), AccessibleOnly: true, ExcludeArchived: true})},
		{name: "defaults the page and limit", wantFilter: firstPage(types.GuideFilter{})},
		{name: "offsets later pages", page: 3, limit: 5, wantFilter: types.GuideFilter{TeamID: &teamID, Offset: 10, Limit: 5}},
		{name: "sorts descending by default", sortBy: string(types.GuideSortCreatedAt), wantFilter: firstPage(types.GuideFilter{SortBy: types.GuideSortCreatedAt, SortDesc: true})},
		{name: "sorts ascending on request", sortBy: string(types.GuideSortUpdatedAt), sortDir: "asc", wantFilter: firstPage(types.GuideFilter{SortBy: types.GuideSortUpdatedAt})},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			guides := []*models.Guide{fixture.guide}
			fixture.guides.On("GetAll", mock.Anything, &tc.wantFilter).Return(guides, 7, nil).Once()

			// WHEN
			result, total, err := fixture.service.GetAll(context.Background(), testTeamID, tc.status, tc.viewer, tc.excludeArchived, tc.page, tc.limit, tc.sortBy, tc.sortDir)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, guides, result)
			assert.Equal(t, 7, total)
		})
	}
}

func TestGuidesService_GetAll_Rejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name           string
		teamID         string
		status         *string
		sortBy         string
		wantErrMessage string
	}{
		{name: "rejects an invalid team id", teamID: "not-a-uuid", wantErrMessage: constants.ErrTeamNotFound.Error()},
		{name: "rejects an unknown status", teamID: testTeamID, status: new("some_invalid_status"), wantErrMessage: "invalid status: some_invalid_status"},
		{name: "rejects an unknown sort field", teamID: testTeamID, sortBy: "title", wantErrMessage: "invalid sort_by: title (must be created_at or updated_at)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)

			// WHEN
			result, total, err := fixture.service.GetAll(context.Background(), tc.teamID, tc.status, nil, false, 1, 10, tc.sortBy, "")

			// THEN
			require.EqualError(t, err, tc.wantErrMessage)
			assert.Nil(t, result)
			assert.Zero(t, total)
		})
	}
}

func TestGuidesService_GetAll_RepositoryFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)
	fixture.guides.On("GetAll", mock.Anything, &types.GuideFilter{TeamID: &fixture.teamID, Limit: 10}).
		Return(([]*models.Guide)(nil), 0, assert.AnError).Once()

	// WHEN
	result, total, err := fixture.service.GetAll(context.Background(), testTeamID, nil, nil, false, 1, 10, "", "")

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, result)
	assert.Zero(t, total)
}

func TestGuidesService_GetOrgCount(t *testing.T) {
	t.Parallel()

	orgID := uuid.New()

	testCases := []struct {
		name       string
		viewer     *string
		wantFilter types.GuideFilter
		count      int
		countErr   error
		wantErr    error
	}{
		{name: "counts the organization's guides", wantFilter: types.GuideFilter{OrganizationID: &orgID}, count: 5},
		{name: "restricts a viewer to accessible guides", viewer: new("user-1"), wantFilter: types.GuideFilter{OrganizationID: &orgID, ViewerUserID: new("user-1"), AccessibleOnly: true}, count: 3},
		{name: "propagates a repository failure", wantFilter: types.GuideFilter{OrganizationID: &orgID}, countErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			fixture.guides.On("GetCount", mock.Anything, &tc.wantFilter).Return(tc.count, tc.countErr).Once()

			// WHEN
			count, err := fixture.service.GetOrgCount(context.Background(), orgID.String(), tc.viewer)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.count, count)
		})
	}
}

func TestGuidesService_GetOrgCount_InvalidOrganization(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)

	// WHEN
	count, err := fixture.service.GetOrgCount(context.Background(), "not-a-uuid", nil)

	// THEN
	require.ErrorIs(t, err, constants.ErrOrganizationNotFound)
	assert.Zero(t, count)
}

func TestGuidesService_GetByID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		unfiltered bool
		status     models.GuideStatus
		wantErr    error
	}{
		{name: "returns a live guide", status: models.StatusDraft},
		{name: "hides a deleted guide", status: models.StatusDeleted, wantErr: constants.ErrGuideNotFound},
		{name: "returns a deleted guide when unfiltered", unfiltered: true, status: models.StatusDeleted},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			fixture.guide.Status = tc.status
			fixture.expectGetByID(fixture.guide, nil)
			get := fixture.service.GetByID
			if tc.unfiltered {
				get = fixture.service.GetByIDUnfiltered
			}

			// WHEN
			guide, err := get(context.Background(), fixture.guide.ID.String())

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			if tc.wantErr != nil {
				assert.Nil(t, guide)
				return
			}
			assert.Same(t, fixture.guide, guide)
		})
	}
}

func TestGuidesService_GetByID_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		unfiltered bool
		emptyID    bool
		repoErr    error
		wantErr    error
	}{
		{name: "rejects an empty id", emptyID: true, wantErr: constants.ErrInvalidGuideID},
		{name: "reports a missing guide", wantErr: constants.ErrGuideNotFound},
		{name: "propagates a repository failure", repoErr: assert.AnError, wantErr: assert.AnError},
		{name: "rejects an empty id when unfiltered", unfiltered: true, emptyID: true, wantErr: constants.ErrInvalidGuideID},
		{name: "reports a missing guide when unfiltered", unfiltered: true, wantErr: constants.ErrGuideNotFound},
		{name: "propagates a repository failure when unfiltered", unfiltered: true, repoErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			guideID := ""
			if !tc.emptyID {
				guideID = fixture.guide.ID.String()
				fixture.expectGetByID(nil, tc.repoErr)
			}
			get := fixture.service.GetByID
			if tc.unfiltered {
				get = fixture.service.GetByIDUnfiltered
			}

			// WHEN
			guide, err := get(context.Background(), guideID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, guide)
		})
	}
}

func TestGuidesService_GetCount(t *testing.T) {
	t.Parallel()

	teamID := uuid.MustParse(testTeamID)

	testCases := []struct {
		name       string
		viewer     *string
		wantFilter types.GuideFilter
		count      int
		countErr   error
		wantErr    error
	}{
		{name: "counts the team's guides", wantFilter: types.GuideFilter{TeamID: &teamID}, count: 5},
		{name: "restricts a viewer to accessible guides", viewer: new("user-1"), wantFilter: types.GuideFilter{TeamID: &teamID, ViewerUserID: new("user-1"), AccessibleOnly: true}, count: 3},
		{name: "propagates a repository failure", wantFilter: types.GuideFilter{TeamID: &teamID}, countErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			fixture.guides.On("GetCount", mock.Anything, &tc.wantFilter).Return(tc.count, tc.countErr).Once()

			// WHEN
			count, err := fixture.service.GetCount(context.Background(), testTeamID, tc.viewer)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.count, count)
		})
	}
}

func TestGuidesService_GetCount_InvalidTeam(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newGuidesFixture(t)

	// WHEN
	count, err := fixture.service.GetCount(context.Background(), "not-a-uuid", nil)

	// THEN
	require.ErrorIs(t, err, constants.ErrTeamNotFound)
	assert.Zero(t, count)
}

func TestGuidesService_Delete_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		emptyID   bool
		missing   bool
		lookupErr error
		deleteErr error
		wantErr   error
	}{
		{name: "rejects an empty id", emptyID: true, wantErr: constants.ErrInvalidGuideID},
		{name: "reports a missing guide", missing: true, wantErr: constants.ErrGuideNotFound},
		{name: "propagates a lookup failure", lookupErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a repository failure", deleteErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports a guide that was already deleted", wantErr: constants.ErrGuideNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			guideID := ""
			if !tc.emptyID {
				guideID = fixture.guide.ID.String()
				if tc.missing || tc.lookupErr != nil {
					fixture.expectGetByID(nil, tc.lookupErr)
				} else {
					fixture.expectGetByID(fixture.guide, nil)
					fixture.guides.On("Delete", mock.Anything, guideID).Return(nil, tc.deleteErr).Once()
				}
			}

			// WHEN
			deleted, err := fixture.service.Delete(context.Background(), fixture.actor, guideID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, deleted)
			assert.Empty(t, fixture.recorder.Events())
		})
	}
}
