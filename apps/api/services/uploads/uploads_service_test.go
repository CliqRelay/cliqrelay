package uploads_test

import (
	"context"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
)

func (f *uploadsFixture) uploadKey() any {
	pattern := regexp.MustCompile(`^uploads/guides/` + f.guide.ID.String() + `/steps/` + f.step.ID.String() + `/\d+\.webp$`)
	return mock.MatchedBy(pattern.MatchString)
}

func TestUploadsService_GeneratePresignedPutURL(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newUploadsFixture(t)
	fixture.expectGetStep(fixture.step, nil)
	var presignedKey string
	fixture.presign.On("PutURL", mock.Anything, "test-bucket", fixture.uploadKey(), constants.StepUploadContentType).
		Run(func(args mock.Arguments) { presignedKey = args.String(2) }).
		Return("https://test-bucket.s3.amazonaws.com/upload", nil).
		Once()

	// WHEN
	result, err := fixture.service.GeneratePresignedPutURL(context.Background(), fixture.guide.ID.String(), fixture.step.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Equal(t, "https://test-bucket.s3.amazonaws.com/upload", result.URL)
	assert.Equal(t, presignedKey, result.StoragePath)
}

func TestUploadsService_GeneratePresignedPutURL_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		emptyGuideID bool
		emptyStepID  bool
		stepMissing  bool
		stepErr      error
		presignErr   error
		wantErr      error
	}{
		{name: "rejects an empty guide id", emptyGuideID: true, wantErr: constants.ErrInvalidGuideID},
		{name: "rejects an empty step id", emptyStepID: true, wantErr: constants.ErrInvalidStepID},
		{name: "reports a missing step", stepMissing: true, wantErr: constants.ErrStepNotFound},
		{name: "propagates a step lookup failure", stepErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a presign failure", presignErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadsFixture(t)
			guideID, stepID := fixture.guide.ID.String(), fixture.step.ID.String()
			switch {
			case tc.emptyGuideID:
				guideID = ""
			case tc.emptyStepID:
				stepID = ""
			case tc.stepMissing || tc.stepErr != nil:
				fixture.expectGetStep(nil, tc.stepErr)
			default:
				fixture.expectGetStep(fixture.step, nil)
				fixture.presign.On("PutURL", mock.Anything, "test-bucket", fixture.uploadKey(), constants.StepUploadContentType).Return("", tc.presignErr).Once()
			}

			// WHEN
			result, err := fixture.service.GeneratePresignedPutURL(context.Background(), guideID, stepID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, result)
		})
	}
}
