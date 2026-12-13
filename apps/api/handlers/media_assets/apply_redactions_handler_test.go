package media_assets_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

type applyRedactionsHandlerFixture struct {
	handler *handlersmediaassets.ApplyRedactionsHandler
	useCase *tests.MockRedactionsUseCase
}

func newApplyRedactionsHandlerFixture(t *testing.T) *applyRedactionsHandlerFixture {
	t.Helper()

	fixture := &applyRedactionsHandlerFixture{useCase: new(tests.MockRedactionsUseCase)}
	fixture.handler = handlersmediaassets.NewApplyRedactionsHandler(fixture.useCase)

	t.Cleanup(func() {
		fixture.useCase.AssertExpectations(t)
	})

	return fixture
}

func (f *applyRedactionsHandlerFixture) expectApplySuccess(assetID string, request *types.ApplyRedactionsRequest, asset *models.MediaAsset) {
	f.useCase.On("Apply", mock.Anything, mock.Anything, assetID, request).
		Return(asset, nil).
		Once()
}

func (f *applyRedactionsHandlerFixture) expectApplyFailure(assetID string, request *types.ApplyRedactionsRequest, err error) {
	f.useCase.On("Apply", mock.Anything, mock.Anything, assetID, request).
		Return(nil, err).
		Once()
}

func TestApplyRedactionsHandler_Handle(t *testing.T) {
	t.Parallel()

	const assetID = "11111111-1111-4111-8111-111111111111"

	validBoxes := []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}
	appliedAsset := &models.MediaAsset{
		ID:          uuid.MustParse(assetID),
		StoragePath: "uploads/guides/g/steps/s/1.webp",
	}

	testCases := []struct {
		name            string
		boxes           []models.RedactionBox
		asset           *models.MediaAsset
		useCaseErr      error
		wantStatus      int
		wantStoragePath string
		wantMessage     string
	}{
		{
			name:            "returns updated media asset",
			boxes:           validBoxes,
			asset:           appliedAsset,
			wantStatus:      http.StatusOK,
			wantStoragePath: appliedAsset.StoragePath,
		},
		{
			name:        "returns not found when asset does not exist",
			boxes:       validBoxes,
			useCaseErr:  constants.ErrMediaAssetNotFound,
			wantStatus:  http.StatusNotFound,
			wantMessage: constants.ErrMediaAssetNotFound.Error(),
		},
		{
			name:        "returns server error when use case fails",
			boxes:       validBoxes,
			useCaseErr:  assert.AnError,
			wantStatus:  http.StatusInternalServerError,
			wantMessage: assert.AnError.Error(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newApplyRedactionsHandlerFixture(t)
			request := &types.ApplyRedactionsRequest{Boxes: tc.boxes}
			if tc.useCaseErr != nil {
				fixture.expectApplyFailure(assetID, request, tc.useCaseErr)
			} else {
				fixture.expectApplySuccess(assetID, request, tc.asset)
			}

			req := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/media-assets/"+assetID+"/redactions/apply", *request)
			req.Req.SetPathValue("id", assetID)

			// WHEN
			fixture.handler.Handle()(req.W, req.Req)

			// THEN
			tests.AssertResponseStatus(t, req.ReqCtx, tc.wantStatus)

			if tc.wantStoragePath != "" {
				var payload types.ApplyRedactionsResponse
				tests.DecodeResponsePayload(t, req.ReqCtx, &payload)

				require.NotNil(t, payload.MediaAsset)
				assert.Equal(t, tc.asset.ID, payload.MediaAsset.ID)
				assert.Equal(t, tc.wantStoragePath, payload.MediaAsset.StoragePath)
			}
			if tc.wantMessage != "" {
				tests.AssertResponseMessage(t, req.ReqCtx, tc.wantMessage)
			}
		})
	}
}

func TestApplyRedactionsHandler_Handle_InvalidRequest(t *testing.T) {
	t.Parallel()

	const assetID = "11111111-1111-4111-8111-111111111111"

	validBoxes := []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}}

	tooManyBoxes := make([]models.RedactionBox, models.MaxRedactionBoxes+1)
	for i := range tooManyBoxes {
		tooManyBoxes[i] = validBoxes[0]
	}

	testCases := []struct {
		name    string
		payload any
	}{
		{
			name: "rejects boxes that exceed image bounds",
			payload: types.ApplyRedactionsRequest{
				Boxes: []models.RedactionBox{
					{X: 0.9, Y: 0.1, Width: 0.3, Height: 0.3, Mode: models.MaskModeBlur},
				},
			},
		},
		{
			name:    "rejects more boxes than maximum allowed",
			payload: types.ApplyRedactionsRequest{Boxes: tooManyBoxes},
		},
		{
			name: "rejects body over size limit",
			payload: map[string]any{
				"boxes":   validBoxes,
				"padding": strings.Repeat("a", 300*1024),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newApplyRedactionsHandlerFixture(t)

			req := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/media-assets/"+assetID+"/redactions/apply", tc.payload)
			req.Req.SetPathValue("id", assetID)

			// WHEN
			fixture.handler.Handle()(req.W, req.Req)

			// THEN
			tests.AssertResponseStatus(t, req.ReqCtx, http.StatusUnprocessableEntity)

			var response struct {
				Message string `json:"message"`
			}
			tests.DecodeResponsePayload(t, req.ReqCtx, &response)
			assert.NotEmpty(t, response.Message)
			fixture.useCase.AssertNotCalled(t, "Apply", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
}
