package mcpserver

import (
	"encoding/json"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCatalog(t *testing.T) {
	b, err := Catalog()
	must(t, err)
	var doc struct {
		ServerInfo      *mcp.Implementation
		ProtocolVersion string
		Tools           []catalogTool
	}
	must(t, json.Unmarshal(b, &doc))
	if doc.ServerInfo == nil || doc.ServerInfo.Name != "extworks-analytics" || doc.ProtocolVersion == "" || len(doc.Tools) != len(examples) {
		t.Fatalf("unexpected server info or tool count: %+v %s %d", doc.ServerInfo, doc.ProtocolVersion, len(doc.Tools))
	}
	for _, tool := range doc.Tools {
		t.Run(tool.Name, func(t *testing.T) {
			if tool.Description == "" || tool.Annotations == nil || tool.OutputSchema == nil || tool.Example.Data == nil {
				t.Fatal("incomplete tool documentation")
			}
			if len(tool.Scopes) == 0 && len(tool.ScopesByOperation) != len(commands) {
				t.Fatal("missing scope requirements")
			}
			b, err := json.Marshal(tool.InputSchema)
			must(t, err)
			var schema jsonschema.Schema
			must(t, json.Unmarshal(b, &schema))
			resolved, err := schema.Resolve(nil)
			must(t, err)
			must(t, resolved.Validate(tool.Example.Arguments))
		})
	}
}
