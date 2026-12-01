//go:build dev

package app

import (
	"os"
	"path/filepath"
)

// devBuild is true in a development build: it takes the switches below, writes notes on standard error and keeps its
// own folders in the temporary folder.
const devBuild = true

// uniqueID is the single-instance name. A development build has its own, so the smoke script's second launches can
// never reach an installed app.
const uniqueID = "app.scriobh.dev"

// parseOptions reads a development build's switches and returns them with the arguments left over.
func parseOptions(args []string) (Options, []string) {
	var o Options
	var rest []string
	next := func(i *int) string {
		if *i+1 < len(args) {
			*i++
			return args[*i]
		}
		return ""
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--sidecar":
			o.Sidecar = next(&i)
		case "--data-dir":
			o.DataDir = next(&i)
		case "--keychain-service":
			o.KeychainService = next(&i)
		case "--auto-dialogs":
			o.AutoDialogs = next(&i)
		case "--press-restart":
			o.PressRestart = true
		case "--press-quit":
			o.PressQuit = true
		case "--close-window":
			o.CloseWindow = true
		case "--note-url":
			o.NoteURL = true
		case "--note-windows":
			o.NoteWindows = true
		case "--go":
			o.GoTo = next(&i)
		case "--no-netlock":
			o.NoNetLock = true
		case "--record-browser":
			o.RecordBrowser = next(&i)
		case "--answer-signin":
			o.AnswerSignIn = true
		case "--press":
			o.Press = next(&i)
		// Make one check now, whatever was answered; restart to a ready update unasked; restart the app unasked.
		case "--update-now":
			o.Update.CheckNow = true
		case "--update-restart":
			o.Update.RestartWhenReady = true
		case "--restart-now":
			o.Update.RestartNow = true
		default:
			rest = append(rest, args[i])
		}
	}
	// A development build never touches the real data directory or the real keychain entry by accident: with no
	// --data-dir it uses one in the temporary folder, and with no --keychain-service it uses no keychain at all.
	if o.DataDir == "" {
		o.DataDir = filepath.Join(os.TempDir(), "scriobh-desktop-dev")
	}
	return o, rest
}
