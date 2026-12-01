// Package menuspec is the shell's menu as data: the item ids, the accelerators the shell claims, and the zoom steps.
// Every item that opens something opens an ordinary page of the app in the same webview; nothing here does what the
// web app cannot do in a browser. The menus themselves are built with the window.
//
// A port of the table in desktop/src-tauri/src/menu.rs and next_zoom in app.rs. The chords the web app listens for
// are not copied here: the test reads them from internal/shortcuts.
package menuspec

import "math"

// The menu items' ids.
const (
	Import     = "file.import"
	Export     = "file.export"
	Print      = "file.print"
	Quit       = "app.quit"
	Library    = "go.library"
	Settings   = "go.settings"
	Reload     = "view.reload"
	ZoomIn     = "view.zoom_in"
	ZoomOut    = "view.zoom_out"
	ZoomReset  = "view.zoom_reset"
	FullScreen = "view.fullscreen"
	Docs       = "help.docs"
	DataFolder = "help.data_folder"
	Updates    = "help.updates"
	// UpdatesApp and AutoUpdatesApp are the same two items in the macOS application menu, where the notice is also
	// seen (docs/UPDATES.md, decision 8).
	UpdatesApp     = "app.updates"
	AutoUpdates    = "help.auto_updates"
	AutoUpdatesApp = "app.auto_updates"
)

// Accelerator is one item's chord. CmdOrCtrl is Command on macOS and Control elsewhere.
type Accelerator struct {
	ID    string
	Chord string
}

// Accelerators are the chords the shell claims. The Edit menu's are the platform's own (undo, redo, cut, copy,
// paste, select all), and the full screen item's is FullScreenChord.
var Accelerators = []Accelerator{
	{Import, "CmdOrCtrl+Shift+I"},
	{Export, "CmdOrCtrl+Shift+E"},
	{Print, "CmdOrCtrl+P"},
	{Quit, "CmdOrCtrl+Q"},
	{Settings, "CmdOrCtrl+,"},
	{Reload, "CmdOrCtrl+R"},
	{ZoomIn, "CmdOrCtrl+="},
	{ZoomOut, "CmdOrCtrl+-"},
	{ZoomReset, "CmdOrCtrl+0"},
}

// Chord is the accelerator of an item, or "" for one that has none in the table.
func Chord(id string) string {
	for _, a := range Accelerators {
		if a.ID == id {
			return a.Chord
		}
	}
	return ""
}

// FullScreenChords are the full screen item's chords: macOS first, then elsewhere.
var FullScreenChords = [2]string{"Ctrl+Cmd+F", "F11"}

// FullScreenChord is the full screen item's chord on goos.
func FullScreenChord(goos string) string {
	if goos == "darwin" {
		return FullScreenChords[0]
	}
	return FullScreenChords[1]
}

// NextZoom is the zoom after the item id is chosen at zoom now: a tenth up or down, or back to 1, kept between 0.5
// and 3.
func NextZoom(now float64, id string) float64 {
	z := 1.0
	switch id {
	case ZoomIn:
		z = now + 0.1
	case ZoomOut:
		z = now - 0.1
	}
	return min(max(math.Round(z*10)/10, 0.5), 3.0)
}
