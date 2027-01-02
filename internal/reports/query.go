package reports

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tonic20/extworks-analytics/contracts"
	"golang.org/x/sync/singleflight"
)

// Reader shares one immutable aggregate between authorized clients. Never cache journey
// rows, installation IDs or the live anonymous event breakdown.
type Reader struct {
	latest  atomic.Pointer[snapshot]
	pending singleflight.Group
	changes sync.Map
}

// EventsChanged runs after commit. No report work runs on the ingestion path.
func (r *Reader) EventsChanged(project string) {
	r.changes.Store(project, time.Now().UnixNano())
}

// LiveVersion also advances without writes as pending attempts time out.
func (r *Reader) LiveVersion(project string, now time.Time) string {
	last, _ := r.changes.Load(project)
	return fmt.Sprintf("%v/%d", last, now.Unix()/30)
}

// Live reports skip the comparison period. Keep two prior days of raw
// attempts to cover delayed events and the hourly activity refresh.
func rawDays(span int, q url.Values) int {
	if q.Get("includeToday") == "1" {
		return max(span, 3)
	}
	return min(90, 2*span)
}

func reportEnd(now time.Time, q url.Values) time.Time {
	end := now.UTC().Truncate(Day)
	if q.Get("includeToday") == "1" {
		return end.Add(Day)
	}
	return end
}

type snapshot struct {
	filter string
	until  time.Time
	report Report
}

func (r *Reader) Query(ctx context.Context, pool *pgxpool.Pool, key string, p contracts.Project, span int, q url.Values, now time.Time) (Report, error) {
	end := reportEnd(now, q)
	if key == "journeys" {
		return calculate(ctx, pool, p, span, q, now, true)
	}
	report, err := r.aggregate(ctx, pool, p, span, q, now)
	if err != nil {
		return Report{}, err
	}
	if key == "events" && q.Get("input") == "" && q.Get("channel") == "" {
		start := end.AddDate(0, 0, -span)
		if span == 0 {
			if err := pool.QueryRow(ctx, `SELECT coalesce(min(occurred_at),$2::timestamptz) FROM anonymous_events WHERE project=$1`, p.ID, end).Scan(&start); err != nil {
				return Report{}, err
			}
			start = start.UTC().Truncate(Day)
			// Both dashboard series use zero-based daily buckets. Extend only
			// this response if standalone traffic predates the first attempt.
			n := len(report.History)
			if first := end.AddDate(0, 0, -n); start.After(first) {
				start = first
			} else if extra := int(end.Sub(start)/Day) - n; extra > 0 {
				report.History = append(days(1-n-extra, extra), report.History...)
				events := make([]*EventRow, len(report.Events))
				for i, event := range report.Events {
					copyRow := *event
					copyRow.Daily = append(make([]int, extra), event.Daily...)
					events[i] = &copyRow
				}
				report.Events = events
			}
			report.AnonymousSince = start.Format(time.DateOnly)
		}
		rows, err := pool.Query(ctx, `WITH counts AS (
 SELECT name,browser,version, (occurred_at AT TIME ZONE 'UTC')::date -
   ($2::timestamptz AT TIME ZONE 'UTC')::date AS day, count(*) AS n FROM anonymous_events
 WHERE project=$1 AND occurred_at >= $2 AND occurred_at < $3 AND ($4='' OR lower(browser)=lower($4)) AND ($5='' OR version=$5)
 GROUP BY GROUPING SETS ((name,day),(name,browser,version))),
 breakdown AS (
 SELECT name,browser,version,n FROM counts WHERE day IS NULL
 ORDER BY n DESC,name,browser,version LIMIT 100)
 SELECT name,sum(n)::bigint AS total,jsonb_object_agg(day,n),
   (SELECT coalesce(jsonb_agg(jsonb_build_object('browser',browser,'version',version,'count',n)
     ORDER BY n DESC,browser,version),'[]') FROM breakdown b WHERE b.name=c.name)
 FROM counts c WHERE day IS NOT NULL GROUP BY name ORDER BY total DESC,name`, p.ID, start, end, q.Get("browser"), q.Get("version"))
		if err != nil {
			return Report{}, err
		}
		report.Anonymous, err = pgx.CollectRows(rows, pgx.RowToStructByPos[AnonymousCount])
		if err != nil {
			return Report{}, err
		}
	}
	return report, nil
}

func (r *Reader) aggregate(ctx context.Context, pool *pgxpool.Pool, p contracts.Project, span int, q url.Values, now time.Time) (Report, error) {
	filter := fmt.Sprintf("%s:%d:%d:%d:%q", p.ID, p.Revision, span, now.UTC().Truncate(Day).Unix(),
		[]string{p.FunnelID, q.Get("browser"), q.Get("channel"), q.Get("version"), q.Get("input")})
	if q.Get("includeToday") == "1" {
		filter += ":" + r.LiveVersion(p.ID, now)
	}
	// A tab switch may cancel the first caller while another tab still needs the same report.
	result := r.pending.DoChan(filter, func() (any, error) {
		if cached := r.latest.Load(); cached != nil && cached.filter == filter && now.Before(cached.until) {
			return cached, nil
		}
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		report, err := calculate(work, pool, p, span, q, now, false)
		if err != nil {
			return nil, err
		}
		entry := &snapshot{filter, now.Add(30 * time.Second), report}
		r.latest.Store(entry)
		return entry, nil
	})
	select {
	case <-ctx.Done():
		return Report{}, ctx.Err()
	case completed := <-result:
		if completed.Err != nil {
			return Report{}, completed.Err
		}
		return completed.Val.(*snapshot).report, nil
	}
}

func calculate(ctx context.Context, pool *pgxpool.Pool, p contracts.Project, span int, q url.Values, now time.Time, details bool) (Report, error) {
	project := p.ID
	end := reportEnd(now, q)
	var first *time.Time
	query := "SELECT min(occurred_at) FROM events WHERE project=$1"
	args := []any{project}
	if p.FunnelID != "" || len(p.Funnels) > 0 {
		query += " AND name=$2"
		args = append(args, p.Steps[0])
	}
	if err := pool.QueryRow(ctx, query, args...).Scan(&first); err != nil {
		return Report{}, err
	}
	days := rawDays(span, q)
	if p.AllTime && span == 0 {
		span = 1
		if first != nil {
			span = max(1, int(end.Sub(first.UTC().Truncate(Day))/Day))
		}
		days = span
	}
	attempts, err := Load(ctx, pool, p.Settings, end.AddDate(0, 0, -days), end, now)
	if err != nil {
		return Report{}, err
	}
	report := Summarize(p.Settings, span, end, attempts, q, details)
	if first != nil {
		report.Since = first.UTC().Format(time.DateOnly)
	}
	if q.Get("includeToday") == "1" || report.Since == "" || report.Since > end.AddDate(0, 0, -2*span).Format(time.DateOnly) {
		report.Prev = Stats{}
		report.Previous = nil
	}
	if !details && len(p.Funnels) > 0 {
		for _, f := range p.Funnels {
			child := p
			child.Settings, _ = p.Funnel(f.ID)
			period := span
			filters := q
			if f.AllTime {
				period = 0
				filters = url.Values{"includeToday": {"1"}, "channel": q["channel"], "browser": q["browser"], "version": q["version"], "input": q["input"]}
			}
			result, err := calculate(ctx, pool, child, period, filters, now, false)
			if err != nil {
				return Report{}, err
			}
			report.Funnels = append(report.Funnels, FunnelSummary{ID: f.ID, Now: result.Now, Stages: result.Stages, Losses: result.Losses})
		}
	}
	if p.FunnelID == "" && (p.Has("extension") || p.WebRetention) && !details {
		activity, err := Retention(ctx, pool, p.Settings, span, end, q, attempts)
		if err != nil {
			return Report{}, err
		}
		report.Activity = &activity
	}

	return report, nil
}
