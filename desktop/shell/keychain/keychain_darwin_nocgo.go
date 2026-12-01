//go:build darwin && !cgo

package keychain

// Without cgo there is no Security.framework: the keychain is unavailable, which the rules answer safely (a first run
// keeps its key in the data folder; existing data with no key file does not start). Release builds use cgo.

func osGet(string) (string, bool, error) { return "", false, unavailable("built without cgo") }
func osSet(string, string) error         { return unavailable("built without cgo") }
func osDelete(string) error              { return unavailable("built without cgo") }

// SetInteractionAllowed does nothing without cgo.
func SetInteractionAllowed(bool) error { return unavailable("built without cgo") }
