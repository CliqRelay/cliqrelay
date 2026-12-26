package repositories_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/repositories/steps"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestBunStepsRepository_Create_WithMedia(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		storagePaths []string
		wantErr      bool
	}{
		{name: "inserts the step and its media together", storagePaths: []string{"uploads/atomic/a.webp", "uploads/atomic/b.webp"}},
		{name: "persists nothing when a media insert fails", storagePaths: []string{"uploads/atomic/dup.webp", "uploads/atomic/dup.webp"}, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			ctx := context.Background()
			tx, err := stepsDB.Begin()
			require.NoError(t, err)
			t.Cleanup(func() { _ = tx.Rollback() })
			repo := steps.NewBunStepsRepository(tx)
			guide := seedGuide(t, tx, "", "Guide")
			stepID := uuid.New()
			media := make([]*types.CreateMediaAssetDTO, len(tc.storagePaths))
			for index, path := range tc.storagePaths {
				media[index] = &types.CreateMediaAssetDTO{StoragePath: path}
			}

			// WHEN
			created, createErr := repo.Create(ctx, &types.CreateStepDTO{ID: stepID, GuideID: guide.ID, Type: models.StepTypeInteraction, MediaAssets: media})
			stored, getErr := repo.GetByID(ctx, stepID.String())

			// THEN
			require.NoError(t, getErr)
			if tc.wantErr {
				require.Error(t, createErr)
				assert.NotErrorIs(t, createErr, constants.ErrDuplicateClientID)
				assert.NotErrorIs(t, createErr, constants.ErrCommitOutcomeUnknown)
				assert.Nil(t, stored)
				return
			}
			require.NoError(t, createErr)
			assert.Equal(t, stepID, created.ID)
			assert.Len(t, created.MediaAssets, 2)
			require.NotNil(t, stored)
			assert.Len(t, stored.MediaAssets, 2)
		})
	}
}

type cancelAfterMediaInsert struct{ cancel context.CancelFunc }

func (h cancelAfterMediaInsert) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context {
	return ctx
}

func (h cancelAfterMediaInsert) AfterQuery(_ context.Context, event *bun.QueryEvent) {
	if strings.HasPrefix(event.Query, `INSERT INTO "media_assets"`) {
		h.cancel()
	}
}

func TestBunStepsRepository_Create_ReportsAnUnknownCommitOutcome(t *testing.T) {
	t.Parallel()

	// GIVEN
	guide := seedGuide(t, stepsDB, "", "Commit fails")
	t.Cleanup(func() { _, _ = stepsDB.NewRaw("DELETE FROM guides WHERE id = ?", guide.ID).Exec(context.Background()) })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	db := bun.NewDB(stepsDB.DB, pgdialect.New())
	db.AddQueryHook(cancelAfterMediaInsert{cancel: cancel})
	repo := steps.NewBunStepsRepository(db)

	// WHEN
	created, err := repo.Create(ctx, &types.CreateStepDTO{
		GuideID: guide.ID, Type: models.StepTypeInteraction,
		MediaAssets: []*types.CreateMediaAssetDTO{{StoragePath: "uploads/unknown/" + uuid.NewString() + ".webp"}},
	})

	// THEN
	require.ErrorIs(t, err, constants.ErrCommitOutcomeUnknown)
	assert.Nil(t, created)
}
