package reports

import (
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestSecondaryFunnelWithFixedSource(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	p := contracts.Project{Settings: contracts.Settings{
		ID: "sample", Name: "Sample", Channels: []string{"web"},
		Steps: []string{"requested", "ready"},
		Events: map[string]contracts.Property{
			"requested": {Key: "mode", Values: []string{"edit", "preview"}},
			"ready":     {}, "edit_opened": {Source: "edit"}, "saved": {Source: "edit"},
			"preview_opened": {Source: "preview"},
		},
		Funnels: []contracts.Funnel{{ID: "edit", Name: "Edit", Steps: []string{"edit_opened", "saved"}}},
	}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(Day).Add(time.Hour)
	_, err := pool.Exec(ctx, `WITH attempt AS (
 INSERT INTO flows(project,flow_id,channel,browser) VALUES ('sample',gen_random_uuid(),'web','other') RETURNING *)
 INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i,$1,name,'{}' FROM attempt
 CROSS JOIN unnest(ARRAY['edit_opened','saved','preview_opened']) WITH ORDINALITY AS steps(name,i)`, now)
	if err != nil {
		t.Fatal(err)
	}
	p.Settings, _ = p.Funnel("edit")
	var reader Reader
	report, err := reader.Query(ctx, pool, "events", p, 7, url.Values{"includeToday": {"1"}}, now)
	if err != nil || report.Now.G != 1 || report.Eligible["Edit"] != 1 || len(report.Events) != 2 {
		t.Fatal(err, report.Now, report.Eligible, report.Events)
	}
}

func TestAllTimeStandaloneHistory(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	p := contracts.Project{Settings: testdb.Projects["sample-store"], Revision: 1}
	p.AllTime, p.WebRetention = true, false
	now := time.Now().UTC().Truncate(Day)
	_, err := pool.Exec(ctx, `INSERT INTO anonymous_events VALUES ('sample-store',gen_random_uuid(),'chrome','',$1,'standalone','{}')`, now.Add(-3*Day))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reader
	filters := url.Values{"includeToday": {"1"}}
	r, err := reader.Query(ctx, pool, "events", p, 0, filters, now)
	if err != nil || len(r.Anonymous) != 1 || r.Anonymous[0].Daily[0] != 1 || len(r.History) != 4 {
		t.Fatal(err, r)
	}
	cached, err := reader.Query(ctx, pool, "overview", p, 0, filters, now)
	if err != nil || len(cached.History) != 1 || len(cached.Anonymous) != 0 {
		t.Fatal("standalone data changed shared aggregate")
	}
}

func TestReportCache(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	var reader Reader
	p := contracts.Project{Settings: testdb.Projects["sample-board"], Revision: 1}
	now := time.Now().UTC().Truncate(Day).Add(-time.Second)
	var filters url.Values
	read := func(key string) Report {
		t.Helper()
		report, err := reader.Query(ctx, pool, key, p, 7, filters, now)
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	read("overview")
	first := reader.latest.Load()
	if _, err := pool.Exec(ctx, `INSERT INTO anonymous_events VALUES ('sample-board',gen_random_uuid(),'chrome','1.1',$1,'reminder_enabled','{}')`, now.Add(-Day)); err != nil {
		t.Fatal(err)
	}
	if got := read("events"); len(got.Anonymous) != 1 || reader.latest.Load() != first {
		t.Fatal("expected fresh anonymous counts on a shared aggregate")
	} else if days := got.Anonymous[0].Daily; len(days) != 1 || days[6] != 1 {
		t.Fatalf("unexpected daily event counts: %v", days)
	}
	if got := read("versions"); len(got.Anonymous) != 0 {
		t.Fatal("anonymous rows leaked into another report")
	}
	filters = url.Values{"flow": {"detail"}, "offset": {"12"}}
	read("journeys")
	if reader.latest.Load() != first || read("overview").Offset != 0 {
		t.Fatal("journey filters affected aggregate")
	}
	assertMiss := func(reason string) {
		t.Helper()
		before := reader.latest.Load()
		read("overview")
		if reader.latest.Load() == before {
			t.Fatalf("reused snapshot across %s", reason)
		}
	}
	now = now.Add(time.Second)
	assertMiss("UTC midnight")
	now = now.Add(30 * time.Second)
	assertMiss("expiration")
	filters.Set("browser", "Chrome")
	assertMiss("dimensions")
	p.Revision++
	assertMiss("project revision")
	p.Settings = testdb.Projects["sample-store"]
	assertMiss("project ID")

	// Concurrent misses must share one immutable aggregate.
	now = now.Add(time.Minute)
	var wg sync.WaitGroup
	results := make([]Report, 8)
	for i := range results {
		wg.Go(func() {
			report, err := reader.Query(ctx, pool, "overview", p, 7, filters, now)
			if err != nil {
				t.Error(err)
			}
			results[i] = report
		})
	}
	wg.Wait()
	for _, got := range results {
		if got.Activity == nil || got.Activity != results[0].Activity {
			t.Fatal("duplicate refresh")
		}
	}
}

func TestEventOnlyTotals(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	var reader Reader
	p := contracts.Project{Settings: testdb.Projects["sample-board"]}
	now := time.Now().UTC().Truncate(Day)
	if _, err := pool.Exec(ctx, `INSERT INTO anonymous_events
 SELECT 'sample-board',gen_random_uuid(),'chrome',i::text,$1::timestamptz,'task_saved','{}'::jsonb
 FROM generate_series(1,101) i UNION ALL
 SELECT 'sample-board',gen_random_uuid(),'firefox','1',$2::timestamptz,'task_saved','{}'`, now.Add(-Day), now.Add(-7*Day)); err != nil {
		t.Fatal(err)
	}
	read := func(q url.Values) []AnonymousCount {
		t.Helper()
		report, err := reader.Query(ctx, pool, "events", p, 7, q, now)
		if err != nil || report.Now.N != 0 || len(report.Events) != 0 {
			t.Fatalf("unexpected attempt data or error: %v, %v", report.Now, err)
		}
		return report.Anonymous
	}
	rows := read(nil)
	if len(rows) != 1 || rows[0].Count != 102 || rows[0].Daily[0] != 1 || rows[0].Daily[6] != 101 || len(rows[0].Breakdown) != 100 {
		t.Fatalf("unexpected event totals: %+v", rows)
	}
	rows = read(url.Values{"browser": {"Firefox"}, "version": {"1"}})
	if len(rows) != 1 || rows[0].Count != 1 || rows[0].Breakdown[0].Browser != "firefox" {
		t.Fatalf("unexpected filtered totals: %+v", rows)
	}
	for _, key := range []string{"channel", "input"} {
		if len(read(url.Values{key: {"Web"}})) != 0 {
			t.Fatalf("unexpected event-only data under %s filter", key)
		}
	}
}

func TestLiveDay(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	var reader Reader
	p := contracts.Project{Settings: testdb.Projects["sample-board"], Revision: 1}
	today := time.Now().UTC().Truncate(Day)
	now := today.Add(Day - time.Minute)
	live := url.Values{"includeToday": {"1"}}
	read := func(key string, span int, q url.Values) Report {
		t.Helper()
		report, err := reader.Query(ctx, pool, key, p, span, q, now)
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	read("overview", 1, live)
	before := reader.latest.Load()
	if _, err := pool.Exec(ctx, `WITH added AS (
 INSERT INTO flows(project,flow_id,channel,browser) VALUES('sample-board',gen_random_uuid(),'web','chrome')
 RETURNING project,flow_id)
 INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,1,$1::timestamptz+interval '10 seconds','task_opened','{}' FROM added`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO anonymous_events
 SELECT 'sample-board',gen_random_uuid(),'chrome','1.1',$1::timestamptz+i*interval '10 seconds','reminder_enabled','{}'
 FROM generate_series(0,6) i`, now); err != nil {
		t.Fatal(err)
	}
	reader.EventsChanged("sample-store")
	if read("overview", 1, live).Now.N != 0 || reader.latest.Load() != before {
		t.Fatal("unrelated project invalidated cached data")
	}
	reader.EventsChanged(p.ID)
	got := read("events", 1, live)
	if got.End != today.UnixMilli() || got.Now.Open != 1 || got.Previous != nil || len(got.History) != 1 || len(got.Anonymous) != 1 || got.Anonymous[0].Count != 6 {
		t.Fatalf("unexpected live report %+v", got)
	}
	if got := read("journeys", 1, live); len(got.Rows) != 1 || got.Rows[0].Day != 0 {
		t.Fatal("missing live journey")
	}
	if read("overview", 7, nil).Now.N != 0 || read("overview", 7, live).Now.N != 1 {
		t.Fatal("closed and live periods must be distinct")
	}
	now = now.Add(time.Minute)
	if read("overview", 1, live).Now.N != 0 || read("overview", 7, nil).Now.Open != 1 {
		t.Fatal("UTC rollover lost or duplicated a pending attempt")
	}
	now = now.Add(Window)
	if read("overview", 7, live).Now.Open != 0 {
		t.Fatal("expired attempt still pending")
	}
}
