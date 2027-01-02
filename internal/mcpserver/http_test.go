package mcpserver

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tonic20/extworks-analytics/db/migrations"
	"github.com/tonic20/extworks-analytics/internal/access"
	"github.com/tonic20/extworks-analytics/internal/reports"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

type testServer struct {
	t *testing.T
	*access.Store
	handler http.Handler
	grant   access.Grant
	token   string
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func setup(t *testing.T) *testServer {
	t.Helper()
	ctx := t.Context()
	pool := testdb.Pool(t)
	must(t, migrations.Up(ctx, pool))
	testdb.Seed(t, pool)
	store := &access.Store{Pool: pool, Owner: sha256.Sum256([]byte(rand.Text()))}
	h, err := New(ctx, Config{Mode: "token", URL: "http://localhost/mcp"}, store, &reports.Reader{})
	must(t, err)
	g, token, err := store.Issue(ctx, access.Policy{Name: "Sample agent", All: true, Scopes: access.Scopes})
	must(t, err)
	return &testServer{t, store, h, g, token}
}
func (s *testServer) send(body string, code int) []byte {
	s.t.Helper()
	r := httptest.NewRequest("POST", "http://localhost/mcp", strings.NewReader(body))
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("MCP-Protocol-Version", "2025-11-25")
	r.Header.Set("Authorization", "Bearer "+s.token)
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	if w.Code != code {
		s.t.Fatalf("HTTP %d want %d %s", w.Code, code, w.Body.String())
	}
	return w.Body.Bytes()
}
func (s *testServer) call(name string, args object, want string) object {
	s.t.Helper()
	b, err := json.Marshal(object{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": object{"name": name, "arguments": args}})
	must(s.t, err)
	code := 200
	if want == "forbidden" {
		code = 403
	}
	raw := s.send(string(b), code)
	if code != 200 {
		return nil
	}
	var res struct {
		Result struct {
			Content           []struct{ Text string }
			StructuredContent object
			IsError           bool
		}
	}
	must(s.t, json.Unmarshal(raw, &res))
	if len(res.Result.Content) == 0 {
		s.t.Fatalf("%s invalid result: %s", name, raw)
	}
	if res.Result.IsError != (want != "") || want != "" && !strings.Contains(res.Result.Content[0].Text, want) {
		s.t.Fatalf("%s expected %q: %.1000s", name, want, raw)
	}
	if want != "" {
		return nil
	}
	if res.Result.StructuredContent["schemaVersion"] != float64(1) {
		s.t.Fatalf("missing output: %s", raw)
	}
	return res.Result.StructuredContent
}
func data(v object) object { return v["data"].(object) }
func cursor(v object) any  { return v["meta"].(object)["nextCursor"] }

type bearer string

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}
func TestDiscovery(t *testing.T) {
	s := setup(t)
	ctx := t.Context()
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = "localhost"; s.handler.ServeHTTP(w, r) }))
	defer h.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: h.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer(s.token)}}, nil)
	must(t, err)
	defer func() { _ = session.Close() }()
	tools, err := session.ListTools(ctx, nil)
	must(t, err)
	if len(tools.Tools) != 11 {
		t.Fatalf("tool count %d", len(tools.Tools))
	}
	catalog, err := Catalog()
	must(t, err)
	var published mcp.ListToolsResult
	must(t, json.Unmarshal(catalog, &published))
	if !reflect.DeepEqual(published.Tools, tools.Tools) {
		t.Fatal("owner catalog differs from full-access tools/list")
	}
	for _, tool := range tools.Tools {
		if tool.InputSchema == nil || tool.OutputSchema == nil || tool.Annotations == nil {
			t.Fatal(tool.Name)
		}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_project", Arguments: object{"projectId": "sample-board"}})
	must(t, err)
	if result.StructuredContent == nil || result.IsError {
		t.Fatal(result)
	}
	s.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"tester","version":"0"}}}`, 200)
	s.send(`{"method":"tools/list","method":"tools/call"}`, 400)
	s.send(strings.Repeat("x", 129<<10), 413)
	for _, method := range []string{"GET", "DELETE", "POST"} {
		r := httptest.NewRequest(method, "http://localhost/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+s.token)
		code := 405
		if method == "POST" {
			r.Header.Set("Origin", "https://foreign.example")
			code = 403
		}
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatal(w.Code)
		}
	}
}
func TestGrants(t *testing.T) {
	s := setup(t)
	ctx := t.Context()
	g, tok, err := s.Issue(ctx, access.Policy{Name: "Viewer", Projects: []string{"sample-board"}})
	must(t, err)
	s.token = tok
	list := s.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, 200)
	if bytes.Contains(list, []byte("query_data")) || !bytes.Contains(list, []byte("get_report")) {
		t.Fatal(string(list))
	}
	if len(s.call("list_projects", object{}, "")["data"].([]any)) != 1 {
		t.Fatal("visible projects")
	}
	s.call("get_project", object{"projectId": "sample-store"}, "project_not_found")
	project := data(s.call("get_project", object{"projectId": "sample-board"}, ""))
	if len(project["settings"].(object)["channels"].([]any)) != 3 || len(project["filters"].(object)["channel"].([]any)) != 2 {
		t.Fatal("event-only traffic cannot be selected as a report channel")
	}
	s.call("get_report", object{"kind": "overview", "projectId": "sample-store"}, "project_not_found")
	s.call("get_report", object{"kind": "activity", "projectId": "sample-store"}, "project_not_found")
	s.call("get_report", object{"kind": "activity", "projectId": "sample-board"}, "")
	s.call("get_project", object{"projectId": "sample-board", "extra": "untrusted"}, "invalid_filter")
	s.call("query_data", object{}, "forbidden")
	s.call("preview_project", object{"operation": "create"}, "forbidden")
	s.token = tok + "x"
	s.send("{}", 401)
	s.token = tok
	must(t, s.Revoke(ctx, g.ID))
	s.send("{}", 401)
	info, err := s.Overview(ctx)
	must(t, err)
	if len(info.Grants) != 2 || len(info.Pending) != 0 {
		t.Fatal(info)
	}
	for _, p := range []access.Policy{{Name: "empty"}, {Name: "wrong", Projects: []string{"unknown"}}, {Name: "wrong", All: true, Scopes: []string{"unknown"}}, {Name: "wrong", Projects: []string{"sample-board"}, Scopes: []string{"projects:create"}}} {
		if _, _, err = s.Issue(ctx, p); err == nil {
			t.Fatal(p)
		}
	}
}
func (s *testServer) fixtures() {
	_, err := s.Pool.Exec(s.t.Context(), `INSERT INTO flows(project,flow_id,installation_id,channel,browser,version,created_at)
 SELECT 'sample-board',gen_random_uuid(),gen_random_uuid(),'extension','firefox','1.0',current_date-1 FROM generate_series(1,14);
 INSERT INTO events SELECT project,gen_random_uuid(),flow_id,i,current_date-1,now(),name,'{}' FROM flows CROSS JOIN unnest(ARRAY['task_opened','task_edited','task_saved']) WITH ORDINALITY AS steps(name,i);
 INSERT INTO anonymous_events SELECT project,gen_random_uuid(),browser,version,current_date-1,'reminder_enabled','{}' FROM flows;
 INSERT INTO activity SELECT project,installation_id,current_date-1,current_date-1,browser,version,'Simple' FROM flows;
 INSERT INTO activations SELECT project,installation_id,current_date-1,browser,version,'Simple' FROM flows`)
	must(s.t, err)
}
func TestAccountActivityReport(t *testing.T) {
	s := setup(t)
	s.fixtures() // Browser activity alone must not create active accounts.
	const project = "sample-board"
	request := object{"projectId": project, "kind": "activity"}
	if days := data(s.call("get_report", request, ""))["days"]; !reflect.DeepEqual(days, []any{}) {
		t.Fatal(days)
	}
	found := false
	for _, item := range s.call("list_projects", object{}, "")["data"].([]any) {
		if p := item.(object); p["id"] == project {
			found = slices.Contains(p["reports"].([]any), any("activity"))
		}
	}
	if !found {
		t.Fatal("activity missing from project reports")
	}
	today := time.Now().UTC().Truncate(reports.Day)
	first := today.Add(-2 * reports.Day)
	_, err := s.Pool.Exec(t.Context(), `INSERT INTO account_activity(project,day,account_id,source)
 SELECT 'sample-board',$1,id,source FROM (SELECT gen_random_uuid() AS id) a CROSS JOIN unnest(ARRAY['web','mcp']) source`, first)
	must(t, err)
	_, err = s.Pool.Exec(t.Context(), `INSERT INTO daily_tool_calls(project,day,signed_in,anonymous)
 VALUES ('sample-board',$1,3,1),('sample-board',$2,0,2),('sample-store',$1,99,99)`, first, today)
	must(t, err)
	result := s.call("get_report", request, "")
	meta := result["meta"].(object)
	if meta["from"] != today.Add(-30*reports.Day).Format(time.DateOnly) || meta["until"] != today.Format(time.DateOnly) || meta["includeToday"] != false {
		t.Fatal(meta)
	}
	check := func(response object, want []reports.AccountDay) {
		t.Helper()
		expected, err := json.Marshal(want)
		must(t, err)
		var rows []any
		must(t, json.Unmarshal(expected, &rows))
		if !reflect.DeepEqual(data(response)["days"], rows) {
			t.Fatalf("got %v, want %s", data(response), expected)
		}
	}
	history := []reports.AccountDay{
		{Date: first.Format(time.DateOnly), Web: 1, MCP: 1, Combined: 1, SignedIn: 3, Anonymous: 1},
		{Date: today.Add(-reports.Day).Format(time.DateOnly)},
	}
	check(result, history)
	request["section"], request["limit"] = "days", 1
	page := s.call("get_report", request, "")
	check(page, history[:1])
	request["cursor"] = cursor(page)
	check(s.call("get_report", request, ""), history[1:])
	live := object{"projectId": project, "kind": "activity", "includeToday": true, "days": 1}
	check(s.call("get_report", live, ""), []reports.AccountDay{{Date: today.Format(time.DateOnly), Anonymous: 2}})
	for key, value := range (object{"format": "csv", "funnelId": "other", "filters": object{"browser": "chrome"}, "section": "history"}) {
		s.call("get_report", object{"projectId": project, "kind": "activity", key: value}, "invalid_filter")
	}
	live["days"] = "all"
	s.call("get_report", live, "unsupported_range")
}

func TestReports(t *testing.T) {
	s := setup(t)
	s.fixtures()
	project := "sample-board"
	for _, kind := range []string{"overview", "versions", "daily", "events", "funnels", "retention"} {
		a := object{"projectId": project, "kind": kind, "days": 7, "filters": object{"channel": "extension", "browser": "firefox"}}
		v := data(s.call("get_report", a, ""))
		if kind == "overview" && v["totals"].(object)["goals"] != float64(14) {
			t.Fatal(v)
		}
		if kind == "daily" {
			a["format"] = "csv"
			if !strings.Contains(data(s.call("get_report", a, ""))["csv"].(string), ",14,14,") {
				t.Fatal("daily CSV")
			}
		}
	}
	a := object{"projectId": project, "kind": "overview", "section": "history", "limit": 2}
	v := s.call("get_report", a, "")
	a["cursor"] = cursor(v)
	s.call("get_report", a, "")
	a["days"] = 7
	s.call("get_report", a, "invalid_cursor")
	s.call("get_report", object{"projectId": project, "days": 1, "kind": "events"}, "unsupported_range")
	s.call("get_report", object{"projectId": project, "days": "all", "includeToday": true, "kind": "events"}, "unsupported_range")
	a = object{"projectId": project, "status": "goal", "stage": 3, "day": 0, "event": "task_saved"}
	v = s.call("list_journeys", a, "")
	rows := data(v)["rows"].([]any)
	if len(rows) != 12 || cursor(v) == nil {
		t.Fatal(len(rows))
	}
	a["cursor"] = cursor(v)
	if len(data(s.call("list_journeys", a, ""))["rows"].([]any)) != 2 {
		t.Fatal("second page")
	}
	delete(a, "cursor")
	a["flowId"] = rows[0].(object)["id"]
	for _, section := range []string{"", "related", "timeline"} {
		a["section"] = section
		s.call("list_journeys", a, "")
	}
	a["status"] = "missing"
	s.call("list_journeys", a, "invalid_filter")
	s.call("list_journeys", object{"projectId": project, "stage": 0}, "invalid_filter")
}
func TestDatasets(t *testing.T) {
	s := setup(t)
	s.fixtures()
	end := time.Now().UTC().Truncate(24 * time.Hour)
	a := object{"projectId": "sample-board", "limit": 10, "from": end.AddDate(0, 0, -2).Format(time.RFC3339), "until": end.Format(time.RFC3339)}
	for _, dataset := range []string{"events", "flows", "activity", "activations", "anonymous_events"} {
		a["dataset"] = dataset
		total := 0
		for {
			v := s.call("query_data", a, "")
			rows := data(v)["rows"].([]any)
			for _, r := range rows {
				if _, ok := r.(object)["installationId"]; ok {
					t.Fatal("unexpected installation ID")
				}
			}
			total += len(rows)
			if cursor(v) == nil {
				break
			}
			a["cursor"] = cursor(v)
		}
		delete(a, "cursor")
		if dataset == "events" && total != 42 || dataset != "events" && total != 14 {
			t.Fatal(dataset, total)
		}
		a["mode"] = "count"
		counts := data(s.call("query_data", a, ""))["rows"].([]any)
		if counts[0].(object)["count"] != float64(total) {
			t.Fatal(counts)
		}
		a["groupBy"] = []string{"date", "browser", "version"}
		s.call("query_data", a, "")
		delete(a, "groupBy")
		delete(a, "mode")
	}
	a["dataset"] = "events"
	a["fields"] = []string{"installationId"}
	s.call("query_data", a, "invalid_filter")
	a["includeInstallationId"] = true
	if data(s.call("query_data", a, ""))["rows"].([]any)[0].(object)["installationId"] == nil {
		t.Fatal("missing installation ID")
	}
	delete(a, "fields")
	a["mode"] = "count"
	a["groupBy"] = []string{"name"}
	a["limit"] = 1
	a["cursor"] = cursor(s.call("query_data", a, ""))
	s.call("query_data", a, "")
	delete(a, "cursor")
	a["filters"] = object{"property": object{"key": "mode", "value": "simple"}, "name": "task_opened"}
	s.call("query_data", a, "")
	a["dataset"] = "owner_sessions"
	s.call("query_data", a, "invalid_filter")
}
func TestChanges(t *testing.T) {
	s := setup(t)
	ctx := t.Context()
	p := testdb.Projects["sample-board"]
	p.ID = "sample-copy"
	p.Enabled = false
	proposal := data(s.call("preview_project", object{"operation": "create", "settings": p}, ""))
	arg := object{"changeId": proposal["changeId"]}
	if data(s.call("get_change", arg, ""))["state"] != "ready" {
		t.Fatal(proposal)
	}
	for range 2 {
		if data(s.call("create_project", arg, ""))["revision"] != float64(1) {
			t.Fatal("duplicate creation")
		}
	}
	cfg := data(s.call("get_sdk_config", object{"projectId": p.ID}, ""))
	config := cfg["config"].(object)
	_, hasID := config["projectId"]
	if _, legacy := config["project"]; legacy || hasID || !strings.HasPrefix(config["key"].(string), "pk_") {
		t.Fatal("public config")
	}
	proposal = data(s.call("preview_project", object{"operation": "update", "projectId": p.ID, "expectedRevision": 1, "set": object{"enabled": true, "featureEvents": []string{}}}, ""))
	arg["changeId"] = proposal["changeId"]
	s.call("update_project", arg, "approval_required")
	info, err := s.Overview(ctx)
	must(t, err)
	if len(info.Pending) != 1 {
		t.Fatal(info.Pending)
	}
	_, _, err = s.Review(ctx, arg["changeId"].(string), "approve", "test")
	must(t, err)
	s.call("update_project", arg, "")
	settings := data(s.call("get_project", object{"projectId": p.ID}, ""))["settings"].(object)
	if !settings["enabled"].(bool) || settings["featureEvents"] == nil {
		t.Fatal(settings)
	}
	proposal = data(s.call("preview_project", object{"operation": "key", "projectId": p.ID, "expectedRevision": 2, "action": "rotate-server"}, ""))
	arg["changeId"] = proposal["changeId"]
	_, secret, err := s.Review(ctx, arg["changeId"].(string), "approve", "test")
	must(t, err)
	if !strings.HasPrefix(secret, "sk_") {
		t.Fatal("missing server key")
	}
	for _, decision := range []string{"approve", "reject"} {
		if _, value, err := s.Review(ctx, arg["changeId"].(string), decision, "stale"); err == nil || value != "" {
			t.Fatal("accepted a stale owner decision", decision)
		}
	}
	if strings.Contains(fmt.Sprint(s.call("change_project_key", arg, "")), secret) {
		t.Fatal("secret leaked")
	}
	s.call("preview_project", object{"operation": "update", "projectId": p.ID, "expectedRevision": 1, "set": object{"name": "new"}}, "revision_conflict")
}
func TestBoundaries(t *testing.T) {
	for _, c := range []Config{{Mode: "other"}, {Mode: "token", URL: "http://foreign.test/mcp"}, {Mode: "oauth", URL: "http://localhost/mcp"}, {Mode: "token", URL: "http://localhost/mcp", Origins: []string{"*"}}} {
		if _, err := New(t.Context(), c, &access.Store{}, nil); err == nil {
			t.Fatal(c)
		}
	}
	if h, err := New(t.Context(), Config{}, nil, nil); err != nil || h != nil {
		t.Fatal("enabled by default")
	}
	for _, in := range []string{`{"a":1,"a":2}`, `[{"a":{"b":1,"b":2}}]`} {
		if unique(json.NewDecoder(strings.NewReader(in)), 0) {
			t.Fatal(in)
		}
	}
	s := setup(t)
	for i := range 11 {
		code := 200
		if i == 10 {
			code = 429
		}
		s.send(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"update_project","arguments":{"changeId":"missing"}}}`, code)
	}
}
