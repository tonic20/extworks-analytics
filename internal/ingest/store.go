package ingest

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tonic20/extworks-analytics/contracts"
)

type Store struct{ Pool *pgxpool.Pool }

var ErrConflict = errors.New("conflicting flow or event")

func requireMatch(row pgx.Row) error {
	var same bool
	if err := row.Scan(&same); err != nil {
		return err
	}
	if !same {
		return ErrConflict
	}
	return nil
}

// Insert validates the whole request before opening a short transaction.
// A separate comparison after each insert sees concurrent commits under
// READ COMMITTED without rewriting rows when clients retry.
func (s Store) Insert(ctx context.Context, b Batch) (int, error) {
	p, err := contracts.Lookup(ctx, s.Pool, b.Project)
	if err != nil {
		return 0, err
	}
	if !p.Enabled {
		return 0, errInvalid
	}
	if err := b.Validate(time.Now(), p.Settings); err != nil {
		return 0, err
	}
	return s.insertValidated(ctx, b)
}

func (s Store) insertValidated(ctx context.Context, b Batch) (int, error) {
	events := slices.Clone(b.Events)
	slices.SortFunc(events, func(a, b Event) int {
		if a.FlowID != b.FlowID {
			return strings.Compare(a.FlowID, b.FlowID)
		}
		return strings.Compare(a.ID, b.ID)
	})
	var queries, activity pgx.Batch
	var lastFlow string
	inserted := 0
	for _, e := range events {
		onInsert := func(tag pgconn.CommandTag) error {
			if tag.RowsAffected() == 1 {
				inserted++
				if e.Activity != nil {
					e.Activity.queue(&activity, b.Project, e.OccurredAt.UTC())
				}
			}
			return nil
		}
		if b.Channel == "event" {
			if e.Props == nil {
				e.Props = map[string]string{}
			}
			args := []any{b.Project, e.ID, b.Browser, b.Version, e.OccurredAt, e.Name, e.Props}
			queries.Queue(`INSERT INTO anonymous_events(project,event_id,browser,version,occurred_at,name,props)
 VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, args...).Exec(onInsert)
			queries.Queue(`SELECT browser=$3 AND version=$4 AND occurred_at=$5 AND name=$6 AND props=$7
 FROM anonymous_events WHERE project=$1 AND event_id=$2`, args...).QueryRow(requireMatch)
			continue
		}
		if lastFlow != e.FlowID {
			lastFlow = e.FlowID
			args := []any{b.Project, e.FlowID, b.Channel, b.Browser, b.Version, b.InstallationID}
			queries.Queue(`INSERT INTO flows (project,flow_id,channel,browser,version,installation_id)
 VALUES ($1,$2,$3,$4,nullif($5,''),nullif($6,'')::uuid)
 ON CONFLICT DO NOTHING`, args...)
			queries.Queue(`SELECT channel=$3 AND browser=$4
 AND version IS NOT DISTINCT FROM nullif($5,'')
 AND installation_id IS NOT DISTINCT FROM nullif($6,'')::uuid
 FROM flows WHERE project=$1 AND flow_id=$2`, args...).QueryRow(requireMatch)
		}
		if e.Props == nil {
			e.Props = map[string]string{}
		}
		args := []any{b.Project, e.ID, e.FlowID, e.Seq, e.OccurredAt, e.Name, e.Props}
		queries.Queue(`INSERT INTO events (project,event_id,flow_id,seq,occurred_at,name,props)
 VALUES ($1,$2,$3,$4,$5,$6,$7)
 ON CONFLICT (project,event_id) DO NOTHING`, args...).Exec(onInsert)
		queries.Queue(`SELECT flow_id=$3 AND seq=$4 AND occurred_at=$5 AND name=$6 AND props=$7
 FROM events WHERE project=$1 AND event_id=$2`, args...).QueryRow(requireMatch)
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.SendBatch(ctx, &queries).Close(); err != nil || activity.Len() == 0 {
			return err
		}
		return tx.SendBatch(ctx, &activity).Close()
	})
	if err != nil {
		var dbErr *pgconn.PgError
		if errors.As(err, &dbErr) && dbErr.Code == "23505" {
			return 0, ErrConflict
		}
		return 0, err
	}
	return inserted, nil
}
