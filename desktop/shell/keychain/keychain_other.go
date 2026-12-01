//go:build !darwin && !windows && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package keychain

func osGet(string) (string, bool, error) { return "", false, unavailable("no keychain on this system") }
func osSet(string, string) error         { return unavailable("no keychain on this system") }
func osDelete(string) error              { return unavailable("no keychain on this system") }
