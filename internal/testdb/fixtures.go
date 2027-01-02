package testdb

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tonic20/extworks-analytics/contracts"
)

var Projects = map[string]contracts.Settings{
	"sample-board": {
		ID: "sample-board", Name: "Sample Board", Enabled: true,
		Channels: []string{"extension", "web", "event"}, Origins: []string{"https://site.test"},
		Steps: []string{"task_opened", "task_edited", "task_saved"}, Error: "task_failed", Stop: "task_closed",
		Events: map[string]contracts.Property{
			"task_opened":      {Key: "mode", Values: []string{"simple", "pro"}},
			"task_edited":      {},
			"task_saved":       {},
			"task_failed":      {},
			"task_closed":      {},
			"reminder_enabled": {},
		},
	},
	"sample-editor": {
		ID: "sample-editor", Name: "Sample Editor", Enabled: true,
		Channels: []string{"extension", "event"}, Origins: []string{"https://example.test"},
		Steps: []string{"document_opened", "document_ready", "edit_started", "edit_saved"}, Error: "edit_failed", Dimension: "theme_selected",
		Events: map[string]contracts.Property{
			"document_opened":       {Key: "input", Values: []string{"tab", "file", "demo"}, Required: true},
			"document_ready":        {},
			"edit_started":          {},
			"edit_saved":            {},
			"edit_failed":           {},
			"theme_selected":        {Key: "theme", Values: []string{"blue", "green", "red"}, Required: true},
			"file_export_requested": {Source: "file"},
			"changes_compared":      {},
		},
	},
	"sample-store": {
		ID: "sample-store", Name: "Sample Store", Enabled: true,
		Channels: []string{"web"}, Origins: []string{"https://store.test"}, WebRetention: true,
		Steps: []string{"checkout_started", "order_reviewed", "order_placed"}, Error: "checkout_failed",
		Events: map[string]contracts.Property{
			"checkout_started": {},
			"order_reviewed":   {},
			"order_placed":     {},
			"checkout_failed":  {},
		},
	},
}

// Seed is only called from tests. Production migrations create an empty catalog.
func Seed(t *testing.T, p *pgxpool.Pool, origins ...string) {
	t.Helper()
	for _, cfg := range Projects {
		if len(origins) > 0 {
			cfg.Origins = origins
		}
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Exec(t.Context(), "INSERT INTO projects(id,settings,public_key) VALUES($1,$2,$3)", cfg.ID, cfg, "pk_"+cfg.ID); err != nil {
			t.Fatal(err)
		}
	}
}
