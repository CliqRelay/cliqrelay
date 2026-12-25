package media_assets_test

import (
	"context"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/events"
	"github.com/CliqRelay/cliqrelay/models"
	mediaassetsservice "github.com/CliqRelay/cliqrelay/services/media_assets"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestMediaAssetsService_Mutations_EmitParentIdentifiers(t *testing.T) {
	t.Parallel()

	guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New(), Title: "Guide"}
	step := &models.Step{ID: uuid.New(), GuideID: guide.ID}
	asset := &models.MediaAsset{ID: uuid.New(), StepID: step.ID, StoragePath: "uploads/1.webp", Thumbnail: new("data:image/webp;base64,AA==")}
	actor := &authulamodels.Actor{ID: "user-1"}
	changed := types.MediaAssetEvent{
		MediaAsset: types.MediaAssetSnapshot{ID: asset.ID, StepID: step.ID, StoragePath: asset.StoragePath},
		Step:       types.StepRef{ID: step.ID},
		Guide:      types.GuideRef{ID: guide.ID, Title: guide.Title},
	}

	cases := []struct {
		name  string
		setup func(*tests.MockMediaAssetsRepository)
		act   func(*mediaassetsservice.MediaAssetsService) error
		want  tests.HookEvent
	}{
		{
			name: "create",
			setup: func(repo *tests.MockMediaAssetsRepository) {
				repo.On("Create", mock.Anything, mock.Anything).Return(asset, nil).Once()
			},
			act: func(svc *mediaassetsservice.MediaAssetsService) error {
				_, err := svc.Create(context.Background(), actor, &types.CreateMediaAssetRequest{StepID: step.ID})
				return err
			},
			want: tests.HookEvent{Name: events.HookMediaAssetCreated, Payload: changed},
		},
		{
			name: "update",
			setup: func(repo *tests.MockMediaAssetsRepository) {
				repo.On("GetByID", mock.Anything, asset.ID.String()).Return(asset, nil).Once()
				repo.On("Update", mock.Anything, mock.Anything).Return(asset, nil).Once()
			},
			act: func(svc *mediaassetsservice.MediaAssetsService) error {
				_, err := svc.Update(context.Background(), actor, asset.ID.String(), &types.UpdateMediaAssetRequest{AltText: new("alt")})
				return err
			},
			want: tests.HookEvent{Name: events.HookMediaAssetUpdated, Payload: changed},
		},
		{
			name: "delete",
			setup: func(repo *tests.MockMediaAssetsRepository) {
				repo.On("GetByID", mock.Anything, asset.ID.String()).Return(asset, nil).Once()
				repo.On("Delete", mock.Anything, asset.ID.String()).Return(asset, nil).Once()
			},
			act: func(svc *mediaassetsservice.MediaAssetsService) error {
				_, err := svc.Delete(context.Background(), actor, asset.ID.String())
				return err
			},
			want: tests.HookEvent{Name: events.HookMediaAssetDeleted, Payload: types.MediaAssetDeletedEvent{MediaAssetID: asset.ID, StepID: step.ID, GuideID: guide.ID, TeamID: guide.TeamID}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			media := new(tests.MockMediaAssetsRepository)
			tc.setup(media)
			steps := new(tests.MockStepsRepository)
			steps.On("GetByID", mock.Anything, step.ID.String()).Return(step, nil)
			guides := new(tests.MockGuidesRepository)
			guides.On("GetByID", mock.Anything, guide.ID.String()).Return(guide, nil)
			recorder := &tests.HookRecorder{}
			service := mediaassetsservice.NewMediaAssetsService(media, steps, guides, tests.NewTestRedisClient(t), nil, recorder.MediaAssetHooks())

			// WHEN
			err := tc.act(service)

			// THEN
			require.NoError(t, err)
			want := tc.want
			want.Change = types.ChangeContext{ActorID: actor.ID, TeamID: guide.TeamID}
			assert.Equal(t, []tests.HookEvent{want}, recorder.Events())
			media.AssertExpectations(t)
		})
	}
}
