package bootstrap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/uptrace/bun"
)

func TestBuildRepositories_RejectsAnOpenTransaction(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		db   bun.IDB
	}{
		{name: "transaction value", db: bun.Tx{}},
		{name: "transaction pointer", db: &bun.Tx{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			o := defaultOptions()
			o.apply(WithDB(tc.db))

			// WHEN
			repos, err := buildRepositories(o)

			// THEN
			assert.ErrorContains(t, err, "open transaction")
			assert.Nil(t, repos)
		})
	}
}
