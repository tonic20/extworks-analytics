package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"github.com/tonic20/extworks-analytics/contracts"
	"golang.org/x/time/rate"
)

const maxBody = 64 << 10

func (s Store) Ready(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `SELECT e.event_id, f.installation_id FROM events e
 JOIN flows f USING (project,flow_id) LEFT JOIN anonymous_events a ON false LEFT JOIN projects p ON false LIMIT 0`)
	return err
}

func (b Batch) acceptsOrigin(origin string, p contracts.Settings) bool {
	if origin == "" {
		return b.Channel != "web"
	}
	if slices.Contains(p.Origins, origin) {
		return origin != contracts.FirefoxExtensionOrigins
	}
	return firefoxOrigin(origin) && p.Has("extension") && slices.Contains(p.Origins, contracts.FirefoxExtensionOrigins) &&
		b.Browser == "firefox" && b.Version != "" && (b.Channel == "extension" || b.Channel == "event")
}

func Handler(s Store) http.Handler {
	return Controlled(s, Options{})
}

func Controlled(s Store, options Options) http.Handler {
	if options.RequestsPerMinute <= 0 {
		options.RequestsPerMinute = 6000
	}
	if options.EventsPerMinute <= 0 {
		options.EventsPerMinute = 30000
	}
	var limiter sync.Map
	e := echo.New()
	e.Use(producerGuard, requestLimit(options.RequestsPerMinute), s.cors())
	e.GET("/healthz", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })
	e.GET("/readyz", func(c *echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), time.Second)
		defer cancel()
		if err := s.Ready(ctx); err != nil {
			return c.NoContent(http.StatusServiceUnavailable)
		}
		return c.NoContent(http.StatusOK)
	})
	accept := func(c *echo.Context) error {
		r := c.Request()
		key, kind := writeKey(r)
		legacyServer := c.Path() == "/v1/server/events"
		if kind == "invalid" || (legacyServer && kind != "server") {
			c.Response().Header().Set("WWW-Authenticate", "Bearer")
			return c.NoContent(http.StatusUnauthorized)
		}
		content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || content != "application/json" || r.Header.Get("Content-Encoding") != "" {
			return c.JSON(http.StatusUnsupportedMediaType, map[string]string{"error": "expected_json"})
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if len(body) > maxBody {
			return c.JSON(http.StatusRequestEntityTooLarge, map[string]string{"error": "body_too_large"})
		}
		var input struct {
			Batch
			LegacyKey json.RawMessage `json:"project"`
		}
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.DisallowUnknownFields()
		if err != nil || decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		}
		if !legacyServer && input.LegacyKey != nil {
			if key != "" || json.Unmarshal(input.LegacyKey, &key) != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid_batch"})
			}
		}
		if key == "" || len(key) > 100 || (kind == "public" && strings.HasPrefix(key, "sk_")) {
			c.Response().Header().Set("WWW-Authenticate", "Bearer")
			return c.NoContent(http.StatusUnauthorized)
		}
		b := input.Batch
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		p, err := s.lookupKey(ctx, key, kind)
		if errors.Is(err, pgx.ErrNoRows) {
			c.Response().Header().Set("WWW-Authenticate", "Bearer")
			return c.NoContent(http.StatusUnauthorized)
		}
		if err != nil {
			return c.NoContent(503)
		}
		if legacyServer {
			var id string
			if json.Unmarshal(input.LegacyKey, &id) != nil || id != p.ID {
				return c.NoContent(http.StatusForbidden)
			}
		}
		if !p.Enabled {
			return c.NoContent(403)
		}
		if kind == "public" {
			if !b.acceptsOrigin(r.Header.Get("Origin"), p) {
				return c.NoContent(403)
			}
			for _, event := range b.Events {
				if p.Events[event.Name].ServerOnly {
					return c.NoContent(403)
				}
			}
		}
		b.Project = p.ID
		if b.Validate(time.Now(), p) != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid_batch"})
		}
		// Allocate only after resolving a persisted project, never for arbitrary keys.
		bucketID := kind + "/" + p.ID
		bucket, ok := limiter.Load(bucketID)
		if !ok {
			bucket, _ = limiter.LoadOrStore(bucketID, rate.NewLimiter(rate.Limit(options.EventsPerMinute)/60, min(1000, options.EventsPerMinute)))
		}
		if !bucket.(*rate.Limiter).AllowN(time.Now(), len(b.Events)) {
			c.Response().Header().Set("Retry-After", "60")
			return c.NoContent(http.StatusTooManyRequests)
		}
		inserted, err := s.insertValidated(ctx, b)
		switch {
		case errors.Is(err, ErrConflict):
			return c.JSON(http.StatusConflict, map[string]string{"error": "identity_conflict"})
		case err != nil:
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "storage_unavailable"})
		}
		if inserted > 0 && options.OnCommit != nil {
			options.OnCommit(p.ID)
		}
		return c.JSON(http.StatusOK, map[string]int{"inserted": inserted, "duplicates": len(b.Events) - inserted})
	}
	e.POST("/v1/events", accept)
	// Only during the coordinated rollout, until both backend senders switch.
	e.POST("/v1/server/events", accept)
	return e
}
