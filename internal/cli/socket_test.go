//go:build unix

package cli_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/cli"
	"github.com/crueber/scriobh/internal/desktopsock"
	"github.com/crueber/scriobh/internal/domain/keys"
	"github.com/crueber/scriobh/internal/ops"
	"github.com/crueber/scriobh/internal/server"
	"github.com/crueber/scriobh/internal/testutil"
)

// A desktop instance takes the command line and MCP on its socket only (docs/plans/DESKTOP-IPC.md, "Tests the build
// owes", 4): a "unix:" address, finding the instance with no address at all, the MCP bridge over the socket, the
// checks made before a key is sent, and the error for an address that is a desktop window's port.

// deskEnv is a desktop-mode server serving its socket in a data folder short enough for the usual place.
type deskEnv struct {
	t      *testing.T
	data   string
	sock   string
	key    string
	home   string
	config string
	cache  string
	seen   chan string
}

func newDeskEnv(t *testing.T) *deskEnv {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	data, err := os.MkdirTemp("", "cs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(data) })
	d := testutil.DB(t)
	cfg := testutil.Config(t, map[string]string{"SCRIOBH_DESKTOP": "1", "SCRIOBH_LAUNCH_TOKEN": strings.Repeat("ab", 32), "SCRIOBH_DATA_DIR": data,
		"SCRIOBH_BASE_URL": "", "SCRIOBH_OIDC_STUB": ""})
	s, err := server.New(server.Deps{Cfg: cfg, DB: d})
	if err != nil {
		t.Fatal(err)
	}
	ln, path, err := desktopsock.Listen(data)
	if err != nil {
		t.Fatal(err)
	}
	e := &deskEnv{t: t, data: data, sock: path, home: t.TempDir(), config: t.TempDir(), cache: t.TempDir(), seen: make(chan string, 256)}
	h := s.SocketHandler()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case e.seen <- r.Method + " " + r.URL.Path + " " + r.Host:
		default:
		}
		h.ServeHTTP(w, r)
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	uid := testutil.User(t, d, ops.RoleWriter, "writer@test.local")
	raw, err := s.Reg.CallJSON(context.Background(), ops.Principal{UserID: uid, Role: ops.RoleWriter}, "key.create", []byte(`{"name":"t","scope":"write"}`))
	if err != nil {
		t.Fatal(err)
	}
	e.key = raw.(keys.CreateOut).Secret
	return e
}

func (e *deskEnv) run(vars map[string]string, stdin string, args ...string) result {
	e.t.Helper()
	var out, errb bytes.Buffer
	all := map[string]string{"SCRIOBH_CONFIG_DIR": e.config, "SCRIOBH_CACHE_DIR": e.cache, "HOME": e.home, "SCRIOBH_API_KEY": e.key}
	for k, v := range vars {
		all[k] = v
	}
	rt := &cli.Runtime{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb, Getenv: func(k string) string { return all[k] },
		IsTTY: func(io.Writer) bool { return false }, Now: time.Now}
	code := cli.Main(rt, args)
	return result{code, out.String(), errb.String()}
}

func TestTheCLIOverADesktopSocket(t *testing.T) {
	e := newDeskEnv(t)
	// A "unix:" address.
	r := e.run(map[string]string{"SCRIOBH_URL": "unix:" + e.sock}, "", "project", "create", "--title", "By the socket", "--kind", "novel")
	if r.code != 0 {
		t.Fatalf("project create over unix:%s: %d\n%s%s", e.sock, r.code, r.stdout, r.stderr)
	}
	if got := <-e.seen; !strings.HasSuffix(got, " localhost") {
		t.Errorf("the request over the socket carried %q, want Host localhost", got)
	}
	// unix:///path too, and the flag.
	if r := e.run(nil, "", "--server", "unix://"+e.sock, "project", "get", "By the socket"); r.code != 0 {
		t.Errorf("--server unix://: %d %s", r.code, r.stderr)
	}
	// No address at all: the desktop instance is found through <data>/desktop/socket.
	r = e.run(map[string]string{"SCRIOBH_DATA_DIR": e.data}, "", "project", "get", "By the socket")
	if r.code != 0 || !strings.Contains(r.stdout, "By the socket") {
		t.Fatalf("with no address the desktop app was not found: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := e.run(map[string]string{"SCRIOBH_DATA_DIR": e.data}, "", "--json", "config"); !strings.Contains(r.stdout, `"desktop app"`) || !strings.Contains(r.stdout, "unix:"+e.sock) {
		t.Errorf("config show does not say the address is the desktop app's: %s", r.stdout)
	}
	// With nothing recorded and nothing configured, the old answer.
	if r := e.run(map[string]string{"SCRIOBH_DATA_DIR": t.TempDir()}, "", "project", "list"); r.code == 0 || !strings.Contains(r.stdout+r.stderr, "No server is configured") {
		t.Errorf("no address and no desktop app: %d %s", r.code, r.stderr)
	}
	// The MCP bridge over the socket.
	lines := strings.Join([]string{
		`{"jsonrpc":"2.0","id":"i","method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"l","method":"tools/list"}`,
	}, "\n") + "\n"
	r = e.run(map[string]string{"SCRIOBH_DATA_DIR": e.data}, lines, "mcp")
	if r.code != 0 || !strings.Contains(r.stdout, `"id":"i"`) || !strings.Contains(r.stdout, `"tools"`) {
		t.Errorf("the MCP bridge over the socket: %d\n%.400s\n%s", r.code, r.stdout, r.stderr)
	}
	found := false
	for len(e.seen) > 0 {
		if strings.HasPrefix(<-e.seen, "POST /mcp ") {
			found = true
		}
	}
	if !found {
		t.Error("the bridge's requests did not reach /mcp over the socket")
	}
}

// TestTheCLIChecksTheSocketBeforeSendingAKey: a socket in a folder others can write to is not used, and the key is not
// sent; a socket address that is not an absolute path is a usage error.
func TestTheCLIChecksTheSocketBeforeSendingAKey(t *testing.T) {
	e := newDeskEnv(t)
	dir := filepath.Dir(e.sock)
	os.Chmod(dir, 0o777)
	defer os.Chmod(dir, 0o700)
	for _, vars := range []map[string]string{{"SCRIOBH_URL": "unix:" + e.sock}, {"SCRIOBH_DATA_DIR": e.data}} {
		r := e.run(vars, "", "project", "list")
		if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "was not used, so the key was not sent") {
			t.Errorf("%v: a socket in a world-writable folder was used: %d %s %s", vars, r.code, r.stdout, r.stderr)
		}
		r = e.run(vars, "", "mcp")
		if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "was not used") {
			t.Errorf("%v: the MCP bridge used a socket in a world-writable folder: %d %s", vars, r.code, r.stderr)
		}
	}
	if len(e.seen) != 0 {
		t.Errorf("a request reached the server through a socket that was refused: %v", <-e.seen)
	}
	if r := e.run(map[string]string{"SCRIOBH_URL": "unix:relative/scriobh.sock"}, "", "project", "list"); r.code == 0 || !strings.Contains(r.stdout+r.stderr, "absolute path") {
		t.Errorf("a relative socket path: %d %s", r.code, r.stderr)
	}
}

// TestAnAddressThatIsADesktopWindowNamesTheSocket: a saved address that points at a desktop instance's window port
// (where the CLI used to talk to it) gets an error naming the socket, not a bare refusal from the port check.
func TestAnAddressThatIsADesktopWindowNamesTheSocket(t *testing.T) {
	e := newDeskEnv(t)
	if err := os.WriteFile(filepath.Join(e.data, "desktop", "port"), []byte("53124\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Saved by an earlier login.
	if err := os.WriteFile(filepath.Join(e.config, "config.json"), []byte(`{"server":"http://127.0.0.1:53124","key":"`+e.key+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"SCRIOBH_DATA_DIR": e.data, "SCRIOBH_API_KEY": ""}
	r := e.run(vars, "", "project", "list")
	if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "unix:"+e.sock) || !strings.Contains(r.stdout+r.stderr, "desktop Scríobh's window") {
		t.Errorf("an address that is a desktop window: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	r = e.run(vars, "", "mcp")
	if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "unix:"+e.sock) {
		t.Errorf("the MCP bridge with an address that is a desktop window: %d %s", r.code, r.stderr)
	}
	// Another loopback port is not the desktop app's, and is tried as before.
	if r := e.run(map[string]string{"SCRIOBH_DATA_DIR": e.data, "SCRIOBH_URL": "http://127.0.0.1:1"}, "", "project", "list"); strings.Contains(r.stdout+r.stderr, "desktop Scríobh's window") {
		t.Errorf("another loopback port was taken for the desktop window: %s", r.stderr)
	}
}
