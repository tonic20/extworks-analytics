package mcpserver

import (
	"crypto/sha256"
	"errors"
	"sync"
	"testing"

	"github.com/tonic20/extworks-analytics/contracts"
	"github.com/tonic20/extworks-analytics/internal/access"
	"github.com/tonic20/extworks-analytics/internal/testdb"
)

func TestConcurrentApplyAndConflicts(t *testing.T) {
	s := setup(t)
	ctx := t.Context()
	g := s.grant
	in := access.Preview{Operation: "update", ProjectID: "sample-board", Revision: 1, Set: object{"name": "Renamed", "featureEvents": []string{}}}
	stage := func() string {
		c, err := s.Preview(ctx, g, in)
		must(t, err)
		return c.ID
	}
	apply := func(id string) (access.Change, error) {
		return s.AgentChange(ctx, g, id, "update", "test")
	}
	id, stale := stage(), stage()
	other, _, err := s.Issue(ctx, g.Policy)
	must(t, err)
	if _, err = s.AgentChange(ctx, other, id, "update", "other"); err == nil {
		t.Fatal("cross-grant change")
	}
	if _, err = s.AgentChange(ctx, g, id, "key", "wrong"); err == nil {
		t.Fatal("wrong operation")
	}
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			c, err := apply(id)
			if err != nil || c.Receipt == nil || c.Receipt.Revision != 2 {
				t.Error(c, err)
			}
		})
	}
	group.Wait()
	if _, _, err = s.Review(ctx, id, "reject", "stale"); err == nil {
		t.Fatal("reported a committed change as rejected")
	}
	var problem *access.Problem
	if _, err = apply(stale); !errors.As(err, &problem) || problem.Code != "revision_conflict" || problem.Revision != 2 {
		t.Fatal(err)
	}
	in.Revision = 2
	in.Set = object{}
	in.Unset = []string{"featureEvents"}
	id = stage()
	_, err = s.Pool.Exec(ctx, `ALTER TABLE agent_audit ADD CONSTRAINT fail_test CHECK (operation!='update') NOT VALID`)
	must(t, err)
	if _, err = apply(id); err == nil {
		t.Fatal("missing audit rollback")
	}
	p, err := contracts.Lookup(ctx, s.Pool, in.ProjectID, false)
	must(t, err)
	if p.Revision != 2 || p.FeatureEvents == nil {
		t.Fatal("mutation not rolled back")
	}
	_, err = s.Pool.Exec(ctx, "ALTER TABLE agent_audit DROP CONSTRAINT fail_test")
	must(t, err)
	_, err = apply(id)
	must(t, err)
	p, err = contracts.Lookup(ctx, s.Pool, in.ProjectID, false)
	must(t, err)
	if p.FeatureEvents != nil || p.Revision != 3 {
		t.Fatal("automatic features not restored")
	}
	in.Revision = 3
	in.Set = object{"enabled": false}
	in.Unset = nil
	id = stage()
	_, _, err = s.Review(ctx, id, "reject", "test")
	must(t, err)
	if _, err = apply(id); !errors.As(err, &problem) || problem.Code != "change_rejected" {
		t.Fatal(err)
	}
	id = stage()
	_, err = s.Pool.Exec(ctx, "UPDATE agent_changes SET expires_at=now() WHERE id=$1", id)
	must(t, err)
	if _, err = apply(id); !errors.As(err, &problem) || problem.Code != "change_expired" {
		t.Fatal(err)
	}
	id = stage()
	must(t, s.Revoke(ctx, g.ID))
	if _, err = apply(id); err == nil {
		t.Fatal("applied after revocation")
	}
}

func TestValidationAndIsolation(t *testing.T) {
	s := setup(t)
	p := testdb.Projects["sample-board"]
	p.Enabled = false
	proposal := data(s.call("preview_project", object{"operation": "create", "settings": p}, ""))
	s.call("create_project", object{"changeId": proposal["changeId"]}, "project_id_taken")
	for _, set := range []object{{"id": "another"}, {"enabled": nil}, {"publicKey": "attempt"}, {"unknown": true}, {"events": object{"task_opened": object{"required": "bad"}}}} {
		s.call("preview_project", object{"operation": "update", "expectedRevision": 1, "projectId": p.ID, "set": set}, "invalid_filter")
	}
	a := object{"limit": 1}
	v := s.call("list_projects", a, "")
	a["cursor"] = cursor(v)
	if a["cursor"] == nil {
		t.Fatal("missing cursor")
	}
	s.call("list_projects", a, "")
	ctx := t.Context()
	_, token, err := s.Issue(ctx, access.Policy{Name: "Reader", All: true, Scopes: []string{"projects:read", "data:read"}})
	must(t, err)
	s.token = token
	s.call("list_projects", a, "invalid_cursor")
	s.call("query_data", object{"includeInstallationId": true}, "forbidden")
	s.Owner = sha256.Sum256([]byte("rotated"))
	s.send("{}", 401)
}
