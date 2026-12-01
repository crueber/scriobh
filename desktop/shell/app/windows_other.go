//go:build !darwin || !dev

package app

// nativeWindows describes the windows of this process as the system sees them (macOS only, for the smoke script).
func nativeWindows() string { return "" }
