package reports

import (
	"context"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tonic20/extworks-analytics/contracts"
)

var offsets = [...]int{1, 3, 7, 14, 30}

type Cell struct {
	Offset   int `json:"offset"`
	Eligible int `json:"eligible"`
	Returned int `json:"returned"`
}
type Cohort struct {
	Start int     `json:"start"`
	End   int     `json:"end"`
	N     int     `json:"n"`
	Cells [5]Cell `json:"cells"`
}
type Point struct {
	Day    int    `json:"day"`
	Counts [3]int `json:"counts"`
}
type Activity struct {
	Counts    [3]int   `json:"counts"`
	Frequency [4]int   `json:"frequency"`
	Trend     []Point  `json:"trend"`
	Rows      []Cohort `json:"rows"`
	Overall   Cohort   `json:"overall"`
}

func cohort(start, end int) Cohort {
	c := Cohort{Start: start, End: end}
	for i, n := range offsets {
		c.Cells[i].Offset = n
	}
	return c
}
func (c *Cohort) add(first int, days map[int]bool, lastComplete int) {
	c.N++
	for i, n := range offsets {
		if first+n > lastComplete {
			continue
		}
		c.Cells[i].Eligible++
		if days[first+n] {
			c.Cells[i].Returned++
		}
	}
}

type activation struct {
	start   time.Time
	day     int
	matches bool
}

// Keep one activation per installation and one membership per active day.
// Retained activity rows do not need full attempts or timelines.
type activityDays struct {
	first   map[string]activation
	history map[string]map[int]bool
	byDay   map[int]map[string]bool
}

func collectDays(list []Attempt, q url.Values) *activityDays {
	a := &activityDays{map[string]activation{}, map[string]map[int]bool{}, map[int]map[string]bool{}}
	for i := range list {
		if list[i].Status == Goal {
			a.add(&list[i], q)
		}
	}
	return a
}
func (a *activityDays) add(goal *Attempt, q url.Values) {
	id, day := goal.Installation, goal.Day
	if id == "" || day > 0 {
		return
	}
	matched := goal.matches(q)
	if old, ok := a.first[id]; !ok || goal.Start.Before(old.start) {
		a.first[id] = activation{goal.Start, day, matched}
	}
	if a.history[id] == nil {
		a.history[id] = map[int]bool{}
	}
	a.history[id][day] = true
	if matched {
		if a.byDay[day] == nil {
			a.byDay[day] = map[string]bool{}
		}
		a.byDay[day][id] = true
	}
}

func (a *activityDays) summarize(span, lastComplete int) Activity {
	r := Activity{Overall: cohort(1-span, 0)}
	for d := 1 - span; d <= 0; d += 7 {
		r.Rows = append(r.Rows, cohort(d, min(0, d+6)))
	}
	for id, f := range a.first {
		if f.day <= -span || !f.matches {
			continue
		}
		r.Rows[(f.day+span-1)/7].add(f.day, a.history[id], lastComplete)
		r.Overall.add(f.day, a.history[id], lastComplete)
	}
	// Count active days per installation in each rolling window.
	start := 1 - span - 29
	weekly, monthly := map[string]int{}, map[string]int{}
	advance := func(counts map[string]int, day, width int) {
		// Only evict days that entered this window during the scan.
		if day-width >= start {
			for id := range a.byDay[day-width] {
				if counts[id] <= 1 {
					delete(counts, id)
				} else {
					counts[id]--
				}
			}
		}
		for id := range a.byDay[day] {
			counts[id]++
		}
	}
	for day := start; day <= 0; day++ {
		advance(weekly, day, 7)
		advance(monthly, day, 30)
		if day > -span {
			r.Counts = [3]int{len(a.byDay[day]), len(weekly), len(monthly)}
			r.Trend = append(r.Trend, Point{Day: day, Counts: r.Counts})
		}
	}
	for _, n := range monthly {
		switch {
		case n == 1:
			r.Frequency[0]++
		case n <= 3:
			r.Frequency[1]++
		case n <= 7:
			r.Frequency[2]++
		default:
			r.Frequency[3]++
		}
	}
	return r
}

// Retention combines retained history with fresh attempts. Replacing the
// overlapping dates lets a delayed failure invalidate a previously seen goal.
func Retention(ctx context.Context, p *pgxpool.Pool, project contracts.Settings, span int, end time.Time, q url.Values, raw []Attempt) (Activity, error) {
	boundary := end.AddDate(0, 0, -rawDays(span, q))
	rows, err := p.Query(ctx, `SELECT installation_id::text,first_at,browser,version,source
 FROM activity WHERE project=$1 AND first_at<$2 AND first_at>=$3
 UNION ALL SELECT installation_id::text,first_at,browser,version,source
 FROM activations WHERE project=$1 AND first_at<$2`, project.ID, boundary, end.AddDate(0, 0, -119))
	if err != nil {
		return Activity{}, err
	}
	days := collectDays(raw, q)
	var goal Attempt
	_, err = pgx.ForEachRow(rows, []any{&goal.Installation, &goal.Start, &goal.Browser, &goal.Version, &goal.Input}, func() error {
		goal.Channel = "Extension"
		if goal.Version == "" {
			if !project.WebRetention {
				return nil
			}
			goal.Channel = "Web"
		}
		goal.Day = int(goal.Start.UTC().Truncate(Day).Sub(end)/Day) + 1
		days.add(&goal, q)
		return nil
	})
	if err != nil {
		return Activity{}, err
	}
	lastComplete := 0
	if q.Get("includeToday") == "1" {
		lastComplete = -1
	}
	return days.summarize(span, lastComplete), nil
}
