package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/ingest"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestBrowserSDK(t *testing.T) {
	if os.Getenv("LIVE_BROWSER") != "1" {
		t.Skip("run mise run check for browser tests")
	}
	pool := testdb.Pool(t)
	ctx := t.Context()
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	files := http.NewServeMux()
	files.Handle("GET /sdk/", http.StripPrefix("/sdk/", http.FileServer(http.Dir("../../sdk/dist"))))
	files.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><title>SDK</title>"))
	})
	client := httptest.NewServer(files)
	defer client.Close()
	testdb.Seed(t, pool, client.URL)
	collector := httptest.NewServer(ingest.Handler(ingest.Store{Pool: pool}))
	defer collector.Close()
	cmd := exec.CommandContext(ctx, "node", "../../sdk/tests/browsers.mjs", client.URL, collector.URL+"/v1/events")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	} else {
		t.Log(string(out))
	}
	for _, browser := range []string{"chrome", "firefox", "safari"} {
		var events, flows, installs int
		if err := pool.QueryRow(ctx, `SELECT count(*),count(DISTINCT flow_id),count(DISTINCT installation_id)
 FROM events JOIN flows USING (project,flow_id) WHERE browser=$1`, browser).Scan(&events, &flows, &installs); err != nil {
			t.Fatal(err)
		}
		if events != 8 || flows != 4 || installs != 2 {
			t.Errorf("%s: %d events, %d flows, %d installations", browser, events, flows, installs)
		}
	}
}
