package migrations

import (
	"context"

	authulamigrations "github.com/Authula/authula/migrations"
	"github.com/uptrace/bun"
)

func stepSummariesInitial() authulamigrations.Migration {
	return authulamigrations.Migration{
		Version: "20261227000000_step_summaries",
		Up: func(ctx context.Context, tx bun.Tx) error {
			return authulamigrations.ExecStatements(
				ctx,
				tx,
				`ALTER TABLE steps ADD COLUMN title TEXT;`,
				`ALTER TABLE steps ADD COLUMN summary TEXT;`,
			)
		},
		Down: func(ctx context.Context, tx bun.Tx) error {
			return authulamigrations.ExecStatements(
				ctx,
				tx,
				`ALTER TABLE steps DROP COLUMN IF EXISTS summary;`,
				`ALTER TABLE steps DROP COLUMN IF EXISTS title;`,
			)
		},
	}
}
