package datadir

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/crueber/scriobh/internal/config"
)

func env(pairs ...string) Lookup {
	return func(k string) (string, bool) {
		for i := 0; i+1 < len(pairs); i += 2 {
			if pairs[i] == k {
				return pairs[i+1], true
			}
		}
		return "", false
	}
}

func dataDir(t *testing.T, goos string, l Lookup) string {
	t.Helper()
	d, ok := DefaultDataDir(goos, l)
	if !ok {
		t.Fatalf("%s: no data directory", goos)
	}
	return d
}

func none(t *testing.T, goos string, l Lookup) {
	t.Helper()
	if d, ok := DefaultDataDir(goos, l); ok {
		t.Errorf("%s: %q", goos, d)
	}
}

// The Rust tests run each platform's rule on that platform only; the rule takes the platform as a parameter here, so
// the macOS and Linux ones run on any host whose paths use /.
func TestMacOSLocation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the expected path is written with /")
	}
	if d := dataDir(t, "darwin", env("HOME", "/Users/a")); d != "/Users/a/Library/Application Support/Scriobh" {
		t.Error(d)
	}
	none(t, "darwin", env())
	none(t, "darwin", env("HOME", "relative"))
}

func TestLinuxLocation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the expected path is written with /")
	}
	if d := dataDir(t, "linux", env("HOME", "/home/a")); d != "/home/a/.local/share/scriobh" {
		t.Error(d)
	}
	if d := dataDir(t, "linux", env("HOME", "/home/a", "XDG_DATA_HOME", "/data")); d != "/data/scriobh" {
		t.Error(d)
	}
	// A relative XDG_DATA_HOME is invalid by the specification and is ignored.
	if d := dataDir(t, "linux", env("HOME", "/home/a", "XDG_DATA_HOME", "rel")); d != "/home/a/.local/share/scriobh" {
		t.Error(d)
	}
	none(t, "linux", env())
}

func TestWindowsLocation(t *testing.T) {
	appData := `C:\Users\a\AppData\Roaming`
	d := dataDir(t, "windows", env("APPDATA", appData))
	want := filepath.Join(appData, "Scriobh") // C:\Users\a\AppData\Roaming\Scriobh on Windows
	if runtime.GOOS == "windows" {
		want = `C:\Users\a\AppData\Roaming\Scriobh`
	}
	if d != want {
		t.Errorf("%q, want %q", d, want)
	}
	none(t, "windows", env())
	none(t, "windows", env("APPDATA", `relative\dir`))
}

// The shell's answer is the server's wherever the server's is an absolute path: the two read the same variables.
func TestTheShellAndTheServerAgreeOnTheDataDirectory(t *testing.T) {
	cases := []struct {
		goos string
		l    Lookup
	}{
		{"darwin", env("HOME", "/Users/a")},
		{"linux", env("HOME", "/home/a")},
		{"linux", env("HOME", "/home/a", "XDG_DATA_HOME", "/x")},
		{"linux", env("XDG_DATA_HOME", "/x")},
		{"freebsd", env("HOME", "/home/b")},
		{"windows", env("APPDATA", `D:\Profiles\b`)},
	}
	for _, c := range cases {
		server, err := config.DesktopDataDir(c.goos, c.l)
		shell, ok := DefaultDataDir(c.goos, c.l)
		if err != nil || !ok || server != shell {
			t.Errorf("%s: server %q (%v), shell %q (%v)", c.goos, server, err, shell, ok)
		}
	}
}

func TestStateIsReadFromTwoFileNames(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if s := StateOf(dir); s != Fresh {
		t.Fatal(s)
	}
	os.MkdirAll(dir, 0o755)
	if s := StateOf(dir); s != Fresh {
		t.Fatal(s)
	}
	os.WriteFile(filepath.Join(dir, "scriobh.db"), nil, 0o644)
	if s := StateOf(dir); s != DataWithoutKeyFile {
		t.Fatal(s)
	}
	os.WriteFile(filepath.Join(dir, "secret.key"), nil, 0o644)
	if s := StateOf(dir); s != HasKeyFile {
		t.Fatal(s)
	}
}

// Review. A check that answers "not there" for "could not look" reports a folder that cannot be read as a first run,
// and a first run is when the shell makes a new key and puts it in the keychain.
func TestADataFolderThatCannotBeReadIsNotAFirstRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions (the Rust test is cfg(unix))")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	dir := filepath.Join(t.TempDir(), "data")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "scriobh.db"), []byte("x"), 0o644)
	os.Chmod(dir, 0)
	got := StateOf(dir)
	os.Chmod(dir, 0o700)
	if got != Unreadable {
		t.Errorf("an unreadable folder holding a database was called %v", got)
	}
}

// own_dir in app.rs has no Rust test: each platform's folder, where Tauri put it for app.scriobh (dirs 7 and Tauri
// 2.12's app_config_dir, app_local_data_dir and app_cache_dir).
func TestTheShellsOwnFolderIsWhereTheTauriShellKeptIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the expected paths are written with /")
	}
	homeA := func() (string, bool) { return "/home/a", true }
	noLocal := func() (string, bool) { return "", false }
	for _, c := range []struct {
		f     Folders
		cache bool
		want  string
	}{
		{Folders{"darwin", env(), homeA, noLocal}, false, "/home/a/Library/Application Support/app.scriobh"},
		{Folders{"darwin", env(), homeA, noLocal}, true, "/home/a/Library/Caches/app.scriobh"},
		{Folders{"linux", env(), homeA, noLocal}, false, "/home/a/.config/app.scriobh"},
		{Folders{"linux", env(), homeA, noLocal}, true, "/home/a/.cache/app.scriobh"},
		{Folders{"linux", env("XDG_CONFIG_HOME", "/c", "XDG_CACHE_HOME", "/k"), homeA, noLocal}, false, "/c/app.scriobh"},
		{Folders{"linux", env("XDG_CONFIG_HOME", "/c", "XDG_CACHE_HOME", "/k"), homeA, noLocal}, true, "/k/app.scriobh"},
		{Folders{"linux", env("XDG_CONFIG_HOME", "rel"), homeA, noLocal}, false, "/home/a/.config/app.scriobh"},
		{Folders{"windows", env("APPDATA", "/roaming"), homeA, func() (string, bool) { return "/local", true }}, false, "/local/app.scriobh"},
		{Folders{"windows", env(), homeA, func() (string, bool) { return "/local", true }}, true, "/local/app.scriobh"},
	} {
		got, ok := OwnDir(c.f, c.cache)
		if !ok || got != c.want {
			t.Errorf("%s cache=%v: %q, want %q", c.f.GOOS, c.cache, got, c.want)
		}
	}
	if _, ok := OwnDir(Folders{"windows", env(), homeA, noLocal}, false); ok {
		t.Error("no known folder, no folder")
	}
}

// The webview's folder on Linux, where the released Tauri 2.6.1 AppImage kept its website data and cookies (seen on
// Ubuntu 22.04: ~/.local/share/app.scriobh), and none elsewhere.
func TestTheWebviewsFolderOnLinuxIsWhereTheTauriShellKeptIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the expected paths are written with /")
	}
	homeA := func() (string, bool) { return "/home/a", true }
	noHome := func() (string, bool) { return "", false }
	noLocal := func() (string, bool) { return "", false }
	for _, c := range []struct {
		f    Folders
		want string
	}{
		{Folders{"linux", env(), homeA, noLocal}, "/home/a/.local/share/app.scriobh"},
		{Folders{"linux", env("XDG_DATA_HOME", "/d"), homeA, noLocal}, "/d/app.scriobh"},
		{Folders{"linux", env("XDG_DATA_HOME", "rel"), homeA, noLocal}, "/home/a/.local/share/app.scriobh"},
		{Folders{"linux", env("XDG_DATA_HOME", "/d"), noHome, noLocal}, "/d/app.scriobh"},
	} {
		if got, ok := WebviewDir(c.f); !ok || got != c.want {
			t.Errorf("%v: %q, want %q", c.f.Lookup, got, c.want)
		}
	}
	for _, f := range []Folders{{"linux", env(), noHome, noLocal}, {"darwin", env(), homeA, noLocal}, {"windows", env(), homeA, noLocal}} {
		if d, ok := WebviewDir(f); ok {
			t.Errorf("%s: %q, want none", f.GOOS, d)
		}
	}
}

// tell_once in app.rs: an empty marker file remembers that a notice was said.
func TestANoticeIsSaidOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "config")
	if !TellOnce(dir, "notice-key-missing") {
		t.Fatal("the first time is said")
	}
	if TellOnce(dir, "notice-key-missing") {
		t.Fatal("the second is not")
	}
	if !TellOnce(dir, "notice-keychain-unavailable") {
		t.Fatal("another notice is its own")
	}
	if fi, err := os.Stat(filepath.Join(dir, "notice-key-missing")); err != nil || fi.Size() != 0 {
		t.Fatalf("%v %v", fi, err)
	}
	if d := DevOwnDir(true); filepath.Base(d) != "cache" || filepath.Dir(filepath.Dir(d)) != filepath.Clean(os.TempDir()) {
		t.Error(d)
	}
}
