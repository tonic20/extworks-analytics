package ingest

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/internal/reports"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestUnlinkedExtensionGoal(t *testing.T) {
	s := testStore(t)
	handler := Handler(s)
	ctx := t.Context()
	b := sample()
	b.InstallationID = ""
	b.Unlinked = true
	f := testdb.Projects[b.Project]
	now := time.Now().UTC()
	for i, name := range f.Steps {
		event := &b.Events[0]
		event.Name = name
		event.ID = string(rune('a'+i)) + event.ID[1:]
		event.Seq = int32(i + 1)
		event.OccurredAt = now.Add(time.Duration(i) * time.Second)
		if i > 0 {
			event.Props = nil
		}
		body, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		if w := post(handler, string(body), "application/json"); w.Code != http.StatusOK {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	end := now.Add(time.Minute)
	attempts, err := reports.Load(ctx, s.Pool, f, now.Add(-time.Minute), end, end)
	if err != nil || len(attempts) != 1 {
		t.Fatal(attempts, err)
	}
	a := attempts[0]
	if a.Installation != "" || a.Channel != "Extension" || a.Version != b.Version || a.Status != reports.Goal {
		t.Fatal(a)
	}
	if _, err := s.Insert(ctx, sample()); err != ErrConflict {
		t.Fatal("linked replay must conflict", err)
	}
}
