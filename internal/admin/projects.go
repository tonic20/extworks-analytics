package admin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"github.com/tonic20/extworks-analytics/contracts"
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
		return c.JSON(http.StatusOK, list)
	}
	var revision int64
	var secret, publicKey string
	var err error
	if op := c.Param("action"); op != "" {
		var req struct {
			Revision int64 `json:"revision"`
		}
		if !decode(r, &req) {
			return c.String(http.StatusBadRequest, "Expected a JSON request")
		}
		update := ""
		var arg any
		switch op {
		case "rotate-public":
			update = "public_key"
			arg = "pk_" + rand.Text()
		case "revoke-public":
			update = "public_key"
		case "rotate-server":
			update = "server_hash"
			secret = "sk_" + rand.Text() + rand.Text()
			digest := sha256.Sum256([]byte(secret))
			arg = digest[:]
		case "revoke-server":
			update = "server_hash"
		default:
			return echo.ErrNotFound
		}
		err = s.Pool.QueryRow(ctx, "UPDATE projects SET "+update+"=$1,revision=revision+1 WHERE id=$2 AND revision=$3 RETURNING revision, coalesce(public_key,'')", arg, c.Param("id"), req.Revision).Scan(&revision, &publicKey)
	} else {
		var p contracts.Project
		if !decode(r, &p) {
			return c.String(http.StatusBadRequest, "Expected a JSON request")
		}
		if err := p.Validate(); err != nil {
			return c.String(http.StatusBadRequest, err.Error())
		}
		if p.Revision == 0 {
			err = s.Pool.QueryRow(ctx, `INSERT INTO projects(id,settings,public_key) VALUES($1,$2,$3) ON CONFLICT DO NOTHING RETURNING revision, coalesce(public_key,'')`, p.ID, p.Settings, "pk_"+rand.Text()).Scan(&revision, &publicKey)
		} else {
			err = s.Pool.QueryRow(ctx, `UPDATE projects SET settings=$1,revision=revision+1 WHERE id=$2 AND revision=$3 RETURNING revision, coalesce(public_key,'')`, p.Settings, p.ID, p.Revision).Scan(&revision, &publicKey)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return c.String(http.StatusConflict, "Project ID taken or settings changed. Reload and retry.")
	}
	if err != nil {
		return c.String(http.StatusServiceUnavailable, "Could not save project")
	}
	return c.JSON(http.StatusOK, map[string]any{"revision": revision, "secret": secret, "publicKey": publicKey})
}
