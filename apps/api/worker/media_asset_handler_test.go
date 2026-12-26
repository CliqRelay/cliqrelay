package worker_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/worker"
)

func TestHandleMediaAssetsEvent_Deleted(t *testing.T) {
	t.Parallel()

	const storagePath = "uploads/guides/g/steps/s/1.webp"

	cases := []struct {
		name        string
		referenced  []string
		lookupErr   error
		wantDeleted bool
		wantErr     error
	}{
		{name: "deletes an unreferenced object", referenced: []string{}, wantDeleted: true},
		{name: "keeps an object that a media asset references again", referenced: []string{storagePath}},
		{name: "retries when the reference lookup fails", lookupErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			storage := new(tests.MockStorageService)
			media := new(tests.MockMediaAssetsRepository)
			media.On("ExistingStoragePaths", mock.Anything, []string{storagePath}).Return(tc.referenced, tc.lookupErr).Once()
			if tc.wantDeleted {
				storage.On("DeleteObject", mock.Anything, "bucket", storagePath).Return(nil).Once()
			}
			t.Cleanup(func() {
				storage.AssertExpectations(t)
				media.AssertExpectations(t)
			})
			event, err := events.NewEvent(events.EventTypeMediaAssetDeleted, &events.MediaAssetDeletePayload{
				StepID:      uuid.NewString(),
				StoragePath: storagePath,
			})
			require.NoError(t, err)
			payload, err := event.Marshal()
			require.NoError(t, err)

			// WHEN
			err = worker.HandleMediaAssetsEvent(storage, media, "bucket")(context.Background(), "1-0", payload)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}
