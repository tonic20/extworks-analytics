package reports

import (
	"encoding/csv"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tonic20/extworks-analytics/contracts"
)

type Stats struct {
	Name    string `json:"name"`
	Day     int    `json:"day"`
	N       int    `json:"n"`
	G       int    `json:"g"`
	E       int    `json:"e"`
	Open    int    `json:"pending"`
	Metrics [4]any `json:"metrics"`
}

func (s *Stats) add(a *Attempt) {
	s.N++
	switch a.Status {
	case Goal:
		s.G++
	case Failure:
		s.E++
	case Pending:
		s.Open++
	}
}

// Compute rates once per output row instead of once for every attempt.
func (s *Stats) finish(includePending bool) {
	s.Metrics[0], s.Metrics[1] = s.N, s.G
	n := s.N
	if !includePending {
		n -= s.Open
	}
	if n > 0 {
		s.Metrics[2] = 100 * float64(s.G) / float64(n)
		s.Metrics[3] = 100 * float64(s.E) / float64(n)
	}
}
func days(start, n int) []Stats {
	out := make([]Stats, n)
	for i := range out {
		out[i].Day = start + i
	}
	return out
}

type EventRow struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
	Reach int    `json:"reach"`
	Daily []int  `json:"daily"`
}
type Stage struct {
	N    int `json:"n"`
	Last int `json:"last"`
}
type AnonymousCount struct {
	Name      string        `json:"name"`
	Count     int64         `json:"count"`
	Daily     map[int]int64 `json:"daily"`
	Breakdown []SourceCount `json:"breakdown"`
}
type SourceCount struct {
	Browser string `json:"browser"`
	Version string `json:"version"`
	Count   int64  `json:"count"`
}
type FunnelSummary struct {
	ID     string  `json:"id"`
	Now    Stats   `json:"now"`
	Stages []Stage `json:"stages"`
	Losses []Stats `json:"losses"`
}
type Report struct {
	AnonymousSince string             `json:"anonymousSince,omitempty"`
	Funnels        []FunnelSummary    `json:"funnels,omitempty"`
	Anonymous      []AnonymousCount   `json:"anonymous,omitempty"`
	Available      []string           `json:"available"`
	Since          string             `json:"since"`
	Activity       *Activity          `json:"activity,omitempty"`
	End            int64              `json:"end"`
	Now            Stats              `json:"now"`
	Prev           Stats              `json:"prev"`
	History        []Stats            `json:"history"`
	Previous       []Stats            `json:"previous"`
	Stages         []Stage            `json:"stages"`
	Mix            []Stats            `json:"mix"`
	Losses         []Stats            `json:"losses"`
	Releases       []Stats            `json:"releases"`
	Versions       map[string][]Stats `json:"versions"`
	Choices        []Stats            `json:"choices"`
	Events         []*EventRow        `json:"events"`
	Eligible       map[string]int     `json:"eligible"`
	Rows           []Attempt          `json:"rows"`
	Total          int                `json:"total"`
	Offset         int                `json:"offset"`
	Active         *Attempt           `json:"active"`
	Related        []Attempt          `json:"related"`
}

func matches(q url.Values, key, value string) bool { return q.Get(key) == "" || q.Get(key) == value }
func (d Dimensions) matches(q url.Values) bool {
	return matches(q, "browser", d.Browser) && matches(q, "channel", d.Channel) && matches(q, "version", d.Version) && matches(q, "input", d.Input)
}

type group map[string]*Stats

func (g group) add(key string, a *Attempt) {
	if key == "" {
		return
	}
	if g[key] == nil {
		g[key] = &Stats{Name: key}
	}
	g[key].add(a)
}
func (g group) sorted(includePending bool) []Stats {
	list := make([]Stats, 0, len(g))
	for _, v := range g {
		v.finish(includePending)
		list = append(list, *v)
	}
	slices.SortFunc(list, func(a, b Stats) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return strings.Compare(a.Name, b.Name)
	})
	return list
}

// Summarize uses the last selected UTC day as day zero. Detail filters
// narrow the journey table without altering the overview denominators.
func Summarize(project contracts.Settings, span int, end time.Time, list []Attempt, q url.Values, details bool) Report {
	r := Report{Eligible: map[string]int{}, End: end.Add(-Day).UnixMilli(), History: days(1-span, span), Previous: days(1-2*span, span), Stages: make([]Stage, len(project.Steps)), Versions: map[string][]Stats{}, Events: []*EventRow{}, Rows: []Attempt{}, Related: []Attempt{}}
	mix, loss, versions, values := group{}, group{}, group{}, group{}
	counts := map[string]*EventRow{}
	available := map[string]bool{}
	offset, _ := strconv.Atoi(q.Get("offset"))
	if details && offset > 0 {
		r.Offset = offset
	}
	for i := range list {
		a := &list[i]
		if a.Version != "" && !available[a.Version] {
			available[a.Version] = true
			r.Available = append(r.Available, a.Version)
		}
		if !a.matches(q) || a.Day > 0 || a.Day <= -2*span {
			continue
		}
		if a.Day <= -span {
			r.Prev.add(a)
			r.Previous[a.Day+2*span-1].add(a)
			continue
		}
		idx := a.Day + span - 1
		r.Now.add(a)
		r.History[idx].add(a)
		if a.Input != "" {
			r.Eligible[a.Input]++
			mix.add(a.Input, a)
		} else {
			mix.add(a.Browser, a)
		}
		loss.add(a.Reason, a)
		if a.Channel == "Extension" {
			versions.add(a.Version, a)
			if r.Versions[a.Version] == nil {
				r.Versions[a.Version] = days(1-span, span)
			}
			r.Versions[a.Version][idx].add(a)
		}
		for j := 0; j < a.Stage; j++ {
			r.Stages[j].N++
		}
		r.Stages[a.Stage-1].Last++
		seen := map[string]bool{}
		choices := map[string]bool{}
		for _, step := range a.Timeline {
			k := step.Key
			if src := project.Events[k].Source; src != "" && display(src) != a.Input {
				continue
			}
			if counts[k] == nil {
				counts[k] = &EventRow{Key: k, Daily: make([]int, span)}
				r.Events = append(r.Events, counts[k])
			}
			row := counts[k]
			row.Count++
			row.Daily[idx]++
			if !seen[k] {
				row.Reach++
				seen[k] = true
			}
			if k == project.Dimension && step.Prop != "" && !choices[display(step.Prop)] {
				choices[display(step.Prop)] = true
				values.add(display(step.Prop), a)
			}
		}
		if !details || !matches(q, "status", a.Status) || !matches(q, "stage", strconv.Itoa(a.Stage)) || !matches(q, "day", strconv.Itoa(a.Day)) || !matches(q, "reason", a.Reason) || q.Get("event") != "" && !seen[q.Get("event")] || q.Get("choice") != "" && !choices[q.Get("choice")] {
			continue
		}
		if r.Total >= r.Offset && len(r.Rows) < 12 {
			r.Rows = append(r.Rows, *a)
		}
		r.Total++
		if a.ID == q.Get("flow") {
			r.Active = a
		}
	}
	if r.Active != nil && r.Active.Installation != "" {
		for _, a := range list {
			if a.Day > -span && a.Installation == r.Active.Installation {
				a.Timeline = nil
				r.Related = append(r.Related, a)
			}
		}
	}
	includePending := project.AllTime
	r.Now.finish(includePending)
	r.Prev.finish(includePending)
	for i := range r.History {
		r.History[i].finish(includePending)
		r.Previous[i].finish(includePending)
	}
	for _, rows := range r.Versions {
		for i := range rows {
			rows[i].finish(includePending)
		}
	}
	r.Mix = mix.sorted(includePending)
	r.Losses = loss.sorted(includePending)
	r.Releases = versions.sorted(includePending)
	r.Choices = values.sorted(includePending)
	slices.SortStableFunc(r.Events, func(a, b *EventRow) int { return b.Count - a.Count })
	// Raw retention cannot supply the preceding 90-day comparison.
	if span == 90 {
		r.Prev = Stats{}
		r.Previous = nil
	}
	return r
}

func (r Report) CSV(w io.Writer) error {
	rows := [][]string{{"Date (UTC)", "Attempts", "Goals", "Errors", "Pending", "Goal rate", "Error rate"}}
	for _, d := range r.History {
		row := []string{time.UnixMilli(r.End).UTC().AddDate(0, 0, d.Day).Format(time.DateOnly), strconv.Itoa(d.N), strconv.Itoa(d.G), strconv.Itoa(d.E), strconv.Itoa(d.Open)}
		for _, value := range d.Metrics[2:] {
			rate := ""
			if v, ok := value.(float64); ok {
				rate = strconv.FormatFloat(v, 'f', 1, 64) + "%"
			}
			row = append(row, rate)
		}
		rows = append(rows, row)
	}
	return csv.NewWriter(w).WriteAll(rows)
}
