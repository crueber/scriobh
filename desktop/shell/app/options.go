package app

import (
	"github.com/crueber/scriobh/desktop/shell/update"
)

// Options is what a development build may be told on its command line (options_dev.go, behind the dev build tag). A
// release build takes none of these (options_release.go): its server is the one inside the app, its data directory is
// the system's, and its keychain entry is the app's.
type Options struct {
	Sidecar         string
	DataDir         string
	KeychainService string
	// AutoDialogs is the folder saves go to when no dialog is shown ("" shows them).
	AutoDialogs string
	// A second launch with PressRestart does what the error question's Restart does, PressQuit what the Quit menu item
	// does, and CloseWindow closes the app's window, for the smoke script.
	PressRestart bool
	PressQuit    bool
	CloseWindow  bool
	// NoteURL and NoteWindows, on a second launch, make the running app note the address its window shows and how
	// many windows exist, for the smoke script.
	NoteURL     bool
	NoteWindows bool
	// GoTo, on a second launch, sends the window to this path on the app's origin (a deep link names only a few
	// routes; the smoke script also loads the stand-in's probe pages).
	GoTo string
	// NoNetLock leaves the webview's network unlocked, to observe what WebKit does without the lock.
	NoNetLock bool
	// RecordBrowser is a file the addresses the shell would open in the system browser are written to instead, and
	// AnswerSignIn answers the sign-in question Open without showing it: the smoke's stand-ins for a person and a
	// browser. Neither opens anything.
	RecordBrowser string
	AnswerSignIn  bool
	// Press, on a second launch, clicks the element of the window's page with this id, as the person would: the smoke's
	// stand-in for a click, since it drives no keyboard or mouse (press_dev.go).
	Press string
	// The switches that start an update unattended (--update-now, --update-restart, --restart-now).
	Update update.Debug
}
