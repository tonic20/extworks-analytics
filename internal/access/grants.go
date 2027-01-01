// Package access owns agent grants and the owner review workflow.
package access

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var Scopes = []string{"projects:read", "reports:read", "journeys:read", "data:read", "identifiers:read", "sdk:read", "projects:create", "projects:write", "keys:write"}

type Store struct {
	Pool     *pgxpool.Pool
	Owner    [32]byte
	Issuer   string
	Resource string
}

type Policy struct {
	Name     string   `json:"name"`
	All      bool     `json:"allProjects"`
	Projects []string `json:"projects"`
	Scopes   []string `json:"scopes"`
	Subject  string   `json:"subject,omitempty"`
	Client   string   `json:"clientId,omitempty"`
	Days     int      `json:"days"`
}
type Grant struct {
	Policy
	ID      string     `json:"id"`
	Expires time.Time  `json:"expiresAt"`
	Used    *time.Time `json:"lastUsed"`
	Revoked *time.Time `json:"revokedAt"`
}

func (g Grant) Can(id string) bool { return g.All || slices.Contains(g.Projects, id) }
func (g Grant) Has(scopes ...string) bool {
	for _, s := range scopes {
		if !slices.Contains(g.Scopes, s) || s == "projects:create" && !g.All {
			return false
		}
	}
	return true
}

type Problem struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Revision int64  `json:"currentRevision,omitempty"`
}

func (p *Problem) Error() string { return p.Message }

var Denied = &Problem{"forbidden", "Grant does not allow this operation", 0}
var Missing = &Problem{"project_not_found", "Unknown project", 0}

func (s *Store) Issue(ctx context.Context, p Policy) (Grant, string, error) {
	var g Grant
	invalid := &Problem{"invalid_grant", "Check name, expiry, project selection, scopes and identity", 0}
	if p.Days == 0 {
		p.Days = 30
	}
	if len(p.Scopes) == 0 {
		p.Scopes = []string{"projects:read", "reports:read"}
	}
	if strings.TrimSpace(p.Name) == "" || len(p.Name) > 120 || p.Days < 1 || p.Days > 365 || p.All != (len(p.Projects) == 0) || len(p.Subject) > 256 || len(p.Client) > 256 {
		return g, "", invalid
	}
	for _, scope := range p.Scopes {
		if !slices.Contains(Scopes, scope) || scope == "projects:create" && !p.All {
			return g, "", invalid
		}
		if scope == "identifiers:read" && !slices.Contains(p.Scopes, "data:read") ||
			slices.Contains([]string{"projects:write", "keys:write", "sdk:read"}, scope) && !slices.Contains(p.Scopes, "projects:read") {
			return g, "", invalid
		}
	}
	if !p.All {
		var n int
		if err := s.Pool.QueryRow(ctx, "SELECT count(*) FROM projects WHERE id=ANY($1)", p.Projects).Scan(&n); err != nil {
			return g, "", err
		}
		if n != len(p.Projects) {
			return g, "", invalid
		}
	}
	g.Policy = p
	g.ID = rand.Text()
	var secret string
	var digest []byte
	if s.Issuer == "" {
		if p.Subject != "" || p.Client != "" {
			return g, "", invalid
		}
		var b [32]byte
		rand.Read(b[:])
		secret = "agent_" + g.ID + "." + base64.RawURLEncoding.EncodeToString(b[:])
		hash := sha256.Sum256([]byte(secret))
		digest = hash[:]
	} else if strings.TrimSpace(p.Subject) == "" || strings.TrimSpace(p.Client) == "" {
		return g, "", invalid
	}
	err := s.Pool.QueryRow(ctx, `INSERT INTO agent_grants(id,owner_hash,token_hash,issuer,subject,client_id,policy,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,now()+$8::int*interval '1 day') RETURNING expires_at`, g.ID, s.Owner[:], digest, s.Issuer, p.Subject, p.Client, p, p.Days).Scan(&g.Expires)
	if err != nil {
		return Grant{}, "", err
	}
	return g, secret, nil
}

func (s *Store) Revoke(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, "UPDATE agent_grants SET revoked_at=now() WHERE id=$1 AND owner_hash=$2 AND revoked_at IS NULL", id, s.Owner[:])
	return err
}

const active = `owner_hash=$1 AND issuer=$2 AND revoked_at IS NULL AND expires_at>clock_timestamp()`

func (s *Store) Authenticate(ctx context.Context, token, subject, client string, scopes []string) (Grant, error) {
	var g Grant
	var hash []byte
	query := "SELECT id,policy,expires_at,token_hash FROM agent_grants WHERE " + active
	args := []any{s.Owner[:], s.Issuer}
	if s.Issuer == "" {
		id, _, ok := strings.Cut(strings.TrimPrefix(token, "agent_"), ".")
		if !ok {
			return g, Denied
		}
		query += " AND id=$3"
		args = append(args, id)
	} else {
		if subject == "" || client == "" {
			return g, Denied
		}
		query += " AND subject=$3 AND client_id=$4"
		args = append(args, subject, client)
	}
	if err := s.Pool.QueryRow(ctx, query, args...).Scan(&g.ID, &g.Policy, &g.Expires, &hash); err != nil {
		return Grant{}, err
	}
	if s.Issuer == "" {
		sum := sha256.Sum256([]byte(token))
		if subtle.ConstantTimeCompare(sum[:], hash) != 1 {
			return Grant{}, Denied
		}
	} else {
		g.Scopes = slices.DeleteFunc(g.Scopes, func(k string) bool { return !slices.Contains(scopes, k) })
	}
	_, err := s.Pool.Exec(ctx, `UPDATE agent_grants SET last_used=now() WHERE id=$1 AND (last_used IS NULL OR last_used<now()-interval '1 minute')`, g.ID)
	return g, err
}

type Overview struct {
	Resource string   `json:"resource"`
	Issuer   string   `json:"issuer"`
	Scopes   []string `json:"scopes"`
	Grants   []Grant  `json:"grants"`
	Pending  []Change `json:"pending"`
	Usage    []Usage  `json:"usage"`
}

type Usage struct {
	Tool     string `json:"tool"`
	Calls    int64  `json:"calls"`
	Failures int64  `json:"failures"`
	P95      int64  `json:"p95Ms"`
}

func (s *Store) Overview(ctx context.Context) (Overview, error) {
	out := Overview{Resource: s.Resource, Issuer: s.Issuer, Scopes: Scopes}
	rows, err := s.Pool.Query(ctx, `SELECT policy,id,expires_at,last_used,revoked_at FROM agent_grants WHERE owner_hash=$1 AND issuer=$2 ORDER BY expires_at DESC`, s.Owner[:], s.Issuer)
	if err != nil {
		return out, err
	}
	out.Grants, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Grant, error) {
		var g Grant
		err := row.Scan(&g.Policy, &g.ID, &g.Expires, &g.Used, &g.Revoked)
		return g, err
	})
	if err != nil {
		return out, err
	}
	rows, err = s.Pool.Query(ctx, `SELECT operation,count(*),count(*) FILTER(WHERE details->>'result'<>'ok'),
 percentile_disc(0.95) WITHIN GROUP (ORDER BY (details->>'durationMs')::bigint)
 FROM agent_audit a JOIN agent_grants g ON g.id=a.grant_id
 WHERE g.owner_hash=$1 AND g.issuer=$2 AND created_at>=now()-interval '24 hours' AND details ? 'durationMs'
 GROUP BY operation ORDER BY operation`, s.Owner[:], s.Issuer)
	if err != nil {
		return out, err
	}
	out.Usage, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Usage])
	if err != nil {
		return out, err
	}
	rows, err = s.Pool.Query(ctx, `SELECT id,grant_id,state,proposal,expires_at FROM agent_changes WHERE grant_id IN (SELECT id FROM agent_grants WHERE `+active+`) AND expires_at>now() AND state IN ('awaiting_approval','ready') ORDER BY expires_at`, s.Owner[:], s.Issuer)
	if err == nil {
		out.Pending, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Change, error) {
			var c Change
			err := row.Scan(&c.ID, &c.GrantID, &c.State, &c.Plan, &c.Expires)
			return c, err
		})
	}
	return out, err
}

const auditSQL = `INSERT INTO agent_audit(request_id,grant_id,operation,details) VALUES($1,$2,$3,$4)`

func (s *Store) Audit(ctx context.Context, requestID, grantID, op string, details any) error {
	_, err := s.Pool.Exec(ctx, auditSQL, requestID, grantID, op, details)
	return err
}
