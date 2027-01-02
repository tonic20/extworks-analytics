package mcpserver

import (
	"context"
	"encoding/json"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tonic20/extworks-analytics/internal/access"
)

type catalogTool struct {
	*mcp.Tool
	Scopes            []string            `json:"scopes,omitempty"`
	ScopesByOperation map[string][]string `json:"scopesByOperation,omitempty"`
	ExtraScopes       map[string]string   `json:"extraScopes,omitempty"`
	Example           example             `json:"example"`
}

// Catalog runs discovery against the same registrations as /mcp. The local
// server has no credentials, database or HTTP listener. It never calls a tool.
func Catalog() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := &server{schemas: mcp.NewSchemaCache()}
	srv := s.tools(access.Grant{Policy: access.Policy{All: true, Scopes: access.Scopes}})
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = ss.Close() }()
	client := mcp.NewClient(&mcp.Implementation{Name: "docs", Version: "1"}, nil)
	session, err := client.Connect(ctx, ct, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()

	var tools []catalogTool
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		item := catalogTool{Tool: tool, Scopes: permissions(tool.Name, ""), Example: examples[tool.Name]}
		if tool.Name == "query_data" {
			item.ExtraScopes = map[string]string{"includeInstallationId": identifierScope}
		}
		if tool.Name == "preview_project" || tool.Name == "get_change" {
			item.ScopesByOperation = make(map[string][]string)
			for _, op := range commands {
				item.ScopesByOperation[op] = access.Required(op)
			}
		}
		tools = append(tools, item)
	}
	info := session.InitializeResult()
	return json.MarshalIndent(object{
		"serverInfo": info.ServerInfo, "protocolVersion": info.ProtocolVersion,
		"instructions": info.Instructions, "tools": tools,
	}, "", "  ")
}

// Only the examples are curated. Data excerpts illustrate the tool-specific
// payload inside the shared structuredContent envelope.
type example struct {
	Arguments any `json:"arguments"`
	Data      any `json:"data"`
}

var examples = map[string]example{
	"list_projects": {
		listInput{Limit: 10},
		[]object{{"id": "sample-board", "name": "Sample Board", "enabled": true, "revision": 3}},
	},
	"get_project": {
		projectInput{ID: "sample-board"},
		object{"revision": 3, "settings": object{"id": "sample-board", "steps": []string{"started", "completed"}}, "hasPublicKey": true},
	},
	"get_sdk_config": {
		projectInput{ID: "sample-board"},
		object{
			"collectorUrl": "https://api.example.org/v1/events", "enabled": true, "revision": 3,
			"config": object{
				"projectId": "sample-board", "key": "pk_example", "origins": []string{"https://app.example.org"},
				"webRetention": false, "events": object{"started": object{}, "completed": object{}},
			},
		},
	},
	"get_report": {
		reportInput{Selection: Selection{ProjectID: "sample-board", Days: 7}, Kind: "overview"},
		object{"totals": object{"attempts": 40, "goals": 32, "errors": 2, "pending": 0, "denominator": 40, "goalPercent": 80, "errorPercent": 5}},
	},
	"list_journeys": {
		journeyInput{Selection: Selection{ProjectID: "sample-board", Days: 7, Limit: 5}, Status: "goal"},
		object{"total": 32, "rows": []object{{"id": "ea4a01f4-03ee-4bc4-8420-64c5343e79f7", "status": "Reached goal", "stage": 2}}},
	},
	"query_data": {
		object{"projectId": "sample-board", "dataset": "events", "from": "2026-01-01T00:00:00Z", "until": "2026-01-08T00:00:00Z", "mode": "count", "groupBy": []string{"name"}},
		object{"rows": []object{{"name": "started", "count": 40}, {"name": "completed", "count": 32}}},
	},
	"preview_project": {
		access.Preview{Operation: "update", ProjectID: "sample-board", Revision: 3, Set: object{"name": "Team Board"}},
		object{"changeId": "sample-update", "state": "ready", "plan": object{"diff": object{"name": access.Diff{Before: "Sample Board", After: "Team Board"}}}},
	},
	"get_change": {
		changeInput{ID: "sample-update"},
		object{"changeId": "sample-update", "state": "committed", "receipt": object{"revision": 4, "projectId": "sample-board"}},
	},
	"create_project": {
		changeInput{ID: "sample-create"},
		object{"projectId": "sample-board", "revision": 1, "hasPublicKey": true},
	},
	"update_project": {
		changeInput{ID: "sample-update"},
		object{"projectId": "sample-board", "revision": 4, "changedFields": []string{"name"}},
	},
	"change_project_key": {
		changeInput{ID: "sample-key"},
		object{"projectId": "sample-board", "revision": 5, "hasPublicKey": true, "changedFields": []string{"key"}},
	},
}
