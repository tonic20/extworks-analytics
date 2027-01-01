// Package datasets exposes fixed projections of retained observations.
package datasets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrInvalid = errors.New("check dataset, fields, filters and UTC bounds (up to 31 days)")

type Property struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type Filters struct {
	EventID      string    `json:"eventId,omitempty"`
	FlowID       string    `json:"flowId,omitempty"`
	Installation string    `json:"installationId,omitempty"`
	Name         string    `json:"name,omitempty"`
	Channel      string    `json:"channel,omitempty"`
	Browser      string    `json:"browser,omitempty"`
	Version      string    `json:"version,omitempty"`
	Source       string    `json:"source,omitempty"`
	Property     *Property `json:"property,omitempty"`
}
type Query struct {
	ProjectID   string   `json:"projectId"`
	Dataset     string   `json:"dataset" jsonschema:"events, anonymous_events, flows, activity or activations"`
	From        string   `json:"from" jsonschema:"Inclusive UTC timestamp"`
	Until       string   `json:"until" jsonschema:"Exclusive UTC timestamp, maximum 31 days"`
	Mode        string   `json:"mode,omitempty" jsonschema:"rows (default) or count"`
	Fields      []string `json:"fields,omitempty"`
	Filters     Filters  `json:"filters,omitempty"`
	Group       []string `json:"groupBy,omitempty"`
	Identifiers bool     `json:"includeInstallationId,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	Cursor      string   `json:"cursor,omitempty"`
}
type Page struct {
	Rows     []json.RawMessage `json:"rows"`
	Earliest *string           `json:"earliestDate"`
	Next     []string          `json:"-"`
}
type table struct {
	source string
	fields string
	order  []string
}

var tables = map[string]table{
	"events":           {"events t JOIN flows f USING(project,flow_id)", "eventId flowId seq occurredAt receivedAt name props channel browser version linked installationId", []string{"occurredAt", "eventId"}},
	"anonymous_events": {"anonymous_events t", "eventId occurredAt name props browser version", []string{"occurredAt", "eventId"}},
	"flows":            {"flows t", "flowId createdAt channel browser version linked installationId", []string{"createdAt", "flowId"}},
	"activity":         {"activity t", "day firstAt browser version source linked installationId", []string{"day", "installationId", "browser", "version", "source"}},
	"activations":      {"activations t", "firstAt browser version source linked installationId", []string{"firstAt", "installationId"}},
}
var columns = map[string]string{
	"eventId": "event_id", "flowId": "flow_id", "installationId": "installation_id", "seq": "seq", "occurredAt": "occurred_at", "receivedAt": "received_at", "createdAt": "created_at", "firstAt": "first_at", "day": "day", "name": "name", "props": "props", "channel": "channel", "browser": "browser", "version": "version", "source": "source",
}

func (q Query) Read(ctx context.Context, pool *pgxpool.Pool, key []string) (Page, error) {
	page := Page{Rows: []json.RawMessage{}}
	table, ok := tables[q.Dataset]
	from, e1 := time.Parse(time.RFC3339Nano, q.From)
	until, e2 := time.Parse(time.RFC3339Nano, q.Until)
	if !ok || e1 != nil || e2 != nil || !strings.HasSuffix(q.From, "Z") || !strings.HasSuffix(q.Until, "Z") || !until.After(from) || until.Sub(from) > 31*24*time.Hour || q.Limit < 1 || q.Limit > 200 {
		return page, ErrInvalid
	}
	if q.Dataset == "activity" && (!from.Equal(from.Truncate(24*time.Hour)) || !until.Equal(until.Truncate(24*time.Hour))) {
		return page, ErrInvalid
	}
	fields := map[string]string{}
	for _, k := range strings.Fields(table.fields) {
		alias := "t."
		if q.Dataset == "events" && slices.Contains([]string{"browser", "channel", "version", "installationId", "linked"}, k) {
			alias = "f."
		}
		fields[k] = alias + columns[k]
		if k == "linked" {
			fields[k] = alias + "installation_id IS NOT NULL"
		}
	}
	start := fields[table.order[0]]
	order := []string{}
	for _, k := range table.order {
		order = append(order, fields[k])
	}
	if !q.Identifiers {
		delete(fields, "installationId")
	}
	args := []any{q.ProjectID, from, until}
	bind := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	where := " FROM " + table.source + " WHERE t.project=$1 AND " + start + ">=$2 AND " + start + "<$3"
	f := q.Filters
	for _, filter := range []struct{ field, value string }{
		{"eventId", f.EventID}, {"flowId", f.FlowID}, {"installationId", f.Installation},
		{"browser", f.Browser}, {"channel", f.Channel}, {"version", f.Version},
		{"name", f.Name}, {"source", f.Source},
	} {
		k, v := filter.field, filter.value
		if v == "" {
			continue
		}
		if fields[k] == "" {
			return page, ErrInvalid
		}
		where += " AND " + fields[k] + "=" + bind(v)
	}
	if p := f.Property; p != nil {
		if fields["props"] == "" || p.Key == "" || p.Value == "" {
			return page, ErrInvalid
		}
		where += " AND t.props->>" + bind(p.Key) + "::text=" + bind(p.Value)
	}
	selectFields := q.Fields
	suffix := ""
	seek := " AND "
	switch q.Mode {
	case "", "rows":
		if len(q.Group) > 0 {
			return page, ErrInvalid
		}
		if len(selectFields) == 0 {
			selectFields = slices.Sorted(maps.Keys(fields))
		}
	case "count":
		if len(q.Fields) > 0 || len(q.Group) > 3 {
			return page, ErrInvalid
		}
		date := start
		if q.Dataset != "activity" {
			date = "(" + start + " AT TIME ZONE 'UTC')::date"
		}
		fields["date"] = date
		fields["count"] = "count(*)"
		selectFields = append(slices.Clone(q.Group), "count")
		order = nil
		var groups []string
		for _, k := range q.Group {
			if !slices.Contains([]string{"date", "name", "channel", "browser", "version", "source"}, k) || fields[k] == "" {
				return page, ErrInvalid
			}
			groups = append(groups, fields[k])
			// Sort null versions before present values without a magic sentinel.
			order = append(order, "("+fields[k]+" IS NOT NULL)", "coalesce("+fields[k]+"::text,'')")
		}
		if len(groups) > 0 {
			suffix = " GROUP BY " + strings.Join(groups, ",")
			seek = " HAVING "
		}
	default:
		return page, ErrInvalid
	}
	var pairs []string
	seen := map[string]bool{}
	for _, k := range selectFields {
		if seen[k] || fields[k] == "" {
			return page, ErrInvalid
		}
		seen[k] = true
		pairs = append(pairs, "'"+k+"'", fields[k])
	}
	if len(key) > 0 {
		if len(order) != len(key) {
			return page, ErrInvalid
		}
		var params []string
		for i, v := range key {
			cast := "text"
			switch order[i] {
			case "t.day":
				cast = "date"
			case "t.event_id", "t.flow_id", "t.installation_id":
				cast = "uuid"
			case "t.first_at", "t.occurred_at", "t.created_at":
				cast = "timestamptz"
			default:
				if strings.HasSuffix(order[i], " IS NOT NULL)") {
					cast = "boolean"
				}
			}
			params = append(params, bind(v)+"::text::"+cast)
		}
		suffix += seek + "(" + strings.Join(order, ",") + ") > (" + strings.Join(params, ",") + ")"
	}
	var keys []string
	for _, expr := range order {
		keys = append(keys, "("+expr+")::text")
	}
	if len(order) > 0 {
		suffix += " ORDER BY " + strings.Join(order, ",")
	}
	sql := "SELECT jsonb_build_object(" + strings.Join(pairs, ",") + "), ARRAY[" + strings.Join(keys, ",") + "]::text[]" + where + suffix + " LIMIT " + bind(q.Limit+1)
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout='9s'; SET LOCAL TIME ZONE 'UTC'"); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT min("+start+")::date::text FROM "+table.source+" WHERE t.project=$1", q.ProjectID).Scan(&page.Earliest); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		var pos []string
		for rows.Next() {
			if len(page.Rows) == q.Limit {
				page.Next = pos
				break
			}
			var row json.RawMessage
			if err = rows.Scan(&row, &pos); err != nil {
				return err
			}
			page.Rows = append(page.Rows, row)
		}
		return rows.Err()
	})
	return page, err
}
