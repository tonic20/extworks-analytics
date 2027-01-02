package ingest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func post(h http.Handler, body, content string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/v1/events", strings.NewReader(body))
	r.Header.Set("Content-Type", content)
	r.Header.Set("Authorization", "Bearer pk_sample-board")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHTTPValidation(t *testing.T) {
	h := Handler(testStore(t))
	valid, _ := json.Marshal(sample())
	for _, tc := range []struct {
		body, content string
		status        int
	}{
		{string(valid), "text/plain", 415},
		{strings.Repeat(" ", 65537), "application/json", 413},
		{"{}", "application/json", 400},
		{strings.Replace(string(valid), "{", `{"project":"pk_sample-board",`, 1), "application/json", 400},
		{string(valid) + "{}", "application/json", 400},
		{strings.Replace(string(valid), "{", "\"INVALID\":", 1), "application/json", 400},
		{strings.Replace(string(valid), "{", `{"key":"pk_sample-board",`, 1), "application/json", 400},
		{strings.Replace(string(valid), "{", `{"projectId":"sample-board",`, 1), "application/json", 400},
		{strings.Replace(string(valid), "{", `{"private":"secret",`, 1), "application/json", 400},
		{strings.Replace(string(valid), `"mode":"pro"`, `"url":"secret"`, 1), "application/json", 400},
	} {
		w := post(h, tc.body, tc.content)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "secret") {
			t.Errorf("want %d, got %d: %s", tc.status, w.Code, w.Body.String())
		}
	}
}

func TestWriteKeyRequired(t *testing.T) {
	h := Handler(testStore(t))
	body, _ := json.Marshal(sample())
	for _, headers := range [][]string{
		nil, {"Basic pk_sample-board"}, {"Bearer sample-board"}, {"Bearer pk_unknown"},
		{"Bearer sk_unknown"}, {"Bearer pk_sample-board", "Bearer sk_other"},
	} {
		r := httptest.NewRequest("POST", "/v1/events?project=pk_sample-board", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		for _, value := range headers {
			r.Header.Add("Authorization", value)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 401 || w.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("expected a bearer challenge, got %d", w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/server/events", nil))
	if w.Code != 404 {
		t.Errorf("unexpected legacy endpoint status %d", w.Code)
	}
}

func TestLegacyPublicKey(t *testing.T) {
	s := testStore(t)
	h := Handler(s)
	b := sample()
	body, _ := json.Marshal(b)
	send := func(key, auth string, want int) {
		t.Helper()
		data := strings.Replace(string(body), "{", `{"project":"`+key+`",`, 1)
		r := httptest.NewRequest("POST", "/v1/events", strings.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
	}
	send("pk_sample-board", "", 200)
	send("pk_sample-board", "Basic bad", 401)
	send("pk_sample-board", "Bearer pk_sample-editor", 400)
	send("sk_test", "", 401)
	send("sample-board", "", 401)
	if _, err := s.Pool.Exec(t.Context(), "UPDATE projects SET public_key='imported-key' WHERE id='sample-board'"); err != nil {
		t.Fatal(err)
	}
	send("pk_sample-board", "", 401)
	send("imported-key", "", 200)
	r := httptest.NewRequest("POST", "/v1/events", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer imported-key")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"duplicates":1`) {
		t.Fatalf("expected a retry for the same project, got %d", w.Code)
	}
}

func TestHTTPPostgres(t *testing.T) {
	s := testStore(t)
	h := Handler(s)
	get := func(path string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Errorf("%s: got %d, want %d", path, w.Code, want)
		}
	}
	get("/healthz", 200)
	get("/readyz", 200)
	b := sample()
	send := func(status, stored, duplicates int) {
		t.Helper()
		body, _ := json.Marshal(b)
		w := post(h, string(body), "application/json; charset=utf-8")
		if w.Code != status {
			t.Fatalf("got %d %s, want %d", w.Code, w.Body.String(), status)
		}
		if status == 200 {
			var ack struct{ Inserted, Duplicates int }
			if err := json.Unmarshal(w.Body.Bytes(), &ack); err != nil || ack.Inserted != stored || ack.Duplicates != duplicates {
				t.Fatalf("unexpected ack %s", w.Body.String())
			}
		}
	}
	send(200, 1, 0)
	send(200, 0, 1)
	b.Events[0].Props["mode"] = "simple"
	send(409, 0, 0)
	if _, err := s.Pool.Exec(t.Context(), "DROP TABLE events"); err != nil {
		t.Fatal(err)
	}
	get("/healthz", 200)
	get("/readyz", 503)
	send(503, 0, 0)
}
