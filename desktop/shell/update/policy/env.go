package policy

import (
	"errors"
	"os"
	"path/filepath"
)

// This file is the only place in desktop/shell/update that reads the environment (a test holds that): where the Tauri
// shell kept its markers and its cache, and the AppImage this process runs from. Nothing here, or anywhere in the
// update code, says WHERE updates come from: that is the build's -ldflags -X values and nothing else.

// Identifier is the bundle identifier the Tauri shell's folders are named after (tauri.conf.json, "identifier").
const Identifier = "app.scriobh"

// MarkersDir is the folder of the markers, where the Tauri shell kept them (app.rs own_dir(app, false)):
//   - macOS: Tauri's app_config_dir, ~/Library/Application Support/app.scriobh;
//   - Windows: app_local_data_dir, %LOCALAPPDATA%\app.scriobh (not the roaming profile: a "yes" belongs to this computer);
//   - Linux: app_config_dir, $XDG_CONFIG_HOME/app.scriobh when that is an absolute path, else ~/.config/app.scriobh.
//
// Read from tauri 2.12.6 (path/desktop.rs) and dirs 7.0.0, the versions in Cargo.lock.
func MarkersDir() (string, error) {
	base, err := markersBase()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, Identifier), nil
}

// CacheDir is Tauri's app_cache_dir, where the shell kept downloads and the update (app.rs own_dir(app, true)):
// macOS ~/Library/Caches/app.scriobh, Windows %LOCALAPPDATA%\app.scriobh, Linux $XDG_CACHE_HOME/app.scriobh when that
// is absolute, else ~/.cache/app.scriobh. The update is kept in its `update` folder.
func CacheDir() (string, error) {
	base, err := cacheBase()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, Identifier), nil
}

// xdg is dirs-sys's rule: the variable when it is an absolute path, otherwise the fallback under the home folder.
func xdg(variable, fallback string) (string, error) {
	if v := os.Getenv(variable); v != "" && filepath.IsAbs(v) {
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if home == "" {
		return "", errors.New("no home folder")
	}
	return filepath.Join(home, fallback), nil
}

// AppImagePath is the AppImage file this process runs from: the AppImage runtime sets $APPIMAGE to it. "" when unset.
func AppImagePath() string { return os.Getenv("APPIMAGE") }

// LinuxCacheBase is dirs::cache_dir on Linux, one of the places the AppImage installer may put its temporary folder.
func LinuxCacheBase() (string, error) { return xdg("XDG_CACHE_HOME", ".cache") }
