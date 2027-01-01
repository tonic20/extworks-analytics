package admin

import (
	"crypto/rand"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v5"
	"github.com/tonic20/extworks-analytics/internal/access"
)

func (s *Site) agents(c *echo.Context) error {
	r := c.Request()
	ctx := r.Context()
	var result any
	var err error
	if r.Method != http.MethodPost {
		result, err = s.Agents.Overview(ctx)
	} else {
		id := c.Param("id")
		action := c.Param("action")
		switch action {
		case "":
			var policy access.Policy
			if !decode(r, &policy) {
				return echo.ErrBadRequest
			}
			var g access.Grant
			var token string
			g, token, err = s.Agents.Issue(ctx, policy)
			result = map[string]any{"grant": g, "token": token}
		case "revoke":
			err = s.Agents.Revoke(ctx, id)
			result = map[string]bool{"revoked": true}
		case "approve", "reject":
			var change access.Change
			var secret string
			change, secret, err = s.Agents.Review(ctx, id, action, rand.Text())
			result = map[string]any{"change": change, "secret": secret}
		default:
			return echo.ErrNotFound
		}
	}
	var p *access.Problem
	var db *pgconn.PgError
	if errors.As(err, &p) {
		return c.String(409, p.Message)
	}
	if errors.As(err, &db) && db.Code == "23505" {
		return c.String(409, "Revoke the existing grant for this identity first.")
	}
	if err != nil {
		return c.String(503, "Agent access unavailable")
	}
	return c.JSON(200, result)
}
