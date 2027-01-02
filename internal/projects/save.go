// Package projects shares project reads and optimistic writes between the dashboard and agents.
package projects

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/tonic20/extworks-analytics/contracts"
)

type Writer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Result struct {
	Revision     int64  `json:"revision"`
	PublicKey    string `json:"publicKey"`
	Secret       string `json:"secret"`
	HasServerKey bool   `json:"-"`
}

var ErrAction = errors.New("unknown key action")

func Save(ctx context.Context, db Writer, p contracts.Project, action string) (Result, error) {
	var r Result
	const ret = ` RETURNING revision, coalesce(public_key,''),server_hash IS NOT NULL`
	var row pgx.Row
	if action == "" {
		if err := p.Validate(); err != nil {
			return r, err
		}
		if p.Revision == 0 {
			row = db.QueryRow(ctx, `INSERT INTO projects(id,settings,public_key) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`+ret, p.ID, p.Settings, "pk_"+rand.Text())
		} else {
			row = db.QueryRow(ctx, `UPDATE projects SET settings=$1,revision=revision+1 WHERE id=$2 AND revision=$3`+ret, p.Settings, p.ID, p.Revision)
		}
	} else {
		var val any
		column := "public_key"
		switch action {
		case "rotate-public":
			val = "pk_" + rand.Text()
		case "revoke-public":
		case "rotate-server", "revoke-server", "rotate-report", "revoke-report":
			column = "server_hash"
			prefix := "sk_"
			if action == "rotate-report" || action == "revoke-report" {
				column, prefix = "report_hash", "rk_"
			}
			if action == "rotate-server" || action == "rotate-report" {
				r.Secret = prefix + rand.Text() + rand.Text()
				digest := sha256.Sum256([]byte(r.Secret))
				val = digest[:]
			}
		default:
			return r, ErrAction
		}
		row = db.QueryRow(ctx, "UPDATE projects SET "+column+"=$1,revision=revision+1 WHERE id=$2 AND revision=$3"+ret, val, p.ID, p.Revision)
	}
	err := row.Scan(&r.Revision, &r.PublicKey, &r.HasServerKey)
	return r, err
}
