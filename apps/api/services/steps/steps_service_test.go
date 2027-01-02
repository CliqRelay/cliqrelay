package steps_test

import (
	"context"
	"testing"
	"time"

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

func TestStepsService_Create(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		request types.CreateStepRequest
	}{
		{
			name: "stores every field of an interaction step",
			request: types.CreateStepRequest{
				Type:              models.StepTypeInteraction,
				Action:            new(models.StepActionClick),
				ActionText:        new("Click Save"),
				URL:               new("https://example.com"),
				Notes:             new("note"),
				TargetElement:     map[string]any{"tag": "button"},
				InsertAfterStepID: new(uuid.NewString()),
			},
		},
		{
			name: "stores canvas content before an anchor",
			request: types.CreateStepRequest{
				Type:               models.StepTypeCanvas,
				CanvasContent:      &models.StepCanvasContent{Type: models.StepCanvasTypeCallout},
				InsertBeforeStepID: new(uuid.NewString()),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			request := tc.request
			request.GuideID = fixture.guide.ID
			fixture.expectGuide(fixture.guide, nil)
			fixture.steps.On("Create", mock.Anything, &types.CreateStepDTO{
				GuideID:            fixture.guide.ID,
				Type:               request.Type,
				Action:             request.Action,
				ActionText:         request.ActionText,
				URL:                request.URL,
				Notes:              request.Notes,
				TargetElement:      request.TargetElement,
				CanvasContent:      request.CanvasContent,
				InsertBeforeStepID: request.InsertBeforeStepID,
				InsertAfterStepID:  request.InsertAfterStepID,
			}).Return(fixture.step, nil).Once()
			fixture.expectDurationRecalculation()

			// WHEN
			step, err := fixture.service.Create(context.Background(), fixture.actor, &request)

			// THEN
			require.NoError(t, err)
			assert.Same(t, fixture.step, step)
		})
	}
}

func TestStepsService_Create_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		guideMissing bool
		guideDeleted bool
		guideErr     error
		createErr    error
		wantErr      error
	}{
		{name: "reports a missing guide", guideMissing: true, wantErr: constants.ErrGuideNotFound},
		{name: "propagates a guide lookup failure", guideErr: assert.AnError, wantErr: assert.AnError},
		{name: "rejects a deleted guide", guideDeleted: true, wantErr: constants.ErrGuideDeleted},
		{name: "propagates a repository failure", createErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			guide := fixture.guide
			if tc.guideMissing || tc.guideErr != nil {
				guide = nil
			}
			if tc.guideDeleted {
				guide.DeletedAt = new(time.Now())
			}
			fixture.expectGuide(guide, tc.guideErr)
			if tc.createErr != nil {
				fixture.steps.On("Create", mock.Anything, &types.CreateStepDTO{GuideID: fixture.guide.ID}).Return(nil, tc.createErr).Once()
			}

			// WHEN
			step, err := fixture.service.Create(context.Background(), fixture.actor, &types.CreateStepRequest{GuideID: fixture.guide.ID})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, step)
		})
	}
}

func TestStepsService_Create_SucceedsWhenTheDurationCannotBeRecalculated(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		readErr   error
		updateErr error
	}{
		{name: "reading the steps fails", readErr: assert.AnError},
		{name: "storing the duration fails", updateErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			fixture.expectGuide(fixture.guide, nil)
			fixture.steps.On("Create", mock.Anything, &types.CreateStepDTO{GuideID: fixture.guide.ID}).Return(fixture.step, nil).Once()
			fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return([]*models.Step{}, tc.readErr).Once()
			if tc.readErr == nil {
				fixture.guides.On("UpdateDuration", mock.Anything, fixture.guide.ID.String(), models.CalculateSyntheticDuration(nil)).Return(nil, tc.updateErr).Once()
			}

			// WHEN
			step, err := fixture.service.Create(context.Background(), fixture.actor, &types.CreateStepRequest{GuideID: fixture.guide.ID})

			// THEN
			require.NoError(t, err)
			assert.Same(t, fixture.step, step)
		})
	}
}

func TestStepsService_GetByID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		withMedia bool
	}{
		{name: "returns the step"},
		{name: "presigns its media", withMedia: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			if tc.withMedia {
				asset := fixture.mediaAsset("1")
				fixture.step.MediaAssets = []*models.MediaAsset{asset}
				fixture.expectPresign(asset.StoragePath, "https://presigned.test/asset")
			}
			fixture.expectGetStep(fixture.step, nil)

			// WHEN
			step, err := fixture.service.GetByID(context.Background(), fixture.step.ID.String())

			// THEN
			require.NoError(t, err)
			assert.Same(t, fixture.step, step)
			for _, asset := range step.MediaAssets {
				assert.Equal(t, new("https://presigned.test/asset"), asset.URL)
			}
		})
	}
}

func TestStepsService_GetByIDWithoutMedia(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixture(t)
	asset := fixture.mediaAsset("1")
	fixture.step.MediaAssets = []*models.MediaAsset{asset}
	fixture.expectGetStep(fixture.step, nil)

	// WHEN
	step, err := fixture.service.GetByIDWithoutMedia(context.Background(), fixture.step.ID.String())

	// THEN
	require.NoError(t, err)
	assert.Same(t, fixture.step, step)
	assert.Nil(t, asset.URL)
}

func TestStepsService_GetByID_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		emptyID bool
		repoErr error
		wantErr error
	}{
		{name: "rejects an empty step id", emptyID: true, wantErr: constants.ErrInvalidStepID},
		{name: "reports a missing step", wantErr: constants.ErrStepNotFound},
		{name: "propagates a repository failure", repoErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			stepID := ""
			if !tc.emptyID {
				stepID = fixture.step.ID.String()
				fixture.expectGetStep(nil, tc.repoErr)
			}

			// WHEN
			step, err := fixture.service.GetByID(context.Background(), stepID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, step)
		})
	}
}

func TestStepsService_ListByGuideID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		cursor     *string
		withMedia  bool
		nextCursor *string
		total      int
	}{
		{name: "passes the page through", cursor: new("a0"), nextCursor: new("a2"), total: 7},
		{name: "presigns the media of each step", withMedia: true, total: 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			if tc.withMedia {
				asset := fixture.mediaAsset("1")
				fixture.step.MediaAssets = []*models.MediaAsset{asset}
				fixture.expectPresign(asset.StoragePath, "https://presigned.test/asset")
			}
			params := &types.ListStepsParams{GuideID: fixture.guide.ID.String(), Cursor: tc.cursor, Limit: 2}
			want := &types.StepsPage{Steps: []*models.Step{fixture.step}, NextCursor: tc.nextCursor, Total: tc.total}
			fixture.steps.On("ListByGuideID", mock.Anything, params).Return(want, nil).Once()

			// WHEN
			page, err := fixture.service.ListByGuideID(context.Background(), params)

			// THEN
			require.NoError(t, err)
			assert.Same(t, want, page)
			for _, asset := range page.Steps[0].MediaAssets {
				assert.Equal(t, new("https://presigned.test/asset"), asset.URL)
			}
		})
	}
}

func TestStepsService_ListByGuideID_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		params  *types.ListStepsParams
		repoErr error
		wantErr error
	}{
		{name: "rejects missing params", wantErr: constants.ErrInvalidGuideID},
		{name: "rejects a blank guide id", params: &types.ListStepsParams{GuideID: "  ", Limit: 20}, wantErr: constants.ErrInvalidGuideID},
		{name: "propagates a repository failure", params: &types.ListStepsParams{GuideID: "guide", Limit: 20}, repoErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			if tc.repoErr != nil {
				fixture.steps.On("ListByGuideID", mock.Anything, tc.params).Return(nil, tc.repoErr).Once()
			}

			// WHEN
			page, err := fixture.service.ListByGuideID(context.Background(), tc.params)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, page)
		})
	}
}

func TestStepsService_GetByGuideID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		withMedia bool
	}{
		{name: "returns the steps"},
		{name: "presigns the media of each step", withMedia: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			if tc.withMedia {
				asset := fixture.mediaAsset("1")
				fixture.step.MediaAssets = []*models.MediaAsset{asset}
				fixture.expectPresign(asset.StoragePath, "https://presigned.test/asset")
			}
			fixture.steps.On("GetByGuideID", mock.Anything, fixture.guide.ID.String()).Return([]*models.Step{fixture.step}, nil).Once()

			// WHEN
			steps, err := fixture.service.GetByGuideID(context.Background(), fixture.guide.ID.String())

			// THEN
			require.NoError(t, err)
			require.Equal(t, []*models.Step{fixture.step}, steps)
			for _, asset := range steps[0].MediaAssets {
				assert.Equal(t, new("https://presigned.test/asset"), asset.URL)
			}
		})
	}
}

func TestStepsService_GetByGuideID_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		guideID string
		repoErr error
		wantErr error
	}{
		{name: "rejects an empty guide id", wantErr: constants.ErrInvalidGuideID},
		{name: "propagates a repository failure", guideID: "guide", repoErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			if tc.repoErr != nil {
				fixture.steps.On("GetByGuideID", mock.Anything, tc.guideID).Return([]*models.Step{}, tc.repoErr).Once()
			}

			// WHEN
			steps, err := fixture.service.GetByGuideID(context.Background(), tc.guideID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, steps)
		})
	}
}

func TestStepsService_Update(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		request types.UpdateStepRequest
	}{
		{name: "updates the text fields", request: types.UpdateStepRequest{Action: new(models.StepActionNavigation), ActionText: new("Go"), URL: new("https://example.com"), Notes: new("note"), TargetElement: map[string]any{"tag": "a"}}},
		{name: "updates canvas content", request: types.UpdateStepRequest{Type: new(models.StepTypeCanvas), CanvasContent: &models.StepCanvasContent{Type: models.StepCanvasTypeCallout}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			updated := &models.Step{ID: fixture.step.ID, GuideID: fixture.guide.ID, SortOrder: "a0"}
			fixture.expectGetStep(fixture.step, nil)
			fixture.steps.On("Update", mock.Anything, &types.UpdateStepDTO{
				ID:            fixture.step.ID,
				Type:          tc.request.Type,
				Action:        tc.request.Action,
				ActionText:    tc.request.ActionText,
				URL:           tc.request.URL,
				Notes:         tc.request.Notes,
				TargetElement: tc.request.TargetElement,
				CanvasContent: tc.request.CanvasContent,
			}).Return(updated, nil).Once()
			fixture.expectDurationRecalculation()

			// WHEN
			step, err := fixture.service.Update(context.Background(), fixture.actor, fixture.step.ID.String(), &tc.request)

			// THEN
			require.NoError(t, err)
			assert.Same(t, updated, step)
		})
	}
}

func TestStepsService_Update_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		stepID      string
		stepMissing bool
		getErr      error
		updateErr   error
		wantErr     error
	}{
		{name: "rejects a blank step id", stepID: " ", wantErr: constants.ErrInvalidStepID},
		{name: "rejects a step id that is not a uuid", stepID: "not-a-uuid", wantErr: constants.ErrInvalidStepID},
		{name: "reports a missing step", stepMissing: true, wantErr: constants.ErrStepNotFound},
		{name: "propagates a lookup failure", getErr: assert.AnError, wantErr: assert.AnError},
		{name: "propagates a repository failure", updateErr: assert.AnError, wantErr: assert.AnError},
		{name: "reports a step removed before the write", wantErr: constants.ErrStepNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			stepID := tc.stepID
			if stepID == "" {
				stepID = fixture.step.ID.String()
				if tc.stepMissing || tc.getErr != nil {
					fixture.expectGetStep(nil, tc.getErr)
				} else {
					fixture.expectGetStep(fixture.step, nil)
					fixture.steps.On("Update", mock.Anything, &types.UpdateStepDTO{ID: fixture.step.ID}).Return(nil, tc.updateErr).Once()
				}
			}

			// WHEN
			step, err := fixture.service.Update(context.Background(), fixture.actor, stepID, &types.UpdateStepRequest{})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, step)
		})
	}
}

func TestStepsService_Update_MediaOnCanvasTypeChange(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		canvasType  models.StepCanvasType
		wantDeleted bool
	}{
		{name: "deletes media when the step becomes a header", canvasType: models.StepCanvasTypeHeader, wantDeleted: true},
		{name: "keeps media when the step stays a callout", canvasType: models.StepCanvasTypeCallout},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			asset := fixture.mediaAsset("1")
			request := &types.UpdateStepRequest{CanvasContent: &models.StepCanvasContent{Type: tc.canvasType}}
			updated := &models.Step{ID: fixture.step.ID, GuideID: fixture.guide.ID, Type: models.StepTypeCanvas, CanvasContent: request.CanvasContent, MediaAssets: []*models.MediaAsset{asset}}
			fixture.expectGetStep(fixture.step, nil)
			fixture.steps.On("Update", mock.Anything, &types.UpdateStepDTO{ID: fixture.step.ID, CanvasContent: request.CanvasContent}).Return(updated, nil).Once()
			fixture.expectDurationRecalculation()
			wantAssets, wantQueued := []*models.MediaAsset{asset}, []string(nil)
			if tc.wantDeleted {
				wantAssets, wantQueued = nil, []string{asset.StoragePath}
				fixture.media.On("DeleteByStepID", mock.Anything, fixture.step.ID.String()).Return([]*models.MediaAsset{asset}, nil).Once()
			} else {
				fixture.expectPresign(asset.StoragePath, "https://presigned.test/asset")
			}

			// WHEN
			step, err := fixture.service.Update(context.Background(), fixture.actor, fixture.step.ID.String(), request)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, wantAssets, step.MediaAssets)
			assert.Equal(t, wantQueued, fixture.queuedStoragePaths(t))
		})
	}
}

func TestStepsService_Delete(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		assetNames []string
	}{
		{name: "queues cleanup for every media asset", assetNames: []string{"1", "2"}},
		{name: "queues nothing for a step without media"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			assets := []*models.MediaAsset{}
			var wantQueued []events.MediaAssetDeletePayload
			for _, name := range tc.assetNames {
				asset := fixture.mediaAsset(name)
				assets = append(assets, asset)
				wantQueued = append(wantQueued, events.MediaAssetDeletePayload{StepID: fixture.step.ID.String(), StoragePath: asset.StoragePath})
			}
			fixture.expectGetStep(fixture.step, nil)
			fixture.media.On("GetByStepID", mock.Anything, fixture.step.ID.String()).Return(assets, nil).Once()
			fixture.steps.On("Delete", mock.Anything, fixture.step.ID.String()).Return(nil).Once()
			fixture.expectDurationRecalculation()

			// WHEN
			err := fixture.service.Delete(context.Background(), fixture.actor, fixture.step.ID.String())

			// THEN
			require.NoError(t, err)
			assert.Equal(t, wantQueued, fixture.queuedMediaDeletes(t))
		})
	}
}

func TestStepsService_Delete_SucceedsWhenCleanupCannotBeQueued(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newStepsFixtureWith(t, tests.NewUnreachableRedis(t), nil, nil)
	fixture.expectGetStep(fixture.step, nil)
	fixture.media.On("GetByStepID", mock.Anything, fixture.step.ID.String()).Return([]*models.MediaAsset{fixture.mediaAsset("1")}, nil).Once()
	fixture.steps.On("Delete", mock.Anything, fixture.step.ID.String()).Return(nil).Once()
	fixture.expectDurationRecalculation()

	// WHEN
	err := fixture.service.Delete(context.Background(), fixture.actor, fixture.step.ID.String())

	// THEN
	require.NoError(t, err)
}

func TestStepsService_Delete_Failure(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		emptyID   bool
		missing   bool
		mediaErr  error
		deleteErr error
		wantErr   error
	}{
		{name: "rejects an empty step id", emptyID: true, wantErr: constants.ErrInvalidStepID},
		{name: "reports a missing step", missing: true, wantErr: constants.ErrStepNotFound},
		{name: "does not delete when the media cannot be listed", mediaErr: assert.AnError, wantErr: assert.AnError},
		{name: "queues nothing when the delete fails", deleteErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			stepID := ""
			switch {
			case tc.emptyID:
			case tc.missing:
				stepID = fixture.step.ID.String()
				fixture.expectGetStep(nil, nil)
			default:
				stepID = fixture.step.ID.String()
				fixture.expectGetStep(fixture.step, nil)
				fixture.media.On("GetByStepID", mock.Anything, stepID).Return([]*models.MediaAsset{fixture.mediaAsset("1")}, tc.mediaErr).Once()
				if tc.mediaErr == nil {
					fixture.steps.On("Delete", mock.Anything, stepID).Return(tc.deleteErr).Once()
				}
			}

			// WHEN
			err := fixture.service.Delete(context.Background(), fixture.actor, stepID)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Empty(t, fixture.queuedMediaDeletes(t))
		})
	}
}

func TestStepsService_Reorder(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		prevStepID *string
		nextStepID *string
	}{
		{name: "moves a step between two others", prevStepID: new(uuid.NewString()), nextStepID: new(uuid.NewString())},
		{name: "moves a step to the beginning", nextStepID: new(uuid.NewString())},
		{name: "moves a step to the end", prevStepID: new(uuid.NewString())},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			reordered := []*models.Step{fixture.step}
			fixture.steps.On("Reorder", mock.Anything, fixture.guide.ID.String(), fixture.step.ID.String(), tc.prevStepID, tc.nextStepID).Return(reordered, nil).Once()

			// WHEN
			steps, err := fixture.service.Reorder(context.Background(), fixture.actor, fixture.guide.ID.String(), fixture.step.ID.String(), tc.prevStepID, tc.nextStepID)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, reordered, steps)
		})
	}
}

func TestStepsService_Reorder_Failure(t *testing.T) {
	t.Parallel()

	targetID := uuid.NewString()

	testCases := []struct {
		name         string
		guideID      string
		targetStepID string
		repoErr      error
		wantErr      error
	}{
		{name: "rejects an empty guide id", targetStepID: targetID, wantErr: constants.ErrInvalidGuideID},
		{name: "rejects a malformed target step id", guideID: "guide", targetStepID: "not-a-uuid", wantErr: constants.ErrInvalidStepID},
		{name: "propagates a repository failure", guideID: "guide", targetStepID: targetID, repoErr: assert.AnError, wantErr: assert.AnError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newStepsFixture(t)
			if tc.repoErr != nil {
				fixture.steps.On("Reorder", mock.Anything, tc.guideID, tc.targetStepID, (*string)(nil), (*string)(nil)).Return([]*models.Step{}, tc.repoErr).Once()
			}

			// WHEN
			steps, err := fixture.service.Reorder(context.Background(), fixture.actor, tc.guideID, tc.targetStepID, nil, nil)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, steps)
		})
	}
}
