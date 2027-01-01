package mcpserver

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jws"
	"github.com/lestrrat-go/jwx/v3/jwt"
	"github.com/tonic20/extworks-analytics/internal/access"
	"github.com/tonic20/extworks-analytics/internal/reports"
)

func TestOAuth(t *testing.T) {
	s := setup(t)
	ctx := t.Context()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	pub, err := jwk.Import(&private.PublicKey)
	must(t, err)
	must(t, pub.Set("kid", "fixture"))
	keys, err := json.Marshal(object{"keys": []any{pub}})
	must(t, err)
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(keys)
	}))
	defer issuer.Close()
	cfg := Config{Mode: "oauth", URL: "http://localhost/mcp", Issuer: issuer.URL, JWKS: issuer.URL + "/keys"}
	s.handler, err = New(ctx, cfg, s.Store, &reports.Reader{})
	must(t, err)
	g, raw, err := s.Issue(ctx, access.Policy{Name: "Sample", All: true, Scopes: []string{"projects:read", "reports:read"}, Subject: "sample", Client: "app"})
	must(t, err)
	if raw != "" {
		t.Fatal("unexpected bearer")
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost"+MetadataPath, nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), issuer.URL) {
		t.Fatal(w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	s.handler.ServeHTTP(w, httptest.NewRequest("POST", cfg.URL, nil))
	if w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), MetadataPath) {
		t.Fatal(w.Code, w.Header())
	}
	issue := func(kind, kid string, claims object) string {
		token := jwt.New()
		for k, v := range (object{"aud": cfg.URL, "iss": issuer.URL, "sub": "sample", "client_id": "app", "exp": time.Now().Add(time.Hour), "scope": "projects:read data:read"}) {
			must(t, token.Set(k, v))
		}
		for k, v := range claims {
			must(t, token.Set(k, v))
		}
		hdr := jws.NewHeaders()
		must(t, hdr.Set("typ", kind))
		must(t, hdr.Set("kid", kid))
		b, err := jwt.Sign(token, jwt.WithKey(jwa.RS256(), private, jws.WithProtectedHeaders(hdr)))
		must(t, err)
		return string(b)
	}
	for _, claims := range []object{{"iss": "https://other.example.org"}, {"aud": "https://other.example.org/mcp"}, {"exp": time.Now().Add(-time.Minute)}, {"nbf": time.Now().Add(time.Hour)}, {"client_id": "wrong"}, {"sub": "wrong"}} {
		s.token = issue("at+jwt", "fixture", claims)
		s.send("{}", 401)
	}
	s.token = issue("JWT", "fixture", nil)
	s.send("{}", 401)
	s.token = issue("at+jwt", "unknown", nil)
	s.send("{}", 401)
	s.token = issue("at+jwt", "fixture", nil)
	s.call("list_projects", object{}, "")
	s.call("query_data", object{}, "forbidden")
	s.call("get_report", object{}, "forbidden")
	must(t, s.Revoke(ctx, g.ID))
	s.send("{}", 401)
}
