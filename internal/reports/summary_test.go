package reports

import (
	"bytes"
	"net/url"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestAllTimeRatesIncludePendingStarts(t *testing.T) {
	f := testdb.Projects["sample-store"]
	f.WebRetention, f.AllTime = false, true
	list := make([]Attempt, 10)
	for i := range list {
		list[i] = Attempt{Stage: 1, Status: Pending, Dimensions: Dimensions{Input: "Form"}}
	}
	list[0].Stage, list[0].Status = len(f.Steps), Goal
	r := Summarize(f, 7, time.Now().UTC().Truncate(Day), list, nil, false)
	for _, row := range []Stats{r.Now, r.History[6], r.Mix[0]} {
		if row.Open != 9 || row.Metrics[2] != 10.0 || row.Metrics[3] != 0.0 {
			t.Fatal(row)
		}
	}
}

func TestSummary(t *testing.T) {
	a := Attempt{ID: "first", Installation: "i", Status: Goal, Stage: 4, Dimensions: Dimensions{Input: "File", Browser: "Chrome", Version: "1.0", Channel: "Extension"}, Timeline: []Step{{"theme_selected", 1, "tape"}, {"theme_selected", 2, "tape"}, {"file_export_requested", 3, ""}}}
	b := a
	b.Status = Pending
	b.Input = "Tab"
	b.ID = "second"
	b.Stage = 1
	c := a
	c.Status = Failure
	c.Day = -1
	c.ID = "third"
	c.Reason = "engine"
	c.Stage = 2
	c.Timeline = nil
	old := c
	old.Day = -7
	list := []Attempt{a, b, c, old}
	end := time.Now().UTC().Truncate(Day)
	r := Summarize(testdb.Projects["sample-editor"], 7, end, list, url.Values{"flow": {"first"}, "choice": {"Tape"}}, true)
	if r.Now.N != 3 || r.Now.Open != 1 || r.Now.Metrics[2] != 50.0 || r.Now.Metrics[3] != 50.0 || r.Prev.N != 1 || r.Stages[1].N != 2 || r.Losses[0].N != 1 {
		t.Fatal(r.Now)
	}
	if r.Events[0].Reach != 2 || r.Events[0].Count != 4 || r.Events[1].Count != 1 || r.Eligible["File"] != 2 || r.Choices[0].N != 2 || r.Versions["1.0"][6].G != 1 || r.Total != 2 || len(r.Related) != 3 {
		t.Fatal(r)
	}
	var buf bytes.Buffer
	if err := r.CSV(&buf); err != nil || !bytes.Contains(buf.Bytes(), []byte("100.0%")) {
		t.Fatal(buf.String())
	}
	q := url.Values{"input": {"File"}, "offset": {"12"}}
	for range 14 {
		list = append(list, a)
	}
	r = Summarize(testdb.Projects["sample-editor"], 90, end, list, q, true)
	if r.Total != 17 || len(r.Rows) != 5 || r.Prev.N != 0 {
		t.Fatal(r.Total)
	}
}
