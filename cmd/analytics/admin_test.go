package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/admin"
	"github.com/tonic20/extworks-analytics/internal/ingest"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestOwnerReports(t *testing.T) {
	store := ingest.Store{Pool: testdb.Pool(t)}
	if err := migrations.Up(t.Context(), store.Pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, store.Pool)
	site := &admin.Site{Pool: store.Pool, Owner: rand.Text() + rand.Text()}
	h := routes(site, ingest.Handler(store), nil, "analytics.example", "api.example")
	var cookie *http.Cookie
	call := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		if !strings.HasPrefix(path, "/") {
			path = "/admin/" + path
		}
		r := httptest.NewRequest(method, "https://analytics.example"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		if body == "foreign" {
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			r.Header.Set("Origin", "https://other.example")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	call("GET", "", "", 303)
	call("GET", "login", "", 200)
	call("POST", "login", "key=no", 401)
	call("POST", "login", "foreign", 403)
	call("GET", "/v1/reports/overview", "", 401)
	cookie = call("POST", "login", "key="+site.Owner, 303).Result().Cookies()[0]
	for path, contentType := range map[string]string{
		"/api-docs": "text/html", "/openapi.yaml": "application/yaml",
		"/mcp-docs": "text/html", "/mcp.json": "application/json",
	} {
		w := call("GET", path, "", 200)
		if !strings.HasPrefix(w.Header().Get("Content-Type"), contentType) || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("unexpected headers for %s: %v", path, w.Header())
		}
		if path == "/mcp-docs" && !strings.Contains(w.Body.String(), `data-mode="off"`) {
			t.Fatal("expected disabled MCP status")
		}
		if path == "/mcp.json" && (!json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), site.Owner)) {
			t.Fatal("invalid MCP catalog")
		}
	}
	var raw string
	var data []byte
	if err := store.Pool.QueryRow(t.Context(), "SELECT token, data FROM owner_sessions").Scan(&raw, &data); err != nil {
		t.Fatal(err)
	}
	if raw == cookie.Value || strings.Contains(string(data), cookie.Value) || strings.Contains(string(data), site.Owner) {
		t.Fatal("session contains a reusable credential")
	}
	if !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.SameSite != http.SameSiteStrictMode ||
		cookie.MaxAge != 180*86400 || time.Until(cookie.Expires) < 179*24*time.Hour {
		t.Fatal("unsafe cookie")
	}
	// A fresh instance must accept the same browser and key, but reject a rotated key.
	h = (&admin.Site{Pool: store.Pool, Owner: rand.Text() + rand.Text()}).Handler(true)
	call("GET", "/v1/reports/overview", "", 401)
	h = (&admin.Site{Pool: store.Pool, Owner: site.Owner}).Handler(true)
	call("GET", "/v1/reports/unknown", "", 404)
	// Re-authentication rotates this browser's session without revoking other browsers.
	old := cookie
	first := call("POST", "login", "key="+site.Owner, 303).Result().Cookies()[0]
	if first.Value == old.Value {
		t.Fatal("login reused a token")
	}
	call("GET", "/v1/projects", "", 401)
	cookie = nil
	second := call("POST", "login", "key="+site.Owner, 303).Result().Cookies()[0]
	cookie = first
	call("GET", "/v1/reports/unknown", "", 404)
	call("GET", "/v1/reports/overview?days=10", "", 400)
	call("GET", "/v1/reports/activity?project=sample-board&days=7&includeToday=1", "", 200)
	// Use yesterday even if the integration suite runs near UTC midnight.
	b := ingest.Batch{Project: "sample-board", Browser: "chrome", Channel: "extension", Version: "1.2", InstallationID: "be865ab6-0994-4fd7-8e99-66ed62c50cb8", Events: []ingest.Event{{ID: "ea4a01f4-03ee-4bc4-8420-64c5343e79f7", FlowID: "d6222215-28ff-4f4e-9dc1-a6395e531ee5", Seq: 1, Name: "task_opened"}}}
	b.Events[0].OccurredAt = time.Now().UTC().Truncate(24 * time.Hour).Add(-time.Second)
	if _, err := store.Insert(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"overview", "retention", "versions", "events", "funnels", "journeys", "daily.csv"} {
		w := call("GET", "/v1/reports/"+key+"?project=sample-board", "", 200)
		if key == "daily.csv" {
			if strings.Count(w.Body.String(), "\n") != 31 {
				t.Fatal("wrong CSV")
			}
		} else if !strings.Contains(w.Body.String(), `"n":1`) || strings.Contains(w.Body.String(), b.InstallationID) {
			t.Fatal("invalid report")
		}
	}
	call("POST", "logout", "foreign", 403)
	if call("POST", "logout", "", 303).Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("logout did not remove the cookie")
	}
	call("GET", "/v1/reports/events", "", 401)
	cookie = second
	call("GET", "/v1/reports/overview?project=sample-board", "", 200)
	if _, err := store.Pool.Exec(t.Context(), "UPDATE owner_sessions SET expiry = now()"); err != nil {
		t.Fatal(err)
	}
	call("GET", "/v1/reports/events", "", 401)
}

func TestLoginLimit(t *testing.T) {
	site := &admin.Site{Owner: rand.Text() + rand.Text()}
	h := site.Handler(true)
	for i := 0; i <= 10; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "https://site.test/admin/login", strings.NewReader("key=wrong"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.RemoteAddr = fmt.Sprintf("192.0.2.%d:8000", i+1)
		h.ServeHTTP(w, r)
		if i == 10 && w.Header().Get("Retry-After") == "" {
			t.Fatal("missing login retry interval")
		}
		if (i < 10 && w.Code != 401) || (i == 10 && w.Code != 429) {
			t.Fatalf("login %d: %d", i, w.Code)
		}
	}
}

func TestRuntimeProjects(t *testing.T) {
	pool := testdb.Pool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	site := &admin.Site{Pool: pool, Owner: rand.Text() + rand.Text()}
	h := routes(site, ingest.Handler(ingest.Store{Pool: pool}), nil, "", "")
	var cookie *http.Cookie
	call := func(method, path, body, origin, bearer string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://localhost"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if path == "/admin/login" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if path != "/v1/events" {
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			if origin != "" {
				r.Header.Set("Sec-Fetch-Site", "cross-site")
			}
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		if cookie != nil && path != "/v1/events" {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s returned %d, want %d", path, w.Code, want)
		}
		return w
	}
	const root = "/v1/projects"
	const op = root + "/draft/keys/"
	const siteURL = "https://service.test"
	call("GET", root+"/draft/icon", "", "", "", 401)
	call("GET", root, "", "", "", 401)
	call("POST", root, "{}", "", "", 401)
	cookie = call("POST", "/admin/login", "key="+site.Owner, "", "", 303).Result().Cookies()[0]
	call("GET", "/v1/reports/journeys?project=draft", "", "", "rk_invalid", 404)
	call("GET", root, "", "", "rk_invalid", 401)
	if list := call("GET", root, "", "", "", 200); strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatal("expected empty project list")
	}
	post := func(path, body string, want int) string {
		t.Helper()
		return call("POST", path, body, "", "", want).Body.String()
	}
	settings := `{"id":"draft","name":"Draft","enabled":true,"channels":["web"],"origins":["https://service.test"],"steps":["start","finish"],"events":{"start":{},"finish":{}}}`
	call("GET", root+"/missing/icon", "", "", "", 404)
	post(root, "{}", 400)
	post(root, "{} {}", 400)
	call("POST", root, settings, siteURL, "", 403)
	post(root, settings, 200)
	post(root, settings, 409)
	var projects []struct{ PublicKey string }
	if err := json.Unmarshal(call("GET", root, "", "", "", 200).Body.Bytes(), &projects); err != nil || len(projects) != 1 {
		t.Fatal("unreadable project list", err)
	}
	key := projects[0].PublicKey
	if !strings.HasPrefix(key, "pk_") {
		t.Fatal("missing public key")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	batch := fmt.Sprintf(`{"channel":"web","browser":"other","events":[{"name":"start","occurred_at":%q,"event_id":"ea4a01f4-03ee-4bc4-8420-64c5343e79f7","flow_id":"d6222215-28ff-4f4e-9dc1-a6395e531ee5","seq":1}]}`, now)
	send := func(k, origin string, want int) { t.Helper(); call("POST", "/v1/events", batch, origin, k, want) }
	send(key, "", 403)
	send(key, siteURL, 200)
	post(op+"unknown", "{}", 404)
	rotate := func(action string, rev int) string { return post(op+action, fmt.Sprintf(`{"revision":%d}`, rev), 200) }
	rotate("rotate-public", 1)
	send(key, siteURL, 401)
	post(op+"revoke-public", `{"revision":1}`, 409)
	result := rotate("rotate-server", 2)
	var issued struct{ Secret, PublicKey string }
	if err := json.Unmarshal([]byte(result), &issued); err != nil || !strings.HasPrefix(issued.Secret, "sk_") {
		t.Fatal("missing secret", err)
	}
	send(issued.PublicKey, siteURL, 200)
	list := call("GET", root, "", "", "", 200).Body.String()
	if strings.Contains(list, issued.Secret) || strings.Contains(list, "server_hash") {
		t.Fatal("credential leak")
	}
	send(issued.Secret, "", 200)
	rotate("revoke-server", 3)
	send(issued.Secret, "", 401)
	call("POST", root, `{"revision":4,"enabled":false}`, "", "", 400)
	call("PATCH", root+"/draft", `{"enabled":false}`, "", "", 400)
	call("PATCH", root+"/draft", `{"revision":4,"id":"another"}`, "", "", 400)
	call("PATCH", root+"/draft", `{"revision":4,"name":"changed"}`, siteURL, "", 403)
	call("PATCH", root+"/draft", `{"revision":4,"enabled":false}`, "", "", 200)
	call("PATCH", root+"/draft", `{"revision":4,"enabled":true}`, "", "", 409)
	send(issued.PublicKey, siteURL, 403)
	rotate("revoke-public", 5)
	send(issued.PublicKey, "", 401)
	var report struct{ Secret string }
	if err := json.Unmarshal([]byte(rotate("rotate-report", 6)), &report); err != nil || !strings.HasPrefix(report.Secret, "rk_") {
		t.Fatal("expected a report key", err)
	}
	list = call("GET", root, "", "", "", 200).Body.String()
	if !strings.Contains(list, `"hasReportKey":true`) || strings.Contains(list, report.Secret) {
		t.Fatal("invalid report key status")
	}
	const activity = "/v1/reports/activity?project=draft&days=7&includeToday=1"
	ownerReport := call("GET", activity, "", "", "", 200)
	keyReport := call("GET", activity, "", "", report.Secret, 200)
	if ownerReport.Body.String() != keyReport.Body.String() || keyReport.Header().Get("ETag") == "" {
		t.Fatal("inconsistent live activity reports")
	}
	rotate("revoke-report", 7)
	call("GET", activity, "", "", report.Secret, 401)
	if strings.Contains(call("GET", root, "", "", "", 200).Body.String(), `"hasReportKey":true`) {
		t.Fatal("report key still active")
	}
	if strings.Contains(call("GET", root, "", "", "", 200).Body.String(), issued.PublicKey) {
		t.Fatal("key still active")
	}
}
