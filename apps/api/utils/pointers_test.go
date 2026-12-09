package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSamePtr(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		left     *int
		right    *int
		expected bool
	}{
		{name: "both nil", expected: true},
		{name: "left nil", right: new(1), expected: false},
		{name: "right nil", left: new(1), expected: false},
		{name: "equal values", left: new(1), right: new(1), expected: true},
		{name: "different values", left: new(1), right: new(2), expected: false},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, SamePtr(tt.left, tt.right))
		})
	}
}
