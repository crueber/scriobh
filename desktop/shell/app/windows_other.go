//go:build !(darwin && dev) && !(linux && dev && gtk3)

package app

// nativeWindows describes the windows of this process as the system sees them (macOS and Linux development builds
// only, for the smoke script).
func nativeWindows() string { return "" }
