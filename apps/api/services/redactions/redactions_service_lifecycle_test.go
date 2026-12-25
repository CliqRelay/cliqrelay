package redactions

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
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestRedactionsService_Apply_Hooks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		updateErr  error
		presignErr error
		wantNames  []events.HookEvent
		wantErr    error
	}{
		{name: "emits the redacted asset", wantNames: []events.HookEvent{events.HookMediaAssetUpdated}},
		{name: "emits the committed redaction even when presigning fails", presignErr: assert.AnError, wantNames: []events.HookEvent{events.HookMediaAssetUpdated}, wantErr: assert.AnError},
		{name: "emits nothing when the redaction is not saved", updateErr: assert.AnError, wantNames: []events.HookEvent{}, wantErr: assert.AnError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newRedactionsServiceFixture(t)
			guide := &models.Guide{ID: uuid.New(), TeamID: uuid.New()}
			steps := new(tests.MockStepsRepository)
			steps.On("GetByID", mock.Anything, fixture.asset.StepID.String()).Return(&models.Step{ID: fixture.asset.StepID, GuideID: guide.ID}, nil)
			guides := new(tests.MockGuidesRepository)
			guides.On("GetByID", mock.Anything, guide.ID.String()).Return(guide, nil)
			recorder := &tests.HookRecorder{}
			fixture.service = NewRedactionsService(fixture.repo, steps, guides, fixture.storage, fixture.presign, testBucket, nil, recorder.MediaAssetHooks())
			fixture.expectGetByID()
			fixture.expectLockByIDForUpdate()
			fixture.expectGetObject()
			fixture.expectWrite()
			switch {
			case tc.updateErr != nil:
				fixture.expectUpdateFailure(tc.updateErr)
			case tc.presignErr != nil:
				fixture.expectUpdate()
				fixture.expectPresignedURLFailure(tc.presignErr)
			default:
				fixture.expectUpdate()
				fixture.expectPresignedURL()
			}

			// WHEN
			_, err := fixture.service.Apply(context.Background(), &authulamodels.Actor{ID: "user-1"}, fixture.asset.ID.String(), &types.ApplyRedactionsRequest{
				Boxes: []models.RedactionBox{{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}},
			})

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantNames, recorder.Names())
		})
	}
}
