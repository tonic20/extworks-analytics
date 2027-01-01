// Package reports reconstructs product attempts from immutable event rows.
package reports

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tonic20/extworks-analytics/contracts"
)

const (
	Goal    = "Reached goal"
	Failure = "Error"
	Short   = "Short"
	Pending = "Pending"
	Unknown = "Unknown"
	Window  = 30 * time.Minute
	Day     = 24 * time.Hour
)

type Step struct {
	Key     string `json:"key"`
	Seconds int    `json:"sec"`
	Prop    string `json:"prop"`
}
type Dimensions struct {
	Channel string `json:"channel"`
	Browser string `json:"browser"`
	Version string `json:"version"`
	Input   string `json:"input"`
}
type Attempt struct {
	Dimensions
	ID           string    `json:"id"`
	Installation string    `json:"-"`
	Start        time.Time `json:"-"`
	Time         int64     `json:"time"`
	Day          int       `json:"day"`
	Stage        int       `json:"stage"`
	Status       string    `json:"status"`
	Reason       string    `json:"reason"`
	Timeline     []Step    `json:"timeline"`
}

func display(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Rows arrive in sequence order. Only the first terminal outcome wins.
// Feature events after a goal still contribute to reach and the timeline.
func (a *Attempt) apply(f contracts.Settings, when time.Time, name string, prop string) {
	elapsed := when.Sub(a.Start)
	if elapsed < 0 || (!f.AllTime && elapsed > Window) {
		return
	}
	a.Timeline = append(a.Timeline, Step{name, int(elapsed / time.Second), prop})
	if a.Status != Pending && a.Status != Unknown {
		return
	}
	switch name {
	case f.Error:
		a.Status = Failure
		a.Reason = prop
		if a.Reason == "" {
			a.Reason = "other"
		}
	case f.Stop:
		a.Status = Short
		a.Reason = "short"
	case f.Steps[a.Stage]:
		a.Stage++
		if a.Stage == len(f.Steps) {
			a.Status = Goal
			a.Reason = ""
		}
	}
}

// Load attributes each attempt to its first start and includes steps across
// midnight. The exclusive upper bound applies to starts only.
func Load(ctx context.Context, pool *pgxpool.Pool, f contracts.Settings, from, until, now time.Time) ([]Attempt, error) {
	// Ingestion allows a small client clock skew. Show committed steps dated
	// today immediately, while timing pending attempts by the server clock.
	through := now
	if until.After(now) {
		through = until.Add(-time.Microsecond)
	}
	if limit := until.Add(Window); !f.AllTime && limit.Before(through) {
		through = limit
	}
	var names []string
	if f.AllTime && f.FunnelID != "" {
		names = (contracts.Funnel{Steps: f.Steps, Error: f.Error, Stop: f.Stop, Dimension: f.Dimension, FeatureEvents: f.FeatureEvents}).Names()
	}
	rows, err := pool.Query(ctx, `SELECT e.flow_id::text, f.channel,f.browser,coalesce(f.version,''),coalesce(f.installation_id::text,''),
 e.occurred_at,e.name,
 (e.name=$2 AND (e.seq=1 OR NOT EXISTS (
   SELECT 1 FROM events prior WHERE prior.project=$1 AND prior.flow_id=e.flow_id
   AND prior.seq<e.seq AND prior.name=$2))),
 CASE WHEN e.props='{}' THEN '' ELSE coalesce(jsonb_path_query_first(e.props,'$.*') #>> '{}','') END
 FROM events e JOIN flows f USING(project,flow_id)
 WHERE e.project=$1 AND e.occurred_at >= $3 AND e.occurred_at <= $4
 AND ($5::text[] IS NULL OR e.name=ANY($5))
 ORDER BY e.flow_id,e.seq`, f.ID, f.Steps[0], from, through, names)
	if err != nil {
		return nil, err
	}
	var out []Attempt
	var a *Attempt
	var id, name, installation string
	var when time.Time
	var prop string
	var first bool
	var d Dimensions
	_, err = pgx.ForEachRow(rows, []any{&id, &d.Channel, &d.Browser, &d.Version, &installation, &when, &name, &first, &prop}, func() error {
		if a == nil || a.ID != id {
			if !first || !when.Before(until) {
				return nil
			}
			d.Channel = display(d.Channel)
			d.Browser = display(d.Browser)
			if d.Channel == "Web" && !f.WebRetention {
				installation = ""
			}
			// A secondary funnel can start at a mode-specific action without
			// repeating the primary start's source property.
			if rule := f.Events[name]; rule.Key != "" {
				d.Input = display(prop)
			} else if f.FunnelID != "" && rule.Source != "" {
				d.Input = display(rule.Source)
			}
			start := when.UTC()
			out = append(out, Attempt{Dimensions: d, ID: id, Installation: installation, Start: start, Time: start.UnixMilli(), Day: int(start.Truncate(Day).Sub(until.Truncate(Day))/Day) + 1, Status: Pending, Timeline: make([]Step, 0, len(f.Steps))})
			a = &out[len(out)-1]
			if !f.AllTime && !now.Before(start.Add(Window)) {
				a.Status = Unknown
				a.Reason = "unknown"
			}
		}
		a.apply(f, when, name, prop)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The index streams steps in sequence order. Only attempts need a time sort.
	slices.SortFunc(out, func(a, b Attempt) int {
		if diff := b.Start.Compare(a.Start); diff != 0 {
			return diff
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, nil
}
