//go:build !darwin && !(linux && gtk3)

package app

// lockWebViewNetwork has no form here yet: WebView2 is not locked (not run on that system), and on Linux the lock is
// made for the GTK 3 build (netlock_linux.go), the one the shell is built as.
func lockWebViewNetwork(string) bool { return false }
