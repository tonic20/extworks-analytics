package admin

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type iconTransport func(*http.Request) *http.Response

func (rt iconTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res := rt(req)
	res.Request = req
	return res, nil
}
func TestProjectIcons(t *testing.T) {
	const site = "https://app.example.org"
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"/>`
	for _, tc := range []struct {
		name, html, asset, content, expected string
		status                               int
	}{
		{"relative", `<link REL="shortcut ICON" href="img/brand.svg">`, "/img/brand.svg", svg, svg, 200},
		{"prefer SVG", `<link rel="icon" href="/other.ico"><link rel="icon" href="/app.svg">`, "/app.svg", svg, svg, 200},
		{"fallback", `<link rel="icon" href="//other.test/remote.svg">`, "/favicon.ico", "\x00\x00\x01\x00ico", "\x00\x00\x01\x00ico", 200},
		{"wrong type", "", "/favicon.ico", "<html>Missing</html>", "", 404},
		{"oversize", "", "/favicon.ico", strings.Repeat("x", iconLimit+1), "", 404},
		{"redirect", "", "/favicon.ico", "redirect", "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{CheckRedirect: iconClient.CheckRedirect, Transport: iconTransport(func(req *http.Request) *http.Response {
				if req.URL.Host != "app.example.org" || req.URL.Scheme != "https" || req.Header.Get("Cookie") != "" {
					t.Fatal("unexpected request")
				}
				res := &http.Response{StatusCode: 200, Header: make(http.Header)}
				body := tc.content
				switch req.URL.Path {
				case "/":
					body = tc.html
				case tc.asset:
					if body == svg {
						res.Header.Set("Content-Type", "image/svg+xml; charset=utf-8")
					}
					if body == "redirect" {
						res.StatusCode = 302
						res.Header.Set("Location", "https://other.test/logo.svg")
					}
				default:
					t.Fatalf("unexpected path %s", req.URL.Path)
				}
				res.Body = io.NopCloser(strings.NewReader(body))
				return res
			})}
			w := httptest.NewRecorder()
			serveIcon(t.Context(), w, client, site)
			if w.Code != tc.status || w.Body.String() != tc.expected {
				t.Fatalf("response %d, %d bytes", w.Code, w.Body.Len())
			}
			if w.Code == 200 && (!strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") || w.Header().Get("Cache-Control") != "private, max-age=86400") {
				t.Fatal("unsafe icon headers")
			}
		})
	}
}
