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
		{string(valid) + "{}", "application/json", 400},
		{strings.Replace(string(valid), "{", "\"INVALID\":", 1), "application/json", 400},
		{strings.Replace(string(valid), "{", `{"private":"secret",`, 1), "application/json", 400},
		{strings.Replace(string(valid), `"mode":"pro"`, `"url":"secret"`, 1), "application/json", 400},
	} {
		w := post(h, tc.body, tc.content)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "secret") {
			t.Errorf("want %d, got %d: %s", tc.status, w.Code, w.Body.String())
		}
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
