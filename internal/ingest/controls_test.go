package ingest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"maps"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestServerFunnelIsolation(t *testing.T) {
	s := testStore(t)
	parent := testdb.Projects["sample-board"]
	parent.Events = maps.Clone(parent.Events)
	parent.Events["joined"] = contracts.Property{ServerOnly: true}
	parent.Events["activated"] = contracts.Property{ServerOnly: true}
	parent.Funnels = []contracts.Funnel{{ID: "welcome", Name: "Welcome", Steps: []string{"joined", "activated"}, AllTime: true}}
	if err := parent.Validate(); err != nil {
		t.Fatal(err)
	}
	key := "sk_" + rand.Text()
	hash := sha256.Sum256([]byte(key))
	if _, err := s.Pool.Exec(t.Context(), "UPDATE projects SET settings=$1,server_hash=$2 WHERE id=$3", parent, hash[:], parent.ID); err != nil {
		t.Fatal(err)
	}
	h := Handler(s)
	b := sample()
	b.Channel, b.Version = "web", ""
	b.Events[0].Name, b.Events[0].Props = "joined", nil
	send := func(public bool, want int) {
		t.Helper()
		body, _ := json.Marshal(b)
		r := httptest.NewRequest("POST", "/v1/events", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		if public {
			r.Header.Set("Authorization", "Bearer pk_"+parent.ID)
			r.Header.Set("Origin", parent.Origins[0])
		} else {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
	}
	send(false, 400) // Persistent browser ID.
	b.InstallationID = ""
	send(true, 403)
	send(false, 200)
	parent.Events["joined"] = contracts.Property{}
	if parent.Validate() == nil {
		t.Fatal("public event allowed in a persistent server funnel")
	}
}

func TestProducerControls(t *testing.T) {
	s := testStore(t)
	token := "sk_" + rand.Text() + rand.Text()
	const site = "https://site.test"
	hash := sha256.Sum256([]byte(token))
	if _, err := s.Pool.Exec(t.Context(), "UPDATE projects SET server_hash=$1 WHERE id='sample-board'", hash[:]); err != nil {
		t.Fatal(err)
	}
	h := Controlled(s, Options{EventsPerMinute: 2, RequestsPerMinute: 6})
	b := sample()
	b.Channel = "event"
	b.Events[0].FlowID = ""
	b.Events[0].Seq = 0
	if b.Validate(b.Events[0].OccurredAt, testdb.Projects[b.Project]) == nil {
		t.Fatal("installation on anonymous event")
	}
	b.InstallationID = ""
	send := func(method, origin, key string, want int) string {
		t.Helper()
		data, _ := json.Marshal(b)
		r := httptest.NewRequest(method, "/v1/events", strings.NewReader(string(data)))
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		r.Header.Set("Access-Control-Request-Method", "POST")
		r.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: got %d, want %d", method, w.Code, want)
		}
		if want == 429 && w.Header().Get("Retry-After") == "" {
			t.Fatal("missing retry interval")
		}
		if want == 204 && (w.Header().Get("Access-Control-Allow-Origin") != site ||
			!strings.Contains(strings.ToLower(w.Header().Get("Access-Control-Allow-Headers")), "authorization")) {
			t.Fatal("missing CORS")
		}
		return w.Body.String()
	}
	const public = "pk_sample-board"
	send("OPTIONS", site, "", 204)
	send("POST", "null", public, 403)
	send("POST", "https://other.test", public, 403)
	send("POST", site, token, 403)
	send("POST", "", "", 401)
	send("POST", "", "sk_incorrect", 401)
	send("POST", "", token, 200)
	if !strings.Contains(send("POST", site, public, 200), `"duplicates":1`) {
		t.Fatal("retry double counted")
	}
	b.Events[0].Props["mode"] = "simple"
	send("POST", site, public, 409)
	send("POST", site, public, 429)
	send("POST", "", token, 409)
	b.Events[0].Seq = 1
	send("POST", site, public, 400)
	send("POST", site, public, 429)
	// Exhausting the client request budget must not block preflights or server traffic.
	send("OPTIONS", site, "", 204)
	send("POST", "", token, 400)
	var n int
	if err := s.Pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM flows)+(SELECT count(*) FROM events)").Scan(&n); err != nil || n != 0 {
		t.Fatal("unexpected linked events", n, err)
	}
}

func TestFirefoxInstallationOrigins(t *testing.T) {
	s := testStore(t)
	h := Handler(s)
	const origin = "moz-extension://5695bfc1-2831-455e-8846-a11a84d71938"
	b := sample()
	check := func(method, from string, want int) {
		t.Helper()
		data, _ := json.Marshal(b)
		r := httptest.NewRequest(method, "/v1/events", strings.NewReader(string(data)))
		r.Header.Set("Content-Type", "application/json")
		if method == "POST" {
			r.Header.Set("Authorization", "Bearer pk_"+b.Project)
		}
		r.Header.Set("Origin", from)
		r.Header.Set("Access-Control-Request-Method", "POST")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || (want < 300 && w.Header().Get("Access-Control-Allow-Origin") != from) {
			t.Fatalf("%s %s: got %d, want %d", method, from, w.Code, want)
		}
	}
	check("OPTIONS", origin, 403)
	p := testdb.Projects["sample-board"]
	p.Origins = []string{"https://site.test", "moz-extension://*"}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(t.Context(), "UPDATE projects SET settings=$1 WHERE id='sample-board'", p); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"moz-extension://*", "moz-extension://example.org", origin + ".example.org", origin + "/", "https://other.test"} {
		check("OPTIONS", invalid, 403)
	}
	check("OPTIONS", origin, 204)
	b.Project = "sample-editor"
	check("POST", origin, 403)
	b = sample()
	b.Browser = "chrome"
	check("POST", origin, 403)
	b = sample()
	b.Channel, b.Version, b.InstallationID = "web", "", ""
	check("POST", origin, 403)
	b.Channel, b.Events[0].FlowID, b.Events[0].Seq = "event", "", 0
	check("POST", origin, 403)
	b.Version = "1.0"
	check("POST", origin, 200)
	b = sample()
	check("POST", origin, 200)
}

func TestWebProducer(t *testing.T) {
	const siteOrigin = "https://store.test"
	const other = "https://example.test"
	h := Handler(testStore(t))
	b := sample()
	send := func(origin string, want int) {
		t.Helper()
		data, _ := json.Marshal(b)
		r := httptest.NewRequest("POST", "/v1/events", strings.NewReader(string(data)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer pk_"+b.Project)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
	}
	send(siteOrigin, 403)
	b.Project = "sample-store"
	b.Events[0].Name = "checkout_started"
	b.Events[0].Props = nil
	send(siteOrigin, 400)
	b.Channel, b.Version, b.InstallationID = "web", "", ""
	send(other, 403)
	b.Events[0].Props = map[string]string{"text": "private"}
	send(siteOrigin, 400)
	b.Events[0].Props = nil
	send(siteOrigin, 200)
}
