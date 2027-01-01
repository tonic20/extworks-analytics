package main

import (
	"crypto/rand"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/admin"
	"github.com/tonic20/extworks-analytics/internal/ingest"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestLive(t *testing.T) {
	if os.Getenv("LIVE_BROWSER") != "1" {
		t.Skip("run mise run check for Chromium tests")
	}
	pool := testdb.Pool(t)
	ctx := t.Context()
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	start := time.Now().UTC().Truncate(24 * time.Hour)
	_, err := pool.Exec(ctx, `INSERT INTO flows(project,flow_id,installation_id,channel,browser,version)
 VALUES('sample-board',gen_random_uuid(),gen_random_uuid(),'extension','firefox','8.1.9')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i,$1::timestamptz,name,'{}' FROM flows
 CROSS JOIN unnest(ARRAY['task_opened','task_edited','task_saved']) WITH ORDINALITY AS steps(name,i)`, start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO anonymous_events VALUES
 ('sample-board',gen_random_uuid(),'firefox','8.1.9',$1,'reminder_enabled','{}'),
 ('sample-board',gen_random_uuid(),'chrome','8.1.7',$1,'reminder_enabled','{}')`, start); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `WITH checkout AS (
 INSERT INTO flows(project,flow_id,installation_id,channel,browser) VALUES('sample-store',gen_random_uuid(),gen_random_uuid(),'web','chrome')
 RETURNING project,flow_id)
 INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i,$1::timestamptz,name,'{}' FROM checkout
 CROSS JOIN unnest(ARRAY['checkout_started','order_reviewed','order_placed']) WITH ORDINALITY AS steps(name,i)`, start)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `UPDATE projects SET settings = jsonb_set(settings, '{events,edit_failed}',
 '{"key":"reason","values":["locked","full"]}') WHERE id='sample-editor'`)
	if err != nil {
		t.Fatal(err)
	}
	site := &admin.Site{Pool: pool, Owner: rand.Text() + rand.Text()}
	server := httptest.NewUnstartedServer(nil)
	t.Setenv("MCP_AUTH", "token")
	t.Setenv("MCP_URL", "http://"+server.Listener.Addr().String()+"/mcp")
	t.Setenv("SITE_HOST", "")
	t.Setenv("API_HOST", "")
	t.Setenv("MCP_ORIGINS", "")
	agents, err := configureAgents(ctx, site)
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = routes(site, ingest.Controlled(ingest.Store{Pool: pool}, ingest.Options{OnCommit: site.Reports.EventsChanged}), agents, "", "")
	server.Start()
	defer server.Close()
	cmd := exec.CommandContext(ctx, "node", "../../web/dashboard/tests/live.mjs", server.URL)
	cmd.Env = []string{"OWNER_TOKEN=" + site.Owner, "HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH"), "PLAYWRIGHT_BROWSERS_PATH=" + os.Getenv("PLAYWRIGHT_BROWSERS_PATH")}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("live dashboard: %v\n%s", err, out)
	}
}
