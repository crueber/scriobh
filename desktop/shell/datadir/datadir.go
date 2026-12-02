// Package datadir knows the data directory's place on this system, by the same rule the server uses when it is
// started in desktop mode without one, and the shell's own folder for the little it keeps. The shell computes the
// data directory for two things only: to show the folder in the file manager, and to see whether a key file or a
// database is already there before it decides about the keychain. It never opens a file in it.
//
// A port of desktop/src-tauri/src/datadir.rs, with own_dir and the "said once" markers of app.rs.
package datadir

import (
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/crueber/scriobh/internal/config"
)

// State is what is already in the data directory, by the presence of two files.
type State int

const (
	// Fresh has no key file and no database: a first run.
	Fresh State = iota
	// HasKeyFile has secret.key: an install that keeps its key in the file.
	HasKeyFile
	// DataWithoutKeyFile has a database without a key file.
	DataWithoutKeyFile
	// Unreadable could not be looked at (permission, I/O). Not a first run: nothing may be decided from it.
	Unreadable
)

func (s State) String() string {
	return [...]string{"Fresh", "HasKeyFile", "DataWithoutKeyFile", "Unreadable"}[s]
}

// Lookup reads an environment variable.
type Lookup func(string) (string, bool)

// isAbs is filepath.IsAbs for goos's paths.
func isAbs(goos, p string) bool {
	if goos == "windows" {
		return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') ||
			strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")
	}
	return strings.HasPrefix(p, "/")
}

// DefaultDataDir is the server's rule (internal/config.DesktopDataDir): macOS ~/Library/Application Support/Scriobh,
// Linux ${XDG_DATA_HOME:-~/.local/share}/scriobh, Windows %AppData%\Scriobh. False when the variables it needs are
// not set, or when what they give is not an absolute path: then nothing can be said about what is already there.
func DefaultDataDir(goos string, lookup Lookup) (string, bool) {
	dir, err := config.DesktopDataDir(goos, lookup)
	if err != nil || !isAbs(goos, dir) {
		return "", false
	}
	return dir, true
}

// SystemDataDir is DefaultDataDir for this process.
func SystemDataDir() (string, bool) { return DefaultDataDir(runtime.GOOS, os.LookupEnv) }

// StateOf looks for the two files. A file that cannot be looked at is not taken for one that is not there: a folder
// that cannot be read would otherwise be a first run, and a first run is when the shell makes a new key.
func StateOf(dir string) State {
	switch exists(filepath.Join(dir, "secret.key")) {
	case yes:
		return HasKeyFile
	case unknown:
		return Unreadable
	}
	switch exists(filepath.Join(dir, "scriobh.db")) {
	case yes:
		return DataWithoutKeyFile
	case no:
		return Fresh
	}
	return Unreadable
}

type answer int

const (
	no answer = iota
	yes
	unknown
)

// exists is Rust's Path::try_exists: only "not found" is no.
func exists(p string) answer {
	_, err := os.Stat(p)
	switch {
	case err == nil:
		return yes
	case errors.Is(err, fs.ErrNotExist):
		return no
	}
	return unknown
}

// Identifier is the app's bundle identifier, which names its own folders.
const Identifier = "app.scriobh"

// Folders is what OwnDir needs from the system, so that each platform's rule can be tested on any.
type Folders struct {
	GOOS   string
	Lookup Lookup
	// Home is the home folder: HOME when it is not empty, else the password database (dirs-sys home_dir).
	Home func() (string, bool)
	// LocalAppData is Windows' FOLDERID_LocalAppData.
	LocalAppData func() (string, bool)
}

// System is this process's Folders.
func System() Folders {
	return Folders{GOOS: runtime.GOOS, Lookup: os.LookupEnv, Home: home, LocalAppData: localAppData}
}

func home() (string, bool) {
	if h, ok := os.LookupEnv("HOME"); ok && h != "" {
		return h, true
	}
	u, err := user.Current()
	if err != nil || u.HomeDir == "" {
		return "", false
	}
	return u.HomeDir, true
}

// OwnDir is the shell's own folder, where the Tauri shell kept it for the identifier app.scriobh, so that what was
// said once and the answer about updates carry over: the configuration folder for the markers (on Windows the local,
// not the roaming, profile: they belong to this computer, and a roaming profile would carry a "yes" to another one),
// or the cache folder for downloads on their way to where the person wants them.
//
//	macOS    config ~/Library/Application Support/app.scriobh   cache ~/Library/Caches/app.scriobh
//	Linux    config ${XDG_CONFIG_HOME:-~/.config}/app.scriobh   cache ${XDG_CACHE_HOME:-~/.cache}/app.scriobh
//	Windows  config and cache %LocalAppData%\app.scriobh (the known folder, not the variable)
func OwnDir(f Folders, cache bool) (string, bool) {
	join := func(base string, ok bool, parts ...string) (string, bool) {
		if !ok {
			return "", false
		}
		return filepath.Join(append([]string{base}, parts...)...), true
	}
	switch f.GOOS {
	case "darwin":
		h, ok := f.Home()
		if cache {
			return join(h, ok, "Library", "Caches", Identifier)
		}
		return join(h, ok, "Library", "Application Support", Identifier)
	case "windows":
		d, ok := f.LocalAppData()
		return join(d, ok, Identifier)
	}
	name, fallback := "XDG_CONFIG_HOME", ".config"
	if cache {
		name, fallback = "XDG_CACHE_HOME", ".cache"
	}
	if v, ok := f.Lookup(name); ok && isAbs(f.GOOS, v) {
		return filepath.Join(v, Identifier), true
	}
	h, ok := f.Home()
	return join(h, ok, fallback, Identifier)
}

// WebviewDir is where the Tauri shell's webview kept its website data on Linux (wry made WebKitGTK's data manager with
// the app's data folder as both its data and its cache folder, and its cookies in a text file named cookies there):
// ${XDG_DATA_HOME:-~/.local/share}/app.scriobh. Seen in the released 2.6.1 AppImage on Ubuntu 22.04. The Go shell keeps
// its webview's data there too, so what the pages kept (local drafts, the sign-in cookie) carries over the switch. False
// on other systems, where the webview's storage is set another way (macOS by the bundle identifier, Windows by
// WebviewUserDataPath).
func WebviewDir(f Folders) (string, bool) {
	if f.GOOS != "linux" {
		return "", false
	}
	if v, ok := f.Lookup("XDG_DATA_HOME"); ok && isAbs(f.GOOS, v) {
		return filepath.Join(v, Identifier), true
	}
	h, ok := f.Home()
	if !ok {
		return "", false
	}
	return filepath.Join(h, ".local", "share", Identifier), true
}

// DevWebviewDir is a development build's webview folder, beside its own folder in the temporary folder.
func DevWebviewDir() string {
	return filepath.Join(os.TempDir(), "scriobh-desktop-dev-shell", "webview")
}

// DevOwnDir is a development build's own folder: in the temporary folder, so that it leaves nothing in the places
// the installed app uses.
func DevOwnDir(cache bool) string {
	sub := "config"
	if cache {
		sub = "cache"
	}
	return filepath.Join(os.TempDir(), "scriobh-desktop-dev-shell", sub)
}

// TellOnce reports whether a notice named name should be shown now, and if so remembers that it was, with an empty
// marker file in dir. A marker that is there means it was said. When the folder cannot be written the notice is
// shown anyway (as app.rs does: the marker is best effort, the notice is not).
func TellOnce(dir, name string) bool {
	if dir == "" {
		return true
	}
	marker := filepath.Join(dir, name)
	if _, err := os.Stat(marker); err == nil {
		return false
	}
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(marker, nil, 0o644)
	return true
}
