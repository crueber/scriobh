package desktopsock

import (
	"errors"
	"path/filepath"
	"strings"
)

// DataDir is where a desktop instance keeps its data when SCRIOBH_DATA_DIR is unset: the operating system's
// place for a program's own data. goos and lookup are parameters so that every platform's rule is tested on one.
func DataDir(goos string, lookup func(string) (string, bool)) (string, error) {
	get := func(k string) string {
		v, _ := lookup(k)
		return strings.TrimSpace(v)
	}
	home := get("HOME")
	switch goos {
	case "darwin":
		if home == "" {
			return "", errors.New("SCRIOBH_DESKTOP: HOME is not set, so the data directory cannot be found; set SCRIOBH_DATA_DIR")
		}
		return filepath.Join(home, "Library", "Application Support", "Scriobh"), nil
	case "windows":
		if d := get("APPDATA"); d != "" {
			return filepath.Join(d, "Scriobh"), nil
		}
		return "", errors.New("SCRIOBH_DESKTOP: APPDATA is not set, so the data directory cannot be found; set SCRIOBH_DATA_DIR")
	default:
		// The XDG rule: a relative XDG_DATA_HOME is invalid and is ignored.
		if d := get("XDG_DATA_HOME"); d != "" && filepath.IsAbs(d) {
			return filepath.Join(d, "scriobh"), nil
		}
		if home == "" {
			return "", errors.New("SCRIOBH_DESKTOP: neither XDG_DATA_HOME nor HOME is set, so the data directory cannot be found; set SCRIOBH_DATA_DIR")
		}
		return filepath.Join(home, ".local", "share", "scriobh"), nil
	}
}
