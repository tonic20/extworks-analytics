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
		for _, name := range []string{"001_events.sql", "002_activity.sql", "003_anonymous.sql", "004_remove_unused_index.sql", "005_projects.sql", "006_owner_sessions.sql", "007_scs_sessions.sql", "008_unlinked_extensions.sql", "009_agent_access.sql", "010_server_key_lookup.sql", "011_account_activity.sql", "River"} {
			if !strings.Contains(out.String(), name) {
				t.Fatal(out.String())
			}
		}
	}
}

func TestServerKeyUpgrade(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	p, err := provider(pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	if _, err := p.UpTo(ctx, 9); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	const assign = "UPDATE projects SET server_hash=sha256('synthetic'::bytea) WHERE id=$1"
	if _, err := pool.Exec(ctx, assign, "sample-board"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 10); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := pool.QueryRow(ctx, "SELECT id FROM projects WHERE server_hash=sha256('synthetic'::bytea)").Scan(&id); err != nil || id != "sample-board" {
		t.Fatal("existing server key did not resolve after upgrade", id, err)
	}
	if _, err := pool.Exec(ctx, assign, "sample-store"); err == nil {
		t.Fatal("a server key must identify a single project")
	}
}

func TestUnlinkedExtensionUpgrade(t *testing.T) {
	ctx, pool := t.Context(), testdb.Pool(t)
	p, err := provider(pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	if _, err := p.UpTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO flows(project, flow_id, channel, browser, version, installation_id)
		VALUES ('sample-board', gen_random_uuid(), 'extension', 'firefox', '1.0', $1)`
	const id = "0880a3fe-0f15-41c4-b037-8dc29beaad17"
	if _, err := pool.Exec(ctx, insert, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insert, nil); err == nil {
		t.Fatal("old schema accepted a missing installation ID")
	}
	if _, err := p.UpTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insert, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Down(ctx); err == nil {
		t.Fatal("rollback must refuse incompatible rows")
	}
	var linked, unlinked int
	err = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE installation_id=$1),
		count(*) FILTER (WHERE installation_id IS NULL) FROM flows`, id).Scan(&linked, &unlinked)
	if err != nil || linked != 1 || unlinked != 1 {
		t.Fatal(linked, unlinked, err)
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
