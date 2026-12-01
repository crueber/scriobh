//go:build !dev

package app

import "github.com/crueber/scriobh/desktop/shell/dialogs"

// autoDialogsOnMainThread does nothing in a release build, which never answers dialogs automatically.
func autoDialogsOnMainThread(*dialogs.Dialogs) {}
