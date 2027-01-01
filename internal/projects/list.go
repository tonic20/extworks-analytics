package projects

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tonic20/extworks-analytics/contracts"
)

type ListOptions struct {
	All     bool
	IDs     []string
	Enabled *bool
	After   string
	Limit   int
}

// List returns settings and revisions only. An empty allowlist denies all
// projects unless the caller explicitly requests all projects.
func List(ctx context.Context, pool *pgxpool.Pool, opts ListOptions) ([]contracts.Project, error) {
	rows, err := pool.Query(ctx, `SELECT settings,revision FROM projects
 WHERE id>$1 AND ($2 OR id=ANY($3::text[]))
 AND ($4::boolean IS NULL OR (settings->>'enabled')::boolean=$4)
 ORDER BY id LIMIT $5`, opts.After, opts.All, opts.IDs, opts.Enabled, opts.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (contracts.Project, error) {
		var p contracts.Project
		err := row.Scan(&p.Settings, &p.Revision)
		return p, err
	})
}
