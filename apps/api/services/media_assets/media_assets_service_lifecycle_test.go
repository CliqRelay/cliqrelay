package media_assets_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestMediaAssetsService_Mutations_EmitParentIdentifiers(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		operation string
		wantName  events.HookEvent
	}{
		{name: "emits the created asset", operation: "Create", wantName: events.HookMediaAssetCreated},
		{name: "emits the updated asset", operation: "Update", wantName: events.HookMediaAssetUpdated},
		{name: "emits the deleted identifiers", operation: "Delete", wantName: events.HookMediaAssetDeleted},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			recorder := &tests.HookRecorder{}
			fixture := newMediaAssetsFixtureWith(t, tests.NewTestRedisClient(t), recorder.MediaAssetHooks())
			assetID := fixture.asset.ID.String()
			var wantPayload any = types.MediaAssetEvent{
				MediaAsset: types.MediaAssetSnapshot{ID: fixture.asset.ID, StepID: fixture.step.ID, StoragePath: fixture.asset.StoragePath},
				Step:       types.StepRef{ID: fixture.step.ID},
				Guide:      types.GuideRef{ID: fixture.guide.ID, Title: fixture.guide.Title},
			}
			fixture.expectGetStep(fixture.step, nil)
			fixture.guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil).Once()
			switch tc.operation {
			case "Create":
				fixture.assets.On("Create", mock.Anything, &types.CreateMediaAssetDTO{StepID: fixture.step.ID, StoragePath: fixture.uploadPath()}).Return(fixture.asset, nil).Once()
			case "Update":
				fixture.expectGetAsset(fixture.asset, nil)
				fixture.assets.On("Update", mock.Anything, &types.UpdateMediaAssetDTO{ID: fixture.asset.ID, AltText: new("alt")}).Return(fixture.asset, nil).Once()
			case "Delete":
				fixture.expectGetAsset(fixture.asset, nil)
				fixture.assets.On("Delete", mock.Anything, assetID).Return(fixture.asset, nil).Once()
				wantPayload = types.MediaAssetDeletedEvent{MediaAssetID: fixture.asset.ID, StepID: fixture.step.ID, GuideID: fixture.guide.ID, TeamID: fixture.guide.TeamID}
			}

			// WHEN
			var err error
			switch tc.operation {
			case "Create":
				_, err = fixture.service.Create(context.Background(), fixture.actor, &types.CreateMediaAssetRequest{StepID: fixture.step.ID, StoragePath: fixture.uploadPath()})
			case "Update":
				_, err = fixture.service.Update(context.Background(), fixture.actor, assetID, &types.UpdateMediaAssetRequest{AltText: new("alt")})
			case "Delete":
				_, err = fixture.service.Delete(context.Background(), fixture.actor, assetID)
			}

			// THEN
			require.NoError(t, err)
			assert.Equal(t, []tests.HookEvent{{
				Name:    tc.wantName,
				Change:  types.ChangeContext{ActorID: fixture.actor.ID, TeamID: fixture.guide.TeamID},
				Payload: wantPayload,
			}}, recorder.Events())
		})
	}
}
