package web

import (
	"net/http"
	"net/http/httptest"
	"path"
	"regexp"
	"strings"
	"testing"
)

func TestAssetPolicy(t *testing.T) {
	mux := http.NewServeMux()
	Assets(mux)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) { _ = Landing(w, false) })
	files, err := build.ReadDir("dist/assets/build")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	fingerprint := regexp.MustCompile(`-[a-zA-Z0-9_-]{8,}\.[a-z0-9]+$`)
	for _, file := range files {
		if !fingerprint.MatchString(file.Name()) {
			t.Errorf("unversioned asset %s", file.Name())
		}
		seen[path.Ext(file.Name())] = true
		for _, method := range []string{"GET", "HEAD"} {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(method, "/assets/build/"+file.Name(), nil))
			if w.Code != 200 || w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" || (w.Body.Len() == 0) != (method == "HEAD") {
				t.Errorf("%s %s: %d %v", method, file.Name(), w.Code, w.Header())
			}
		}
	}
	for _, extension := range []string{".css", ".js", ".png", ".svg", ".woff2"} {
		if !seen[extension] {
			t.Errorf("missing external %s", extension)
		}
	}
	for _, url := range []string{"/", "/assets/build/", "/assets/build/site.css", "/assets/build/missing-Y98xZAQ0.js", "/landing/index.html", "/dist/dashboard/index.html"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		if url == "/" {
			if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Fatal("cacheable landing HTML")
			}
		} else if w.Code != 404 || strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("unexpected response for %s", url)
		}
	}
}

func TestFavicons(t *testing.T) {
	mux := http.NewServeMux()
	Assets(mux)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) { _ = Landing(w, false) })
	mux.HandleFunc("GET /admin/login", func(w http.ResponseWriter, _ *http.Request) { _ = Login(w, "") })
	mux.HandleFunc("GET /admin/", func(w http.ResponseWriter, _ *http.Request) { _ = Dashboard(w, "") })
	icon := regexp.MustCompile(`rel="icon"[^>]+href="(/assets/build/logo-[A-Za-z0-9_-]+\.svg)"`)
	for _, path := range []string{"/", "/admin/", "/admin/login"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		link := icon.FindStringSubmatch(w.Body.String())
		if len(link) != 2 {
			t.Fatalf("missing icon on %s", path)
		}
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", link[1], nil))
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "image/svg+xml") {
			t.Fatalf("broken icon %s", link[1])
		}
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/favicon.ico", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/x-icon" || !strings.HasPrefix(w.Body.String(), "\x00\x00\x01\x00") {
		t.Fatal("missing fallback icon")
	}
}
