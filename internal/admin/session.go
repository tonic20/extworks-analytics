package admin

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"net/http"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/tonic20/extworks-analytics/web"
)

//go:embed openapi.yaml
var openAPI []byte

func (s *Site) sessions(secure bool) *scs.SessionManager {
	// Configure pgxstore directly so SCS does not start a second, in-memory store.
	return &scs.SessionManager{
		Store:            pgxstore.NewWithConfig(s.Pool, pgxstore.Config{TableName: "owner_sessions"}),
		Codec:            scs.GobCodec{},
		HashTokenInStore: true,
		Lifetime:         180 * 24 * time.Hour,
		Cookie: scs.SessionCookie{
			Name: "analytics_session", Path: "/", Persist: true,
			HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
		},
		ErrorFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Session unavailable", http.StatusServiceUnavailable)
		},
	}
}

func (s *Site) Handler(secure bool) http.Handler {
	sessions := s.sessions(secure)
	owner := sha256.Sum256([]byte(s.Owner))
	signedIn := func(c *echo.Context) bool {
		return len(s.Owner) >= 32 && subtle.ConstantTimeCompare(sessions.GetBytes(c.Request().Context(), "owner"), owner[:]) == 1
	}

	e := echo.New()
	get := []string{http.MethodGet, http.MethodHead}
	e.Match(get, "/", func(c *echo.Context) error { return web.Landing(c.Response(), signedIn(c)) })
	e.Match(get, "/api-docs", func(c *echo.Context) error { return web.APIDocs(c.Response()) })
	e.Match(get, "/openapi.yaml", func(c *echo.Context) error {
		c.Response().Header().Set("X-Content-Type-Options", "nosniff")
		return c.Blob(http.StatusOK, "application/yaml", openAPI)
	})
	e.Match(get, "/mcp-docs", func(c *echo.Context) error {
		if !signedIn(c) {
			return web.MCPDocs(c.Response(), "example", "https://analytics.example.org/mcp")
		}
		if s.Agents == nil {
			return web.MCPDocs(c.Response(), "off", "")
		}
		mode := "token"
		if s.Agents.Issuer != "" {
			mode = "oauth"
		}
		return web.MCPDocs(c.Response(), mode, s.Agents.Resource)
	})
	e.Match(get, "/mcp.json", func(c *echo.Context) error {
		if s.MCPCatalog == nil {
			return echo.ErrServiceUnavailable
		}
		doc, err := s.MCPCatalog()
		if err != nil {
			return echo.ErrServiceUnavailable
		}
		c.Response().Header().Set("X-Content-Type-Options", "nosniff")
		return c.JSONBlob(http.StatusOK, doc)
	})

	csrf := middleware.CSRFWithConfig(middleware.CSRFConfig{
		TokenLookup: "header:X-CSRF-Token,form:csrf", CookiePath: "/", CookieSecure: secure,
		CookieHTTPOnly: true, CookieSameSite: http.SameSiteStrictMode,
		ErrorHandler: func(*echo.Context, error) error { return echo.ErrForbidden },
	})
	admin := e.Group("/admin", csrf)
	admin.Match(get, "/login", func(c *echo.Context) error { return web.Login(c.Response(), csrfToken(c)) })
	admin.POST("/login", func(c *echo.Context) error {
		r := c.Request()
		if r.ParseForm() != nil {
			return echo.ErrBadRequest
		}
		supplied := sha256.Sum256([]byte(r.PostForm.Get("key")))
		if len(s.Owner) < 32 || subtle.ConstantTimeCompare(supplied[:], owner[:]) != 1 {
			return c.String(http.StatusUnauthorized, "Invalid access key")
		}
		if err := sessions.RenewToken(r.Context()); err != nil {
			return echo.ErrServiceUnavailable
		}
		sessions.Put(r.Context(), "owner", owner[:])
		return c.Redirect(http.StatusSeeOther, "/admin/")
	}, middleware.BodyLimit(2048), middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		IdentifierExtractor: func(*echo.Context) (string, error) { return "owner", nil },
		Store:               middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{Rate: 10.0 / 60, Burst: 10}),
	}))

	requireOwner := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if len(c.Request().Header.Values("Authorization")) != 0 {
				return echo.ErrUnauthorized
			}
			if signedIn(c) {
				return next(c)
			}
			if c.Path() == "/admin/" {
				return c.Redirect(http.StatusSeeOther, "/admin/login")
			}
			return echo.ErrUnauthorized
		}
	}
	private := admin.Group("", requireOwner)
	private.POST("/logout", func(c *echo.Context) error {
		if err := sessions.Destroy(c.Request().Context()); err != nil {
			return echo.ErrServiceUnavailable
		}
		return c.Redirect(http.StatusSeeOther, "/")
	})
	private.Match(get, "/", func(c *echo.Context) error { return web.Dashboard(c.Response(), csrfToken(c)) })
	api := e.Group("/v1", csrf, requireOwner)
	api.Match(get, "/projects", s.projects)
	if s.Agents != nil {
		api.Match(get, "/agents", s.agents)
		api.POST("/agents", s.agents)
		api.POST("/agents/:id/:action", s.agents)
	}
	api.Match(get, "/projects/:id/icon", s.projectIcon)
	api.POST("/projects", s.projects)
	api.PATCH("/projects/:id", s.projects)
	api.POST("/projects/:id/keys/:action", s.projects)
	api.Match(get, "/reports/:report", s.report)

	handler := sessions.LoadAndSave(e)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		handler.ServeHTTP(w, r.WithContext(ctx))
	})
}

func csrfToken(c *echo.Context) string {
	token, _ := c.Get("csrf").(string)
	if token == middleware.CSRFUsingSecFetchSite {
		return ""
	}
	return token
}
