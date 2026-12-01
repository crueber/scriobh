//go:build darwin && !cgo

package opener

import "errors"

// open has no way to reach NSWorkspace without cgo, and never falls back to running open(1) with the address.
func open(string) error { return errors.New("opener: built without cgo, so nothing is opened") }
