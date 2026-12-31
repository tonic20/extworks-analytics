package ingest

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func testStore(t *testing.T) Store {
	t.Helper()
	ctx := t.Context()
	pool := testdb.Pool(t)
	for range 2 {
		if err := migrations.Up(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	testdb.Seed(t, pool)
	return Store{Pool: pool}
}

func TestPostgres(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	first := sample()
	step := first.Events[0]
	step.ID = "da4a01f4-03ee-4bc4-8420-64c5343e79f7"
	step.Seq = 2
	step.Name = "task_edited"
	step.Props = nil
	later := first
	later.Events = []Event{step}
	check := func(b Batch, n int, want error) {
		t.Helper()
		got, err := s.Insert(ctx, b)
		if !errors.Is(err, want) || got != n {
			t.Fatalf("got (%d, %v), want (%d, %v)", got, err, n, want)
		}
	}
	check(later, 1, nil)
	check(first, 1, nil)
	check(first, 0, nil)
	check(editor(), 1, nil)
	changed := first
	changed.InstallationID = "c0865ab6-0994-4fd7-8e99-66ed62c50cb8"
	check(changed, 0, ErrConflict)
	extra := step
	extra.ID = "aa4a01f4-03ee-4bc4-8420-64c5343e79f7"
	extra.Seq = 3
	extra.Name = "task_saved"
	step.Name = "task_closed"
	mixed := first
	mixed.Events = []Event{extra, step}
	check(mixed, 0, ErrConflict)
	step.ID = "fa4a01f4-03ee-4bc4-8420-64c5343e79f7"
	mixed.Events = []Event{step}
	check(mixed, 0, ErrConflict)
	var total int
	if err := s.Pool.QueryRow(ctx, "SELECT count(*) FROM events").Scan(&total); err != nil || total != 3 {
		t.Fatalf("count %d, error %v", total, err)
	}
	web := sample()
	web.Channel = "web"
	web.Version = ""
	web.InstallationID = ""
	web.Events[0].ID = "ab4a01f4-03ee-4bc4-8420-64c5343e79f7"
	web.Events[0].FlowID = "b6222215-28ff-4f4e-9dc1-a6395e531ee5"
	check(web, 1, nil)
	check(web, 0, nil)
}

func TestPostgresFullBatchReplay(t *testing.T) {
	s := testStore(t)
	b := sample()
	for i := 1; i < 50; i++ {
		event := b.Events[0]
		event.ID = fmt.Sprintf("%08x-03ee-4bc4-8420-64c5343e79f7", i)
		event.FlowID = fmt.Sprintf("%08x-28ff-4f4e-9dc1-a6395e531ee5", i)
		b.Events = append(b.Events, event)
	}
	for _, want := range []int{50, 0} {
		if got, err := s.Insert(t.Context(), b); err != nil || got != want {
			t.Fatalf("want %d inserted, got %d (%v)", want, got, err)
		}
	}
}

func TestPostgresConcurrentOwners(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	a := sample()
	b := sample()
	b.InstallationID = "c0865ab6-0994-4fd7-8e99-66ed62c50cb8"
	b.Events[0].ID = "ba4a01f4-03ee-4bc4-8420-64c5343e79f7"
	b.Events[0].Seq = 2
	start := make(chan struct{})
	result := make(chan error, 2)
	for _, batch := range []Batch{a, b} {
		go func() { <-start; _, err := s.Insert(ctx, batch); result <- err }()
	}
	close(start)
	x, y := <-result, <-result
	if x == nil {
		x, y = y, x
	}
	if !errors.Is(x, ErrConflict) || y != nil {
		t.Fatalf("expected one winner and one conflict, got %v and %v", x, y)
	}
	var count int
	if err := s.Pool.QueryRow(ctx, "SELECT count(*) FROM events").Scan(&count); err != nil || count != 1 {
		t.Fatalf("count %d, error %v", count, err)
	}
}
