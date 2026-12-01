//go:build dev

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// app.rs a_development_build_never_defaults_to_the_real_data_folder_or_keychain
func TestADevelopmentBuildNeverDefaultsToTheRealDataFolderOrKeychain(t *testing.T) {
	o, rest := parseOptions([]string{"scriobh://open/import"})
	if !strings.HasPrefix(o.DataDir, os.TempDir()) {
		t.Fatalf("the data folder defaults to %q", o.DataDir)
	}
	if o.KeychainService != "" {
		t.Fatalf("the keychain service defaults to %q", o.KeychainService)
	}
	if strings.Join(rest, " ") != "scriobh://open/import" {
		t.Fatalf("rest %v", rest)
	}
	o, rest = parseOptions([]string{"--data-dir", "/tmp/x", "--sidecar", "/tmp/s", "book.epub"})
	if o.DataDir != filepath.FromSlash("/tmp/x") || o.Sidecar != "/tmp/s" || strings.Join(rest, " ") != "book.epub" {
		t.Fatalf("%+v %v", o, rest)
	}
	o, _ = parseOptions([]string{"--keychain-service", "scriobh-test", "--auto-dialogs", "/tmp/a", "--press-restart", "--press-quit", "--close-window", "--note-url", "--note-windows", "--go", "/settings", "--no-netlock", "--update-now", "--update-restart", "--restart-now"})
	if o.KeychainService != "scriobh-test" || o.AutoDialogs != "/tmp/a" || !o.PressRestart || !o.PressQuit || !o.CloseWindow || !o.NoteURL || !o.NoteWindows || o.GoTo != "/settings" || !o.NoNetLock || !o.Update.CheckNow || !o.Update.RestartWhenReady || !o.Update.RestartNow {
		t.Fatalf("%+v", o)
	}
	// A switch at the end with no value takes nothing and swallows nothing.
	o, rest = parseOptions([]string{"book.md", "--data-dir"})
	if !strings.HasPrefix(o.DataDir, os.TempDir()) || strings.Join(rest, " ") != "book.md" {
		t.Fatalf("%+v %v", o, rest)
	}
	if uniqueID == "app.scriobh" {
		t.Fatal("a development build shares the installed app's single-instance name")
	}
	if !devBuild {
		t.Fatal("devBuild is false in a development build")
	}
}
