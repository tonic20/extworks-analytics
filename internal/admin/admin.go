// Package admin serves the owner dashboard and the versioned report and management API.
package admin

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/internal/access"
	"github.com/tonic20/extworks-analytics/internal/reports"
)

type Site struct {
	Pool       *pgxpool.Pool
	Owner      string
	Reports    reports.Reader
	Agents     *access.Store
	MCPCatalog func() ([]byte, error)
}

// KeyReports shares the dashboard's report handler, without session middleware
// or any management routes. Each request must authenticate before cache lookup.
func (s *Site) KeyReports() http.Handler {
	e := echo.New()
	e.Use(middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		IdentifierExtractor: func(*echo.Context) (string, error) { return "reports", nil },
		Store:               middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{Rate: 100, Burst: 100}),
	}))
	e.GET("/v1/reports/:report", s.report, s.requireReportKey)
	return e
}

func aggregate(name string) bool {
	switch name {
	case "activity", "retention", "overview", "events", "funnels", "versions", "daily.csv":
		return true
	}
	return false
}

func (s *Site) requireReportKey(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		c.Response().Header().Set("Cache-Control", "no-store")
		if !aggregate(c.Param("report")) {
			return echo.ErrNotFound
		}
		if len(r.Header.Values("Origin")) != 0 {
			return echo.ErrForbidden
		}
		key := contracts.Bearer(r.Header.Values("Authorization"))
		var allowed bool
		if strings.HasPrefix(key, "rk_") {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			sum := sha256.Sum256([]byte(key))
			err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM projects WHERE id=$1 AND report_hash=$2)`,
				r.URL.Query().Get("project"), sum[:]).Scan(&allowed)
			if err != nil {
				return echo.ErrServiceUnavailable
			}
		}
		if !allowed {
			c.Response().Header().Set("WWW-Authenticate", "Bearer")
			return echo.ErrUnauthorized
		}
		return next(c)
	}
}

func (s *Site) report(c *echo.Context) error {
	r := c.Request()
	q := r.URL.Query()
	key := c.Param("report")
	if !aggregate(key) && key != "journeys" {
		return echo.ErrNotFound
	}
	project := q.Get("project")
	span, _ := strconv.Atoi(q.Get("days"))
	all := q.Get("days") == "all"
	if q.Get("days") == "" {
		span = 30
	}
	if value := q.Get("includeToday"); value != "" && value != "0" && value != "1" {
		return echo.ErrBadRequest
	}
	live := q.Get("includeToday") == "1"
	if key == "activity" {
		for param := range q {
			if param != "project" && param != "days" && param != "includeToday" {
				return echo.ErrBadRequest
			}
		}
		if all {
			return echo.ErrBadRequest
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	p, err := reports.Resolve(ctx, s.Pool, project, q.Get("funnel"), reports.Period{Days: span, Live: live, All: all})
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, reports.ErrRange) || errors.Is(err, reports.ErrFunnel) {
		return c.String(http.StatusBadRequest, "Invalid project, funnel or period")
	}
	if err != nil {
		return c.String(http.StatusServiceUnavailable, "Project unavailable")
	}
	now := time.Now()
	if live && key != "daily.csv" {
		version := fmt.Sprintf("%s:%d:%s", r.URL.RequestURI(), p.Revision, s.Reports.LiveVersion(p.ID, now))
		tag := fmt.Sprintf(`W/"%x"`, sha256.Sum256([]byte(version)))
		c.Response().Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			return c.NoContent(http.StatusNotModified)
		}
	}
	if key == "activity" {
		if !live {
			now = now.Add(-reports.Day)
		}
		rows, err := reports.AccountActivity(ctx, s.Pool, project, span, now)
		if err != nil {
			return echo.ErrServiceUnavailable
		}
		return c.JSON(http.StatusOK, map[string]any{"project": project, "days": rows})
	}
	report, err := s.Reports.Query(ctx, s.Pool, key, p, span, q, now)
	if err != nil {
		return c.String(http.StatusServiceUnavailable, "Reports unavailable")
	}
	if key == "daily.csv" {
		w := c.Response()
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment; filename=daily.csv")
		return report.CSV(w)
	}
	return c.JSON(http.StatusOK, report)
}
