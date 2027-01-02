package ingest

import (
	"context"
	"crypto/sha256"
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

// Only the database lookup authenticates a key. Old browser SDKs omit the header.
func writeKey(r *http.Request) (key, kind string) {
	values := r.Header.Values("Authorization")
	if len(values) == 0 {
		return "", "public"
	}
	if len(values) != 1 {
		return "", "invalid"
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || len(token) > 100 || strings.ContainsAny(token, " \t,") {
		return "", "invalid"
	}
	if strings.HasPrefix(token, "sk_") {
		return token, "server"
	}
	// Imported public keys can predate the pk_ prefix. Never look up by project ID.
	return token, "public"
}

func (s Store) lookupKey(ctx context.Context, key, kind string) (contracts.Settings, error) {
	var settings contracts.Settings
	var err error
	if kind == "server" {
		digest := sha256.Sum256([]byte(key))
		err = s.Pool.QueryRow(ctx, "SELECT settings FROM projects WHERE server_hash=$1", digest[:]).Scan(&settings)
	} else {
		err = s.Pool.QueryRow(ctx, "SELECT settings FROM projects WHERE public_key=$1", key).Scan(&settings)
	}
	return settings, err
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
		AllowMethods: []string{http.MethodPost}, AllowHeaders: []string{echo.HeaderContentType, "Authorization"},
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
			if _, kind := writeKey(r); kind == "server" && len(r.Header.Values("Origin")) > 0 {
				return echo.ErrForbidden
			}
		case "/healthz", "/readyz":
		default:
			return echo.ErrNotFound
		}
		return next(c)
	}
}

// Public and server traffic have independent budgets. Preflights and probes are free.
func requestLimit(perMinute int) echo.MiddlewareFunc {
	return middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Skipper: func(c *echo.Context) bool {
			r := c.Request()
			return r.Method == http.MethodOptions || !strings.HasPrefix(r.URL.Path, "/v1/")
		},
		IdentifierExtractor: func(c *echo.Context) (string, error) {
			_, kind := writeKey(c.Request())
			return kind, nil
		},
		Store: middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
			Rate: float64(perMinute) / 60, Burst: min(100, perMinute),
		}),
	})
}
