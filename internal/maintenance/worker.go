// Package maintenance manages the single background queue.
package maintenance

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/internal/reports"
)

type Refresh struct{}

func (Refresh) Kind() string { return "refresh_activity" }

type Worker struct {
	river.WorkerDefaults[Refresh]
	Pool  *pgxpool.Pool
	Prune bool
}

func (w *Worker) Work(ctx context.Context, _ *river.Job[Refresh]) error {
	return w.Run(ctx, time.Now())
}
func Start(ctx context.Context, p *pgxpool.Pool, prune bool) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &Worker{Pool: p, Prune: prune})
	client, err := river.NewClient(riverpgxv5.New(p), &river.Config{
		Workers: workers, Queues: map[string]river.QueueConfig{"maintenance": {MaxWorkers: 1}},
		PeriodicJobs: []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return Refresh{}, &river.InsertOpts{Queue: "maintenance"}
		}, &river.PeriodicJobOpts{RunOnStart: true})},
	})
	if err != nil {
		return nil, err
	}
	return client, client.Start(ctx)
}

// Rebuild visible days before expiring raw events. Old anchors survive
// version changes and disappear after 119 days without activity.
func (w *Worker) Run(ctx context.Context, now time.Time) error {
	if _, err := w.Pool.Exec(ctx, "DELETE FROM owner_sessions WHERE expiry <= now()"); err != nil {
		return err
	}
	for _, sql := range []string{"DELETE FROM agent_changes WHERE expires_at <= now()", "DELETE FROM agent_audit WHERE created_at < now() - interval '90 days'"} {
		if _, err := w.Pool.Exec(ctx, sql); err != nil {
			return err
		}
	}
	end := now.UTC().Truncate(reports.Day)
	from := end.AddDate(0, 0, -90)
	for _, query := range []string{
		"DELETE FROM account_activity WHERE day < $1",
		"DELETE FROM daily_tool_calls WHERE day < $1",
	} {
		if _, err := w.Pool.Exec(ctx, query, from.AddDate(0, 0, 1)); err != nil {
			return err
		}
	}
	cutoff := end.AddDate(0, 0, -119)
	projects, err := contracts.List(ctx, w.Pool)
	if err != nil {
		return err
	}
	for _, funnel := range projects {
		project := funnel.ID
		if !funnel.Has("extension") && !funnel.WebRetention {
			// Expire old rows even when the owner stops collecting linked attempts.
			if _, err := w.Pool.Exec(ctx, "DELETE FROM activity WHERE project=$1 AND day < $2", project, cutoff); err != nil {
				return err
			}
			if _, err := w.Pool.Exec(ctx, "DELETE FROM activations a WHERE project=$1 AND NOT EXISTS (SELECT 1 FROM activity d WHERE d.project=a.project AND d.installation_id=a.installation_id)", project); err != nil {
				return err
			}
			continue
		}
		list, err := reports.Load(ctx, w.Pool, funnel.Settings, from, end, now)
		if err != nil {
			return err
		}
		// Traverse newest-first attempts in reverse to copy the earliest goal per day.
		type daily struct {
			id  string
			day int
			dim reports.Dimensions
		}
		seen := map[daily]bool{}
		var goals []*reports.Attempt
		for i := len(list) - 1; i >= 0; i-- {
			a := &list[i]
			key := daily{a.Installation, a.Day, a.Dimensions}
			if a.Installation != "" && a.Status == reports.Goal && !seen[key] {
				seen[key] = true
				goals = append(goals, a)
			}
		}
		if err = pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "DELETE FROM activity WHERE project=$1 AND (day >= $2 OR day < $3)", project, from, cutoff); err != nil {
				return err
			}
			columns := []string{"project", "installation_id", "day", "first_at", "browser", "version", "source"}
			_, copyErr := tx.CopyFrom(ctx, pgx.Identifier{"activity"}, columns, pgx.CopyFromSlice(len(goals), func(i int) ([]any, error) {
				a := goals[i]
				return []any{project, a.Installation, a.Start, a.Start, a.Browser, a.Version, a.Input}, nil
			}))
			if copyErr != nil {
				return copyErr
			}
			if _, err := tx.Exec(ctx, `DELETE FROM activations a WHERE project=$1 AND (first_at >= $2 OR NOT EXISTS
 (SELECT 1 FROM activity d WHERE d.project=a.project AND d.installation_id=a.installation_id))`, project, cutoff); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO activations(project,installation_id,first_at,browser,version,source)
 SELECT DISTINCT ON (installation_id) project,installation_id,first_at,browser,version,source
 FROM activity WHERE project=$1 ORDER BY installation_id,first_at,version,source
 ON CONFLICT DO NOTHING`, project)
			return err
		}); err != nil {
			return err
		}
	}
	if w.Prune {
		if _, err := w.Pool.Exec(ctx, `DELETE FROM anonymous_events WHERE ctid IN
 (SELECT ctid FROM anonymous_events WHERE occurred_at<$1 ORDER BY occurred_at LIMIT 5000)`, from); err != nil {
			return err
		}
		if _, err := w.Pool.Exec(ctx, `DELETE FROM events WHERE ctid IN
 (SELECT ctid FROM events WHERE occurred_at<$1
 AND project NOT IN (SELECT id FROM projects WHERE settings @> '{"allTime":true}')
 AND NOT EXISTS (SELECT 1 FROM projects p, jsonb_array_elements(p.settings->'funnels') f
   WHERE p.id=events.project AND f @> '{"allTime":true}' AND
   (f->'steps' ? events.name OR f->'featureEvents' ? events.name OR events.name IN (f->>'error',f->>'stop',f->>'dimension')))
 ORDER BY occurred_at LIMIT 5000)`, from); err != nil {
			return err
		}
		_, err := w.Pool.Exec(ctx, `DELETE FROM flows WHERE ctid IN (SELECT f.ctid FROM flows f
 WHERE f.created_at<$1 AND NOT EXISTS(SELECT 1 FROM events e WHERE e.project=f.project AND e.flow_id=f.flow_id) LIMIT 5000)`, from)
		return err
	}
	return nil
}
