package export

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/models"
)

func TestExportService_GeneratePDF(t *testing.T) {
	t.Parallel()
	requireTypst(t)

	// GIVEN
	fixture := newExportFixture(t)
	storagePath := "exports/guides/" + fixture.guide.ID.String() + "/" + fixture.export.ID.String() + ".pdf"
	fixture.expectStatus(models.ExportStatusProcessing, "")
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectSteps([]*models.Step{}, nil)
	fixture.storage.On("PutObject", mock.Anything, "bucket", storagePath, mock.AnythingOfType("*bytes.Reader"), "application/pdf").Return(nil).Once()
	fixture.exports.On("UpdateStatus", mock.Anything, fixture.export.ID, models.ExportStatusCompleted, storagePath, "").Return(nil, nil).Once()

	// WHEN
	err := fixture.service.GeneratePDF(context.Background(), fixture.export.ID, fixture.guide.ID)

	// THEN
	require.NoError(t, err)
}

func TestExportService_GeneratePDF_ExportNoLongerProcessable(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExportFixture(t)
	fixture.exports.On("UpdateStatus", mock.Anything, fixture.export.ID, models.ExportStatusProcessing, "", "").Return(nil, nil).Once()

	// WHEN
	err := fixture.service.GeneratePDF(context.Background(), fixture.export.ID, fixture.guide.ID)

	// THEN
	require.NoError(t, err)
}

func TestExportService_GeneratePDF_LookupFails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		guideMissing bool
		guideErr     error
		stepsErr     error
		wantErr      string
	}{
		{name: "marks the export failed when the guide is missing", guideMissing: true, wantErr: "guide not found"},
		{name: "marks the export failed when the guide cannot be fetched", guideErr: assert.AnError, wantErr: "fetch guide: " + assert.AnError.Error()},
		{name: "marks the export failed when the steps cannot be fetched", stepsErr: assert.AnError, wantErr: "fetch steps: " + assert.AnError.Error()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newExportFixture(t)
			fixture.expectStatus(models.ExportStatusProcessing, "")
			guide := fixture.guide
			if tc.guideMissing || tc.guideErr != nil {
				guide = nil
			}
			fixture.expectGuide(guide, tc.guideErr)
			if tc.stepsErr != nil {
				fixture.expectSteps([]*models.Step{}, tc.stepsErr)
			}
			fixture.expectStatus(models.ExportStatusFailed, tc.wantErr)

			// WHEN
			err := fixture.service.GeneratePDF(context.Background(), fixture.export.ID, fixture.guide.ID)

			// THEN
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func TestExportService_GeneratePDF_RenderingFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExportFixture(t)
	steps := []*models.Step{{
		ID:          uuid.New(),
		Type:        models.StepTypeInteraction,
		Action:      new(models.StepActionClick),
		MediaAssets: []*models.MediaAsset{{StoragePath: "uploads/shot.png"}},
	}}
	fixture.expectStatus(models.ExportStatusProcessing, "")
	fixture.expectGuide(fixture.guide, nil)
	fixture.expectSteps(steps, nil)
	fixture.storage.On("GetObject", mock.Anything, "bucket", "uploads/shot.png").
		Return(io.NopCloser(bytes.NewReader(nil)), assert.AnError).
		Once()
	fixture.expectStatus(models.ExportStatusFailed, mock.MatchedBy(func(message string) bool {
		return strings.HasPrefix(message, "generate PDF: ")
	}))

	// WHEN
	err := fixture.service.GeneratePDF(context.Background(), fixture.export.ID, fixture.guide.ID)

	// THEN
	require.ErrorIs(t, err, assert.AnError)
	assert.ErrorContains(t, err, "generate PDF")
}
