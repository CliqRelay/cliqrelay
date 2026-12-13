package models

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/constants"
)

func newTestRedactionBoxes(count int) []RedactionBox {
	boxes := make([]RedactionBox, count)
	for i := range boxes {
		boxes[i] = RedactionBox{
			X:      float64(i%20) * 0.05,
			Y:      float64(i/20) * 0.05,
			Width:  0.04,
			Height: 0.04,
			Mode:   MaskModeBlur,
		}
	}

	return boxes
}

func TestValidateRedactionBoxes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		boxes   []RedactionBox
		wantErr error
	}{
		{
			name:  "accepts a single valid box",
			boxes: []RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: MaskModeBlur}},
		},
		{
			name: "accepts adjacent boxes",
			boxes: []RedactionBox{
				{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: MaskModeSolid},
				{X: 0.3, Y: 0.1, Width: 0.2, Height: 0.2, Mode: MaskModeBlur},
			},
		},
		{
			name: "accepts overlapping boxes",
			boxes: []RedactionBox{
				{X: 0.1, Y: 0.1, Width: 0.3, Height: 0.3, Mode: MaskModeBlur},
				{X: 0.2, Y: 0.2, Width: 0.3, Height: 0.3, Mode: MaskModeBlur},
			},
		},
		{
			name:  "accepts a box exactly within the image bounds",
			boxes: []RedactionBox{{X: 0.8, Y: 0.8, Width: 0.2, Height: 0.2, Mode: MaskModeBlur}},
		},
		{
			name:  "accepts the maximum allowed number of boxes",
			boxes: newTestRedactionBoxes(MaxRedactionBoxes),
		},
		{
			name:    "rejects an empty box list",
			boxes:   nil,
			wantErr: constants.ErrInvalidRedaction,
		},
		{
			name:    "rejects more boxes than the maximum allowed",
			boxes:   newTestRedactionBoxes(MaxRedactionBoxes + 1),
			wantErr: constants.ErrInvalidRedaction,
		},
		{
			name:    "rejects an unknown mask mode",
			boxes:   []RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: "pixelate"}},
			wantErr: constants.ErrInvalidRedaction,
		},
		{
			name:    "rejects a box exceeding the right image bounds",
			boxes:   []RedactionBox{{X: 0.9, Y: 0.1, Width: 0.2, Height: 0.2, Mode: MaskModeBlur}},
			wantErr: constants.ErrInvalidRedaction,
		},
		{
			name:    "rejects a box exceeding the bottom image bounds",
			boxes:   []RedactionBox{{X: 0.1, Y: 0.9, Width: 0.2, Height: 0.2, Mode: MaskModeBlur}},
			wantErr: constants.ErrInvalidRedaction,
		},
		{
			name:    "rejects a box narrower than the minimum size",
			boxes:   []RedactionBox{{X: 0.1, Y: 0.1, Width: 0.001, Height: 0.2, Mode: MaskModeBlur}},
			wantErr: constants.ErrInvalidRedaction,
		},
		{
			name:    "rejects a box shorter than the minimum size",
			boxes:   []RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.001, Mode: MaskModeBlur}},
			wantErr: constants.ErrInvalidRedaction,
		},
		{
			name:    "rejects a box with a negative position",
			boxes:   []RedactionBox{{X: -0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: MaskModeBlur}},
			wantErr: constants.ErrInvalidRedaction,
		},
		{
			name:    "rejects a box with non-finite coordinates",
			boxes:   []RedactionBox{{X: math.NaN(), Y: 0.1, Width: 0.2, Height: 0.2, Mode: MaskModeBlur}},
			wantErr: constants.ErrInvalidRedaction,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// WHEN
			err := ValidateRedactionBoxes(tc.boxes)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
		})
	}
}
