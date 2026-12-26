package purge_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/services/purge"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/utils"
)

const purgeBucket = "bucket"

type purgeServiceFixture struct {
	service *purge.PurgeService
	guides  *tests.MockGuidesRepository
	storage *tests.MockStorageService
	guide   *models.Guide
}

func newPurgeServiceFixture(t *testing.T) *purgeServiceFixture {
	t.Helper()

	fixture := &purgeServiceFixture{
		guides:  new(tests.MockGuidesRepository),
		storage: new(tests.MockStorageService),
		guide:   &models.Guide{ID: uuid.New(), DeletedAt: new(time.Now())},
	}
	fixture.service = purge.NewPurgeService(fixture.guides, fixture.storage, purgeBucket)
	t.Cleanup(func() {
		fixture.guides.AssertExpectations(t)
		fixture.storage.AssertExpectations(t)
	})

	return fixture
}

func (f *purgeServiceFixture) expectEligible() *mock.Call {
	return f.guides.On("GetPendingPurge", mock.Anything).Return([]uuid.UUID{f.guide.ID}, nil).Once()
}

func (f *purgeServiceFixture) expectMark(marked *models.Guide, err error) *mock.Call {
	return f.guides.On("PermanentlyDelete", mock.Anything, f.guide.ID.String()).Return(marked, marked != nil, err).Once()
}

func TestPurgeService_PurgeGuide_MarksTheGuideBeforeDeletingFiles(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newPurgeServiceFixture(t)
	fixture.expectEligible()
	mark := fixture.expectMark(fixture.guide, nil)
	guideID := fixture.guide.ID.String()
	fixture.storage.On("DeleteObjectsByPrefix", mock.Anything, purgeBucket, utils.GuideUploadsPrefix(guideID)).Return(nil).NotBefore(mark).Once()
	fixture.storage.On("DeleteObjectsByPrefix", mock.Anything, purgeBucket, utils.GuideExportsPrefix(guideID)).Return(nil).NotBefore(mark).Once()
	fixture.guides.On("HardDelete", mock.Anything, guideID).Return(nil).Once()

	// WHEN
	err := fixture.service.PurgeGuide(context.Background(), guideID)

	// THEN
	require.NoError(t, err)
}

func TestPurgeService_PurgeGuide_KeepsTheGuideAndItsFiles(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		markErr error
		wantErr error
	}{
		{name: "when the guide was restored after the eligibility check"},
		{name: "when the guide cannot be marked", markErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newPurgeServiceFixture(t)
			fixture.expectEligible()
			fixture.expectMark(nil, tc.markErr)

			// WHEN
			err := fixture.service.PurgeGuide(context.Background(), fixture.guide.ID.String())

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}
