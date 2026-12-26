package media_assets_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestMediaAssetsService_Create_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		beforeErr error
		afterErr  error
		wantOrder []string
		wantErr   error
	}{
		{name: "runs the hooks around the write", wantOrder: []string{"before", "create", "after"}},
		{name: "does not create when the before hook fails", beforeErr: assert.AnError, wantOrder: []string{"before"}, wantErr: assert.AnError},
		{name: "succeeds when the after hook fails", afterErr: assert.AnError, wantOrder: []string{"before", "create", "after"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			hooks := &interfaces.MediaAssetHooks{}
			fixture := newMediaAssetsFixtureWith(t, tests.NewTestRedisClient(t), hooks)
			var order []string
			hooks.RegisterBeforeCreate(func(context.Context, *types.CreateMediaAssetRequest) error {
				order = append(order, "before")
				return tc.beforeErr
			})
			hooks.RegisterAfterCreate(func(context.Context, types.ChangeContext, types.MediaAssetEvent) error {
				order = append(order, "after")
				return tc.afterErr
			})
			fixture.expectGetStep(fixture.step, nil)
			if tc.beforeErr == nil {
				fixture.assets.On("Create", mock.Anything, &types.CreateMediaAssetDTO{StepID: fixture.step.ID, StoragePath: fixture.uploadPath()}).
					Run(func(mock.Arguments) { order = append(order, "create") }).
					Return(fixture.asset, nil).Once()
				fixture.guides.On("GetByID", mock.Anything, fixture.guide.ID.String()).Return(fixture.guide, nil).Once()
			}

			// WHEN
			mediaAsset, err := fixture.service.Create(context.Background(), fixture.actor, &types.CreateMediaAssetRequest{StepID: fixture.step.ID, StoragePath: fixture.uploadPath()})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantOrder, order)
			if tc.wantErr != nil {
				assert.Nil(t, mediaAsset)
				return
			}
			assert.Same(t, fixture.asset, mediaAsset)
		})
	}
}
