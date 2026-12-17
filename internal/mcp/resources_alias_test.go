package mcp_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/mcp"
)

// C15: scriobh://compendium/ URIs must be accepted as an alias for scriobh://canon/
// when reading MCP resources, while still enforcing ID validation.
func TestCompendiumResourceURIAlias(t *testing.T) {
	inv := &fakeInvoker{resp: func(r mcp.Request) mcp.Response {
		switch r.Op {
		case "entity.list":
			return mcp.Response{
				Status:      200,
				ContentType: "application/json",
				Body:        []byte(`{"items":[{"id":"ent_1","kind":"character","name":"Ada"}],"total":1}`),
			}
		case "entity.get":
			return mcp.Response{
				Status:      200,
				ContentType: "application/json",
				Body:        []byte(`{"item":{"id":"ent_1","kind":"character","name":"Ada","canon_id":"cmp_1"}}`),
			}
		default:
			return mcp.Response{Status: 404, ContentType: "application/json", Body: []byte(`{"error":{"code":"not_found"}}`)}
		}
	}}
	s := newTestServer(t, inv, nil)

	read := func(uri string) (int, map[string]any, []byte) {
		b, _ := json.Marshal(uri)
		return send(t, s, writeKey, `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":`+string(b)+`}}`, nil)
	}

	// Alias for canon entities list.
	st, m, raw := read("scriobh://compendium/cmp_1/entities")
	if st != 200 || m["error"] != nil || !strings.Contains(string(raw), "Ada") {
		t.Fatalf("scriobh://compendium/cmp_1/entities failed: st=%d raw=%s", st, raw)
	}
	if got := inv.last(); got.Op != "entity.list" || got.Path != "/api/v1/canons/cmp_1/entities" {
		t.Errorf("unexpected invoker call for entities alias: %+v", got)
	}

	// Alias for single canon entity.
	st, m, raw = read("scriobh://compendium/cmp_1/entity/ent_1")
	if st != 200 || m["error"] != nil || !strings.Contains(string(raw), "# Ada") {
		t.Fatalf("scriobh://compendium/cmp_1/entity/ent_1 failed: st=%d raw=%s", st, raw)
	}
	if got := inv.last(); got.Op != "entity.get" || got.Path != "/api/v1/entities/ent_1" {
		t.Errorf("unexpected invoker call for entity alias: %+v", got)
	}

	// Path traversal via the legacy prefix is still rejected before invoking anything.
	before := inv.saw.Load()
	_, m, _ = read("scriobh://compendium/../etc/passwd/entities")
	if m["error"] == nil {
		t.Errorf("traversal via compendium alias was not rejected: %v", m)
	}
	if inv.saw.Load() != before {
		t.Errorf("traversal via compendium alias reached invoker")
	}
}
