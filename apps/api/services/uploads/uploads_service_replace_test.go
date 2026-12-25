package uploads_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestUploadsService_ReplaceUpload(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		existing   string
		wantQueued string
	}{
		{name: "replaces the asset and queues the old file for deletion", existing: "100", wantQueued: "100"},
		{name: "creates the asset when the step has none"},
		{name: "queues nothing when the same file is uploaded again", existing: "200"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadsFixture(t)
			request := fixture.replaceRequest()
			removed := []*models.MediaAsset{}
			if tc.existing != "" {
				removed = append(removed, fixture.asset(fixture.storagePath(tc.existing)))
			}
			created := fixture.asset(request.StoragePath)
			fixture.expectGetStep(fixture.step, nil)
			fixture.expectReplacement(request, removed, created, nil)
			fixture.expectPresignGet(request.StoragePath, nil)

			// WHEN
			response, err := fixture.service.ReplaceUpload(context.Background(), fixture.actor, request)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, &types.ReplaceUploadResponse{URL: "https://cdn/asset", StoragePath: request.StoragePath, MediaAsset: created}, response)
			assert.Equal(t, new("https://cdn/asset"), response.MediaAsset.URL)
			var wantQueued []events.MediaAssetDeletePayload
			if tc.wantQueued != "" {
				wantQueued = []events.MediaAssetDeletePayload{{StepID: request.StepID, StoragePath: fixture.storagePath(tc.wantQueued)}}
			}
			assert.Equal(t, wantQueued, fixture.queuedDeletes(t))
		})
	}
}

func TestUploadsService_ReplaceUpload_MissingIdentifiers(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		request types.ReplaceUploadDTO
		wantErr error
	}{
		{name: "rejects an empty step id", request: types.ReplaceUploadDTO{StoragePath: "path"}, wantErr: constants.ErrInvalidStepID},
		{name: "rejects a step id that is not a uuid", request: types.ReplaceUploadDTO{StepID: "not-a-uuid", StoragePath: "path"}, wantErr: constants.ErrInvalidStepID},
		{name: "rejects an empty storage path", request: types.ReplaceUploadDTO{StepID: uuid.NewString()}, wantErr: constants.ErrInvalidStoragePath},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadsFixture(t)

			// WHEN
			response, err := fixture.service.ReplaceUpload(context.Background(), fixture.actor, &tc.request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, response)
		})
	}
}

func TestUploadsService_ReplaceUpload_InvalidUpload(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		stepMissing bool
		storagePath string
		noMimeType  bool
		mimeType    string
		noFileSize  bool
		fileSize    *int
		wantErr     error
	}{
		{name: "reports a missing step", stepMissing: true, wantErr: constants.ErrStepNotFound},
		{name: "rejects a path outside the step prefix", storagePath: "uploads/guides/other/steps/other/1.webp", wantErr: constants.ErrInvalidStoragePath},
		{name: "rejects a missing mime type", noMimeType: true, wantErr: constants.ErrInvalidContentType},
		{name: "rejects a mime type other than webp", mimeType: "image/png", wantErr: constants.ErrInvalidContentType},
		{name: "rejects a missing file size", noFileSize: true, wantErr: constants.ErrInvalidFileSize},
		{name: "rejects an empty file", fileSize: new(0), wantErr: constants.ErrInvalidFileSize},
		{name: "rejects a file over the size cap", fileSize: new(constants.StepUploadMaxBytes + 1), wantErr: constants.ErrInvalidFileSize},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadsFixture(t)
			request := fixture.replaceRequest()
			if tc.storagePath != "" {
				request.StoragePath = tc.storagePath
			}
			if tc.mimeType != "" {
				request.MimeType = &tc.mimeType
			}
			if tc.noMimeType {
				request.MimeType = nil
			}
			if tc.fileSize != nil {
				request.FileSize = tc.fileSize
			}
			if tc.noFileSize {
				request.FileSize = nil
			}
			step := fixture.step
			if tc.stepMissing {
				step = nil
			}
			fixture.expectGetStep(step, nil)

			// WHEN
			response, err := fixture.service.ReplaceUpload(context.Background(), fixture.actor, request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, response)
		})
	}
}

func TestUploadsService_ReplaceUpload_TransactionFails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		lockErr   error
		deleteErr error
		createErr error
		wantErr   error
	}{
		{name: "reports a step removed before the lock", lockErr: constants.ErrStepNotFound, wantErr: constants.ErrStepNotFound},
		{name: "does not create when the old asset cannot be deleted", deleteErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a create failure", createErr: assert.AnError, wantErr: assert.AnError},
		{name: "surfaces a storage path held by another step", createErr: constants.ErrStoragePathInUse, wantErr: constants.ErrStoragePathInUse},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newUploadsFixture(t)
			request := fixture.replaceRequest()
			removed := []*models.MediaAsset{fixture.asset(fixture.storagePath("100"))}
			fixture.expectGetStep(fixture.step, nil)
			switch {
			case tc.lockErr != nil:
				fixture.media.On("LockStepForUpdate", mock.Anything, fixture.step.ID).Return(tc.lockErr).Once()
			case tc.deleteErr != nil:
				fixture.media.On("LockStepForUpdate", mock.Anything, fixture.step.ID).Return(nil).Once()
				fixture.media.On("DeleteByStepID", mock.Anything, request.StepID).Return(nil, tc.deleteErr).Once()
			default:
				fixture.expectReplacement(request, removed, nil, tc.createErr)
			}

			// WHEN
			response, err := fixture.service.ReplaceUpload(context.Background(), fixture.actor, request)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, response)
			assert.Empty(t, fixture.queuedDeletes(t))
		})
	}
}

func TestUploadsService_ReplaceUpload_SucceedsWhenPublishingFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newUploadsFixtureWith(t, tests.NewUnreachableRedis(t), nil)
	request := fixture.replaceRequest()
	fixture.expectGetStep(fixture.step, nil)
	fixture.expectReplacement(request, []*models.MediaAsset{fixture.asset(fixture.storagePath("100"))}, fixture.asset(request.StoragePath), nil)
	fixture.expectPresignGet(request.StoragePath, nil)

	// WHEN
	response, err := fixture.service.ReplaceUpload(context.Background(), fixture.actor, request)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, request.StoragePath, response.StoragePath)
}
