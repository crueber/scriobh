//go:build !darwin && !windows

package policy

func markersBase() (string, error) { return xdg("XDG_CONFIG_HOME", ".config") }

func cacheBase() (string, error) { return xdg("XDG_CACHE_HOME", ".cache") }
