package maintenance

import (
	"context"
	"maps"
	"net/url"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/reports"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestAccountActivityExpiry(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, query := range []string{
		`INSERT INTO account_activity SELECT 'sample-board',$1::date-n,gen_random_uuid(),'web' FROM generate_series(89,90) n`,
		`INSERT INTO daily_tool_calls SELECT 'sample-board',$1::date-n,1,1 FROM generate_series(89,90) n`,
	} {
		if _, err := pool.Exec(ctx, query, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := (&Worker{Pool: pool}).Run(ctx, now); err != nil {
		t.Fatal(err)
	}
	var count int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM account_activity JOIN daily_tool_calls USING(project,day) WHERE day=$1::date-89`, now).Scan(&count)
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM account_activity)+(SELECT count(*) FROM daily_tool_calls)`).Scan(&count)
	if err != nil || count != 2 {
		t.Fatal(count, err)
	}
}

func TestAllTimeGoalAfterCleanup(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	p := contracts.Project{Settings: testdb.Projects["sample-store"]}
	p.WebRetention, p.AllTime = false, true
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE projects SET settings=$1 WHERE id=$2", p.Settings, p.ID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(reports.Day).Add(time.Hour)
	start := now.AddDate(-1, 0, 0)
	if _, err := pool.Exec(ctx, `WITH first AS (
 INSERT INTO flows(project,flow_id,channel,browser,created_at)
 VALUES ($1,gen_random_uuid(),'web','other',$2) RETURNING *)
 INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,1,created_at,$3,'{}' FROM first`, p.ID, start, p.Steps[0]); err != nil {
		t.Fatal(err)
	}
	worker := Worker{Pool: pool, Prune: true}
	if err := worker.Run(ctx, now); err != nil {
		t.Fatal(err)
	}
	var reader reports.Reader
	read := func() reports.Stats {
		t.Helper()
		r, err := reader.Query(ctx, pool, "overview", p, 0, url.Values{"includeToday": {"1"}}, now)
		if err != nil {
			t.Fatal(err)
		}
		return r.Now
	}
	if got := read(); got.N != 1 || got.Open != 1 || got.Metrics[2] != 0.0 {
		t.Fatal(got)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i+1,$2,name,'{}' FROM flows
 CROSS JOIN unnest($3::text[]) WITH ORDINALITY AS steps(name,i) WHERE project=$1`, p.ID, now, p.Steps[1:]); err != nil {
		t.Fatal(err)
	}
	reader.EventsChanged(p.ID)
	if got := read(); got.N != 1 || got.G != 1 || got.Open != 0 || got.Metrics[2] != 100.0 {
		t.Fatal(got)
	}
}

func TestSharedProject(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	p := contracts.Project{Settings: testdb.Projects["sample-board"]}
	p.Events = maps.Clone(p.Events)
	f := contracts.Funnel{ID: "checkout", Name: "Checkout", Steps: testdb.Projects["sample-store"].Steps, AllTime: true}
	for _, name := range f.Steps {
		p.Events[name] = contracts.Property{ServerOnly: true}
	}
	p.Funnels = []contracts.Funnel{f, {ID: "review", Name: "Review", Steps: []string{"order_reviewed", "order_placed"}}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE projects SET settings=$1 WHERE id=$2", p.Settings, p.ID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(reports.Day).Add(time.Hour)
	if _, err := pool.Exec(ctx, `WITH attempts AS (
 INSERT INTO flows(project,flow_id,channel,browser,created_at)
 SELECT $1,gen_random_uuid(),'web','other',$2::timestamptz-interval '100 days' FROM generate_series(1,2) RETURNING *)
 INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i,CASE WHEN i<=2 THEN created_at ELSE $2 END,name,'{}' FROM attempts
 CROSS JOIN unnest(ARRAY['task_edited','checkout_started','order_reviewed','order_placed','task_opened']) WITH ORDINALITY AS s(name,i)`, p.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO anonymous_events VALUES ($1,gen_random_uuid(),'other','',$2,'task_saved','{}')`, p.ID, now); err != nil {
		t.Fatal(err)
	}
	w := Worker{Pool: pool, Prune: true}
	if err := w.Run(ctx, now); err != nil {
		t.Fatal(err)
	}
	var expired int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE name='task_edited'").Scan(&expired); err != nil || expired != 0 {
		t.Fatal(err, expired)
	}
	var reader reports.Reader
	q := url.Values{"includeToday": {"1"}}
	main, err := reader.Query(ctx, pool, "events", p, 7, q, now)
	if err != nil || len(main.Anonymous) != 1 || main.Now.N != 2 {
		t.Fatal(err, main.Now)
	}
	if len(main.Funnels) != 2 || main.Funnels[0].Now.G != 2 || main.Funnels[1].Now.G != 2 {
		t.Fatal("shared event missing from funnel", main.Funnels)
	}
	p.Settings, _ = p.Funnel(f.ID)
	recent, err := reader.Query(ctx, pool, "overview", p, 7, q, now)
	if err != nil || recent.Now.N != 0 || len(recent.Anonymous) != 0 || recent.Activity != nil {
		t.Fatal("funnel data or cache leaked", err)
	}
	all, err := reader.Query(ctx, pool, "overview", p, 0, q, now)
	if err != nil || all.Now.G != 2 || len(all.Events) != 3 {
		t.Fatal("all-time funnel was not isolated", err, all.Now)
	}
}

func TestMaintenance(t *testing.T) {
	ctx := t.Context()
	p := testdb.Pool(t)
	if err := migrations.Up(ctx, p); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, p)

	end := time.Now().UTC().Truncate(reports.Day)
	const project = "sample-board"
	_, err := p.Exec(ctx, `INSERT INTO flows
 (project,flow_id,channel,browser,version,installation_id,created_at)
 SELECT 'sample-board',gen_random_uuid(),'extension','chrome','1.0','be865ab6-0994-4fd7-8e99-66ed62c50cb8',$1`, end.AddDate(0, 0, -12))
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Exec(ctx, `INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i,created_at+i*interval '1 second',name,'{}' FROM flows
 CROSS JOIN unnest(ARRAY['task_opened','task_edited','task_saved']) WITH ORDINALITY AS steps(name,i)`)
	if err != nil {
		t.Fatal(err)
	}
	// A second goal on the same UTC day must not shift the first activation.
	_, err = p.Exec(ctx, `WITH extra AS (
 INSERT INTO flows(project,flow_id,installation_id,channel,browser,version,created_at)
 SELECT project,gen_random_uuid(),installation_id,channel,browser,version,created_at+interval '2 hours' FROM flows
 RETURNING *)
 INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i,created_at+i*interval '1 second',name,'{}' FROM extra
 CROSS JOIN unnest(ARRAY['task_opened','task_edited','task_saved']) WITH ORDINALITY AS steps(name,i)`)
	if err != nil {
		t.Fatal(err)
	}
	w := Worker{Pool: p, Prune: true}
	check := func(days, want int) {
		t.Helper()
		now := end.AddDate(0, 0, days)
		if err := w.Run(ctx, now); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := p.QueryRow(ctx, "SELECT count(*) FROM activations").Scan(&count); err != nil || count != want {
			t.Fatalf("day %d got %d: %v", days, count, err)
		}
	}
	check(0, 1)
	var early time.Time
	if err := p.QueryRow(ctx, "SELECT first_at FROM activity").Scan(&early); err != nil || !early.Equal(end.AddDate(0, 0, -12).Add(time.Second)) {
		t.Fatal(err, early)
	}
	check(0, 1)
	if _, err := p.Exec(ctx, "UPDATE events SET occurred_at=occurred_at-interval '4 days'"); err != nil {
		t.Fatal(err)
	}
	check(0, 1)
	activity, err := reports.Retention(ctx, p, testdb.Projects[project], 7, end, nil, nil)
	if err != nil || activity.Counts[2] != 1 {
		t.Fatal(err, activity.Counts)
	}
	check(80, 1)
	var left int
	if err := p.QueryRow(ctx, "SELECT count(*) FROM events").Scan(&left); err != nil || left != 0 {
		t.Fatal(err, left)
	}
	check(104, 0)
	client, err := Start(ctx, p, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	for range 100 {
		var done bool
		if err := p.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM river_job WHERE kind='refresh_activity' AND state='completed')").Scan(&done); err != nil {
			t.Fatal(err)
		}
		if done {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("startup catch-up did not run")
}

func TestSessionCleanupWithoutEventPruning(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO owner_sessions VALUES
 ('old','data',now()-interval '1 day'),('current','data',now()+interval '1 day')`); err != nil {
		t.Fatal(err)
	}
	worker := Worker{Pool: pool}
	if err := worker.Run(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	var remaining string
	if err := pool.QueryRow(ctx, "SELECT string_agg(token, ',') FROM owner_sessions").Scan(&remaining); err != nil || remaining != "current" {
		t.Fatalf("remaining sessions %q: %v", remaining, err)
	}
}

func TestWebRetention(t *testing.T) {
	ctx := t.Context()
	p := testdb.Pool(t)
	if err := migrations.Up(ctx, p); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, p)
	end := time.Now().UTC().Truncate(reports.Day)
	_, err := p.Exec(ctx, `WITH days AS (
 INSERT INTO flows(project,flow_id,installation_id,channel,browser,created_at)
 SELECT 'sample-store',gen_random_uuid(),CASE WHEN n IS NULL THEN NULL WHEN n=2 THEN gen_random_uuid() ELSE 'be865ab6-0994-4fd7-8e99-66ed62c50cb8'::uuid END,
 'web','chrome',$1::timestamptz-coalesce(n,1)*interval '1 day'
 FROM unnest(ARRAY[8,1,1,2,null]) n RETURNING *)
 INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i,created_at+i*interval '1 second',name,'{}' FROM days
 CROSS JOIN unnest(ARRAY['checkout_started','order_reviewed','order_placed']) WITH ORDINALITY AS steps(name,i)`, end)
	if err != nil {
		t.Fatal(err)
	}
	worker := Worker{Pool: p}
	if err = worker.Run(ctx, end); err != nil {
		t.Fatal(err)
	}
	project := contracts.Project{Settings: testdb.Projects["sample-store"]}
	var reader reports.Reader
	report, err := reader.Query(ctx, p, "retention", project, 30, nil, end)
	if err != nil {
		t.Fatal(err)
	}
	a := report.Activity
	if a == nil || a.Counts != [3]int{1, 2, 2} || a.Overall.N != 2 || a.Overall.Cells[2] != (reports.Cell{Offset: 7, Eligible: 1, Returned: 1}) {
		t.Fatalf("unexpected web activity %+v", a)
	}
	// After the raw window moves forward, use the worker's earlier daily rows for MAU.
	later, err := reader.Query(ctx, p, "retention", project, 7, nil, end.AddDate(0, 0, 15))
	if err != nil || later.Activity == nil || later.Activity.Counts != [3]int{0, 0, 2} {
		t.Fatalf("missing retained web history %v %+v", err, later.Activity)
	}
}
