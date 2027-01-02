package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tonic20/extworks-analytics/internal/admin"
	"github.com/tonic20/extworks-analytics/internal/ingest"
)

func TestHosts(t *testing.T) {
	handler := routes(&admin.Site{}, ingest.Handler(ingest.Store{}), nil, "site.test", "api.test")
	for url, status := range map[string]int{
		"site.test/": 200, "site.test/admin/": 303, "site.test/v1/reports/events": 401,
		"site.test/api-docs": 200, "site.test/openapi.yaml": 200,
		"api.test/api-docs": 404, "api.test/openapi.yaml": 404,
		"site.test/mcp-docs": 200, "site.test/mcp.json": 200,
		"api.test/mcp-docs": 404, "api.test/mcp.json": 404,
		"site.test/readyz": 404, "internal:8080/v1/events": 404,
		"site.test/v1/events": 404, "site.test/v1/projects": 401,
		"api.test/v1/projects/sample-board/keys/rotate-server": 404,
		"site.test/mcp": 404, "api.test/mcp": 404,
		"site.test/.well-known/oauth-protected-resource/mcp": 404,
		"site.test/healthz": 404, "api.test/healthz": 200, "api.test/admin/": 404,
		"api.test/v1/projects": 404, "api.test/v1/agents": 404, "api.test/v1/reports/journeys": 404,
		"site.test/v1/reports/activity": 401, "api.test/v1/reports/events": 401, "api.test/": 404, "unknown.test/": 404,
		"site.test/assets/landing.html": 404, "site.test/assets/overview.png": 404,
	} {
		r := httptest.NewRequest(http.MethodGet, "https://"+url, nil)
		r.Header.Set("X-Forwarded-Host", "site.test")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Errorf("%s returned %d, want %d", url, w.Code, status)
		}
	}
}

func TestAgentHost(t *testing.T) {
	agents := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := routes(&admin.Site{}, ingest.Handler(ingest.Store{}), agents, "site.test", "api.test")
	for _, path := range []string{"/mcp", "/.well-known/oauth-protected-resource/mcp"} {
		for host, status := range map[string]int{"site.test": 204, "api.test": 404, "unknown.test": 404} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://"+host+path, nil))
			if w.Code != status {
				t.Errorf("%s%s returned %d, want %d", host, path, w.Code, status)
			}
		}
	}
}

func TestProxyReadiness(t *testing.T) {
	probe := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	handler := routes(&admin.Site{}, probe, nil, "site.test", "api.test")
	for method, expected := range map[string]int{"GET": 503, "POST": 404} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, "http://container:8080/readyz", nil))
		if w.Code != expected {
			t.Errorf("%s returned %d, want %d", method, w.Code, expected)
		}
	}
}
