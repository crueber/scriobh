//go:build !(darwin && dev)

package app

// press does nothing in a release build, which takes no --press and runs no script in a page (nor in a development
// build elsewhere than macOS).
func (sh *shell) press(string) {}
