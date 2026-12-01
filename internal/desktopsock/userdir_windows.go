//go:build windows

package desktopsock

import (
	"errors"
	"os"
	"path/filepath"
)

// userFolder is the person's own folder for a socket whose usual path is too long: %LocalAppData%\Scriobh, which
// stays on this computer (the data folder, under %AppData%, may roam). Compiled only; never run here.
func userFolder() (string, error) {
	d := os.Getenv("LOCALAPPDATA")
	if d == "" || !filepath.IsAbs(d) {
		return "", errors.New("LOCALAPPDATA is not set, so there is no folder of the person's own for it; use a shorter data folder")
	}
	p := filepath.Join(d, "Scriobh")
	if err := os.MkdirAll(p, 0o700); err != nil {
		return "", err
	}
	return p, nil
}
