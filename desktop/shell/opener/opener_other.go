//go:build !darwin && !windows && !linux

package opener

import "errors"

func open(string) error { return errors.New("opener: this system has no way to open an address here") }
