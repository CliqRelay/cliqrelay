package starred_guides_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	starredguidesservice "github.com/CliqRelay/cliqrelay/services/starred_guides"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

type starredGuidesFixture struct {
	service *starredguidesservice.StarredGuidesService
	starred *tests.MockStarredGuidesRepository
	guides  *tests.MockGuidesRepository
	guide   *models.Guide
}

func newStarredGuidesFixture(t *testing.T) *starredGuidesFixture {
	t.Helper()

	fixture := &starredGuidesFixture{
		starred: new(tests.MockStarredGuidesRepository),
		guides:  new(tests.MockGuidesRepository),
		guide:   &models.Guide{ID: uuid.New()},
	}
	fixture.service = starredguidesservice.NewStarredGuidesService(fixture.starred, fixture.guides)
	t.Cleanup(func() {
		fixture.starred.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
	})

	return fixture
}

func (f *starredGuidesFixture) expectGuide(guide *models.Guide, err error) {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(guide, err).Once()
}

func (f *starredGuidesFixture) write(operation string) func(context.Context, string, string) error {
	if operation == "Unstar" {
		return f.service.Unstar
	}
	return f.service.Star
}

func TestStarredGuidesService_Writes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		operation string
		writeErr  error
		wantErr   error
	}{
		{name: "stars the guide", operation: "Star"},
		{name: "unstars the guide", operation: "Unstar"},
		{name: "propagates a star failure", operation: "Star", writeErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates an unstar failure", operation: "Unstar", writeErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStarredGuidesFixture(t)
			fixture.expectGuide(fixture.guide, nil)
			fixture.starred.On(tc.operation, mock.Anything, "user-1", fixture.guide.ID).Return(tc.writeErr).Once()

			// WHEN
			err := fixture.write(tc.operation)(context.Background(), "user-1", fixture.guide.ID.String())

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestStarredGuidesService_Writes_Rejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		operation string
		guideID   string
		lookupErr error
		wantErr   error
	}{
		{name: "does not star an empty id", operation: "Star", guideID: " ", wantErr: constants.ErrInvalidGuideID},
		{name: "does not star a malformed id", operation: "Star", guideID: "not-a-uuid", wantErr: constants.ErrInvalidGuideID},
		{name: "does not star a missing guide", operation: "Star", wantErr: constants.ErrGuideNotFound},
		{name: "does not star when the lookup fails", operation: "Star", lookupErr: assert.AnError, wantErr: assert.AnError},
		{name: "does not unstar an empty id", operation: "Unstar", guideID: " ", wantErr: constants.ErrInvalidGuideID},
		{name: "does not unstar a malformed id", operation: "Unstar", guideID: "not-a-uuid", wantErr: constants.ErrInvalidGuideID},
		{name: "does not unstar a missing guide", operation: "Unstar", wantErr: constants.ErrGuideNotFound},
		{name: "does not unstar when the lookup fails", operation: "Unstar", lookupErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStarredGuidesFixture(t)
			guideID := tc.guideID
			if guideID == "" {
				guideID = fixture.guide.ID.String()
				fixture.expectGuide(nil, tc.lookupErr)
			}

			// WHEN
			err := fixture.write(tc.operation)(context.Background(), "user-1", guideID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestStarredGuidesService_GetStarredGuides(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStarredGuidesFixture(t)
	filter := &types.GuideFilter{Limit: 10}
	rows := []*types.GuideWithStarred{
		{Guide: models.Guide{ID: uuid.New()}, CrID: new("creator-1"), CrName: "Ada", CrEmail: "ada@example.test"},
		{Guide: models.Guide{ID: uuid.New()}},
	}
	fixture.starred.On("GetAll", mock.Anything, filter).Return(rows, 7, nil).Once()

	// WHEN
	guides, total, err := fixture.service.GetStarredGuides(context.Background(), filter)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, 7, total)
	assert.Equal(t, []*models.Guide{
		{ID: rows[0].ID, IsStarred: true, Creator: &models.GuideCreator{ID: "creator-1", Name: "Ada", Email: "ada@example.test"}},
		{ID: rows[1].ID, IsStarred: true},
	}, guides)
}

func TestStarredGuidesService_GetStarredGuides_RepositoryFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStarredGuidesFixture(t)
	filter := &types.GuideFilter{}
	fixture.starred.On("GetAll", mock.Anything, filter).Return(nil, 0, assert.AnError).Once()

	// WHEN
	guides, total, err := fixture.service.GetStarredGuides(context.Background(), filter)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, guides)
	assert.Zero(t, total)
}
