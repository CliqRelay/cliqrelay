package media_assets_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/CliqRelay/cliqrelay/constants"
	handlersmediaassets "github.com/CliqRelay/cliqrelay/handlers/media_assets"
	"github.com/CliqRelay/cliqrelay/models"
	"github.com/CliqRelay/cliqrelay/tests"
	"github.com/CliqRelay/cliqrelay/types"
)

func TestApplyRedactionsHandler(t *testing.T) {
	t.Parallel()

	validRequest := types.ApplyRedactionsRequest{
		Boxes: []models.RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}},
	}

	tooManyBoxes := make([]models.RedactionBox, models.MaxRedactionBoxes+1)
	for i := range tooManyBoxes {
		tooManyBoxes[i] = models.RedactionBox{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: models.MaskModeBlur}
	}

	cases := []struct {
		name           string
		payload        any
		setup          func(*tests.MockRedactionsUseCase, string)
		expectedStatus int
		expectedBody   string
	}{
		{
			name:    "success",
			payload: validRequest,
			setup: func(uc *tests.MockRedactionsUseCase, assetID string) {
				uc.On("Apply", mock.Anything, mock.Anything, assetID, mock.Anything).
					Return(&models.MediaAsset{
						ID:          uuid.MustParse(assetID),
						StoragePath: "uploads/guides/g/steps/s/1.webp",
					}, nil).
					Once()
			},
			expectedStatus: http.StatusOK,
			expectedBody:   "uploads/guides/g/steps/s/1.webp",
		},
		{
			name: "invalid boxes",
			payload: types.ApplyRedactionsRequest{
				Boxes: []models.RedactionBox{
					{X: 0.9, Y: 0.1, Width: 0.3, Height: 0.3, Mode: models.MaskModeBlur},
				},
			},
			setup:          func(*tests.MockRedactionsUseCase, string) {},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name:           "too many boxes",
			payload:        types.ApplyRedactionsRequest{Boxes: tooManyBoxes},
			setup:          func(*tests.MockRedactionsUseCase, string) {},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "body over limit",
			payload: map[string]any{
				"boxes":   validRequest.Boxes,
				"padding": strings.Repeat("a", 300*1024),
			},
			setup:          func(*tests.MockRedactionsUseCase, string) {},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name:    "asset not found",
			payload: validRequest,
			setup: func(uc *tests.MockRedactionsUseCase, assetID string) {
				uc.On("Apply", mock.Anything, mock.Anything, assetID, mock.Anything).
					Return(nil, constants.ErrMediaAssetNotFound).
					Once()
			},
			expectedStatus: http.StatusNotFound,
			expectedBody:   constants.ErrMediaAssetNotFound.Error(),
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assetID := uuid.New().String()
			mockUseCase := new(tests.MockRedactionsUseCase)
			tt.setup(mockUseCase, assetID)

			handler := handlersmediaassets.NewApplyRedactionsHandler(mockUseCase)
			req := tests.NewHandlerRequest(t, http.MethodPost, "/api/v1/media-assets/"+assetID+"/redactions/apply", tt.payload)
			req.Req.SetPathValue("id", assetID)
			handler.Handle()(req.W, req.Req)

			tests.AssertResponseStatus(t, req.ReqCtx, tt.expectedStatus)
			if tt.expectedBody != "" {
				if tt.expectedStatus == http.StatusOK {
					tests.AssertResponseContains(t, req.ReqCtx, "media_asset.storage_path", tt.expectedBody)
				} else {
					tests.AssertResponseMessage(t, req.ReqCtx, tt.expectedBody)
				}
			}

			mockUseCase.AssertExpectations(t)
		})
	}
}
