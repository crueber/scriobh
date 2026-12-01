//go:build !(darwin && dev) && !(linux && dev && gtk3)

package app

// press does nothing in a release build, which takes no --press and runs no script in a page (nor in a development
// build elsewhere than macOS and Linux).
func (sh *shell) press(string) {}
