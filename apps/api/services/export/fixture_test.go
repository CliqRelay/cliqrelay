package export

import (
	"testing"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
)

type exportFixture struct {
	service *ExportService
	exports *tests.MockGuideExportsRepository
	guides  *tests.MockGuidesRepository
	steps   *tests.MockStepsRepository
	storage *tests.MockStorageService
	guide   *models.Guide
	export  *models.GuideExport
}

func newExportFixture(t *testing.T) *exportFixture {
	t.Helper()

	return newExportFixtureWith(t, nil, nil)
}

func newExportFixtureWith(t *testing.T, redisClient *redis.Client, hooks *interfaces.GuideExportHooks) *exportFixture {
	t.Helper()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Getting started", Description: new("A guide"), DurationSeconds: 90}
	fixture := &exportFixture{
		exports: new(tests.MockGuideExportsRepository),
		guides:  new(tests.MockGuidesRepository),
		steps:   new(tests.MockStepsRepository),
		storage: new(tests.MockStorageService),
		guide:   guide,
		export:  &models.GuideExport{ID: uuid.New(), GuideID: guide.ID, UserID: "user-1", Format: models.ExportGuideFormatPDF},
	}
	fixture.service = NewExportService(fixture.exports, fixture.guides, fixture.steps, fixture.storage, nil, redisClient, "bucket", hooks)
	t.Cleanup(func() {
		fixture.exports.AssertExpectations(t)
		fixture.guides.AssertExpectations(t)
		fixture.steps.AssertExpectations(t)
		fixture.storage.AssertExpectations(t)
	})

	return fixture
}

func (f *exportFixture) expectStatus(status models.ExportStatus, errMsg any) {
	f.exports.On("UpdateStatus", mock.Anything, f.export.ID, status, "", errMsg).Return(f.export, nil).Once()
}

func (f *exportFixture) expectGuide(guide *models.Guide, err error) {
	f.guides.On("GetByID", mock.Anything, f.guide.ID.String()).Return(guide, err).Once()
}

func (f *exportFixture) expectSteps(steps []*models.Step, err error) {
	f.steps.On("GetByGuideID", mock.Anything, f.guide.ID.String()).Return(steps, err).Once()
}
