// Package web embeds Vite's production HTML and content-addressed assets.
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"strings"
)

//go:embed all:dist
var build embed.FS

var landing = template.Must(template.ParseFS(build, "dist/landing/index.html"))

var login = template.Must(template.ParseFS(build, "dist/login/index.html"))
var dashboard = template.Must(template.ParseFS(build, "dist/dashboard/index.html"))
var apiDocs = template.Must(template.ParseFS(build, "dist/apidocs/index.html"))
var mcpDocs = template.Must(template.ParseFS(build, "dist/mcpdocs/index.html"))

func Assets(mux *http.ServeMux) {
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Header().Set("Content-Type", "image/x-icon")
		http.ServeFileFS(w, r, build, "dist/favicon.ico")
	})
	mux.HandleFunc("GET /assets/build/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := "dist/assets/build/" + r.PathValue("file")
		if info, err := fs.Stat(build, name); err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFileFS(w, r, build, name)
	})
}

var measurementID = regexp.MustCompile(`^G-[A-Z0-9]{10}$`)

func publicPage(w http.ResponseWriter, policy, connect string) string {
	id := os.Getenv("GA4_MEASUREMENT_ID")
	policy += "; script-src 'self'"
	if measurementID.MatchString(id) {
		policy += " https://www.googletagmanager.com/gtag/js"
		connect += " https://*.google-analytics.com https://*.analytics.google.com https://www.googletagmanager.com"
	} else {
		id = ""
	}
	if connect != "" {
		policy += "; connect-src " + strings.TrimSpace(connect)
	}
	w.Header().Set("Content-Security-Policy", policy)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return id
}

func Landing(w http.ResponseWriter, signedIn bool) error {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	id := publicPage(w, "default-src 'none'; img-src 'self'; style-src 'self'; frame-ancestors 'none'; base-uri 'none'", "")
	return landing.Execute(w, struct {
		SignedIn      bool
		MeasurementID string
	}{signedIn, id})
}

func Login(w http.ResponseWriter, csrf string) error {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return login.Execute(w, csrf)
}

func Dashboard(w http.ResponseWriter, csrf string) error {
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return dashboard.Execute(w, csrf)
}

func APIDocs(w http.ResponseWriter) error {
	id := publicPage(w, "default-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'", "'self'")
	return apiDocs.Execute(w, struct{ MeasurementID string }{id})
}

func MCPDocs(w http.ResponseWriter, mode, endpoint string) error {
	id := publicPage(w, "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'", "'self'")
	return mcpDocs.Execute(w, struct{ Mode, Endpoint, MeasurementID string }{mode, endpoint, id})
}
