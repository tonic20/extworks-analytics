package migrations

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestMigrationLifecycle(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	if Status(ctx, pool, io.Discard) == nil {
		t.Fatal("empty database reported ready")
	}
	for range 2 {
		if err := Up(ctx, pool); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := Status(ctx, pool, &out); err != nil {
			t.Fatal(err, out.String())
		}
		for _, name := range []string{"001_events.sql", "002_activity.sql", "003_anonymous.sql", "004_remove_unused_index.sql", "005_projects.sql", "006_owner_sessions.sql", "007_scs_sessions.sql", "River"} {
			if !strings.Contains(out.String(), name) {
				t.Fatal(out.String())
			}
		}
	}
}

func TestSCSSessionUpgrade(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	p, err := provider(pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	if _, err := p.UpTo(ctx, 6); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO owner_sessions VALUES ('old', now()+interval '1 day')"); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var sessions, projects int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(token) FROM owner_sessions), (SELECT count(*) FROM projects)").Scan(&sessions, &projects); err != nil || sessions != 0 || projects != len(testdb.Projects) {
		t.Fatalf("upgrade retained %d sessions and %d projects: %v", sessions, projects, err)
	}
}
