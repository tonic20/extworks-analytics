package admin

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/internal/projects"
)

func decode(r *http.Request, target any) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return err == nil && mt == "application/json" && d.Decode(target) == nil && d.Decode(new(any)) == io.EOF
}

func (s *Site) projects(c *echo.Context) error {
	r := c.Request()
	ctx := r.Context()
	if r.Method != http.MethodPost {
		list, err := contracts.List(ctx, s.Pool)
		if err != nil {
			return c.String(http.StatusServiceUnavailable, "Projects unavailable")
		}
		if s.Agents != nil {
			c.Response().Header().Set("X-Agent-Access", "enabled")
		}
		return c.JSON(http.StatusOK, list)
	}
	var p contracts.Project
	action := c.Param("action")
	if action != "" {
		var req struct {
			Revision int64 `json:"revision"`
		}
		if !decode(r, &req) {
			return c.String(http.StatusBadRequest, "Expected a JSON request")
		}
		p.ID, p.Revision = c.Param("id"), req.Revision
	} else {
		if !decode(r, &p) {
			return c.String(http.StatusBadRequest, "Expected a JSON request")
		}
		if err := p.Validate(); err != nil {
			return c.String(http.StatusBadRequest, err.Error())
		}
	}
	result, err := projects.Save(ctx, s.Pool, p, action)
	if errors.Is(err, projects.ErrAction) {
		return echo.ErrNotFound
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return c.String(http.StatusConflict, "Project ID taken or settings changed. Reload and retry.")
	}
	if err != nil {
		return c.String(http.StatusServiceUnavailable, "Could not save project")
	}
	return c.JSON(http.StatusOK, result)
}
