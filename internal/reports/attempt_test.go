package reports

import (
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestOrderedOutcomes(t *testing.T) {
	f := testdb.Projects["sample-board"]
	for _, tc := range []struct {
		keys  []string
		want  string
		delay time.Duration
	}{
		{[]string{f.Steps[2], f.Steps[1]}, Pending, 0},
		{[]string{f.Steps[1], f.Steps[2], f.Error}, Goal, Window},
		{[]string{f.Steps[1], f.Steps[2]}, Pending, Window + 1},
		{[]string{f.Error, f.Steps[1], f.Steps[2]}, Failure, 0},
		{[]string{f.Stop, f.Steps[1]}, Short, 0},
	} {
		a := Attempt{Start: time.Now(), Status: Pending}
		a.apply(f, a.Start, f.Steps[0], "")
		for _, key := range tc.keys {
			a.apply(f, a.Start.Add(tc.delay), key, "")
		}
		if a.Status != tc.want {
			t.Fatal(a)
		}
	}
}
