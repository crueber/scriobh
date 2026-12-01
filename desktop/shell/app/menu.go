package app

import (
	"os"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/crueber/scriobh/desktop/shell/menuspec"
	"github.com/crueber/scriobh/desktop/shell/nav"
)

// docsURL is the documentation, offered through the ordinary "open this link?" question.
const docsURL = "https://github.com/crueber/scriobh/tree/main/docs"

// menus is the native menu bar, and the items the update feature changes while the app runs: the one that checks (and
// says Restart to Update when one is ready) and the switch for checking by itself. On macOS each is there twice (the
// application menu and Help).
type menus struct {
	root      *application.Menu
	mu        sync.Mutex
	updates   []*application.MenuItem
	automatic []*application.MenuItem
}

// buildMenus makes the menu bar. Every item that opens something opens an ordinary page of the app in the same
// webview; nothing here does what the web app cannot do in a browser.
func buildMenus(sh *shell) *menus {
	m := &menus{root: sh.app.NewMenu()}
	mac := runtime.GOOS == "darwin"
	item := func(menu *application.Menu, id, label string, do func()) *application.MenuItem {
		it := menu.Add(label).OnClick(func(*application.Context) { do() })
		if chord := menuspec.Chord(id); chord != "" {
			it.SetAccelerator(chord)
		}
		return it
	}
	updatesItem := func(menu *application.Menu, id string) {
		u := item(menu, id, "Check for Updates…", func() { sh.updater.OnUpdatesItem() })
		a := menu.AddCheckbox("Check for Updates Automatically", false).OnClick(func(*application.Context) { sh.updater.OnAutomaticItem() })
		m.updates = append(m.updates, u)
		m.automatic = append(m.automatic, a)
	}
	quit := func(menu *application.Menu) { item(menu, menuspec.Quit, "Quit "+appName, func() { sh.app.Quit() }) }
	settings := func(menu *application.Menu) {
		item(menu, menuspec.Settings, "Settings…", func() { sh.goTo("/settings") })
	}

	// macOS puts About, Settings and Quit in the application menu; elsewhere they go where they are expected.
	if mac {
		app := m.root.AddSubmenu(appName)
		// The system's About panel, which reads the name and version from the app's Info.plist.
		app.AddRole(application.About)
		updatesItem(app, menuspec.UpdatesApp)
		app.AddSeparator()
		settings(app)
		app.AddSeparator()
		app.AddRole(application.ServicesMenu)
		app.AddSeparator()
		app.AddRole(application.Hide)
		app.AddRole(application.HideOthers)
		app.AddRole(application.ShowAll)
		app.AddSeparator()
		quit(app)
	}

	file := m.root.AddSubmenu("File")
	item(file, menuspec.Library, "Library", func() { sh.goTo("/") })
	file.AddSeparator()
	item(file, menuspec.Import, "Import…", func() { sh.goTo("/import") })
	item(file, menuspec.Export, "Export…", sh.export)
	file.AddSeparator()
	item(file, menuspec.Print, "Print…", sh.print)
	file.AddSeparator()
	file.AddRole(application.CloseWindow)
	if !mac {
		settings(file)
		file.AddSeparator()
		quit(file)
	}

	// Native roles: the operating system does the editing, so the clipboard, the input method and the editor's own undo
	// history all behave as they do in a browser. Not on Linux: there the Edit role takes the editing keys from the
	// page (wails#6602), so the page keeps them and there is no Edit menu.
	if runtime.GOOS != "linux" {
		edit := m.root.AddSubmenu("Edit")
		edit.AddRole(application.Undo)
		edit.AddRole(application.Redo)
		edit.AddSeparator()
		edit.AddRole(application.Cut)
		edit.AddRole(application.Copy)
		edit.AddRole(application.Paste)
		edit.AddRole(application.SelectAll)
	}

	view := m.root.AddSubmenu("View")
	item(view, menuspec.Reload, "Reload", func() {
		if w := sh.mainWindow(); w != nil {
			w.Reload()
		}
	})
	view.AddSeparator()
	item(view, menuspec.ZoomIn, "Zoom In", func() { sh.setZoom(menuspec.ZoomIn) })
	item(view, menuspec.ZoomOut, "Zoom Out", func() { sh.setZoom(menuspec.ZoomOut) })
	item(view, menuspec.ZoomReset, "Actual Size", func() { sh.setZoom(menuspec.ZoomReset) })
	view.AddSeparator()
	view.Add("Toggle Full Screen").SetAccelerator(menuspec.FullScreenChord(runtime.GOOS)).OnClick(func(*application.Context) {
		if w := sh.mainWindow(); w != nil {
			w.ToggleFullscreen()
		}
	})

	window := m.root.AddSubmenu("Window")
	window.AddRole(application.Minimise)
	window.AddRole(application.Zoom)

	// The pair is in Help on every system, so the switch is always where the person looks for it.
	help := m.root.AddSubmenu("Help")
	item(help, menuspec.Docs, "Documentation", func() { sh.offerOutside(docsURL) })
	item(help, menuspec.DataFolder, "Show the Data Folder", sh.showDataFolder)
	help.AddSeparator()
	updatesItem(help, menuspec.Updates)
	if !mac {
		help.AddSeparator()
		help.Add("About " + appName).OnClick(func(*application.Context) { sh.about() })
	}
	return m
}

// setUpdateItem sets the text of the update item, and whether it can be chosen.
func (m *menus) setUpdateItem(text string, enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, it := range m.updates {
		it.SetLabel(text)
		it.SetEnabled(enabled)
	}
	m.root.Update()
}

// setAutomaticItem sets the switch for checking by itself: whether it is on, and whether it can be used at all (a
// build with no update source cannot check, so its switch is there and off).
func (m *menus) setAutomaticItem(checked, enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, it := range m.automatic {
		it.SetChecked(checked)
		it.SetEnabled(enabled)
	}
	m.root.Update()
}

// export opens the export page for what the window shows (nav.ExportPath reads the page's address).
func (sh *shell) export() {
	port := sh.currentPort()
	w := sh.mainWindow()
	if port == 0 || w == nil {
		return
	}
	path := "/"
	if u, err := nav.Parse(pageURL(w)); err == nil {
		path = nav.ExportPath(u, port)
	}
	sh.goTo(path)
}

// print is the native print panel (window.print() does nothing in a macOS webview).
func (sh *shell) print() {
	if w := sh.mainWindow(); w != nil {
		if err := w.Print(); err != nil {
			note("print: %v", err)
		}
	}
}

// setZoom moves the zoom a tenth, or back to 1, and keeps it between 0.5 and 3.
func (sh *shell) setZoom(id string) {
	sh.mu.Lock()
	sh.zoom = menuspec.NextZoom(sh.zoom, id)
	z := sh.zoom
	w := sh.window
	sh.mu.Unlock()
	if w != nil {
		w.SetZoom(z)
	}
}

// showDataFolder shows the data folder in the file manager: the folder itself, selected in the folder that holds it.
// The path is the one the shell worked out from the operating system's rule, not something a page or the server said.
func (sh *shell) showDataFolder() {
	dir, ok := sh.dataDir()
	if fi, err := os.Stat(dir); !ok || err != nil || !fi.IsDir() {
		sh.dialogs.Info("The data folder is not there yet", "Scríobh makes it the first time it starts.")
		return
	}
	if err := revealInFileManager(dir); err != nil {
		note("the data folder could not be shown: %v", err)
	}
}

// about says what the app is, where the system has no About panel of its own.
func (sh *shell) about() {
	v := versionText()
	sh.dialogs.Info("About "+appName, appName+" "+v+"\n\nA private place to write long things. This window shows the Scríobh server running on this computer.")
}
