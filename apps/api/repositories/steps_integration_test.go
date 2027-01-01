package repositories_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/CliqRelay/cliqrelay/constants"
	"github.com/CliqRelay/cliqrelay/models"
	stepsrepositories "github.com/CliqRelay/cliqrelay/repositories/steps"
	"github.com/CliqRelay/cliqrelay/types"
)

func seedStep(t *testing.T, db bun.IDB, guideID uuid.UUID, stepType models.StepType, sortOrder string, actionText *string, action models.StepAction, canvasContent *models.StepCanvasContent) *models.Step {
	t.Helper()

	step := &models.Step{
		ID:            uuid.New(),
		GuideID:       guideID,
		Type:          stepType,
		SortOrder:     sortOrder,
		Action:        &action,
		ActionText:    actionText,
		CanvasContent: canvasContent,
	}

	_, err := db.NewInsert().Model(step).Exec(context.Background())
	require.NoError(t, err)

	return step
}

func seedMediaAsset(t *testing.T, db bun.IDB, stepID uuid.UUID, storagePath string) *models.MediaAsset {
	t.Helper()

	mediaAsset := &models.MediaAsset{
		ID:          uuid.New(),
		StepID:      stepID,
		StoragePath: storagePath,
	}

	_, err := db.NewInsert().Model(mediaAsset).Exec(context.Background())
	require.NoError(t, err)

	return mediaAsset
}

func TestBunStepsRepository_Create(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(*bun.DB) *types.CreateStepDTO
		check   func(*testing.T, *models.Step)
		wantErr bool
	}{
		{
			name: "creates step at beginning of empty guide",
			setup: func(db *bun.DB) *types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				return &types.CreateStepDTO{
					GuideID: guide.ID,

					Action: new(models.StepActionClick),
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.NotEqual(t, uuid.Nil, step.ID)
				assert.NotEmpty(t, step.SortOrder)
				require.NotNil(t, step.Action)
				assert.Equal(t, models.StepActionClick, *step.Action)
			},
		},
		{
			name: "appends step at end",
			setup: func(db *bun.DB) *types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				return &types.CreateStepDTO{
					GuideID: guide.ID,

					Action: new(models.StepActionInput),
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.NotEmpty(t, step.SortOrder)
				assert.Greater(t, step.SortOrder, "a0")
				require.NotNil(t, step.Action)
				assert.Equal(t, models.StepActionInput, *step.Action)
			},
		},
		{
			name: "inserts before a specific step",
			setup: func(db *bun.DB) *types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step2 := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionInput, nil)
				sid := step2.ID.String()
				return &types.CreateStepDTO{
					GuideID:            guide.ID,
					Action:             new(models.StepActionClick),
					InsertBeforeStepID: &sid,
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.NotEmpty(t, step.SortOrder)
				assert.Less(t, step.SortOrder, "a0")
				require.NotNil(t, step.Action)
				assert.Equal(t, models.StepActionClick, *step.Action)
			},
		},
		{
			name: "inserts after a specific step",
			setup: func(db *bun.DB) *types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step1 := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				sid := step1.ID.String()
				return &types.CreateStepDTO{
					GuideID:           guide.ID,
					Action:            new(models.StepActionInput),
					InsertAfterStepID: &sid,
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.NotEmpty(t, step.SortOrder)
				assert.Greater(t, step.SortOrder, "a0")
				require.NotNil(t, step.Action)
				assert.Equal(t, models.StepActionInput, *step.Action)
			},
		},
		{
			name: "creates canvas step",
			setup: func(db *bun.DB) *types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				heading := "Welcome"
				body := "This is a canvas step"
				return &types.CreateStepDTO{
					GuideID: guide.ID,

					Type: models.StepTypeCanvas,
					CanvasContent: &models.StepCanvasContent{
						Type:        models.StepCanvasTypeCallout,
						HeadingText: &heading,
						BodyText:    &body,
					},
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.NotEqual(t, uuid.Nil, step.ID)
				assert.NotEmpty(t, step.SortOrder)
				assert.Equal(t, models.StepTypeCanvas, step.Type)
				require.NotNil(t, step.CanvasContent)
				assert.Equal(t, models.StepCanvasTypeCallout, step.CanvasContent.Type)
				require.NotNil(t, step.CanvasContent.HeadingText)
				assert.Equal(t, "Welcome", *step.CanvasContent.HeadingText)
				require.NotNil(t, step.CanvasContent.BodyText)
				assert.Equal(t, "This is a canvas step", *step.CanvasContent.BodyText)
			},
		},
		{
			name: "inserts before first step when no previous exists",
			setup: func(db *bun.DB) *types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step1 := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				sid := step1.ID.String()
				return &types.CreateStepDTO{
					GuideID:            guide.ID,
					Action:             new(models.StepActionInput),
					InsertBeforeStepID: &sid,
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.NotEmpty(t, step.SortOrder)
				assert.Less(t, step.SortOrder, "a0")
			},
		},
		{
			name: "inserts after last step when no next exists",
			setup: func(db *bun.DB) *types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step1 := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				sid := step1.ID.String()
				return &types.CreateStepDTO{
					GuideID:           guide.ID,
					Action:            new(models.StepActionInput),
					InsertAfterStepID: &sid,
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.NotEmpty(t, step.SortOrder)
				assert.Greater(t, step.SortOrder, "a0")
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			ctx := context.Background()
			dto := tt.setup(db)

			step, err := repo.Create(ctx, dto)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				require.NotNil(t, step)
				tt.check(t, step)
				assert.NotZero(t, step.CreatedAt)
				assert.NotZero(t, step.UpdatedAt)
			}
		})
	}
}

func TestBunStepsRepository_CreateBatch(t *testing.T) {
	t.Parallel()

	stepsForGuide := func(t *testing.T, db *bun.DB, guideID uuid.UUID) []*models.Step {
		t.Helper()

		var steps []*models.Step
		err := db.NewSelect().
			Model(&steps).
			Where("guide_id = ?", guideID).
			Order("sort_order ASC").
			Scan(context.Background())
		require.NoError(t, err)
		return steps
	}

	cases := []struct {
		name      string
		setup     func(*testing.T, *bun.DB) []*types.CreateStepDTO
		wantErr   bool
		wantErrIs error
		check     func(*testing.T, *bun.DB, []*types.CreateStepDTO, []*models.Step)
	}{
		{
			name: "creates steps in an empty guide with increasing sort orders",
			setup: func(t *testing.T, db *bun.DB) []*types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Batch Test Guide")
				return []*types.CreateStepDTO{
					{GuideID: guide.ID, Action: new(models.StepActionClick)},
					{GuideID: guide.ID, Action: new(models.StepActionInput)},
					{GuideID: guide.ID, Action: new(models.StepActionNavigation)},
				}
			},
			check: func(t *testing.T, db *bun.DB, dtos []*types.CreateStepDTO, created []*models.Step) {
				require.Len(t, created, 3)
				assert.Less(t, created[0].SortOrder, created[1].SortOrder)
				assert.Less(t, created[1].SortOrder, created[2].SortOrder)

				for _, step := range created {
					assert.NotEqual(t, uuid.Nil, step.ID)
					assert.NotZero(t, step.CreatedAt)
					assert.NotZero(t, step.UpdatedAt)
				}

				persisted := stepsForGuide(t, db, dtos[0].GuideID)
				require.Len(t, persisted, 3)
				for index := range created {
					assert.Equal(t, created[index].ID, persisted[index].ID)
				}
			},
		},
		{
			name: "appends after existing steps",
			setup: func(t *testing.T, db *bun.DB) []*types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Batch Append Test Guide")
				seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				return []*types.CreateStepDTO{
					{GuideID: guide.ID, Action: new(models.StepActionInput)},
					{GuideID: guide.ID, Action: new(models.StepActionNavigation)},
				}
			},
			check: func(t *testing.T, db *bun.DB, dtos []*types.CreateStepDTO, created []*models.Step) {
				require.Len(t, created, 2)
				assert.Greater(t, created[0].SortOrder, "a0")
				assert.Less(t, created[0].SortOrder, created[1].SortOrder)

				persisted := stepsForGuide(t, db, dtos[0].GuideID)
				require.Len(t, persisted, 3)
				assert.Equal(t, "a0", persisted[0].SortOrder)
				assert.Equal(t, created[0].ID, persisted[1].ID)
				assert.Equal(t, created[1].ID, persisted[2].ID)
			},
		},
		{
			name: "preserves interaction and canvas fields",
			setup: func(t *testing.T, db *bun.DB) []*types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Batch Fields Test Guide")
				clientStepID := uuid.New().String()
				heading := "Batch heading"
				body := "Batch body"
				return []*types.CreateStepDTO{
					{
						GuideID:       guide.ID,
						Type:          models.StepTypeInteraction,
						Action:        new(models.StepActionClick),
						ActionText:    new("Click checkout"),
						URL:           new("https://example.com/cart"),
						Notes:         new("Batch notes"),
						TargetElement: map[string]any{"selector": "#checkout"},
						ClientStepID:  &clientStepID,
					},
					{
						GuideID: guide.ID,
						Type:    models.StepTypeCanvas,
						CanvasContent: &models.StepCanvasContent{
							Type:        models.StepCanvasTypeCallout,
							HeadingText: &heading,
							BodyText:    &body,
						},
					},
				}
			},
			check: func(t *testing.T, db *bun.DB, dtos []*types.CreateStepDTO, created []*models.Step) {
				require.Len(t, created, 2)

				persisted := stepsForGuide(t, db, dtos[0].GuideID)
				require.Len(t, persisted, 2)

				interaction := persisted[0]
				require.NotNil(t, interaction.Action)
				assert.Equal(t, models.StepActionClick, *interaction.Action)
				require.NotNil(t, interaction.ActionText)
				assert.Equal(t, "Click checkout", *interaction.ActionText)
				require.NotNil(t, interaction.URL)
				assert.Equal(t, "https://example.com/cart", *interaction.URL)
				require.NotNil(t, interaction.Notes)
				assert.Equal(t, "Batch notes", *interaction.Notes)
				assert.Equal(t, "#checkout", interaction.TargetElement["selector"])
				require.NotNil(t, interaction.ClientStepID)
				assert.Equal(t, *dtos[0].ClientStepID, *interaction.ClientStepID)

				canvas := persisted[1]
				assert.Equal(t, models.StepTypeCanvas, canvas.Type)
				require.NotNil(t, canvas.CanvasContent)
				assert.Equal(t, models.StepCanvasTypeCallout, canvas.CanvasContent.Type)
				require.NotNil(t, canvas.CanvasContent.HeadingText)
				assert.Equal(t, "Batch heading", *canvas.CanvasContent.HeadingText)
				require.NotNil(t, canvas.CanvasContent.BodyText)
				assert.Equal(t, "Batch body", *canvas.CanvasContent.BodyText)
			},
		},
		{
			name: "returns an empty result for an empty batch",
			setup: func(t *testing.T, db *bun.DB) []*types.CreateStepDTO {
				return []*types.CreateStepDTO{}
			},
			check: func(t *testing.T, db *bun.DB, dtos []*types.CreateStepDTO, created []*models.Step) {
				assert.Empty(t, created)
			},
		},
		{
			name: "rejects a batch containing steps from different guides",
			setup: func(t *testing.T, db *bun.DB) []*types.CreateStepDTO {
				first := seedGuide(t, db, "", "Batch First Guide")
				second := seedGuide(t, db, "", "Batch Second Guide")
				return []*types.CreateStepDTO{
					{GuideID: first.ID, Action: new(models.StepActionClick)},
					{GuideID: second.ID, Action: new(models.StepActionInput)},
				}
			},
			wantErr: true,
			check: func(t *testing.T, db *bun.DB, dtos []*types.CreateStepDTO, created []*models.Step) {
				assert.Nil(t, created)
				assert.Empty(t, stepsForGuide(t, db, dtos[0].GuideID))
				assert.Empty(t, stepsForGuide(t, db, dtos[1].GuideID))
			},
		},
		{
			name: "rolls back the whole batch on a duplicate client step ID",
			setup: func(t *testing.T, db *bun.DB) []*types.CreateStepDTO {
				guide := seedGuide(t, db, "", "Batch Duplicate Test Guide")
				clientStepID := uuid.New().String()
				_, err := stepsrepositories.NewBunStepsRepository(db).Create(context.Background(), &types.CreateStepDTO{
					GuideID:      guide.ID,
					Action:       new(models.StepActionClick),
					ClientStepID: &clientStepID,
				})
				require.NoError(t, err)

				return []*types.CreateStepDTO{
					{GuideID: guide.ID, Action: new(models.StepActionInput)},
					{GuideID: guide.ID, Action: new(models.StepActionNavigation), ClientStepID: &clientStepID},
				}
			},
			wantErr:   true,
			wantErrIs: constants.ErrDuplicateClientID,
			check: func(t *testing.T, db *bun.DB, dtos []*types.CreateStepDTO, created []*models.Step) {
				assert.Nil(t, created)
				assert.Len(t, stepsForGuide(t, db, dtos[0].GuideID), 1)
			},
		},
		{
			name: "allows the same client step ID in a different guide",
			setup: func(t *testing.T, db *bun.DB) []*types.CreateStepDTO {
				first := seedGuide(t, db, "", "Batch Client First Guide")
				second := seedGuide(t, db, "", "Batch Client Second Guide")
				clientStepID := uuid.New().String()
				_, err := stepsrepositories.NewBunStepsRepository(db).Create(context.Background(), &types.CreateStepDTO{
					GuideID:      first.ID,
					Action:       new(models.StepActionClick),
					ClientStepID: &clientStepID,
				})
				require.NoError(t, err)

				return []*types.CreateStepDTO{
					{GuideID: second.ID, Action: new(models.StepActionInput), ClientStepID: &clientStepID},
				}
			},
			check: func(t *testing.T, db *bun.DB, dtos []*types.CreateStepDTO, created []*models.Step) {
				require.Len(t, created, 1)
				assert.Len(t, stepsForGuide(t, db, dtos[0].GuideID), 1)
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			dtos := tt.setup(t, db)

			created, err := repo.CreateBatch(context.Background(), dtos)

			if tt.wantErr {
				require.Error(t, err)
				if tt.wantErrIs != nil {
					assert.ErrorIs(t, err, tt.wantErrIs)
				}
			} else {
				require.NoError(t, err)
			}

			if tt.check != nil {
				tt.check(t, db, dtos, created)
			}
		})
	}
}

func TestBunStepsRepository_Create_Duplicate(t *testing.T) {
	t.Parallel()

	db := stepsDB
	repo := stepsrepositories.NewBunStepsRepository(db)
	ctx := context.Background()

	guide := seedGuide(t, db, "", "Duplicate Test Guide")
	action := models.StepActionClick
	actionText := "click me"
	url := "https://example.com"

	original, err := repo.Create(ctx, &types.CreateStepDTO{
		GuideID:    guide.ID,
		Action:     &action,
		ActionText: &actionText,
		URL:        &url,
	})
	require.NoError(t, err)
	require.NotNil(t, original)

	duplicate, err := repo.Create(ctx, &types.CreateStepDTO{
		GuideID:    guide.ID,
		Action:     &action,
		ActionText: &actionText,
		URL:        &url,
	})
	require.NoError(t, err)
	require.NotNil(t, duplicate)

	assert.NotEqual(t, original.ID, duplicate.ID, "duplicate step must have a different ID")
	assert.NotEqual(t, original.SortOrder, duplicate.SortOrder, "duplicate step must have a different sort order")

	assert.Equal(t, guide.ID, original.GuideID)
	assert.Equal(t, guide.ID, duplicate.GuideID)
	assert.Equal(t, original.GuideID, duplicate.GuideID)

	require.NotNil(t, duplicate.Action)
	assert.Equal(t, action, *duplicate.Action)
	require.NotNil(t, duplicate.ActionText)
	assert.Equal(t, actionText, *duplicate.ActionText)
	require.NotNil(t, duplicate.URL)
	assert.Equal(t, url, *duplicate.URL)

	steps, err := repo.GetByGuideID(ctx, guide.ID.String())
	require.NoError(t, err)
	require.Len(t, steps, 2)

	ids := map[string]bool{}
	for _, s := range steps {
		ids[s.ID.String()] = true
	}
	assert.True(t, ids[original.ID.String()], "original step must be in guide")
	assert.True(t, ids[duplicate.ID.String()], "duplicate step must be in guide")
}

func TestBunStepsRepository_GetByID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(*bun.DB) string
		wantErr bool
		wantNil bool
	}{
		{
			name: "returns step",
			setup: func(db *bun.DB) string {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				return step.ID.String()
			},
			wantNil: false,
		},
		{
			name: "returns nil for non-existent",
			setup: func(db *bun.DB) string {
				return uuid.New().String()
			},
			wantNil: true,
		},
		{
			name: "returns step with media assets eagerly loaded",
			setup: func(db *bun.DB) string {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				seedMediaAsset(t, db, step.ID, "/path/to/get-by-id.png")
				return step.ID.String()
			},
			wantNil: false,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			targetID := tt.setup(db)
			ctx := context.Background()

			found, err := repo.GetByID(ctx, targetID)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				if tt.wantNil {
					assert.Nil(t, found)
				} else {
					require.NotNil(t, found)
					assert.Equal(t, targetID, found.ID.String())
					if tt.name == "returns step with media assets eagerly loaded" {
						require.Len(t, found.MediaAssets, 1)
						assert.Equal(t, "/path/to/get-by-id.png", found.MediaAssets[0].StoragePath)
					}
				}
			}
		})
	}
}

func TestBunStepsRepository_GetByGuideID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(*bun.DB) string
		wantErr bool
		wantLen int
	}{
		{
			name: "returns steps ordered by sort_order",
			setup: func(db *bun.DB) string {
				guide := seedGuide(t, db, "", "Test Guide")
				seedStep(t, db, guide.ID, models.StepTypeInteraction, "b0", nil, models.StepActionClick, nil)
				seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				seedStep(t, db, guide.ID, models.StepTypeInteraction, "c0", nil, models.StepActionClick, nil)
				return guide.ID.String()
			},
			wantLen: 3,
		},
		{
			name: "returns empty slice for no steps",
			setup: func(db *bun.DB) string {
				guide := seedGuide(t, db, "", "Test Guide")
				return guide.ID.String()
			},
			wantLen: 0,
		},
		{
			name: "only returns steps for the given guide",
			setup: func(db *bun.DB) string {
				guide1 := seedGuide(t, db, "", "Guide 1")
				seedStep(t, db, guide1.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				guide2 := seedGuide(t, db, "", "Guide 2")
				seedStep(t, db, guide2.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				return guide1.ID.String()
			},
			wantLen: 1,
		},
		{
			name: "returns steps with media assets eagerly loaded",
			setup: func(db *bun.DB) string {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				seedMediaAsset(t, db, step.ID, "/path/to/get-by-guide-id.png")
				return guide.ID.String()
			},
			wantLen: 1,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			guideID := tt.setup(db)
			ctx := context.Background()

			steps, err := repo.GetByGuideID(ctx, guideID)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Len(t, steps, tt.wantLen)

				if tt.wantLen > 0 {
					for i := 1; i < len(steps); i++ {
						assert.LessOrEqual(t, steps[i-1].SortOrder, steps[i].SortOrder)
					}

					if tt.name == "returns steps with media assets eagerly loaded" {
						require.Len(t, steps[0].MediaAssets, 1)
						assert.Equal(t, "/path/to/get-by-guide-id.png", steps[0].MediaAssets[0].StoragePath)
					}
				}
			}
		})
	}
}

func TestBunStepsRepository_GetNeighbors(t *testing.T) {
	t.Parallel()

	type stepSpec struct {
		guide      string
		stepType   models.StepType
		sortOrder  string
		actionText *string
		action     models.StepAction
		canvas     *models.StepCanvasContent
	}
	type wantNeighbor struct {
		exists        bool
		sortOrder     string
		actionText    string
		canvasHeading string
	}

	testCases := []struct {
		name            string
		steps           []stepSpec
		targetSortOrder string
		wantPrevious    wantNeighbor
		wantNext        wantNeighbor
	}{
		{
			name: "returns surrounding steps from the same guide",
			steps: []stepSpec{
				{guide: "main", stepType: models.StepTypeInteraction, sortOrder: "a0", actionText: new("Open settings"), action: models.StepActionClick},
				{guide: "other", stepType: models.StepTypeInteraction, sortOrder: "a0x", actionText: new("Step from another guide"), action: models.StepActionClick},
				{guide: "main", stepType: models.StepTypeInteraction, sortOrder: "a1", actionText: new("Click save"), action: models.StepActionClick},
				{guide: "main", stepType: models.StepTypeInteraction, sortOrder: "a2", actionText: new("Confirm the change"), action: models.StepActionClick},
			},
			targetSortOrder: "a1",
			wantPrevious:    wantNeighbor{exists: true, sortOrder: "a0", actionText: "Open settings"},
			wantNext:        wantNeighbor{exists: true, sortOrder: "a2", actionText: "Confirm the change"},
		},
		{
			name: "returns no previous step for the first step",
			steps: []stepSpec{
				{guide: "main", stepType: models.StepTypeInteraction, sortOrder: "a0", actionText: new("Open settings"), action: models.StepActionClick},
				{guide: "main", stepType: models.StepTypeInteraction, sortOrder: "a1", actionText: new("Click save"), action: models.StepActionClick},
			},
			targetSortOrder: "a0",
			wantPrevious:    wantNeighbor{exists: false},
			wantNext:        wantNeighbor{exists: true, sortOrder: "a1", actionText: "Click save"},
		},
		{
			name: "returns no next step for the last step",
			steps: []stepSpec{
				{guide: "main", stepType: models.StepTypeInteraction, sortOrder: "a0", actionText: new("Open settings"), action: models.StepActionClick},
				{guide: "main", stepType: models.StepTypeInteraction, sortOrder: "a1", actionText: new("Click save"), action: models.StepActionClick},
			},
			targetSortOrder: "a1",
			wantPrevious:    wantNeighbor{exists: true, sortOrder: "a0", actionText: "Open settings"},
			wantNext:        wantNeighbor{exists: false},
		},
		{
			name: "returns canvas heading for canvas neighbours",
			steps: []stepSpec{
				{guide: "main", stepType: models.StepTypeCanvas, sortOrder: "a0", action: "", canvas: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout, HeadingText: new("Section intro")}},
				{guide: "main", stepType: models.StepTypeInteraction, sortOrder: "a1", action: models.StepActionClick},
				{guide: "main", stepType: models.StepTypeCanvas, sortOrder: "a2", action: "", canvas: &models.StepCanvasContent{Type: models.StepCanvasTypeHeader, HeadingText: new("Wrap up")}},
			},
			targetSortOrder: "a1",
			wantPrevious:    wantNeighbor{exists: true, sortOrder: "a0", canvasHeading: "Section intro"},
			wantNext:        wantNeighbor{exists: true, sortOrder: "a2", canvasHeading: "Wrap up"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			guides := map[string]*models.Guide{
				"main":  seedGuide(t, db, "", "Test Guide"),
				"other": seedGuide(t, db, "", "Other Guide"),
			}
			for _, spec := range tc.steps {
				guide := guides[spec.guide]
				seedStep(t, db, guide.ID, spec.stepType, spec.sortOrder, spec.actionText, spec.action, spec.canvas)
			}

			// WHEN
			previous, next, err := repo.GetNeighbors(context.Background(), guides["main"].ID.String(), tc.targetSortOrder)

			// THEN
			require.NoError(t, err)
			assertNeighbor := func(t *testing.T, got *models.Step, want wantNeighbor) {
				t.Helper()
				if !want.exists {
					assert.Nil(t, got)
					return
				}
				require.NotNil(t, got)
				assert.Equal(t, want.sortOrder, got.SortOrder)
				assert.Empty(t, got.MediaAssets)
				if want.actionText != "" {
					require.NotNil(t, got.ActionText)
					assert.Equal(t, want.actionText, *got.ActionText)
				}
				if want.canvasHeading != "" {
					require.NotNil(t, got.CanvasContent)
					require.NotNil(t, got.CanvasContent.HeadingText)
					assert.Equal(t, want.canvasHeading, *got.CanvasContent.HeadingText)
				}
			}
			assertNeighbor(t, previous, tc.wantPrevious)
			assertNeighbor(t, next, tc.wantNext)
		})
	}
}

func TestBunStepsRepository_ListByGuideID(t *testing.T) {
	t.Parallel()

	seedOrdered := func(db *bun.DB, sortOrders ...string) (*models.Guide, []*models.Step) {
		guide := seedGuide(t, db, "", "Test Guide")
		steps := make([]*models.Step, 0, len(sortOrders))
		for _, sortOrder := range sortOrders {
			steps = append(steps, seedStep(t, db, guide.ID, models.StepTypeInteraction, sortOrder, nil, models.StepActionClick, nil))
		}
		return guide, steps
	}

	cases := []struct {
		name           string
		setup          func(*bun.DB) *types.ListStepsParams
		wantSortOrders []string
		wantTotal      int
		wantNextCursor *string
		check          func(*testing.T, *types.StepsPage)
	}{
		{
			name: "first page reports a cursor when more steps exist",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide, _ := seedOrdered(db, "a0", "a1", "a2", "a3", "a4")
				return &types.ListStepsParams{GuideID: guide.ID.String(), Limit: 2}
			},
			wantSortOrders: []string{"a0", "a1"},
			wantTotal:      5,
			wantNextCursor: new("a1"),
		},
		{
			name: "continues from the cursor",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide, _ := seedOrdered(db, "a0", "a1", "a2", "a3", "a4")
				return &types.ListStepsParams{GuideID: guide.ID.String(), Cursor: new("a1"), Limit: 2}
			},
			wantSortOrders: []string{"a2", "a3"},
			wantTotal:      5,
			wantNextCursor: new("a3"),
		},
		{
			name: "last partial page has no cursor",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide, _ := seedOrdered(db, "a0", "a1", "a2", "a3", "a4")
				return &types.ListStepsParams{GuideID: guide.ID.String(), Cursor: new("a3"), Limit: 2}
			},
			wantSortOrders: []string{"a4"},
			wantTotal:      5,
		},
		{
			name: "last full page has no cursor when total is an exact multiple of limit",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide, _ := seedOrdered(db, "a0", "a1", "a2", "a3")
				return &types.ListStepsParams{GuideID: guide.ID.String(), Cursor: new("a1"), Limit: 2}
			},
			wantSortOrders: []string{"a2", "a3"},
			wantTotal:      4,
		},
		{
			name: "cursor past the end returns an empty page with the real total",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide, _ := seedOrdered(db, "a0", "a1", "a2")
				return &types.ListStepsParams{GuideID: guide.ID.String(), Cursor: new("zzz"), Limit: 2}
			},
			wantSortOrders: []string{},
			wantTotal:      3,
		},
		{
			name: "empty guide",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide := seedGuide(t, db, "", "Test Guide")
				return &types.ListStepsParams{GuideID: guide.ID.String(), Limit: 20}
			},
			wantSortOrders: []string{},
			wantTotal:      0,
		},
		{
			name: "only counts and returns steps for the given guide",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide, _ := seedOrdered(db, "a0")
				other := seedGuide(t, db, "", "Other Guide")
				seedStep(t, db, other.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				seedStep(t, db, other.ID, models.StepTypeInteraction, "a1", nil, models.StepActionClick, nil)
				return &types.ListStepsParams{GuideID: guide.ID.String(), Limit: 20}
			},
			wantSortOrders: []string{"a0"},
			wantTotal:      1,
		},
		{
			name: "eagerly loads media assets",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide, steps := seedOrdered(db, "a0", "a1")
				seedMediaAsset(t, db, steps[1].ID, "/path/to/list-by-guide-id.png")
				return &types.ListStepsParams{GuideID: guide.ID.String(), Limit: 20}
			},
			wantSortOrders: []string{"a0", "a1"},
			wantTotal:      2,
			check: func(t *testing.T, page *types.StepsPage) {
				require.Len(t, page.Steps[1].MediaAssets, 1)
				assert.Equal(t, "/path/to/list-by-guide-id.png", page.Steps[1].MediaAssets[0].StoragePath)
			},
		},
		{
			name: "orders and paginates with bytewise collation",
			setup: func(db *bun.DB) *types.ListStepsParams {
				guide, _ := seedOrdered(db, "a0", "Zz", "A0")
				return &types.ListStepsParams{GuideID: guide.ID.String(), Cursor: new("A0"), Limit: 1}
			},
			wantSortOrders: []string{"Zz"},
			wantTotal:      3,
			wantNextCursor: new("Zz"),
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			params := tt.setup(db)

			page, err := repo.ListByGuideID(context.Background(), params)

			require.NoError(t, err)
			sortOrders := make([]string, 0, len(page.Steps))
			for _, step := range page.Steps {
				sortOrders = append(sortOrders, step.SortOrder)
			}
			assert.Equal(t, tt.wantSortOrders, sortOrders)
			assert.Equal(t, tt.wantTotal, page.Total)
			assert.Equal(t, tt.wantNextCursor, page.NextCursor)
			if tt.check != nil {
				tt.check(t, page)
			}
		})
	}
}

func TestBunStepsRepository_Update(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(*bun.DB) *types.UpdateStepDTO
		check   func(*testing.T, *models.Step)
		wantErr bool
		wantNil bool
	}{
		{
			name: "updates action",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				return &types.UpdateStepDTO{
					ID:     step.ID,
					Action: new(models.StepActionNavigation),
				}
			},
			check: func(t *testing.T, step *models.Step) {
				require.NotNil(t, step.Action)
				assert.Equal(t, models.StepActionNavigation, *step.Action)
			},
		},
		{
			name: "updates url",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				return &types.UpdateStepDTO{
					ID:  step.ID,
					URL: new("https://example.com"),
				}
			},
			check: func(t *testing.T, step *models.Step) {
				require.NotNil(t, step.URL)
				assert.Equal(t, "https://example.com", *step.URL)
			},
		},
		{
			name: "updates multiple fields",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				return &types.UpdateStepDTO{
					ID:     step.ID,
					Action: new(models.StepActionInput),
					URL:    new("https://example.com"),
				}
			},
			check: func(t *testing.T, step *models.Step) {
				require.NotNil(t, step.Action)
				assert.Equal(t, models.StepActionInput, *step.Action)
				require.NotNil(t, step.URL)
				assert.Equal(t, "https://example.com", *step.URL)
			},
		},
		{
			name: "updates type and canvas content",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				canvasType := models.StepCanvasTypeCallout
				return &types.UpdateStepDTO{
					ID:   step.ID,
					Type: new(models.StepType(models.StepTypeCanvas)),
					CanvasContent: &models.StepCanvasContent{
						Type: canvasType,
					},
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.Equal(t, models.StepTypeCanvas, step.Type)
				require.NotNil(t, step.CanvasContent)
				assert.Equal(t, models.StepCanvasTypeCallout, step.CanvasContent.Type)
			},
		},
		{
			name: "preserves interaction fields when updating only notes",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				step.ActionText = new("Click me")
				step.URL = new("https://example.com")
				step.TargetElement = map[string]any{"selector": "#btn"}
				_, err := db.NewUpdate().Model(step).WherePK().Exec(context.Background())
				require.NoError(t, err)
				notes := "new notes"
				return &types.UpdateStepDTO{
					ID:    step.ID,
					Notes: &notes,
				}
			},
			check: func(t *testing.T, step *models.Step) {
				require.NotNil(t, step.Action)
				assert.Equal(t, models.StepActionClick, *step.Action)
				require.NotNil(t, step.ActionText)
				assert.Equal(t, "Click me", *step.ActionText)
				require.NotNil(t, step.URL)
				assert.Equal(t, "https://example.com", *step.URL)
				require.NotNil(t, step.TargetElement)
				assert.Equal(t, "#btn", step.TargetElement["selector"])
				require.NotNil(t, step.Notes)
				assert.Equal(t, "new notes", *step.Notes)
			},
		},
		{
			name: "preserves interaction fields when updating only url",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				step.ActionText = new("Click me")
				step.TargetElement = map[string]any{"selector": "#btn"}
				step.Notes = new("original notes")
				_, err := db.NewUpdate().Model(step).WherePK().Exec(context.Background())
				require.NoError(t, err)
				return &types.UpdateStepDTO{
					ID:  step.ID,
					URL: new("https://updated.com"),
				}
			},
			check: func(t *testing.T, step *models.Step) {
				require.NotNil(t, step.Action)
				assert.Equal(t, models.StepActionClick, *step.Action)
				require.NotNil(t, step.ActionText)
				assert.Equal(t, "Click me", *step.ActionText)
				require.NotNil(t, step.URL)
				assert.Equal(t, "https://updated.com", *step.URL)
				require.NotNil(t, step.TargetElement)
				assert.Equal(t, "#btn", step.TargetElement["selector"])
				require.NotNil(t, step.Notes)
				assert.Equal(t, "original notes", *step.Notes)
			},
		},
		{
			name: "preserves canvas content when updating only notes on canvas step",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				heading := "Welcome"
				body := "Hello world"
				step := seedStep(t, db, guide.ID, models.StepTypeCanvas, "a0", nil, "", &models.StepCanvasContent{
					Type:        models.StepCanvasTypeCallout,
					HeadingText: &heading,
					BodyText:    &body,
				})
				notes := "canvas notes"
				return &types.UpdateStepDTO{
					ID:    step.ID,
					Notes: &notes,
				}
			},
			check: func(t *testing.T, step *models.Step) {
				assert.Equal(t, models.StepTypeCanvas, step.Type)
				require.NotNil(t, step.CanvasContent)
				assert.Equal(t, models.StepCanvasTypeCallout, step.CanvasContent.Type)
				require.NotNil(t, step.CanvasContent.HeadingText)
				assert.Equal(t, "Welcome", *step.CanvasContent.HeadingText)
				require.NotNil(t, step.CanvasContent.BodyText)
				assert.Equal(t, "Hello world", *step.CanvasContent.BodyText)
				require.NotNil(t, step.Notes)
				assert.Equal(t, "canvas notes", *step.Notes)
			},
		},
		{
			name: "preserves media assets when updating notes",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				seedMediaAsset(t, db, step.ID, "/path/to/screenshot.png")
				notes := "updated notes"
				return &types.UpdateStepDTO{
					ID:    step.ID,
					Notes: &notes,
				}
			},
			check: func(t *testing.T, step *models.Step) {
				require.Len(t, step.MediaAssets, 1)
				assert.Equal(t, "/path/to/screenshot.png", step.MediaAssets[0].StoragePath)
				require.NotNil(t, step.Notes)
				assert.Equal(t, "updated notes", *step.Notes)
			},
		},
		{
			name: "returns nil for non-existent",
			setup: func(db *bun.DB) *types.UpdateStepDTO {
				return &types.UpdateStepDTO{
					ID:     uuid.New(),
					Action: new(models.StepActionClick),
				}
			},
			wantNil: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			dto := tt.setup(db)
			ctx := context.Background()

			updated, err := repo.Update(ctx, dto)

			if tt.wantErr {
				assert.Error(t, err)
			} else if tt.wantNil {
				require.NoError(t, err)
				assert.Nil(t, updated)
			} else {
				require.NoError(t, err)
				require.NotNil(t, updated)
				assert.Equal(t, dto.ID, updated.ID)
				tt.check(t, updated)
			}
		})
	}
}

func TestBunStepsRepository_Delete(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(*bun.DB) string
		wantErr bool
		wantNil bool
	}{
		{
			name: "hard deletes a step",
			setup: func(db *bun.DB) string {
				guide := seedGuide(t, db, "", "Test Guide")
				step := seedStep(t, db, guide.ID, models.StepTypeInteraction, "a0", nil, models.StepActionClick, nil)
				return step.ID.String()
			},
			wantNil: false,
		},
		{
			name: "returns nil for non-existent",
			setup: func(db *bun.DB) string {
				return uuid.New().String()
			},
			wantNil: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			targetID := tt.setup(db)
			ctx := context.Background()

			err := repo.Delete(ctx, targetID)

			if tt.wantErr {
				assert.Error(t, err)
			} else if tt.wantNil {
				require.NoError(t, err)
			} else {
				require.NoError(t, err)

				found, err := repo.GetByID(ctx, targetID)
				require.NoError(t, err)
				assert.Nil(t, found)
			}
		})
	}
}

func TestBunStepsRepository_Reorder(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(*bun.DB, *stepsrepositories.BunStepsRepository) (guideID string, targetStepID string, prevStepID *string, nextStepID *string)
		check   func(*testing.T, []*models.Step)
		wantErr bool
	}{
		{
			name: "moves step between two others",
			setup: func(db *bun.DB, repo *stepsrepositories.BunStepsRepository) (string, string, *string, *string) {
				ctx := context.Background()
				guide := seedGuide(t, db, "", "Test Guide")

				step1, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionClick)})
				step2, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionInput)})
				step3, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionNavigation)})

				sid1 := step1.ID.String()
				sid2 := step2.ID.String()
				return guide.ID.String(), step3.ID.String(), &sid1, &sid2
			},
			check: func(t *testing.T, steps []*models.Step) {
				require.Len(t, steps, 3)
				assert.Equal(t, "click", string(*steps[0].Action))
				assert.Equal(t, "navigation", string(*steps[1].Action))
				assert.Equal(t, "input", string(*steps[2].Action))
			},
		},
		{
			name: "moves step to beginning",
			setup: func(db *bun.DB, repo *stepsrepositories.BunStepsRepository) (string, string, *string, *string) {
				ctx := context.Background()
				guide := seedGuide(t, db, "", "Test Guide")

				step1, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionClick)})
				step2, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionInput)})

				sid1 := step1.ID.String()
				return guide.ID.String(), step2.ID.String(), nil, &sid1
			},
			check: func(t *testing.T, steps []*models.Step) {
				require.Len(t, steps, 2)
				assert.Equal(t, "input", string(*steps[0].Action))
				assert.Equal(t, "click", string(*steps[1].Action))
			},
		},
		{
			name: "moves step to end",
			setup: func(db *bun.DB, repo *stepsrepositories.BunStepsRepository) (string, string, *string, *string) {
				ctx := context.Background()
				guide := seedGuide(t, db, "", "Test Guide")

				step1, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionClick)})
				step2, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionInput)})

				sid2 := step2.ID.String()
				return guide.ID.String(), step1.ID.String(), &sid2, nil
			},
			check: func(t *testing.T, steps []*models.Step) {
				require.Len(t, steps, 2)
				assert.Equal(t, "input", string(*steps[0].Action))
				assert.Equal(t, "click", string(*steps[1].Action))
			},
		},
		{
			name: "nil next after prev with following steps places target directly after prev",
			setup: func(db *bun.DB, repo *stepsrepositories.BunStepsRepository) (string, string, *string, *string) {
				ctx := context.Background()
				guide := seedGuide(t, db, "", "Test Guide")

				step1, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionClick)})
				_, _ = repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionInput)})
				step3, _ := repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionNavigation)})
				_, _ = repo.Create(ctx, &types.CreateStepDTO{GuideID: guide.ID, Action: new(models.StepActionKeypress)})

				sid3 := step3.ID.String()
				return guide.ID.String(), step1.ID.String(), &sid3, nil
			},
			check: func(t *testing.T, steps []*models.Step) {
				require.Len(t, steps, 4)
				assert.Equal(t, "input", string(*steps[0].Action))
				assert.Equal(t, "navigation", string(*steps[1].Action))
				assert.Equal(t, "click", string(*steps[2].Action))
				assert.Equal(t, "keypress", string(*steps[3].Action))
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := stepsDB
			repo := stepsrepositories.NewBunStepsRepository(db)
			guideID, targetStepID, prevStepID, nextStepID := tt.setup(db, repo)
			ctx := context.Background()

			steps, err := repo.Reorder(ctx, guideID, targetStepID, prevStepID, nextStepID)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				tt.check(t, steps)
			}
		})
	}
}

func TestBunStepsRepository_ClientStepID(t *testing.T) {
	t.Parallel()

	db := stepsDB
	repo := stepsrepositories.NewBunStepsRepository(db)
	ctx := context.Background()
	clientStepID := uuid.New().String()

	guide := seedGuide(t, db, "", "Client Step ID Guide")
	otherGuide := seedGuide(t, db, *guide.CreatorID, "Other Client Step ID Guide")

	created, err := repo.Create(ctx, &types.CreateStepDTO{
		GuideID:      guide.ID,
		Type:         models.StepTypeInteraction,
		Action:       new(models.StepActionClick),
		ClientStepID: new(clientStepID),
	})
	require.NoError(t, err)
	require.NotNil(t, created.ClientStepID)
	assert.Equal(t, clientStepID, *created.ClientStepID)

	found, err := repo.GetByClientID(ctx, clientStepID)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, created.ID, found.ID)

	_, err = repo.Create(ctx, &types.CreateStepDTO{
		GuideID:      guide.ID,
		Type:         models.StepTypeInteraction,
		Action:       new(models.StepActionClick),
		ClientStepID: new(clientStepID),
	})
	assert.ErrorIs(t, err, constants.ErrDuplicateClientID)

	otherGuideStep, err := repo.Create(ctx, &types.CreateStepDTO{
		GuideID:      otherGuide.ID,
		Type:         models.StepTypeInteraction,
		Action:       new(models.StepActionClick),
		ClientStepID: new(clientStepID),
	})
	require.NoError(t, err, "the unique index is scoped to the guide")
	assert.NotEqual(t, created.ID, otherGuideStep.ID)
}
