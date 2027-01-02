package ingest

import (
	"time"

	"github.com/jackc/pgx/v5"
)

// Called only for newly inserted events, in the same transaction. A replay
// cannot increment a counter or attach an account to an existing event.
func (a Activity) queue(batch *pgx.Batch, project string, day time.Time) {
	if a.AccountID != "" {
		batch.Queue(`INSERT INTO account_activity(project,day,account_id,source)
 VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, project, day, a.AccountID, a.Source)
	}
	if a.Source != "web" {
		batch.Queue(`INSERT INTO daily_tool_calls(project,day,signed_in,anonymous)
 VALUES ($1,$2,$3::boolean::int,$4::boolean::int)
 ON CONFLICT (project,day) DO UPDATE SET
 signed_in=daily_tool_calls.signed_in+excluded.signed_in,
 anonymous=daily_tool_calls.anonymous+excluded.anonymous`, project, day, a.Source == "mcp", a.Source == "guest")
	}
}
