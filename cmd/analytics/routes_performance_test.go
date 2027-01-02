package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/internal/ingest"
)

type measurements func(string, []time.Duration)

// Measure the full HTTP response. Exclude fixture setup and assertions.
func measure(t *testing.T, client *http.Client, log measurements, label string, n int, build func(int) *http.Request, status int, contains string) []byte {
	t.Helper()
	samples := make([]time.Duration, n)
	var body []byte
	for i := range n {
		req := build(i)
		start := time.Now()
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err = io.ReadAll(res.Body)
		_ = res.Body.Close()
		samples[i] = time.Since(start)
		if err != nil || res.StatusCode != status || !bytes.Contains(body, []byte(contains)) {
			t.Fatalf("%s: HTTP %d, unexpected response: %v", label, res.StatusCode, err)
		}
	}
	log(label, samples)
	return body
}

func measureRoutes(t *testing.T, base string, client *http.Client, session *http.Cookie, owner string, log measurements) {
	get := func(path string) func(int) *http.Request {
		return func(int) *http.Request {
			req, err := http.NewRequestWithContext(t.Context(), "GET", base+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(path, "/admin") || strings.HasPrefix(path, "/v1/") {
				req.AddCookie(session)
			}
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			return req
		}
	}
	for _, path := range []string{"/healthz", "/readyz", "/", "/favicon.ico", "/admin/login", "/admin/", "/v1/projects"} {
		body := measure(t, client, log, path, 20, get(path), 200, "")
		if path == "/" {
			asset := regexp.MustCompile(`/assets/build/[^"]+\.css`).Find(body)
			if asset == nil {
				t.Fatal("missing landing stylesheet")
			}
			measure(t, client, log, "stylesheet", 20, get(string(asset)), 200, "")
		}
	}
	measure(t, client, log, "CORS preflight", 20, func(int) *http.Request {
		req := get("/v1/events")(0)
		req.Method = http.MethodOptions
		req.Header.Set("Origin", "https://site.test")
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		return req
	}, 204, "")
	measure(t, client, log, "login", 8, func(int) *http.Request {
		req, err := http.NewRequestWithContext(t.Context(), "POST", base+"/admin/login", bytes.NewBufferString(url.Values{"key": {owner}}.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		return req
	}, 303, "")
	const reports = "/v1/reports/"
	for _, days := range []int{1, 30} {
		live := get(fmt.Sprintf("%soverview?project=sample-board&includeToday=1&days=%d", reports, days))
		measure(t, client, log, fmt.Sprintf("live %dd refresh", days), 10, func(i int) *http.Request {
			req := live(i)
			if i%2 == 1 {
				req.URL.RawQuery += "&browser=Chrome"
			}
			return req
		}, 200, fmt.Sprintf(`"now":{"name":"","day":0,"n":%d,`, (days-1)*600))
	}
	var checks []time.Duration
	req := get(reports + "overview?project=sample-board&includeToday=1&days=30")(0)
	for i := 0; i < 25 && len(checks) < 20; i++ {
		start := time.Now()
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		if err != nil || res.Header.Get("ETag") == "" {
			t.Fatal("invalid live response", err)
		}
		switch res.StatusCode {
		case 200:
			req.Header.Set("If-None-Match", res.Header.Get("ETag"))
		case 304:
			checks = append(checks, time.Since(start))
		default:
			t.Fatal(res.Status)
		}
	}
	if len(checks) < 20 {
		t.Fatal("expected conditional responses")
	}
	log("live unchanged", checks)
	const filters = "?project=sample-board&days=90"
	for _, tc := range []struct{ key, check string }{
		{"retention", `"counts":[600,4200,8000]`}, {"versions", `"1.1":[`}, {"funnels", `"stages":[{"n":54000`}, {"daily.csv", "Attempts,Goals"},
		{"events", `"count":27000`}, {"journeys", `"total":54000`},
	} {
		measure(t, client, log, tc.key+" 90d", 20, get(reports+tc.key+filters), 200, tc.check)
	}
	page := measure(t, client, log, "journeys filtered", 20, get(reports+"journeys"+filters+"&day=0&stage=3&offset=12"), 200, `"total":600`)
	var result struct{ Rows []struct{ ID string } }
	if err := json.Unmarshal(page, &result); err != nil || len(result.Rows) != 12 {
		t.Fatal("expected 12 journey rows", err)
	}
	measure(t, client, log, "journey detail", 20, get(reports+"journeys"+filters+"&flow="+result.Rows[0].ID), 200, `"active":{`)
}

func measureWrites(t *testing.T, base string, client *http.Client, session *http.Cookie, log measurements) {
	post := func(path string, value any) *http.Request {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(t.Context(), "POST", base+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		return req
	}
	key := measure(t, client, log, "rotate server key", 20, func(i int) *http.Request {
		req := post("/v1/projects/sample-board/keys/rotate-server", map[string]int{"revision": i + 1})
		req.AddCookie(session)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		return req
	}, 200, `"secret":"sk_`)
	var receipt struct{ Secret string }
	if err := json.Unmarshal(key, &receipt); err != nil {
		t.Fatal(err)
	}
	for i, channel := range []string{"extension", "web", "event"} {
		var batch ingest.Batch
		build := func(j int) *http.Request {
			if j >= 0 {
				batch = ingest.Batch{Project: "sample-board", Channel: channel, Browser: "chrome"}
				if channel == "extension" {
					batch.Version = "1.1"
					batch.InstallationID = "be865ab6-0994-4fd7-8e99-66ed62c50cb8"
				}
				for k := range 50 {
					id := fmt.Sprintf("5c0d2f03-623e-4817-b02a-%012d", i*10000+j*50+k)
					event := ingest.Event{ID: id, Name: "task_opened", OccurredAt: time.Now().UTC()}
					if channel != "event" {
						event.FlowID = id
						event.Seq = 1
					}
					batch.Events = append(batch.Events, event)
				}
			}
			req := post("/v1/events", batch)
			if channel == "event" {
				req.Header.Set("Authorization", "Bearer "+receipt.Secret)
				return req
			}
			req.Header.Set("Authorization", "Bearer pk_"+batch.Project)
			req.Header.Set("Origin", "https://site.test")
			return req
		}
		measure(t, client, log, channel+" batch 50", 100, build, 200, `"inserted":50`)
		measure(t, client, log, channel+" retry 50", 100, func(int) *http.Request { return build(-1) }, 200, `"duplicates":50`)
	}
	measure(t, client, log, "logout", 1, func(int) *http.Request {
		req := post("/admin/logout", nil)
		req.AddCookie(session)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		return req
	}, 303, "")
}
