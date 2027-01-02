package admin

import (
	"bytes"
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
	return err == nil && mt == "application/json" && decodeJSON(r.Body, target)
}

func decodeJSON(reader io.Reader, target any) bool {
	d := json.NewDecoder(reader)
	d.DisallowUnknownFields()
	return d.Decode(target) == nil && d.Decode(new(any)) == io.EOF
}

// PATCH replaces supplied top-level fields, including whole maps and lists.
// The revision is required from the client and checked atomically by Save.
func (s *Site) patchProject(c *echo.Context, p *contracts.Project) error {
	r := c.Request()
	var patch, fields map[string]json.RawMessage
	if !decode(r, &patch) || patch["revision"] == nil {
		return echo.ErrBadRequest
	}
	id := c.Param("id")
	err := s.Pool.QueryRow(r.Context(), "SELECT settings FROM projects WHERE id=$1", id).Scan(&fields)
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.ErrNotFound
	}
	if err != nil {
		return echo.ErrServiceUnavailable
	}
	for name, value := range patch {
		fields[name] = value
	}
	data, err := json.Marshal(fields)
	if err != nil || len(data) > 64<<10 || !decodeJSON(bytes.NewReader(data), p) || p.ID != id || p.Revision < 1 {
		return echo.ErrBadRequest
	}
	return nil
}

func (s *Site) projects(c *echo.Context) error {
	r := c.Request()
	ctx := r.Context()
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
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
		if r.Method == http.MethodPatch {
			if err := s.patchProject(c, &p); err != nil {
				return err
			}
		} else if !decode(r, &p) || p.Revision != 0 {
			return c.String(http.StatusBadRequest, "Expected a new project without a revision")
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
