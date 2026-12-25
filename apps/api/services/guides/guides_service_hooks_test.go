package guides_test

import (
	"context"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/types"
)

// callOrder records the order in which mocked repository calls and hooks run.
type callOrder []string

func (o *callOrder) record(step string) func(mock.Arguments) {
	return func(mock.Arguments) { *o = append(*o, step) }
}

func (o *callOrder) add(step string, err error) error {
	*o = append(*o, step)
	return err
}

func TestGuidesService_Create_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		beforeErr error
		afterErr  error
		wantOrder callOrder
		wantErr   error
	}{
		{name: "runs hooks around the create while the organization is locked", wantOrder: callOrder{"lock", "before", "create", "after 1", "after 2"}},
		{name: "does not create when a before hook fails", beforeErr: assert.AnError, wantOrder: callOrder{"lock", "before"}, wantErr: assert.AnError},
		{name: "succeeds when an after hook fails", afterErr: assert.AnError, wantOrder: callOrder{"lock", "before", "create", "after 1", "after 2"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			order := callOrder{}
			request := &types.CreateGuideRequest{Title: "Test Guide"}
			fixture.hooks.RegisterBeforeCreate(func(context.Context, *authulamodels.Actor, string, *types.CreateGuideRequest) error {
				return order.add("before", tc.beforeErr)
			})
			fixture.hooks.RegisterAfterCreate(func(context.Context, types.ChangeContext, types.GuideSnapshot) error {
				return order.add("after 1", tc.afterErr)
			})
			fixture.hooks.RegisterAfterCreate(func(context.Context, types.ChangeContext, types.GuideSnapshot) error {
				return order.add("after 2", nil)
			})
			fixture.expectLock(nil).Run(order.record("lock"))
			if tc.beforeErr == nil {
				fixture.guides.On("Create", mock.Anything, &types.CreateGuideDTO{TeamID: fixture.teamID, CreatorID: new(fixture.actor.ID), Title: request.Title}).
					Run(order.record("create")).Return(fixture.guide, nil).Once()
			}

			// WHEN
			guide, err := fixture.service.Create(context.Background(), fixture.actor, testTeamID, request)

			// THEN
			assert.Equal(t, tc.wantOrder, order)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, guide)
				return
			}
			require.NoError(t, err)
			assert.Same(t, fixture.guide, guide)
		})
	}
}

func TestGuidesService_Restore_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		beforeErr error
		afterErr  error
		wantOrder callOrder
		wantErr   error
	}{
		{name: "runs hooks around the restore once the guide is locked and reloaded", wantOrder: callOrder{"load", "lock", "reload", "before", "restore", "after"}},
		{name: "does not restore when a before hook fails", beforeErr: assert.AnError, wantOrder: callOrder{"load", "lock", "reload", "before"}, wantErr: assert.AnError},
		{name: "succeeds when an after hook fails", afterErr: assert.AnError, wantOrder: callOrder{"load", "lock", "reload", "before", "restore", "after"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			fixture.guide.Status = models.StatusDeleted
			order := callOrder{}
			fixture.hooks.RegisterBeforeRestore(func(context.Context, *authulamodels.Actor, *models.Guide) error {
				return order.add("before", tc.beforeErr)
			})
			fixture.hooks.RegisterAfterRestore(func(context.Context, types.ChangeContext, types.GuideSnapshot) error {
				return order.add("after", tc.afterErr)
			})
			guideID := fixture.guide.ID.String()
			fixture.guides.On("GetByID", mock.Anything, guideID).Run(order.record("load")).Return(fixture.guide, nil).Once()
			fixture.expectLock(nil).Run(order.record("lock"))
			fixture.guides.On("GetByID", mock.Anything, guideID).Run(order.record("reload")).Return(fixture.guide, nil).Once()
			if tc.beforeErr == nil {
				fixture.guides.On("Restore", mock.Anything, guideID).Run(order.record("restore")).Return(fixture.guide, nil).Once()
			}

			// WHEN
			guide, err := fixture.service.Restore(context.Background(), fixture.actor, guideID)

			// THEN
			assert.Equal(t, tc.wantOrder, order)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, guide)
				return
			}
			require.NoError(t, err)
			assert.Same(t, fixture.guide, guide)
		})
	}
}

func TestGuidesService_BulkRestore_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		beforeErr error
		afterErr  error
		wantOrder callOrder
		wantCount int64
		wantErr   error
	}{
		{name: "runs hooks around the restore while the organization is locked", wantOrder: callOrder{"lock", "before", "restore", "after"}, wantCount: 2},
		{name: "does not restore when a before hook fails", beforeErr: assert.AnError, wantOrder: callOrder{"lock", "before"}, wantErr: assert.AnError},
		{name: "succeeds when an after hook fails", afterErr: assert.AnError, wantOrder: callOrder{"lock", "before", "restore", "after"}, wantCount: 2},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGuidesFixture(t)
			order := callOrder{}
			fixture.hooks.RegisterBeforeBulkRestore(func(context.Context, *authulamodels.Actor, string, []string) error {
				return order.add("before", tc.beforeErr)
			})
			fixture.hooks.RegisterAfterBulkRestore(func(context.Context, types.ChangeContext, []types.GuideSnapshot) error {
				return order.add("after", tc.afterErr)
			})
			fixture.expectLock(nil).Run(order.record("lock"))
			if tc.beforeErr == nil {
				fixture.guides.On("BulkRestore", mock.Anything, fixture.bulkIDs(), fixture.teamID, fixture.actor.ID, false).
					Run(order.record("restore")).Return([]*models.Guide{{ID: fixture.guide.ID}, {ID: fixture.secondID}}, nil).Once()
			}

			// WHEN
			count, err := fixture.service.BulkRestore(context.Background(), fixture.bulkInput(), testTeamID, fixture.actor, false)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantCount, count)
			assert.Equal(t, tc.wantOrder, order)
		})
	}
}
