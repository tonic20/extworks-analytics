// Package admin provides the single-owner session and private report routes.
package admin

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/internal/reports"
)

type Site struct {
	Pool    *pgxpool.Pool
	Owner   string
	Reports reports.Reader
}

func (s *Site) report(c *echo.Context) error {
	r := c.Request()
	q := r.URL.Query()
	key := c.Param("report")
	switch key {
	case "retention", "overview", "events", "funnels", "versions", "journeys", "daily.csv":
	default:
		return echo.ErrNotFound
	}
	project := q.Get("project")
	span, _ := strconv.Atoi(q.Get("days"))
	all := q.Get("days") == "all"
	if q.Get("days") == "" {
		span = 30
	}
	live := q.Get("includeToday") == "1"
	if !all && span != 7 && span != 30 && span != 90 && (!live || span != 1) {
		return c.String(http.StatusBadRequest, "Invalid project or period")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	p, err := contracts.Lookup(ctx, s.Pool, project, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.String(http.StatusBadRequest, "Unknown project")
	}
	if err != nil {
		return c.String(http.StatusServiceUnavailable, "Project unavailable")
	}
	funnel, found := p.Funnel(q.Get("funnel"))
	if !found {
		return c.String(http.StatusBadRequest, "Unknown funnel")
	}
	p.Settings = funnel
	if all && !p.AllTime {
		return c.String(http.StatusBadRequest, "All-time reporting is disabled")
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
