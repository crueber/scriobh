// Package opener hands an address to the system's browser (or mail program) without putting it on a command line.
// An address the shell opens can carry a secret (a browser sign-in's start address carries its one-time ticket), and a
// program's arguments can be read by any account on the computer (ps, /proc/<pid>/cmdline). So the address goes through
// the system's own call: NSWorkspace on macOS, ShellExecuteW on Windows, the desktop portal over D-Bus on Linux (where
// xdg-open, with the address as its argument, is used only when no portal answers).
package opener

import (
	"errors"
	"strings"
)

// ErrNotAnAddress is an address this package does not open: only http, https and mailto, with nothing unprintable.
var ErrNotAnAddress = errors.New("opener: not an address to open")

// OpenURL asks the system to open address. The callers have asked the person first (desktop/shell/outside).
func OpenURL(address string) error {
	if !openable(address) {
		return ErrNotAnAddress
	}
	return open(address)
}

func openable(address string) bool {
	if len(address) > 4096 {
		return false
	}
	for _, c := range address {
		if c <= 0x20 || c == 0x7f || c > 0x7e {
			return false
		}
	}
	lower := strings.ToLower(address)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")
}
