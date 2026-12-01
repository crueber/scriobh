//go:build unix && !darwin

package desktopsock

import (
	"errors"
	"os"
	"path/filepath"
)

// userFolder is the person's own folder for a socket whose usual path is too long: $XDG_RUNTIME_DIR, which the
// system makes for the person alone. A shared temporary folder is never used instead.
func userFolder() (string, error) {
	d := os.Getenv("XDG_RUNTIME_DIR")
	if d == "" || !filepath.IsAbs(d) {
		return "", errors.New("XDG_RUNTIME_DIR is not set to an absolute path, so there is no folder of the person's own for it; use a shorter data folder")
	}
	return filepath.Clean(d), nil
}
