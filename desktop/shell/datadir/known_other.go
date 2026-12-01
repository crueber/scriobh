//go:build !windows

package datadir

func localAppData() (string, bool) { return "", false }
