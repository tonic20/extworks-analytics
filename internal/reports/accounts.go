package reports

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AccountDay struct {
	Date      string `json:"date"`
	Web       int64  `json:"web"`
	MCP       int64  `json:"mcp"`
	Combined  int64  `json:"combined"`
	SignedIn  int64  `json:"signed_in"`
	Anonymous int64  `json:"anonymous"`
}

// Account activity is independent of browser retention. Omit dates before
// the first observation and include quiet days after collection begins.
func AccountActivity(ctx context.Context, pool *pgxpool.Pool, project string, days int, now time.Time) ([]AccountDay, error) {
	end := now.UTC().Truncate(Day)
	rows, err := pool.Query(ctx, `WITH members AS (
 SELECT day, count(*) FILTER (WHERE source='web') AS web,
 count(*) FILTER (WHERE source='mcp') AS mcp, count(DISTINCT account_id) AS combined
 FROM account_activity WHERE project=$1 AND day BETWEEN $2 AND $3 GROUP BY day
), dates AS (
 SELECT $2::date+i AS day FROM generate_series(0,$3::date-$2::date) AS i
 WHERE $2::date+i >= least((SELECT min(day) FROM account_activity WHERE project=$1),
                           (SELECT min(day) FROM daily_tool_calls WHERE project=$1))
)
SELECT to_char(d.day,'YYYY-MM-DD'),coalesce(web,0),coalesce(mcp,0),coalesce(combined,0),
       coalesce(signed_in,0),coalesce(anonymous,0)
FROM dates d LEFT JOIN members USING(day)
LEFT JOIN daily_tool_calls t ON t.project=$1 AND t.day=d.day ORDER BY d.day`,
		project, end.AddDate(0, 0, 1-days), end)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AccountDay])
}
