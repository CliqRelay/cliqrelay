package migrations

import (
	"context"

	authulamigrations "github.com/Authula/authula/migrations"
	"github.com/uptrace/bun"
)

func mediaAssetsRedactions() authulamigrations.Migration {
	return authulamigrations.Migration{
		Version: "20261209000000_media_assets_redactions",
		Up: func(ctx context.Context, tx bun.Tx) error {
			return authulamigrations.ExecStatements(
				ctx,
				tx,
				`ALTER TABLE media_assets ADD COLUMN IF NOT EXISTS redactions JSONB;`,
			)
		},
		Down: func(ctx context.Context, tx bun.Tx) error {
			return authulamigrations.ExecStatements(
				ctx,
				tx,
				`ALTER TABLE media_assets DROP COLUMN IF EXISTS redactions;`,
			)
		},
	}
}
