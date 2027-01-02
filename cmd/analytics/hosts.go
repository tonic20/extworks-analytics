package main

import (
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/tonic20/extworks-analytics/internal/admin"
	"github.com/tonic20/extworks-analytics/internal/mcpserver"
	"github.com/tonic20/extworks-analytics/web"
)

func routes(site *admin.Site, collector, agents http.Handler, webHost, apiHost string) http.Handler {
	siteMux := http.NewServeMux()
	local := webHost == "" && apiHost == ""
	web.Assets(siteMux)
	site.MCPCatalog = sync.OnceValues(mcpserver.Catalog)
	pages := site.Handler(!local)
	reports := site.KeyReports()
	for _, path := range []string{"/{$}", "/api-docs", "/mcp-docs", "/openapi.yaml", "/mcp.json"} {
		siteMux.Handle("GET "+path, pages)
	}
	for _, path := range []string{"/admin/", "/v1/projects", "/v1/projects/", "/v1/reports/", "/v1/agents", "/v1/agents/"} {
		siteMux.Handle(path, pages)
	}
	if agents != nil {
		siteMux.Handle("/mcp", agents)
		siteMux.Handle(mcpserver.MetadataPath, agents)
	}
	if local {
		siteMux.Handle("/", collector)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		}
		report := strings.HasPrefix(r.URL.Path, "/v1/reports/")
		switch {
		case local && (host == "127.0.0.1" || host == "localhost" || host == "::1"):
			if report && len(r.Header.Values("Authorization")) != 0 {
				reports.ServeHTTP(w, r)
			} else {
				siteMux.ServeHTTP(w, r)
			}
		case webHost == "" || apiHost == "" || webHost == apiHost:
			http.NotFound(w, r)
		case host == webHost:
			siteMux.ServeHTTP(w, r)
		case host == apiHost && report:
			reports.ServeHTTP(w, r)
		// Allow direct readiness probes before the proxy starts routing traffic.
		case host == apiHost || (r.Method == http.MethodGet && r.URL.Path == "/readyz"):
			collector.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}
