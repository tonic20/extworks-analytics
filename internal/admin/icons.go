package admin

import (
	"context"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"code.dny.dev/ssrf"
	"github.com/labstack/echo/v5"
	"github.com/tonic20/extworks-analytics/contracts"
	"golang.org/x/net/html"
)

// Use a dedicated transport without cookies, proxies or inbound credentials.
// The dialer checks resolved addresses on each connection, including redirects.
var iconClient = &http.Client{
	Transport: &http.Transport{
		DialContext:            (&net.Dialer{Control: ssrf.New(ssrf.WithPorts(443)).Safe}).DialContext,
		IdleConnTimeout:        30 * time.Second,
		MaxResponseHeaderBytes: 32 << 10,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 2 || !sameSite(via[0].URL, req.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

func sameSite(base, target *url.URL) bool {
	return target.Scheme == "https" && strings.EqualFold(base.Host, target.Host) && target.User == nil
}

func (s *Site) projectIcon(c *echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), 5*time.Second)
	defer cancel()
	p, err := contracts.Lookup(ctx, s.Pool, c.Param("id"), false)
	if err != nil || p.IconOrigin() == "" {
		return echo.ErrNotFound
	}
	serveIcon(ctx, c.Response(), iconClient, p.IconOrigin())
	return nil
}

const iconLimit = 256 << 10

func fetchIconResource(ctx context.Context, client *http.Client, address string) *http.Response {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil
	}
	res, err := client.Do(req)
	if err != nil {
		return nil
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil
	}
	return res
}

func discoverIcon(res *http.Response) string {
	defer func() { _ = res.Body.Close() }()
	z := html.NewTokenizer(io.LimitReader(res.Body, iconLimit))
	var best string
	for {
		switch z.Next() {
		case html.ErrorToken:
			return best
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == "head" {
				return best
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data == "body" {
				return best
			}
			if t.Data != "link" {
				continue
			}
			var rel, href, kind string
			for _, a := range t.Attr {
				switch a.Key {
				case "rel":
					rel = strings.ToLower(a.Val)
				case "href":
					href = a.Val
				case "type":
					kind = a.Val
				}
			}
			if !slices.Contains(strings.Fields(rel), "icon") || href == "" || len(href) > 2048 {
				continue
			}
			u, err := res.Request.URL.Parse(href)
			if err != nil || !sameSite(res.Request.URL, u) {
				continue
			}
			best = u.String()
			if kind == "image/svg+xml" || strings.HasSuffix(strings.ToLower(u.Path), ".svg") {
				return best
			}
		}
	}
}

func readIcon(res *http.Response) (string, []byte) {
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, iconLimit+1))
	if err != nil || len(body) == 0 || len(body) > iconLimit {
		return "", nil
	}
	kind := http.DetectContentType(body)
	switch kind {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/x-icon", "image/vnd.microsoft.icon":
		return kind, body
	}
	if declared, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")); declared == "image/svg+xml" {
		return declared, body
	}
	return "", nil
}

func serveIcon(ctx context.Context, w http.ResponseWriter, client *http.Client, origin string) {
	fallback := origin + "/favicon.ico"
	paths := []string{fallback}
	if res := fetchIconResource(ctx, client, origin+"/"); res != nil {
		if href := discoverIcon(res); href != "" && href != fallback {
			paths = []string{href, fallback}
		}
	}
	for _, address := range paths {
		res := fetchIconResource(ctx, client, address)
		if res == nil {
			continue
		}
		kind, body := readIcon(res)
		if body == nil {
			continue
		}
		// Treat third-party SVGs as untrusted even when opened directly.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "private, max-age=86400")
		_, _ = w.Write(body)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusNotFound)
}
