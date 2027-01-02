package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/admin"
	"github.com/tonic20/extworks-analytics/internal/ingest"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestAccountActivity(t *testing.T) {
	s := ingest.Store{Pool: testdb.Pool(t)}
	ctx := t.Context()
	if err := migrations.Up(ctx, s.Pool); err != nil {
		t.Fatal(err)
	}
	testdb.Seed(t, s.Pool)
	h := routes(&admin.Site{Pool: s.Pool}, ingest.Handler(s), nil, "site.test", "api.test")
	write, read := "sk_"+rand.Text(), "rk_"+rand.Text()
	wHash, rHash := sha256.Sum256([]byte(write)), sha256.Sum256([]byte(read))
	if _, err := s.Pool.Exec(ctx, "UPDATE projects SET server_hash=$1,report_hash=$2 WHERE id='sample-board'", wHash[:], rHash[:]); err != nil {
		t.Fatal(err)
	}
	b := ingest.Batch{Channel: "event", Browser: "other", Events: []ingest.Event{{
		Name: "task_opened", OccurredAt: time.Now().UTC().Truncate(time.Millisecond), ID: "ea4a01f4-03ee-4bc4-8420-64c5343e79f7",
	}}}
	e := &b.Events[0]
	request := func(method, path, key, origin string, want int) string {
		t.Helper()
		body, _ := json.Marshal(b)
		r := httptest.NewRequest(method, "https://api.test"+path, strings.NewReader(string(body)))
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %d expected %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	const path = "/v1/reports/activity?project=sample-board&includeToday=1&days=7"
	const public = "pk_sample-board"
	const account = "d6222215-28ff-4f4e-9dc1-a6395e531ee5"
	const second = "a6222215-28ff-4f4e-9dc1-a6395e531ee5"
	for _, key := range []string{public, write, "rk_unknown"} {
		request("GET", path, key, "", 401)
	}
	request("GET", path, read, "https://site.test", 403)
	request("GET", path+"0", read, "", 400)
	request("GET", strings.Replace(path, "sample-board", "sample-store", 1), read, "", 401)
	if !strings.Contains(request("GET", path, read, "", 200), `"days":[]`) {
		t.Fatal("invented history")
	}
	e.Activity = &ingest.Activity{Source: "web", AccountID: account}
	request("POST", "/v1/events", public, "", 403)
	request("POST", "/v1/events", read, "", 401)
	for _, a := range []ingest.Activity{{Source: "web"}, {Source: "web", AccountID: "user@example.org"}, {Source: "guest", AccountID: account}, {Source: "other", AccountID: account}} {
		e.Activity = &a
		request("POST", "/v1/events", write, "", 400)
	}
	for i, a := range []ingest.Activity{{Source: "web", AccountID: account}, {Source: "web", AccountID: account}, {Source: "mcp", AccountID: account}, {Source: "mcp", AccountID: account}, {Source: "mcp", AccountID: second}, {Source: "mcp"}, {Source: "guest"}} {
		e.ID = fmt.Sprintf("%08x-03ee-4bc4-8420-64c5343e79f7", i)
		e.Activity = &a
		if i == 6 {
			b.Channel, e.Seq, e.FlowID = "web", 1, account
		}
		for range 2 {
			request("POST", "/v1/events", write, "", 200)
		}
	}
	got := request("GET", path, read, "", 200)
	type day struct {
		Date                          string
		Web, MCP, Combined, Anonymous int
		SignedIn                      int `json:"signed_in"`
	}
	var report struct{ Days []day }
	want := day{Date: e.OccurredAt.Format(time.DateOnly), Web: 1, MCP: 2, Combined: 2, SignedIn: 4, Anonymous: 1}
	if json.Unmarshal([]byte(got), &report) != nil || len(report.Days) != 1 || report.Days[0] != want || strings.Contains(got, account) {
		t.Fatal(got)
	}

	// Complete periods omit today's calls and fill gaps after the first observation.
	today := e.OccurredAt
	first := today.AddDate(0, 0, -2)
	if _, err := s.Pool.Exec(ctx, "INSERT INTO daily_tool_calls(project,day,signed_in,anonymous) VALUES ('sample-board',$1,0,3)", first); err != nil {
		t.Fatal(err)
	}
	got = request("GET", "/v1/reports/activity?project=sample-board&days=7", read, "", 200)
	if json.Unmarshal([]byte(got), &report) != nil || len(report.Days) != 2 ||
		report.Days[0] != (day{Date: first.Format(time.DateOnly), Anonymous: 3}) ||
		report.Days[1] != (day{Date: today.AddDate(0, 0, -1).Format(time.DateOnly)}) {
		t.Fatal(got)
	}
	for _, name := range []string{"overview", "funnels", "events", "retention", "versions", "daily.csv"} {
		url := strings.Replace(path, "activity", name, 1)
		got := request("GET", url, read, "", 200)
		if strings.Contains(got, account) || strings.Contains(got, e.ID) {
			t.Fatal("individual journey leaked", name)
		}
		request("GET", strings.Replace(url, "sample-board", "sample-store", 1), read, "", 401)
	}
	request("GET", "/v1/reports/journeys?project=sample-board", read, "", 404)
	request("GET", "/v1/projects", read, "", 404)
	request("GET", "/v1/reports/activity?project=sample-board&days=all", read, "", 400)
	if _, err := s.Pool.Exec(ctx, "UPDATE projects SET report_hash=NULL"); err != nil {
		t.Fatal(err)
	}
	request("GET", path, read, "", 401)
}
