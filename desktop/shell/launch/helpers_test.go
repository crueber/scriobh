package launch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// bin holds the programs the tests build: the stand-in and the production server.
var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "scriobh-shell-launch-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// repoRoot is the repository's top: this package is desktop/shell/launch.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "cmd", "scriobh")); err != nil {
		t.Fatalf("the repository's root is not at %s: %v", root, err)
	}
	return root
}

func readFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func goTool() string {
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	return filepath.Join(runtime.GOROOT(), "bin", exe("go"))
}

type built struct {
	once sync.Once
	path string
	err  error
}

var standinBin, realBin built

// standin builds desktop/testdata/standin once, from the repository's root module. A build that fails fails the
// test: it is never skipped.
func standin(t *testing.T) string {
	t.Helper()
	standinBin.once.Do(func() {
		out := filepath.Join(bin, exe("standin"))
		cmd := exec.Command(goTool(), "build", "-o", out, "./desktop/testdata/standin")
		cmd.Dir = repoRoot(t)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if b, err := cmd.CombinedOutput(); err != nil {
			standinBin.err = fmt.Errorf("the stand-in server could not be built: %v\n%s", err, b)
			return
		}
		standinBin.path = out
	})
	if standinBin.err != nil {
		t.Fatal(standinBin.err)
	}
	return standinBin.path
}

// realServer is the production server, built from this tree the way desktop/scripts/sidecar.sh builds it (no cgo,
// -trimpath, -tags prod, -s -w), once. SCRIOBH_REAL_SERVER may name one built already, as desktop/scripts/test.sh
// does for the Rust tests; it must then be there. A missing or unbuildable server fails the test: these tests never
// skip.
func realServer(t *testing.T) string {
	t.Helper()
	realBin.once.Do(func() {
		if p := os.Getenv("SCRIOBH_REAL_SERVER"); p != "" {
			if fi, err := os.Stat(p); err != nil || fi.IsDir() {
				realBin.err = fmt.Errorf("SCRIOBH_REAL_SERVER names %s, which is not a file: %v", p, err)
				return
			}
			realBin.path = p
			return
		}
		out := filepath.Join(bin, exe("scriobh-desktop-server"))
		began := time.Now()
		cmd := exec.Command(goTool(), "build", "-trimpath", "-tags", "prod", "-ldflags", "-s -w -X main.version=shell-test", "-o", out, "./cmd/scriobh")
		cmd.Dir = repoRoot(t)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if b, err := cmd.CombinedOutput(); err != nil {
			realBin.err = fmt.Errorf("the production server could not be built: %v\n%s", err, b)
			return
		}
		fmt.Fprintf(os.Stderr, "built the production server in %s\n", time.Since(began).Round(time.Second))
		realBin.path = out
	})
	if realBin.err != nil {
		t.Fatal(realBin.err)
	}
	return realBin.path
}

// config is a launch of program with a fresh token, a data directory of the test's own (never the real one), and
// a stand-in mode when one is given.
func config(t *testing.T, program, mode string) (Config, string) {
	t.Helper()
	tok, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	cfg := NewConfig(program, tok)
	cfg.DataDir = filepath.Join(shortTemp(t), "data")
	cfg.StartupTimeout = 20 * time.Second
	if mode != "" {
		cfg.ExtraEnv = append(cfg.ExtraEnv, "STANDIN_MODE="+mode)
	}
	return cfg, tok
}

func status(response string) string {
	f := strings.SplitN(response, " ", 3)
	if len(f) < 2 {
		return ""
	}
	return f[1]
}

func mustSpawn(t *testing.T, cfg Config) *Running {
	t.Helper()
	r, err := Spawn(cfg)
	if err != nil {
		t.Fatalf("the server did not start: %v", err)
	}
	t.Cleanup(r.Close)
	// A long data folder's socket is in the person's own folder, named by the data folder: removed after the test.
	if d := filepath.Dir(r.Socket); strings.HasPrefix(filepath.Base(d), "scriobh-") {
		t.Cleanup(func() { os.RemoveAll(d) })
	}
	return r
}

func launchErr(t *testing.T, err error, want Kind) *Error {
	t.Helper()
	le, ok := err.(*Error)
	if !ok || le.Kind != want {
		t.Fatalf("expected kind %d, got %v", want, err)
	}
	return le
}

// shortTemp is a folder for a data folder whose socket fits the usual place (<data>/desktop/scriobh.sock): t.TempDir()
// carries the test's name and would put the socket in the per-user folder, outside the test's own.
func shortTemp(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "sd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}
