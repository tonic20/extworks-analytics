package access

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/internal/projects"
)

type Preview struct {
	Operation string              `json:"operation" jsonschema:"create with settings, update with set and optional unset, or key with action"`
	Settings  *contracts.Settings `json:"settings,omitempty"`
	ProjectID string              `json:"projectId,omitempty"`
	Revision  int64               `json:"expectedRevision,omitempty"`
	Set       map[string]any      `json:"set,omitempty" jsonschema:"Top-level settings to replace. Arrays and maps replace whole fields."`
	Unset     []string            `json:"unset,omitempty"`
	Action    string              `json:"action,omitempty"`
}
type Diff struct {
	Before any `json:"before"`
	After  any `json:"after"`
}
type Plan struct {
	Operation string          `json:"operation"`
	ProjectID string          `json:"projectId"`
	Revision  int64           `json:"expectedRevision"`
	Action    string          `json:"action,omitempty"`
	Diff      map[string]Diff `json:"diff"`
	Reasons   []string        `json:"reasons"`
}
type Receipt struct {
	ProjectID string   `json:"projectId"`
	Revision  int64    `json:"revision"`
	Public    bool     `json:"hasPublicKey"`
	Server    bool     `json:"hasServerKey"`
	Fields    []string `json:"changedFields"`
}
type Change struct {
	ID      string    `json:"changeId"`
	GrantID string    `json:"grantId"`
	State   string    `json:"state"`
	Plan    Plan      `json:"plan"`
	Expires time.Time `json:"expiresAt"`
	Receipt *Receipt  `json:"receipt,omitempty"`
	Review  string    `json:"reviewPath,omitempty"`
}

func Required(op string) []string {
	switch op {
	case "create":
		return []string{"projects:create"}
	case "update":
		return []string{"projects:read", "projects:write"}
	case "key":
		return []string{"projects:read", "keys:write"}
	default:
		return []string{"invalid"}
	}
}

var invalid = &Problem{"invalid_settings", "Check operation, required fields and settings", 0}
var expired = &Problem{"change_expired", "Unknown or expired change. Preview again.", 0}

func fields(s contracts.Settings) map[string]any {
	b, _ := json.Marshal(s)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}
func settings(m map[string]any) (contracts.Settings, error) {
	var s contracts.Settings
	b, err := json.Marshal(m)
	if err != nil || len(b) > 64<<10 {
		return s, invalid
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&s) != nil {
		return s, invalid
	}
	if err = s.Validate(); err != nil {
		return s, &Problem{"invalid_settings", err.Error(), 0}
	}
	return s, nil
}

func plan(in Preview, old contracts.Settings) (Plan, error) {
	p := Plan{Operation: in.Operation, ProjectID: in.ProjectID, Revision: in.Revision, Action: in.Action, Diff: map[string]Diff{}, Reasons: []string{}}
	before := fields(old)
	after := maps.Clone(before)
	switch in.Operation {
	case "create":
		if in.Settings == nil || in.Set != nil || in.Unset != nil || in.ProjectID != "" || in.Revision != 0 || in.Action != "" {
			return p, invalid
		}
		p.ProjectID = in.Settings.ID
		before = map[string]any{}
		after = fields(*in.Settings)
		if in.Settings.Enabled || in.Settings.WebRetention || in.Settings.AllTime || slices.ContainsFunc(in.Settings.Funnels, func(f contracts.Funnel) bool { return f.AllTime }) {
			p.Reasons = append(p.Reasons, "Review collection, profile linkage and retention before creating this project.")
		}
	case "key":
		if in.Set != nil || in.Unset != nil || in.Settings != nil || !slices.Contains([]string{"rotate-public", "revoke-public", "rotate-server", "revoke-server"}, in.Action) {
			return p, invalid
		}
		p.Reasons = append(p.Reasons, "The previous key will stop working immediately.")
		p.Diff["key"] = Diff{After: in.Action}
		return p, nil
	case "update":
		if in.Settings != nil || in.Action != "" || in.Set == nil {
			return p, invalid
		}
		for k, v := range in.Set {
			if k == "id" || v == nil {
				return p, invalid
			}
			after[k] = v
		}
		for _, k := range in.Unset {
			if _, ok := in.Set[k]; ok || !slices.Contains([]string{"website", "allTime", "dimension", "featureEvents", "eventLabels", "errorReasons", "funnels"}, k) {
				return p, invalid
			}
			delete(after, k)
		}
	default:
		return p, invalid
	}
	cfg, err := settings(after)
	if err != nil {
		return p, err
	}
	after = fields(cfg)
	keys := maps.Clone(before)
	maps.Copy(keys, after)
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if reflect.DeepEqual(before[k], after[k]) {
			continue
		}
		p.Diff[k] = Diff{before[k], after[k]}
		if in.Operation == "create" {
			continue
		}
		switch k {
		case "enabled":
			p.Reasons = append(p.Reasons, "Collection will start or stop.")
		case "origins", "channels", "events":
			p.Reasons = append(p.Reasons, k+" changes accepted traffic. Refresh SDK configuration to prevent rejected batches.")
		case "webRetention":
			p.Reasons = append(p.Reasons, "Browser linkage and SDK configuration will change.")
		case "steps", "stop", "error", "dimension":
			p.Reasons = append(p.Reasons, k+" changes historical funnel results.")
		case "allTime", "funnels":
			p.Reasons = append(p.Reasons, k+" can change history, indefinite retention and cleanup.")
		}
	}
	if len(p.Diff) == 0 {
		return p, invalid
	}
	return p, nil
}

func (s *Store) Preview(ctx context.Context, g Grant, in Preview) (Change, error) {
	var c Change
	if !g.Has(Required(in.Operation)...) {
		return c, Denied
	}
	var old contracts.Settings
	if in.Operation != "create" {
		if !g.Can(in.ProjectID) {
			return c, Missing
		}
		if in.Revision <= 0 {
			return c, invalid
		}
		p, err := contracts.Lookup(ctx, s.Pool, in.ProjectID, false)
		if errors.Is(err, pgx.ErrNoRows) {
			return c, Missing
		}
		if err != nil {
			return c, err
		}
		if p.Revision != in.Revision {
			return c, conflict(p.Revision)
		}
		old = p.Settings
	}
	p, err := plan(in, old)
	if err != nil {
		return c, err
	}
	c = Change{ID: rand.Text(), GrantID: g.ID, State: "ready", Plan: p}
	if len(p.Reasons) > 0 {
		c.State = "awaiting_approval"
		c.Review = "/admin/#/agents?change=" + c.ID
	}
	err = s.Pool.QueryRow(ctx, `INSERT INTO agent_changes(id,grant_id,state,proposal,expires_at)
 SELECT $1,id,$2,$3,now()+interval '10 minutes' FROM agent_grants WHERE id=$4 AND revoked_at IS NULL AND expires_at>now() RETURNING expires_at`, c.ID, c.State, p, g.ID).Scan(&c.Expires)
	return c, err
}

func conflict(rev int64) error {
	return &Problem{"revision_conflict", "Reload project settings and preview again", rev}
}

// AgentChange reads a proposal or applies it with the matching operation.
// A retry can recover a receipt, but never a server secret.
func (s *Store) AgentChange(ctx context.Context, g Grant, id, op, requestID string) (Change, error) {
	c, _, err := s.change(ctx, g, id, op, "", requestID)
	return c, err
}

// Review is reserved for the authenticated dashboard. Only the initial
// approval of a server key rotation can return the one-time secret.
func (s *Store) Review(ctx context.Context, id, decision, requestID string) (Change, string, error) {
	if decision != "approve" && decision != "reject" {
		return Change{}, "", Denied
	}
	return s.change(ctx, Grant{}, id, "", decision, requestID)
}

func (s *Store) change(ctx context.Context, g Grant, id, op, decision, requestID string) (Change, string, error) {
	var c Change
	var secret string
	owner := decision != ""
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id,grant_id,state,proposal,expires_at,receipt FROM agent_changes
 WHERE id=$1 AND expires_at>clock_timestamp() AND ($2 OR grant_id=$3) FOR UPDATE`, id, owner, g.ID).Scan(&c.ID, &c.GrantID, &c.State, &c.Plan, &c.Expires, &c.Receipt)
		if errors.Is(err, pgx.ErrNoRows) {
			return expired
		}
		if err != nil {
			return err
		}
		p := c.Plan
		var policy Policy
		err = tx.QueryRow(ctx, "SELECT policy FROM agent_grants WHERE "+active+" AND id=$3 FOR SHARE", s.Owner[:], s.Issuer, c.GrantID).Scan(&policy)
		if errors.Is(err, pgx.ErrNoRows) {
			return Denied
		}
		if err != nil {
			return err
		}
		allowed := func(grant Grant) bool {
			return grant.Has(Required(p.Operation)...) && grant.Can(p.ProjectID)
		}
		// OAuth tokens can further restrict the stored grant.
		if !allowed(Grant{Policy: policy}) || !owner && !allowed(g) || op != "" && op != p.Operation {
			return Denied
		}
		if owner && (c.State == "committed" || c.State == "rejected" || decision == "approve" && c.State != "awaiting_approval") {
			return &Problem{"change_finalized", "This proposal was already reviewed or applied. Refresh Agent access.", 0}
		}
		if !owner && (c.State == "committed" || op == "") {
			if c.State == "awaiting_approval" {
				c.Review = "/admin/#/agents?change=" + id
			}
			return nil
		}
		if c.State == "rejected" {
			return &Problem{"change_rejected", "Owner rejected this change", 0}
		}
		details := map[string]any{"projectId": p.ProjectID, "baseRevision": p.Revision, "fields": slices.Sorted(maps.Keys(p.Diff)), "decision": decision}
		switch {
		case decision == "reject":
			c.State = "rejected"
		case owner && p.Action != "rotate-server":
			c.State = "ready"
		case !owner && (c.State != "ready" || p.Action == "rotate-server"):
			return &Problem{"approval_required", "Review this proposal in Agent access", 0}
		default:
			result, err := apply(ctx, tx, p)
			if err != nil {
				return err
			}
			secret = result.Secret
			c.State = "committed"
			c.Receipt = &Receipt{p.ProjectID, result.Revision, result.PublicKey != "", result.HasServerKey, slices.Sorted(maps.Keys(p.Diff))}
			details["revision"] = result.Revision
		}
		details["result"] = c.State
		if _, err := tx.Exec(ctx, auditSQL, requestID, c.GrantID, p.Operation, details); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE agent_changes SET state=$1,receipt=$2,
   expires_at=CASE WHEN $1='committed' THEN now()+interval '24 hours' ELSE expires_at END
   WHERE id=$3 AND expires_at>clock_timestamp() RETURNING expires_at`, c.State, c.Receipt, id).Scan(&c.Expires)
	})
	if err != nil {
		return Change{}, "", err
	}
	return c, secret, nil
}

func apply(ctx context.Context, tx pgx.Tx, p Plan) (projects.Result, error) {
	project := contracts.Project{Settings: contracts.Settings{ID: p.ProjectID}, Revision: p.Revision}
	if p.Operation != "create" {
		var rev int64
		err := tx.QueryRow(ctx, "SELECT settings,revision FROM projects WHERE id=$1 FOR UPDATE", p.ProjectID).Scan(&project.Settings, &rev)
		if err != nil {
			return projects.Result{}, err
		}
		if rev != p.Revision {
			return projects.Result{}, conflict(rev)
		}
	}
	if p.Action == "" {
		m := map[string]any{}
		if p.Operation != "create" {
			m = fields(project.Settings)
		}
		for k, d := range p.Diff {
			if d.After == nil {
				delete(m, k)
			} else {
				m[k] = d.After
			}
		}
		definition, err := settings(m)
		if err != nil || definition.ID != p.ProjectID {
			return projects.Result{}, invalid
		}
		project.Settings = definition
	}
	result, err := projects.Save(ctx, tx, project, p.Action)
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.Result{}, &Problem{"project_id_taken", "Choose a different project ID", 0}
	}
	return result, err
}
