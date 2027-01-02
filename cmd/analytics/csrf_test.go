package main

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/admin"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestAdminCSRFFallback(t *testing.T) {
	pool := testdb.Pool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	site := &admin.Site{Pool: pool, Owner: rand.Text() + rand.Text()}
	h := site.Handler(true)
	cookies := map[string]*http.Cookie{}
	call := func(method, path, body, token string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "https://site.test"+path, strings.NewReader(body))
		if strings.HasPrefix(path, "/v1/") {
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-CSRF-Token", token)
		} else {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s returned %d, want %d", method, path, w.Code, want)
		}
		for _, c := range w.Result().Cookies() {
			cookies[c.Name] = c
		}
		return w.Body.String()
	}
	const login = "/admin/login"
	const projects = "/v1/projects"
	page := call("GET", login, "", "", 200)
	csrf := cookies["_csrf"]
	if csrf == nil || !csrf.Secure || !csrf.HttpOnly || csrf.Path != "/" || !strings.Contains(page, `name="csrf" value="`+csrf.Value+`"`) {
		t.Fatal("missing login CSRF token")
	}
	call("POST", login, "key="+site.Owner, "", 403)
	call("POST", login, "key="+site.Owner+"&csrf="+csrf.Value, "", 303)
	if !strings.Contains(call("GET", "/admin/", "", "", 200), `name="csrf-token" content="`+csrf.Value+`"`) {
		t.Fatal("missing dashboard CSRF token")
	}
	if !strings.Contains(call("GET", "/", "", "", 200), "Open dashboard") {
		t.Fatal("landing page lost session")
	}
	call("POST", projects, "{}", "", 403)
	call("POST", projects, "{}", "invalid", 403)
	call("POST", projects, `{"id":"draft","name":"Draft","enabled":true,"channels":["web"],"origins":["https://service.test"],"steps":["start","finish"],"events":{"start":{},"finish":{}}}`, csrf.Value, 200)
	call("PATCH", projects+"/draft", `{"revision":1,"name":"Updated"}`, "", 403)
	call("PATCH", projects+"/draft", `{"revision":1,"name":"Updated"}`, csrf.Value, 200)
	call("POST", "/admin/logout", "", "", 403)
	call("POST", "/admin/logout", "csrf="+csrf.Value, "", 303)
	call("GET", projects, "", "", 401)
}

func TestAdminSessionUnavailable(t *testing.T) {
	// A missing session table simulates a failed lookup without closing a shared pool.
	site := &admin.Site{Pool: testdb.Pool(t), Owner: rand.Text() + rand.Text()}
	r := httptest.NewRequest("GET", "https://site.test/admin/", nil)
	r.AddCookie(&http.Cookie{Name: "analytics_session", Value: rand.Text()})
	w := httptest.NewRecorder()
	site.Handler(true).ServeHTTP(w, r)
	if w.Code != 503 || len(w.Result().Cookies()) != 0 {
		t.Fatalf("storage failure returned %d or cleared the cookie", w.Code)
	}
}
