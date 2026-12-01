//go:build !(linux && dev && gtk3)

package app

import "github.com/wailsapp/wails/v3/pkg/application"

// answerPageDialogs does nothing here: a release build shows a page's own dialogs to the person, and on macOS the
// webview has no panel for them (pagedialogs_linux.go).
func (sh *shell) answerPageDialogs(*application.WebviewWindow) {}
