package ingest

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/tonic20/extworks-analytics/contracts"
)

type Options struct {
	OnCommit                           func(project string)
	RequestsPerMinute, EventsPerMinute int
}

func authorized(r *http.Request, hash []byte) bool {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	digest := sha256.Sum256([]byte(key))
	return ok && subtle.ConstantTimeCompare(digest[:], hash) == 1
}

func firefoxOrigin(origin string) bool {
	id, ok := strings.CutPrefix(origin, "moz-extension://")
	return ok && uuid4.MatchString(id)
}

// Echo owns preflight responses and headers. The POST handler additionally
// checks that the origin belongs to the project selected by the write key.
func (s Store) cors() echo.MiddlewareFunc {
	return middleware.CORSWithConfig(middleware.CORSConfig{
		Skipper:      func(c *echo.Context) bool { return c.Request().URL.Path != "/v1/events" },
		AllowMethods: []string{http.MethodPost}, AllowHeaders: []string{echo.HeaderContentType},
		UnsafeAllowOriginFunc: func(c *echo.Context, origin string) (string, bool, error) {
			if origin == "null" || origin == contracts.FirefoxExtensionOrigins || len(c.Request().Header.Values("Origin")) != 1 {
				return "", false, echo.NewHTTPError(403, "Origin not allowed")
			}
			ctx, cancel := context.WithTimeout(c.Request().Context(), time.Second)
			defer cancel()
			var ok bool
			origins := []string{origin}
			if firefoxOrigin(origin) {
				origins = append(origins, contracts.FirefoxExtensionOrigins)
			}
			err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects WHERE public_key IS NOT NULL AND settings->>'enabled'='true' AND settings->'origins' ?| $1::text[])`, origins).Scan(&ok)
			if err != nil {
				return "", false, echo.NewHTTPError(503, "Unavailable")
			}
			if !ok {
				return "", false, echo.NewHTTPError(403, "Origin not allowed")
			}
			return origin, true, nil
		},
	})
}

func producerGuard(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		switch r.URL.Path {
		case "/v1/events", "/v1/server/events":
			c.Response().Header().Set("Cache-Control", "no-store")
			if r.URL.Path == "/v1/server/events" && r.Header.Get("Origin") != "" {
				return echo.ErrForbidden
			}
		case "/healthz", "/readyz":
		default:
			return echo.ErrNotFound
		}
		return next(c)
	}
}

// Only the two producer paths reach the store. Preflights and probes are free.
func requestLimit(perMinute int) echo.MiddlewareFunc {
	return middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Skipper: func(c *echo.Context) bool {
			r := c.Request()
			return r.Method == http.MethodOptions || !strings.HasPrefix(r.URL.Path, "/v1/")
		},
		IdentifierExtractor: func(c *echo.Context) (string, error) { return c.Request().URL.Path, nil },
		Store: middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
			Rate: float64(perMinute) / 60, Burst: min(100, perMinute),
		}),
	})
}
