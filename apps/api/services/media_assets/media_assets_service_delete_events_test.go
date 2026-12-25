package media_assets_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/tests"
)

func TestMediaAssetsService_Delete_PublishesEvent(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newMediaAssetsFixture(t)
	fixture.expectGetAsset(fixture.asset, nil)
	fixture.assets.On("Delete", mock.Anything, fixture.asset.ID.String()).Return(fixture.asset, nil).Once()

	// WHEN
	deleted, err := fixture.service.Delete(context.Background(), fixture.actor, fixture.asset.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Same(t, fixture.asset, deleted)
	assert.Equal(t, []events.MediaAssetDeletePayload{{StepID: fixture.step.ID.String(), StoragePath: fixture.asset.StoragePath}}, fixture.queuedDeletes(t))
}

func TestMediaAssetsService_Delete_SucceedsWhenPublishingFails(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newMediaAssetsFixtureWith(t, tests.NewUnreachableRedis(t), nil)
	fixture.expectGetAsset(fixture.asset, nil)
	fixture.assets.On("Delete", mock.Anything, fixture.asset.ID.String()).Return(fixture.asset, nil).Once()

	// WHEN
	deleted, err := fixture.service.Delete(context.Background(), fixture.actor, fixture.asset.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Same(t, fixture.asset, deleted)
}

func TestMediaAssetsService_Delete_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		id        string
		missing   bool
		lookupErr error
		deleteErr error
		wantErr   error
	}{
		{name: "rejects a blank id", id: " ", wantErr: constants.ErrInvalidMediaAssetID},
		{name: "rejects an id that is not a uuid", id: "not-a-uuid", wantErr: constants.ErrInvalidMediaAssetID},
		{name: "reports a missing media asset", missing: true, wantErr: constants.ErrMediaAssetNotFound},
		{name: "propagates a lookup failure", lookupErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a repository failure", deleteErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports a media asset removed before the delete", wantErr: constants.ErrMediaAssetNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newMediaAssetsFixture(t)
			mediaAssetID := tc.id
			if mediaAssetID == "" {
				mediaAssetID = fixture.asset.ID.String()
				if tc.missing || tc.lookupErr != nil {
					fixture.expectGetAsset(nil, tc.lookupErr)
				} else {
					fixture.expectGetAsset(fixture.asset, nil)
					fixture.assets.On("Delete", mock.Anything, mediaAssetID).Return(nil, tc.deleteErr).Once()
				}
			}

			// WHEN
			deleted, err := fixture.service.Delete(context.Background(), fixture.actor, mediaAssetID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, deleted)
			assert.Empty(t, fixture.queuedDeletes(t))
		})
	}
}
