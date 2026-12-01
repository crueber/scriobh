//go:build dev

package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/crueber/scriobh/desktop/shell/dialogs"
)

// autoDialogsOnMainThread: a development build's automatic answers (--auto-dialogs) are noted on the main thread, as
// a shown dialog is put up, so they come after the webview callback that asked for them has returned. The dialogs call
// it only from their queue's goroutine, never from the main thread, so InvokeSync always waits for the main thread.
func autoDialogsOnMainThread(d *dialogs.Dialogs) { d.OnMainThread(application.InvokeSync) }
