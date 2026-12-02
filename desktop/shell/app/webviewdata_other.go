//go:build !(linux && gtk3)

package app

// useWebviewData has nothing to do here: macOS keeps the webview's storage by the bundle identifier, and Windows by
// WebviewUserDataPath (shell.go), both where the Tauri shell kept it.
func useWebviewData() string { return "" }
