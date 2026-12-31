package maintenance

import (
	"context"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/reports"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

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
