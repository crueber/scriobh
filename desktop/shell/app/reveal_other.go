//go:build !darwin && !windows

package app

import (
	"os/exec"
	"path/filepath"
)

// revealInFileManager opens the folder that holds dir in the file manager (xdg-open cannot select an item).
func revealInFileManager(dir string) error {
	return exec.Command("xdg-open", filepath.Dir(dir)).Start()
}
