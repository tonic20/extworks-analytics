package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/internal/access"
	"github.com/tonic20/extworks-analytics/internal/reports"
)

var reportBrowsers = []string{"chrome", "firefox", "edge", "safari", "other"}

func reportChannels(p contracts.Settings) []string {
	return slices.DeleteFunc(slices.Clone(p.Channels), func(ch string) bool {
		return ch != "web" && ch != "extension"
	})
}

type Filters struct {
	Channel string `json:"channel,omitempty"`
	Browser string `json:"browser,omitempty"`
	Version string `json:"version,omitempty"`
	Input   string `json:"input,omitempty"`
}
type Selection struct {
	ProjectID string  `json:"projectId"`
	Funnel    string  `json:"funnelId,omitempty"`
	Days      any     `json:"days,omitempty"`
	Live      bool    `json:"includeToday,omitempty"`
	Filters   Filters `json:"filters,omitempty"`
	Section   string  `json:"section,omitempty" jsonschema:"Select one collection to page, e.g. history, events, versions, cohorts, related or timeline"`
	Limit     int     `json:"limit,omitempty"`
	Cursor    string  `json:"cursor,omitempty"`
}
type reportInput struct {
	Selection
	Kind   string `json:"kind"`
	Format string `json:"format,omitempty"`
}
type journeyInput struct {
	Selection
	Status string `json:"status,omitempty" jsonschema:"goal, error, short, pending or unknown"`
	Stage  int    `json:"stage,omitempty"`
	Day    *int   `json:"day,omitempty" jsonschema:"0 is the last selected UTC day. Use negative offsets for earlier dates."`
	Event  string `json:"event,omitempty"`
	Reason string `json:"reason,omitempty"`
	Choice string `json:"choice,omitempty"`
	Flow   string `json:"flowId,omitempty"`
}

func display(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

var badFilter = problem("invalid_filter", "Check filters, funnel, section and pagination arguments")
var badRange = problem("unsupported_range", "Use 7, 30 or 90 days. Today and all-time require includeToday.")

type view struct {
	p        contracts.Project
	r        reports.Report
	accounts []reports.AccountDay
	end      time.Time
	pos      position
	next     func(position)
}

func (c *call) read(ctx context.Context, sel Selection, kind string, j *journeyInput, query any) (view, error) {
	var v view
	if !c.g.Can(sel.ProjectID) {
		return v, access.Missing
	}
	n := 30
	all := sel.Days == "all"
	if sel.Days != nil {
		n, _ = strconv.Atoi(fmt.Sprint(sel.Days))
	}
	if kind == "activity" {
		if all {
			return v, problem("unsupported_range", "Activity supports 7, 30 or 90 days, or 1 with includeToday")
		}
		if sel.Funnel != "" || sel.Filters != (Filters{}) || sel.Section != "" && sel.Section != "days" {
			return v, badFilter
		}
	}
	if all && !sel.Live {
		return v, badRange
	}
	p, err := reports.Resolve(ctx, c.store.Pool, sel.ProjectID, sel.Funnel, reports.Period{Days: n, Live: sel.Live, All: all})
	if errors.Is(err, pgx.ErrNoRows) {
		return v, access.Missing
	}
	if errors.Is(err, reports.ErrFunnel) {
		return v, badFilter
	}
	if errors.Is(err, reports.ErrRange) {
		return v, badRange
	}
	if err != nil {
		return v, err
	}
	if kind == "retention" && (p.FunnelID != "" || !p.Has("extension") && !p.WebRetention) {
		return v, problem("unsupported_range", "Retention requires a primary linked funnel")
	}
	f := sel.Filters
	if f.Channel != "" && !slices.Contains(reportChannels(p.Settings), f.Channel) ||
		f.Browser != "" && !slices.Contains(reportBrowsers, f.Browser) ||
		f.Channel == "web" && f.Version != "" || f.Input != strings.ToLower(f.Input) {
		return v, badFilter
	}
	q := url.Values{"input": {display(f.Input)}, "browser": {display(f.Browser)}, "channel": {display(f.Channel)}, "version": {f.Version}, "funnel": {p.FunnelID}}
	until := c.now.Truncate(reports.Day)
	if sel.Live {
		until = until.Add(reports.Day)
		q.Set("includeToday", "1")
	}
	m := c.out.Meta
	m["until"], m["projectId"], m["revision"], m["filters"], m["funnelId"] = until.Format(time.DateOnly), p.ID, p.Revision, f, p.FunnelID
	m["includeToday"] = sel.Live
	v.pos, v.next, err = c.page(query, sel.Cursor)
	if err != nil {
		return v, err
	}
	v.p, v.end = p, until.Add(-reports.Day)
	if kind == "activity" {
		m["from"] = until.AddDate(0, 0, -n).Format(time.DateOnly)
		m["freshness"] = "Daily account and tool call totals read at request time."
		v.accounts, err = reports.AccountActivity(ctx, c.store.Pool, p.ID, n, v.end)
		return v, err
	}
	m["freshness"] = "Aggregate cached up to 30 seconds. Standalone counts read at request time."
	if j != nil {
		status, ok := map[string]string{"": "", "goal": reports.Goal, "short": reports.Short, "error": reports.Failure, "pending": reports.Pending, "unknown": reports.Unknown}[j.Status]
		if !ok || j.Stage < 0 || j.Stage > len(p.Steps) {
			return v, badFilter
		}
		q.Set("status", status)
		if j.Stage != 0 {
			q.Set("stage", strconv.Itoa(j.Stage))
		}
		if j.Day != nil {
			if *j.Day > 0 || !all && *j.Day <= -n {
				return v, badFilter
			}
			q.Set("day", strconv.Itoa(*j.Day))
		}
		q.Set("reason", j.Reason)
		q.Set("flow", j.Flow)
		q.Set("event", j.Event)
		q.Set("choice", display(j.Choice))
		if j.Section == "" || j.Section == "rows" {
			q.Set("offset", strconv.Itoa(v.pos.Offset))
		}
		m["freshness"] = "Current attempts"
		m["detailFilters"] = q
	}
	// Wait for shared work to finish even if the HTTP caller disconnects.
	if j == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
	}
	r, err := c.reader.Query(ctx, c.store.Pool, kind, p, n, q, c.now)
	if err != nil {
		return v, err
	}
	m["from"] = until.AddDate(0, 0, -len(r.History)).Format(time.DateOnly)
	v.r = r
	return v, nil
}

func stats(s reports.Stats, all bool) object {
	n := s.N
	if !all {
		n -= s.Open
	}
	return object{"attempts": s.N, "goals": s.G, "errors": s.E, "pending": s.Open, "denominator": n, "goalPercent": s.Metrics[2], "errorPercent": s.Metrics[3]}
}
func (v view) series(rows []reports.Stats, dated bool) []object {
	out := make([]object, 0, len(rows))
	for _, r := range rows {
		d := stats(r, v.p.AllTime)
		if dated {
			d["date"] = v.end.AddDate(0, 0, r.Day).Format(time.DateOnly)
		} else {
			d["name"] = r.Name
		}
		out = append(out, d)
	}
	return out
}
func stages(p contracts.Settings, rows []reports.Stage) []object {
	out := []object{}
	for i, r := range rows {
		out = append(out, object{"step": p.Steps[i], "reached": r.N, "endedHere": r.Last})
	}
	return out
}

// Error categories use the whole funnel denominator, including attempts
// outside the category. Keep empty configured categories visible.
func categories(p contracts.Settings, totals reports.Stats, losses []reports.Stats) []object {
	counts := map[string]int{}
	for _, reason := range p.ErrorReasons {
		if reason.Category != "" {
			counts[reason.Category] = 0
		}
	}
	out := []object{}
	if len(counts) == 0 {
		return out
	}
	for _, loss := range losses {
		if loss.E == 0 {
			continue
		}
		category := p.ErrorReasons[loss.Name].Category
		if category == "" {
			category = "Uncategorized"
		}
		counts[category] += loss.E
	}
	n := totals.N
	if !p.AllTime {
		n -= totals.Open
	}
	for _, label := range slices.Sorted(maps.Keys(counts)) {
		var rate *float64
		if n > 0 {
			rate = new(100 * float64(counts[label]) / float64(n))
		}
		out = append(out, object{"category": label, "errors": counts[label], "denominator": n, "errorPercent": rate})
	}
	return out
}

func report(ctx context.Context, c *call, in reportInput) (any, error) {
	if in.Format == "csv" && (in.Kind != "daily" || in.Section != "" || in.Limit != 0 || in.Cursor != "") {
		return nil, badFilter
	}
	sel := in.Selection
	in.Cursor = ""
	v, err := c.read(ctx, sel, in.Kind, nil, in)
	if err != nil {
		return nil, err
	}
	p, r := v.p, v.r
	data := object{"since": r.Since}
	collections := object{}
	switch in.Kind {
	case "activity":
		return c.sections(v, sel, object{}, object{"days": v.accounts})
	case "overview":
		data["totals"] = stats(r.Now, p.AllTime)
		data["previousTotals"] = nil
		if r.Previous != nil {
			data["previousTotals"] = stats(r.Prev, p.AllTime)
			collections["previous"] = v.series(r.Previous, true)
		}
		collections["history"] = v.series(r.History, true)
		collections["mix"] = v.series(r.Mix, false)
		collections["choices"] = v.series(r.Choices, false)
		features := []object{}
		for _, e := range r.Events {
			if p.FeatureEvents == nil && (slices.Contains(p.Steps, e.Key) || e.Key == p.Stop || e.Key == p.Error) || p.FeatureEvents != nil && !slices.Contains(p.FeatureEvents, e.Key) {
				continue
			}
			eligible := r.Now.N
			if src := p.Events[e.Key].Source; src != "" {
				eligible = r.Eligible[display(src)]
			}
			features = append(features, object{"name": e.Key, "reach": e.Reach, "eligible": eligible, "count": e.Count})
		}
		collections["features"] = features
	case "events":
		collections["events"], collections["anonymous"] = r.Events, r.Anonymous
		data["anonymousSince"] = r.AnonymousSince
		c.out.Meta["sourceLimit"] = 100
		c.out.Warnings = append(c.out.Warnings, "Day zero in daily arrays is the first UTC date. Channel or input filters exclude event-only counts. Sources are limited to the top 100.")
	case "funnels":
		data["totals"] = stats(r.Now, p.AllTime)
		collections["stages"] = stages(p.Settings, r.Stages)
		losses := v.series(r.Losses, false)
		for i, s := range r.Losses {
			losses[i]["display"] = p.ErrorReasons[s.Name]
		}
		collections["losses"] = losses
		collections["categories"] = categories(p.Settings, r.Now, r.Losses)
		children := []object{}
		for _, f := range r.Funnels {
			child, _ := p.Funnel(f.ID)
			period := object{"from": c.out.Meta["from"], "until": c.out.Meta["until"]}
			if child.AllTime {
				period = object{"allTime": true, "includeToday": true}
			}
			children = append(children, object{
				"id": f.ID, "period": period, "totals": stats(f.Now, child.AllTime),
				"stages": stages(child, f.Stages), "categories": categories(child, f.Now, f.Losses),
				"losses": view{p: contracts.Project{Settings: child}}.series(f.Losses, false),
			})
		}
		collections["funnels"] = children
	case "daily":
		if in.Format == "csv" {
			var b bytes.Buffer
			if err = r.CSV(&b); err != nil {
				return nil, err
			}
			return object{"csv": b.String()}, nil
		}
		collections["history"] = v.series(r.History, true)
	case "versions":
		releases := v.series(r.Releases, false)
		for i, s := range r.Releases {
			releases[i]["history"] = v.series(r.Versions[s.Name], true)
		}
		collections["versions"], collections["available"] = releases, r.Available
	case "retention":
		a := r.Activity
		if a == nil {
			return nil, badRange
		}
		data["dau"], data["wau"], data["mau"] = a.Counts[0], a.Counts[1], a.Counts[2]
		data["frequency"] = object{"1": a.Frequency[0], "2-3": a.Frequency[1], "4-7": a.Frequency[2], "8-30": a.Frequency[3]}
		data["overall"] = a.Overall
		collections["cohorts"] = a.Rows
		trend := []object{}
		for _, d := range a.Trend {
			trend = append(trend, object{"date": v.end.AddDate(0, 0, d.Day).Format(time.DateOnly), "dau": d.Counts[0], "wau": d.Counts[1], "mau": d.Counts[2]})
		}
		collections["trend"] = trend
	default:
		return nil, badFilter
	}
	return c.sections(v, sel, data, collections)
}
func (c *call) sections(v view, sel Selection, data, collections object) (any, error) {
	data["sections"] = slices.Sorted(maps.Keys(collections))
	if sel.Section == "" {
		if sel.Cursor != "" || sel.Limit != 0 {
			return nil, badFilter
		}
		maps.Copy(data, collections)
		for _, collection := range collections {
			c.count += reflect.ValueOf(collection).Len()
		}
		return data, nil
	}
	rows := reflect.ValueOf(collections[sel.Section])
	if !rows.IsValid() || rows.Kind() != reflect.Slice {
		return nil, badFilter
	}
	if sel.Limit == 0 {
		sel.Limit = 100
	}
	first := min(rows.Len(), v.pos.Offset)
	end := min(rows.Len(), first+sel.Limit)
	if end < rows.Len() {
		v.next(position{Offset: end})
	}
	data[sel.Section] = rows.Slice(first, end).Interface()
	c.out.Meta["limit"] = sel.Limit
	c.count = end - first
	return data, nil
}
func journeys(ctx context.Context, c *call, in journeyInput) (any, error) {
	sel := in.Selection
	in.Cursor = ""
	v, err := c.read(ctx, sel, "journeys", &in, in)
	if err != nil {
		return nil, err
	}
	r := v.r
	data := object{"total": r.Total}
	if in.Section == "timeline" || in.Section == "related" {
		if r.Active == nil {
			return nil, badFilter
		}
		data["flowId"] = r.Active.ID
		data["context"] = "Related attempts share the profile and period, and can fall outside row filters."
		return c.sections(v, sel, data, object{"timeline": r.Active.Timeline, "related": r.Related})
	}
	if in.Section != "" && in.Section != "rows" {
		return nil, badFilter
	}
	limit := 12
	if in.Limit > 0 {
		limit = min(limit, in.Limit)
	}
	rows := r.Rows[:min(len(r.Rows), limit)]
	for i := range rows {
		if len(rows[i].Timeline) > 64 {
			rows[i].Timeline = rows[i].Timeline[:64]
			c.out.Warnings = append(c.out.Warnings, "Timeline shortened. Use flowId and section timeline for "+rows[i].ID)
		}
	}
	if r.Offset+len(rows) < r.Total {
		v.next(position{Offset: r.Offset + len(rows)})
	}
	data["rows"], data["offset"] = rows, r.Offset
	c.count = len(rows)
	c.out.Meta["limit"] = limit
	if r.Active != nil {
		data["active"] = r.Active
		data["relatedCount"] = len(r.Related)
		data["context"] = "Use section related for same-profile context, including attempts outside the row filters."
		if len(r.Active.Timeline) > 64 {
			r.Active.Timeline = r.Active.Timeline[:64]
			c.out.Warnings = append(c.out.Warnings, "Use section timeline to page all steps.")
		}
	}
	return data, nil
}
