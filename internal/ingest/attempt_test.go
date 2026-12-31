package ingest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/internal/reports"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestAttemptWindow(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	midnight := time.Now().UTC().Truncate(reports.Day)
	start := midnight.Add(-5 * time.Second)
	for _, batch := range []Batch{sample(), editor()} {
		f := testdb.Projects[batch.Project]
		load := func(now time.Time) []reports.Attempt {
			t.Helper()
			list, err := reports.Load(ctx, s.Pool, f, start, midnight, now)
			if err != nil {
				t.Fatal(err)
			}
			return list
		}
		put := func(i int, at time.Time) {
			t.Helper()
			e := batch.Events[0]
			e.Name = f.Steps[i]
			e.Seq = int32(i + 1)
			e.OccurredAt = at
			e.ID = string(rune('a'+i)) + e.ID[1:]
			if i > 0 {
				e.Props = nil
			}
			// Simulate delayed delivery without coupling the fixture to wall time.
			props, _ := json.Marshal(e.Props)
			if e.Props == nil {
				props = []byte("{}")
			}
			if _, err := s.Pool.Exec(ctx, `INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 VALUES ($1,$2,$3,$4,$5,$6,$7)`, batch.Project, e.ID, e.FlowID, e.Seq, at, e.Name, props); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Pool.Exec(ctx, `INSERT INTO flows(project,flow_id,channel,browser,version,installation_id) VALUES ($1,$2,$3,$4,$5,$6)`, batch.Project, batch.Events[0].FlowID, batch.Channel, batch.Browser, batch.Version, batch.InstallationID); err != nil {
			t.Fatal(err)
		}
		put(1, start.Add(time.Second))
		if len(load(midnight)) != 0 {
			t.Fatal("missing start counted")
		}
		put(0, start)
		if got := load(midnight)[0]; got.Status != reports.Pending || got.Stage != 2 {
			t.Fatal(got)
		}
		if got := load(start.Add(reports.Window))[0]; got.Status != reports.Unknown {
			t.Fatal(got)
		}
		for i := len(f.Steps) - 1; i >= 2; i-- {
			put(i, start.Add(time.Duration(i)*10*time.Second))
		}
		got := load(midnight.Add(time.Hour))[0]
		if got.Status != reports.Goal || got.Day != 0 || got.Stage != len(f.Steps) || got.Installation != batch.InstallationID || got.Channel != "Extension" {
			t.Fatal(got)
		}
		// A repeated start remains visible but cannot move the attempt into a later period.
		_, err := s.Pool.Exec(ctx, `INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 VALUES ($1,gen_random_uuid(),$2,100,$3,$4,'{}')`, batch.Project, batch.Events[0].FlowID, midnight.Add(time.Minute), f.Steps[0])
		if err != nil {
			t.Fatal(err)
		}
		later, err := reports.Load(ctx, s.Pool, f, midnight, midnight.Add(reports.Day), midnight.Add(reports.Day))
		if err != nil || len(later) != 0 || len(load(midnight.Add(time.Hour))[0].Timeline) != len(f.Steps)+1 {
			t.Fatal(err, later)
		}
		data, err := json.Marshal(got)
		if err != nil || strings.Contains(string(data), got.Installation) {
			t.Fatal("installation leaked")
		}
	}
}
