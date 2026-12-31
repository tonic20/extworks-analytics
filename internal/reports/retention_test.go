package reports

import (
	"net/url"
	"testing"
	"time"
)

func TestCohorts(t *testing.T) {
	goal := func(id string, d int) Attempt {
		v := "2"
		if d < -3 {
			v = "1"
		}
		return Attempt{Installation: id, Start: time.Unix(int64(d)*86400, 0), Day: d, Status: Goal, Dimensions: Dimensions{Channel: "Extension", Version: v}}
	}
	list := []Attempt{goal("a", 0), goal("a", -7), goal("a", 0), goal("b", -6), goal("c", -29), goal("d", -30), goal("e", -100), goal("e", -1), goal("", 0)}
	r := collectDays(list, nil).summarize(30, 0)
	if r.Counts != [3]int{1, 3, 4} || r.Frequency != [4]int{3, 1, 0, 0} || r.Overall.N != 3 || r.Overall.Cells[2] != (Cell{7, 2, 1}) || r.Overall.Cells[4].Eligible != 0 {
		t.Fatal(r)
	}
	if live := collectDays(list, nil).summarize(30, -1); live.Counts != r.Counts || live.Overall.Cells[2] != (Cell{7, 1, 0}) {
		t.Fatal("an incomplete return day must not affect retention", live)
	}
	if filtered := collectDays(list, url.Values{"version": {"1"}}).summarize(30, 0); filtered.Overall.Cells[2].Returned != 1 || filtered.Counts[0] != 0 {
		t.Fatal(filtered)
	}
	for i := range 10 {
		list = append(list, goal("busy", -i))
		if i < 5 {
			list = append(list, goal("medium", -i))
		}
	}
	if r := collectDays(list, nil).summarize(90, 0); r.Frequency != [4]int{3, 1, 1, 1} {
		t.Fatal(r.Frequency)
	}
}

// A retained activation can predate the first day loaded into the rolling window.
func TestMonthlyWindowIgnoresUnseenDays(t *testing.T) {
	var attempts []Attempt
	for _, d := range []int{-40, -16} {
		attempts = append(attempts, Attempt{Installation: "a", Day: d, Start: time.Unix(int64(d)*86400, 0), Status: Goal})
	}
	got := collectDays(attempts, nil).summarize(7, 0)
	if got.Counts != [3]int{0, 0, 1} || got.Frequency != [4]int{1, 0, 0, 0} || got.Overall.N != 0 {
		t.Fatalf("unexpected counts %v, frequency %v, cohort %d", got.Counts, got.Frequency, got.Overall.N)
	}
}
