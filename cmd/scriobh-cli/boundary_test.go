package main

import (
	"os/exec"
	"strings"
	"testing"
)

const module = "github.com/crueber/scriobh"

// TestImportBoundary lists everything scriobh-cli links and fails if it reaches
// the server, its configuration, the database, the op packages or any third-party module. The
// slim CLI is what ships to an agent's machine; it must stay a thin HTTP
// client whatever the server grows.
func TestImportBoundary(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go toolchain on PATH")
	}
	out, err := exec.Command(goBin, "list", "-deps", "-f", "{{.ImportPath}}", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var internal []string
	for _, p := range strings.Fields(string(out)) {
		switch {
		case p == module+"/cmd/scriobh-cli":
		case strings.HasPrefix(p, module+"/"):
			internal = append(internal, strings.TrimPrefix(p, module+"/"))
		case strings.Contains(strings.SplitN(p, "/", 2)[0], "."):
			t.Errorf("scriobh-cli links the third-party package %s", p)
		}
	}
	// internal/desktopsock is the one other package: where a desktop instance keeps its data and its socket, which
	// the CLI needs to find a running desktop instance. It links nothing of this module and, like everything here, no
	// third-party package (the check above).
	allowed := map[string]bool{"internal/cli": true, "internal/desktopsock": true}
	for _, p := range internal {
		if !allowed[p] {
			t.Errorf("scriobh-cli may import only internal/cli and internal/desktopsock of this module, and it links %s", p)
		}
	}
	if len(internal) == 0 || !allowed["internal/cli"] {
		t.Error("scriobh-cli does not link internal/cli")
	}
	for _, p := range strings.Fields(string(out)) {
		for _, banned := range []string{"/internal/server", "/internal/db", "/internal/ops", "/internal/domain", "/internal/registry", "/internal/auth", "/internal/config", "database/sql", "modernc.org", "net/http/httptest"} {
			if strings.Contains(p, banned) {
				t.Errorf("scriobh-cli links %s", p)
			}
		}
	}
}
