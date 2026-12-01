package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/crueber/scriobh/internal/imports"
)

// testRuntimeDir is a short folder of this test process's own (mode 0700), given to every desktop server the tests
// start as XDG_RUNTIME_DIR on Linux and the BSDs, the way a desktop session has one. A test's data folder under its
// temporary directory can make the socket's path longer than the system allows, and the server then puts the socket
// in this folder; without one it refuses to start (a CI container sets no XDG_RUNTIME_DIR). Empty on macOS and
// Windows, which have a per-user folder of their own.
var testRuntimeDir string

// This test binary is its own PDF reader: the importer starts it again with the argument pdf-extract.
func TestMain(m *testing.M) {
	imports.MaybeRunPDFChild()
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		d, err := os.MkdirTemp("", "srun")
		if err != nil {
			fmt.Fprintln(os.Stderr, "a runtime folder for the desktop tests:", err)
			os.Exit(1)
		}
		if err := os.Chmod(d, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, "a runtime folder for the desktop tests:", err)
			os.Exit(1)
		}
		testRuntimeDir = d
	}
	code := m.Run()
	if testRuntimeDir != "" {
		_ = os.RemoveAll(testRuntimeDir)
	}
	os.Exit(code)
}
