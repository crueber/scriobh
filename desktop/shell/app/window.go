package app

import (
	"net/url"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/crueber/scriobh/desktop/shell/deeplink"
	"github.com/crueber/scriobh/desktop/shell/launch"
	"github.com/crueber/scriobh/desktop/shell/nav"
	"github.com/crueber/scriobh/desktop/shell/opener"
	"github.com/crueber/scriobh/desktop/shell/outside"
)

// showWindow sends the window to the server's start address: the one window is made the first time, and shown again
// on the new server after a Restart.
func (sh *shell) showWindow(start string) bool {
	if w := sh.mainWindow(); w != nil {
		w.SetURL(start)
		w.Show()
		w.Focus()
		return true
	}
	deny := map[application.PermissionType]application.Permission{
		application.PermissionMicrophone:    application.PermissionDeny,
		application.PermissionCamera:        application.PermissionDeny,
		application.PermissionGeolocation:   application.PermissionDeny,
		application.PermissionNotifications: application.PermissionDeny,
		application.PermissionClipboardRead: application.PermissionDeny,
	}
	var mac application.MacWebviewPreferences
	// window.open from a script reaches the policy (which refuses it and says so) instead of being dropped by WebKit's
	// pop-up blocker before the shell hears of it.
	mac.JavaScriptCanOpenWindowsAutomatically.Set(true)
	w := sh.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     appName,
		URL:       start,
		Width:     1180,
		Height:    820,
		MinWidth:  390,
		MinHeight: 480,
		// No page may emit an event to the app.
		AllowSimpleEventEmit: false,
		// The page's own drag and drop: with the shell's handler on, a dropped file never reaches the page.
		EnableFileDrop: false,
		// Zoom is the View menu's; the webview's own controls would change it behind the menu's back.
		ZoomControlEnabled: false,
		Permissions:        deny,
		DevToolsEnabled:    false,
		Mac:                application.MacWindow{WebviewPreferences: mac},
		// The same on Linux: WebKitGTK's pop-up blocker would otherwise drop the request before the policy hears of it.
		Linux:              application.LinuxWindow{JavaScriptCanOpenWindowsAutomatically: true},
		OnBeforeNavigate:   sh.onBeforeNavigate,
		OnDownloadStarting: sh.onDownloadStarting,
		OnDownloadFinished: sh.onDownloadFinished,
		OnTitleChanged:     sh.onTitleChanged,
	})
	if w == nil {
		return false
	}
	sh.answerPageDialogs(w)
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { note("wails runtime ready") })
	// Closing the one window quits the app, as it did in the Tauri shell; the quit stops the server.
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		sh.mu.Lock()
		leaving := sh.phase == quitting
		sh.window = nil
		sh.mu.Unlock()
		if !leaving {
			go sh.app.Quit()
		}
	})
	sh.mu.Lock()
	sh.window = w
	sh.mu.Unlock()
	w.Show()
	return true
}

// currentPort is the running server's port, or 0 when there is none (then no address is the app's).
func (sh *shell) currentPort() int {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	return sh.port
}

// onBeforeNavigate is nav's decision, answered at once on the main thread. A question is never put from here: an
// outside address is offered through the dialog queue, later.
func (sh *shell) onBeforeNavigate(_ application.Window, r application.NavigationRequest) bool {
	port := sh.currentPort()
	d := nav.DecideString(r.URL, port)
	if !r.IsMainFrame && !r.IsNewWindow {
		// A frame is the page's, not a link the person followed: only the app's own origin loads, and nothing is
		// offered.
		if d == nav.Allow {
			return true
		}
		note("navigation refused: frame, scheme %s", scheme(r.URL))
		return false
	}
	if r.IsNewWindow {
		// No second window, ever. A link that wanted one is treated as a link.
		note("new window refused: scheme %s", scheme(r.URL))
		switch d {
		case nav.Allow:
			to := r.URL
			go func() {
				if w := sh.mainWindow(); w != nil {
					w.SetURL(to)
				}
			}()
		case nav.OfferExternal:
			sh.offerOutside(r.URL)
		default:
			sh.maybeOfferSignIn(r.URL, port)
		}
		return false
	}
	switch d {
	case nav.Allow:
		return true
	case nav.OfferExternal:
		sh.offerOutside(r.URL)
		// Written after the offer returned: the question itself is put later, from the dialog queue.
		note("navigation refused, offered outside: %s %s", scheme(r.URL), hostOf(r.URL))
	default:
		if sh.maybeOfferSignIn(r.URL, port) {
			note("navigation refused, a sign-in address: the server is asked whether it is its own")
			return false
		}
		note("navigation refused: scheme %s", scheme(r.URL))
	}
	return false
}

// maybeOfferSignIn offers the system browser the start address of the server's browser sign-in, and nothing else on
// this computer: an address of that shape on a port that is not the window's goes on only when the server, asked over
// its socket with the shell's key (launch.SignInPort), names that port as its sign-in listener's, before the question
// and again after a yes (outside.OfferSignIn). A page can navigate the window anywhere, but cannot answer for the
// server. It returns at once; the question is put off the main thread.
func (sh *shell) maybeOfferSignIn(raw string, appPort int) bool {
	u, err := nav.Parse(raw)
	if err != nil || !nav.LooksLikeSignInStart(u, appPort) {
		return false
	}
	if !sh.asking.Start() {
		return true
	}
	go func() {
		defer sh.asking.Done()
		opened := outside.OfferSignIn(u, sh.currentPort, sh.signInPort, sh.askSignIn, sh.openURL)
		note("sign-in address: browser asked to open: %v", opened)
	}()
	return true
}

// askSignIn puts the sign-in question and waits for the answer. A development build given --answer-signin answers it
// Open without showing it, for the smoke (its other automatic answers are always the safe one); a release build takes
// no such switch.
func (sh *shell) askSignIn(q outside.Question) bool {
	if devBuild && sh.opts.AnswerSignIn {
		note("question (not shown, answered Open by --answer-signin): %s %s", q.Title, nav.DisplayHost(q.URL))
		return true
	}
	return sh.dialogs.AskWait(q.Title, q.Body, q.Yes, q.No)
}

// openURL hands an address to the system browser through package opener, never on a command line (a sign-in's start
// address carries its ticket). A development build given --record-browser writes the address to that file instead and
// opens nothing, so the smoke never starts a browser.
func (sh *shell) openURL(address string) error {
	if devBuild && sh.opts.RecordBrowser != "" {
		note("browser stub: the address was recorded, not opened")
		return recordAddress(sh.opts.RecordBrowser, address)
	}
	return opener.OpenURL(address)
}

// recordAddress appends address to the file, one a line, readable by the person only.
func recordAddress(path, address string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(address + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// signInPort is the port the running server says its browser sign-in listener has (0 for none, or when it cannot be
// asked).
func (sh *shell) signInPort() int {
	socket, key, ok := sh.serverAccess()
	if !ok {
		return 0
	}
	n, err := launch.SignInPort(socket, key)
	if err != nil {
		return 0
	}
	return n
}

// offerOutside asks whether to open an outside address in the system browser. The navigation that led here was already
// refused; this returns at once and the question is put from the dialog queue. One question at a time: a page that
// fires a hundred gets one.
func (sh *shell) offerOutside(raw string) {
	u, err := nav.Parse(raw)
	if err != nil {
		return
	}
	q, ok := outside.Prepare(u, sh.currentPort())
	if !ok || !sh.asking.Start() {
		return
	}
	sh.dialogs.Ask(q.Title, q.Body, q.Yes, q.No, func(yes bool) {
		sh.asking.Done()
		if outside.MayOpen(q, yes) {
			if err := sh.openURL(q.URL.String()); err != nil {
				note("the browser could not be asked to open the address")
			}
		}
	})
}

// onTitleChanged names the window after the page it shows, as a browser tab is.
func (sh *shell) onTitleChanged(w application.Window, title string) {
	t := nav.WindowTitle(title)
	note("page title: %s", t)
	w.SetTitle(t)
}

// pageURL is the address the window shows (the patched Wails keeps the last one its policy allowed).
func pageURL(w *application.WebviewWindow) string {
	return w.URL()
}

// mainPaths is the path of the page every main window shows (there is one).
func (sh *shell) mainPaths() []string {
	w := sh.mainWindow()
	if w == nil {
		return nil
	}
	u, err := url.Parse(pageURL(w))
	if err != nil || u.Path == "" {
		return nil
	}
	return []string{u.Path}
}

// goTo sends the window to one of the app's own pages.
func (sh *shell) goTo(path string) {
	port := sh.currentPort()
	w := sh.mainWindow()
	if port == 0 || w == nil {
		return
	}
	w.SetURL(nav.AppURL(port, path))
	w.Focus()
}

// open acts on something handed over: a link or a file from a launch, a second launch or the system.
func (sh *shell) open(what deeplink.Open) {
	sh.mu.Lock()
	if sh.phase != running || sh.window == nil {
		if what.Kind != deeplink.Ignore && sh.phase == starting {
			sh.pending = &what
		}
		sh.mu.Unlock()
		return
	}
	sh.mu.Unlock()
	switch what.Kind {
	case deeplink.Route:
		note("opening %s", what.Text)
		sh.goTo(what.Text)
	case deeplink.ImportNotice:
		sh.goTo("/import")
		sh.dialogs.Info("Choose "+what.Text+" on the import page",
			"Scríobh does not read a file the system hands it. The import page is open: choose the file there, and it is imported the same way as in a browser.")
	case deeplink.BadLink:
		sh.dialogs.Info("That link does not open anything", "The link is not one Scríobh understands, so nothing was opened.")
	}
}

// scheme is the address's scheme, for the notes.
func scheme(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return strings.ToLower(u.Scheme)
	}
	if i := strings.IndexByte(raw, ':'); i > 0 {
		return strings.ToLower(printable(raw[:i]))
	}
	return ""
}

// hostOf is the host the question would name, for the notes.
func hostOf(raw string) string {
	if u, err := nav.Parse(raw); err == nil {
		return nav.DisplayHost(u)
	}
	return ""
}
