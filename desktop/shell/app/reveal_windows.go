package app

import "os/exec"

// revealInFileManager shows dir selected in an Explorer window of its parent.
func revealInFileManager(dir string) error {
	return exec.Command("explorer", "/select,", dir).Start()
}
