package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/access"
	"github.com/tonic20/extworks-analytics/internal/admin"
	"github.com/tonic20/extworks-analytics/internal/ingest"
	"github.com/tonic20/extworks-analytics/internal/maintenance"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

// Run only with scripts/with-postgres.sh. The server and credentials never leave loopback.
func TestPerformance(t *testing.T) {
	if os.Getenv("ANALYTICS_BENCH") != "1" {
		t.Skip("opt-in performance test")
	}
	ctx := t.Context()
	pool := testdb.Pool(t)
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, pool)
	_, err := pool.Exec(ctx, `INSERT INTO flows(project,flow_id,installation_id,channel,browser,version,created_at)
 SELECT 'sample-board',gen_random_uuid(),md5((n%8000)::text)::uuid,'extension','chrome','1.1',
 date_trunc('day',now(),'UTC')-interval '90 days'+n*interval '144 seconds'
 FROM generate_series(0,53999) n;
 INSERT INTO events(project,event_id,flow_id,seq,occurred_at,name,props)
 SELECT project,gen_random_uuid(),flow_id,i,created_at+i*interval '5 seconds',name,
 CASE WHEN i=1 THEN '{"mode":"simple"}'::jsonb ELSE '{}' END FROM flows
 CROSS JOIN unnest(ARRAY['task_opened','task_edited','task_saved']) WITH ORDINALITY AS steps(name,i);
 INSERT INTO anonymous_events(project,event_id,browser,version,occurred_at,name,props)
 SELECT 'sample-board',gen_random_uuid(),'chrome','1.1',date_trunc('day',now(),'UTC')-interval '90 days'+n*interval '288 seconds','reminder_enabled','{}'
 FROM generate_series(0,26999) n;
 ANALYZE anonymous_events; ANALYZE events; ANALYZE flows`)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT relname,pg_relation_size(oid) FROM pg_class WHERE relnamespace=current_schema()::regnamespace
 AND relname ~ '^(events|flows)' ORDER BY relname`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		var size int64
		if err := rows.Scan(&name, &size); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s %.2f MiB", name, float64(size)/1048576)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	var width, props float64
	if err := pool.QueryRow(ctx, `SELECT avg(pg_column_size(e)),avg(pg_column_size(props)) FROM events e`).Scan(&width, &props); err != nil {
		t.Fatal(err)
	}
	t.Logf("mean event %.1f bytes, props %.1f bytes", width, props)
	site := &admin.Site{Pool: pool, Owner: rand.Text() + rand.Text()}
	server := httptest.NewUnstartedServer(nil)
	var agents http.Handler
	if os.Getenv("ANALYTICS_MCP") == "1" {
		t.Setenv("MCP_AUTH", "token")
		t.Setenv("MCP_URL", "http://"+server.Listener.Addr().String()+"/mcp")
		t.Setenv("SITE_HOST", "")
		t.Setenv("API_HOST", "")
		t.Setenv("MCP_ORIGINS", "")
		agents, err = configureAgents(ctx, site)
		if err != nil {
			t.Fatal(err)
		}
	}
	server.Config.Handler = routes(site, ingest.Controlled(ingest.Store{Pool: pool}, ingest.Options{OnCommit: site.Reports.EventsChanged, RequestsPerMinute: 6000000, EventsPerMinute: 6000000}), agents, "", "")
	server.Start()
	defer server.Close()
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/admin/login", bytes.NewBufferString(url.Values{"key": {site.Owner}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	login, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = login.Body.Close()
	if login.StatusCode != 303 || len(login.Cookies()) != 1 {
		t.Fatalf("login: %d", login.StatusCode)
	}
	cookie := login.Cookies()[0]
	timings := func(label string, samples []time.Duration) {
		slices.Sort(samples)
		t.Logf("%s n=%d p50=%v p95=%v", label, len(samples), samples[(len(samples)-1)/2].Round(time.Microsecond), samples[(95*len(samples)-1)/100].Round(time.Microsecond))
	}
	worker := maintenance.Worker{Pool: pool}
	for range 2 {
		start := time.Now()
		if err := worker.Run(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
		t.Log("refresh", time.Since(start))
	}
	for _, span := range []int{7, 30, 90} {
		req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/admin/api/reports/overview?project=sample-board&days=%d", server.URL, span), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(cookie)
		for _, mode := range []string{"miss", "hit"} {
			var samples []time.Duration
			for i := 0; i <= 20; i++ {
				// Alternate equivalent filters on this all-Chrome fixture to force cold reads.
				q := req.URL.Query()
				if mode == "miss" && i%2 == 1 {
					q.Set("browser", "Chrome")
				} else {
					q.Del("browser")
				}
				req.URL.RawQuery = q.Encode()
				start := time.Now()
				res, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(res.Body)
				_ = res.Body.Close()
				if err != nil || res.StatusCode != 200 || !bytes.Contains(body, []byte(fmt.Sprintf(`"now":{"name":"","day":0,"n":%d,"g":%d`, span*600, span*600))) {
					t.Fatalf("incorrect response %d %.150s %v", res.StatusCode, body, err)
				}
				if i > 0 {
					samples = append(samples, time.Since(start))
				}
			}
			timings(fmt.Sprintf("overview %dd %s", span, mode), samples)
		}
	}
	measureRoutes(t, server.URL, client, cookie, site.Owner, timings)
	var wg sync.WaitGroup
	perClient := 100
	mixed := os.Getenv("ANALYTICS_MIXED") == "1"
	if mixed {
		perClient = 1000
	}
	samples := make([]time.Duration, 8*perClient)
	var readers sync.WaitGroup
	if mixed && site.Agents != nil {
		_, token, err := site.Agents.Issue(ctx, access.Policy{Name: "Benchmark", Projects: []string{"sample-board"}})
		if err != nil {
			t.Fatal(err)
		}
		readers.Go(func() {
			for _, days := range []int{90, 30, 7, 90} {
				body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_report","arguments":{"kind":"overview","projectId":"sample-board","days":%d}}}`, days)
				req, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/mcp", bytes.NewBufferString(body))
				if err != nil {
					t.Error(err)
					return
				}
				req.Header.Set("Accept", "application/json, text/event-stream")
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("MCP-Protocol-Version", "2025-11-25")
				req.Header.Set("Authorization", "Bearer "+token)
				at := time.Now()
				res, err := client.Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				b, err := io.ReadAll(res.Body)
				_ = res.Body.Close()
				if err != nil || res.StatusCode != 200 || !bytes.Contains(b, []byte(fmt.Sprintf(`"goals":%d`, days*600))) {
					t.Errorf("MCP %d: %.200s %v", res.StatusCode, b, err)
					return
				}
				t.Logf("mixed MCP %dd %v", days, time.Since(at))
			}
		})
	}
	if mixed {
		readers.Go(func() {
			if err := worker.Run(ctx, time.Now()); err != nil {
				t.Error(err)
			}
		})
		readers.Go(func() {
			for _, panel := range []struct {
				name string
				span int
			}{{"overview", 30}, {"overview", 7}, {"overview", 90}, {"events", 90}, {"journeys", 90}} {
				req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/admin/api/reports/%s?project=sample-board&days=%d", server.URL, panel.name, panel.span), nil)
				if err != nil {
					t.Error(err)
					return
				}
				req.AddCookie(cookie)
				at := time.Now()
				res, err := client.Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				body, err := io.ReadAll(res.Body)
				_ = res.Body.Close()
				if err != nil || res.StatusCode != 200 || !bytes.Contains(body, []byte(fmt.Sprintf(`"now":{"name":"","day":0,"n":%d,"g":%d`, panel.span*600, panel.span*600))) {
					t.Errorf("mixed %s %d %v", panel.name, res.StatusCode, err)
					return
				}
				t.Logf("mixed %s %dd %v", panel.name, panel.span, time.Since(at))
			}
		})
	}
	start := time.Now()
	for n := range 8 {
		wg.Go(func() {
			for j := range perClient {
				i := n*perClient + j
				id := fmt.Sprintf("3c0d2f03-623e-4817-b02a-%012d", i)
				batch := ingest.Batch{Project: "sample-board", Browser: "chrome", Channel: "web", Events: []ingest.Event{{ID: id, FlowID: id, Seq: 1, Name: "task_opened", OccurredAt: time.Now().UTC()}}}
				if mixed {
					batch.Project = "sample-store"
					batch.Events[0].Name = "checkout_started"
				}
				data, _ := json.Marshal(batch)
				at := time.Now()
				request, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/v1/events", bytes.NewReader(data))
				if err != nil {
					t.Error(err)
					return
				}
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Authorization", "Bearer pk_"+batch.Project)
				origin := "https://site.test"
				if mixed {
					origin = "https://store.test"
				}
				request.Header.Set("Origin", origin)
				res, err := client.Do(request)
				if err != nil {
					t.Error(err)
					return
				}
				body, err := io.ReadAll(res.Body)
				_ = res.Body.Close()
				if err != nil || res.StatusCode != 200 || !bytes.Contains(body, []byte(`"inserted":1`)) {
					t.Errorf("ingest %d %s", res.StatusCode, body)
					return
				}
				samples[i] = time.Since(at)
			}
		})
	}
	wg.Wait()
	t.Logf("ingest %.0f requests/s", float64(len(samples))/time.Since(start).Seconds())
	timings("ingest", samples)
	readers.Wait()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	t.Logf("heap in use %.1f MiB, cumulative pool waits %d (%v)", float64(memory.HeapInuse)/1048576, pool.Stat().EmptyAcquireCount(), pool.Stat().EmptyAcquireWaitTime())
	measureWrites(t, server.URL, client, cookie, timings)
}
