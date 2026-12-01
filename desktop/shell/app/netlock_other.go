//go:build !darwin

package app

// lockWebViewNetwork has no form here yet: WebView2 and WebKitGTK are not locked (not run on those systems).
func lockWebViewNetwork(string) bool { return false }
