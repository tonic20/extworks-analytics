// Package mcpserver adapts authorized tool calls to the shared analytics services.
package mcpserver

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lestrrat-go/httprc/v3"
	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"github.com/tonic20/extworks-analytics/internal/access"
	"github.com/tonic20/extworks-analytics/internal/reports"
	"golang.org/x/time/rate"
)

const MetadataPath = "/.well-known/oauth-protected-resource/mcp"

type Config struct {
	Mode, URL, SiteHost, APIHost, Issuer, JWKS string
	Origins                                    []string
}
type quotas struct {
	reads, writes *rate.Limiter
	expires       time.Time
}
type server struct {
	store     *access.Store
	reader    *reports.Reader
	collector string
	keys      jwk.Set
	cursor    cipher.AEAD
	schemas   *mcp.SchemaCache
	slots     chan struct{}
	lock      sync.Mutex
	limits    map[string]quotas
}

func secure(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.RawPath != "" {
		return nil, false
	}
	local := slices.Contains([]string{"127.0.0.1", "localhost", "::1"}, u.Hostname())
	return u, u.Scheme == "https" || local && u.Scheme == "http"
}

func New(ctx context.Context, c Config, store *access.Store, reader *reports.Reader) (http.Handler, error) {
	if c.Mode == "" || c.Mode == "off" {
		return nil, nil
	}
	invalid := errors.New("check MCP_AUTH, MCP_URL, MCP_ORIGINS and OAuth settings")
	u, ok := secure(c.URL)
	if !ok || u.Path != "/mcp" || (c.Mode != "token" && c.Mode != "oauth") ||
		(c.SiteHost != "" && (u.Scheme != "https" || u.Host != c.SiteHost)) ||
		(c.SiteHost == "" && !slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname())) {
		return nil, invalid
	}
	for _, origin := range c.Origins {
		if v, ok := secure(origin); !ok || v.Path != "" {
			return nil, invalid
		}
	}
	base := u.Scheme + "://" + u.Host
	store.Resource = c.URL
	s := &server{store: store, reader: reader, collector: base + "/v1/events", slots: make(chan struct{}, 2), schemas: mcp.NewSchemaCache(), limits: map[string]quotas{}}
	if c.APIHost != "" {
		s.collector = "https://" + c.APIHost + "/v1/events"
	}
	// Cursors are ephemeral and intentionally expire on process restart.
	var key [32]byte
	rand.Read(key[:])
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	s.cursor, err = cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	opts := &auth.RequireBearerTokenOptions{}
	mux := http.NewServeMux()
	if c.Mode == "oauth" {
		if _, ok := secure(c.Issuer); !ok {
			return nil, invalid
		}
		if _, ok := secure(c.JWKS); !ok {
			return nil, invalid
		}
		store.Issuer = c.Issuer
		cache, err := jwk.NewCache(ctx, httprc.NewClient())
		if err != nil {
			return nil, err
		}
		startup, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err = cache.Register(startup, c.JWKS, jwk.WithWaitReady(true), jwk.WithConstantInterval(5*time.Minute)); err != nil {
			return nil, errors.New("cannot load MCP issuer keys")
		}
		s.keys, err = cache.CachedSet(c.JWKS)
		if err != nil {
			return nil, err
		}
		opts.ResourceMetadataURL = base + MetadataPath
		mux.Handle("GET "+MetadataPath, auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{Resource: c.URL, AuthorizationServers: []string{c.Issuer}, ScopesSupported: access.Scopes, BearerMethodsSupported: []string{"header"}}))
	}
	transport := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server { return s.tools(grant(r.Context())) }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, PropagateRequestCancellation: true, MaxRequestBodyBytes: 128 << 10,
		// A local reverse proxy can forward the canonical site host. The
		// outer handler checks the exact configured Host on every request.
		DisableLocalhostProtection: c.SiteHost != "",
	})
	mux.Handle("/mcp", auth.RequireBearerToken(s.verify, opts)(s.authorize(transport)))
	pre := rate.NewLimiter(20, 120)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !strings.EqualFold(r.Host, u.Host) {
			http.NotFound(w, r)
			return
		}
		if v := r.Header.Values("Origin"); len(v) > 1 || len(v) == 1 && !slices.Contains(c.Origins, v[0]) {
			w.WriteHeader(403)
			return
		}
		if !pre.Allow() {
			throttle(w)
			return
		}
		if len(r.Header.Values("Authorization")) > 1 {
			w.WriteHeader(401)
			return
		}
		mux.ServeHTTP(w, r)
	}), nil
}

func grant(ctx context.Context) access.Grant {
	return auth.TokenInfoFromContext(ctx).Extra["grant"].(access.Grant)
}

func (s *server) verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	var sub, client, scopes string
	var exp time.Time
	if s.keys != nil {
		head, _, _ := strings.Cut(token, ".")
		raw, err := base64.RawURLEncoding.DecodeString(head)
		var header struct{ Alg, Typ, Kid string }
		if err != nil || json.Unmarshal(raw, &header) != nil || header.Alg != "RS256" || !strings.EqualFold(header.Typ, "at+jwt") || header.Kid == "" {
			return nil, auth.ErrInvalidToken
		}
		key, ok := s.keys.LookupKeyID(header.Kid)
		if !ok {
			return nil, auth.ErrInvalidToken
		}
		t, err := jwt.Parse([]byte(token), jwt.WithKey(jwa.RS256(), key), jwt.WithIssuer(s.store.Issuer), jwt.WithAudience(s.store.Resource), jwt.WithRequiredClaim("exp"))
		if err != nil {
			return nil, auth.ErrInvalidToken
		}
		sub, _ = t.Subject()
		exp, _ = t.Expiration()
		if t.Get("client_id", &client) != nil || t.Get("scope", &scopes) != nil {
			return nil, auth.ErrInvalidToken
		}
	}
	g, err := s.store.Authenticate(ctx, token, sub, client, strings.Fields(scopes))
	if err != nil {
		return nil, auth.ErrInvalidToken
	}
	if exp.IsZero() || g.Expires.Before(exp) {
		exp = g.Expires
	}
	return &auth.TokenInfo{UserID: g.ID, Scopes: g.Scopes, Expiration: exp, Extra: map[string]any{"grant": g}}, nil
}

func throttle(w http.ResponseWriter) { w.Header().Set("Retry-After", "6"); w.WriteHeader(429) }
func (s *server) allow(g access.Grant, write bool) bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	q, ok := s.limits[g.ID]
	if !ok {
		for id, v := range s.limits {
			if time.Now().After(v.expires) {
				delete(s.limits, id)
			}
		}
		q = quotas{rate.NewLimiter(1, 60), rate.NewLimiter(1.0/6, 10), g.Expires}
		s.limits[g.ID] = q
	}
	if write {
		return q.writes.Allow()
	}
	return q.reads.Allow()
}

// Reject ambiguous duplicate keys before the SDK normalizes tool arguments.
func unique(d *json.Decoder, depth int) bool {
	if depth > 64 {
		return false
	}
	tok, err := d.Token()
	if err != nil {
		return false
	}
	if tok != json.Delim('{') && tok != json.Delim('[') {
		return true
	}
	seen := map[string]bool{}
	for d.More() {
		if tok == json.Delim('{') {
			k, err := d.Token()
			name, ok := k.(string)
			if err != nil || !ok || seen[name] {
				return false
			}
			seen[name] = true
		}
		if !unique(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

func (s *server) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(405)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<10))
		if err != nil {
			w.WriteHeader(413)
			return
		}
		var msg struct {
			Method string
			Params struct {
				Name      string
				Arguments struct {
					Operation             string
					IncludeInstallationID bool
				}
			}
		}
		if json.Unmarshal(raw, &msg) != nil || !unique(json.NewDecoder(bytes.NewReader(raw)), 0) {
			http.Error(w, "Invalid JSON request", 400)
			return
		}
		g := grant(r.Context())
		name := msg.Params.Name
		if msg.Method == "tools/call" {
			required := permissions(name, msg.Params.Arguments.Operation)
			if name == "query_data" && msg.Params.Arguments.IncludeInstallationID {
				required = []string{"data:read", "identifiers:read"}
			}
			if !g.Has(required...) {
				w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="`+strings.Join(required, " ")+`"`)
				w.WriteHeader(403)
				return
			}
			if !s.allow(g, writing(name)) {
				throttle(w)
				return
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		next.ServeHTTP(w, r)
	})
}
