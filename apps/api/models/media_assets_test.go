package models

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CliqRelay/cliqrelay/constants"
)

func TestValidateRedactionBoxes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		boxes   []RedactionBox
		wantErr bool
	}{
		{name: "empty", boxes: nil, wantErr: true},
		{
			name:  "valid single box",
			boxes: []RedactionBox{{X: 0.1, Y: 0.2, Width: 0.2, Height: 0.1}},
		},
		{
			name: "valid adjacent boxes",
			boxes: []RedactionBox{
				{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: MaskModeSolid},
				{X: 0.3, Y: 0.1, Width: 0.2, Height: 0.2, Mode: MaskModeBlur},
			},
		},
		{
			name:    "unknown mask mode",
			boxes:   []RedactionBox{{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2, Mode: "pixelate"}},
			wantErr: true,
		},
		{
			name:    "exceeds bounds",
			boxes:   []RedactionBox{{X: 0.9, Y: 0.1, Width: 0.2, Height: 0.2}},
			wantErr: true,
		},
		{
			name:    "too small",
			boxes:   []RedactionBox{{X: 0.1, Y: 0.1, Width: 0.001, Height: 0.2}},
			wantErr: true,
		},
		{
			name: "overlapping boxes are allowed",
			boxes: []RedactionBox{
				{X: 0.1, Y: 0.1, Width: 0.3, Height: 0.3},
				{X: 0.2, Y: 0.2, Width: 0.3, Height: 0.3},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateRedactionBoxes(tc.boxes)
			if tc.wantErr {
				assert.Error(t, err)
				assert.True(t, errors.Is(err, constants.ErrInvalidRedaction))
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestValidateRedactionBoxes_BoxCountLimit(t *testing.T) {
	t.Parallel()

	makeBoxes := func(count int) []RedactionBox {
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

	assert.NoError(t, ValidateRedactionBoxes(makeBoxes(MaxRedactionBoxes)))
	assert.ErrorIs(t, ValidateRedactionBoxes(makeBoxes(MaxRedactionBoxes+1)), constants.ErrInvalidRedaction)
}
