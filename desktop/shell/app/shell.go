// Package app is the desktop shell's window, menus and the life of its server, put together on the patched Wails: a
// port of desktop/src-tauri/src/app.rs, menu.rs and dialogs.rs onto the shell's core packages.
//
// Nothing here is reachable from a page. The shell binds no service, has no raw message handler, lets no page emit an
// event, answers every request to Wails' own asset server with 403, denies every permission a page can ask for and
// never evaluates a script in a page; the webview is told where it may go and the rest is refused.
package app

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/crueber/scriobh/desktop/shell/datadir"
	"github.com/crueber/scriobh/desktop/shell/deeplink"
	"github.com/crueber/scriobh/desktop/shell/dialogs"
	"github.com/crueber/scriobh/desktop/shell/downloads"
	"github.com/crueber/scriobh/desktop/shell/launch"
	"github.com/crueber/scriobh/desktop/shell/nav"
	"github.com/crueber/scriobh/desktop/shell/outside"
	"github.com/crueber/scriobh/desktop/shell/update"
)

const appName = nav.AppName

// phase is where the server stands.
type phase int

const (
	starting phase = iota
	running
	failed
	quitting
)

// shell is the one running app.
type shell struct {
	opts    Options
	app     *application.App
	dialogs *dialogs.Dialogs
	updater *update.Updater

	mu       sync.Mutex
	phase    phase
	server   *launch.Running
	port     int
	pending  *deeplink.Open // something to open that arrived before the window existed
	zoom     float64
	table    downloads.Table // downloads the webview is still writing
	window   *application.WebviewWindow
	starter  sync.WaitGroup // the goroutine starting the server, if one is
	relaunch bool           // start the app again once it has quit (Restart to Update)

	// asking: a question about an outside address is on screen; further ones are dropped until it is answered.
	asking outside.Asking
	// telling: a notice about downloads is on screen; further ones are dropped until it is dismissed.
	telling atomic.Bool
	// gate holds downloads from the webview's go-ahead until their file is placed or thrown away.
	gate *downloads.Gate

	menu *menus
}

// Run is the desktop app: it returns when the app has quit.
func Run() int {
	// An argument that is not valid Unicode is left out: the shell reads text only, and what it cannot read it cannot
	// open.
	args, dropped := deeplink.TextArgs(os.Args[1:])
	opts, rest := parseOptions(args)
	if dropped > 0 {
		note("a launch argument that is not valid Unicode was ignored")
	}
	sh := &shell{opts: opts, zoom: 1, gate: downloads.NewGate(downloads.MaxInFlight)}
	if first := deeplink.FirstOpen(rest); first.Kind != deeplink.Ignore {
		sh.pending = &first
	}
	sh.dialogs = dialogs.New(wailsDialogs{}, func(s string) { note("%s", s) })
	if opts.AutoDialogs != "" {
		sh.dialogs.AnswerAutomatically(opts.AutoDialogs)
	}

	// Linux: the webview keeps its storage and cookies where the Tauri shell's did (webviewdata_linux.go), in a context
	// made before any webview exists and before the network lock below, which is set on that context.
	if d := useWebviewData(); d != "" {
		note("webview data: %s", d)
	}

	// The webview's network, locked to this computer before any webview exists (macOS 14 and later): on the main
	// thread, where Wails keeps the main goroutine on macOS. Port 9 (discard): nothing listens there, so a connection
	// through the proxy fails at once, on loopback.
	if !opts.NoNetLock {
		note("webview network locked to loopback: %v", lockWebViewNetwork("9"))
	}

	sh.app = application.New(application.Options{
		Name:        appName,
		Description: "A private place to write long things.",
		// Nothing for a page to call: no services, no raw messages, and the asset server answers nothing.
		Services:          nil,
		RawMessageHandler: nil,
		Assets: application.AssetOptions{
			Middleware: func(http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					note("asset request reached Wails: %s %s", r.Method, clip(printable(r.URL.Path), 120))
					http.Error(w, "no", http.StatusForbidden)
				})
			},
		},
		// What Wails reports as an error, the fatal ones it ends the process for with code 1 among them, goes to standard
		// error in every build: a test, or a person who starts the app from a terminal, can then read why it stopped.
		// Nothing else is written there in a release build.
		ErrorHandler: func(err error) { fmt.Fprintf(os.Stderr, "shell: wails: %v\n", err) },
		Logger:       slog.New(slog.NewTextHandler(logSink(), &slog.HandlerOptions{Level: slog.LevelWarn})),
		LogLevel:     slog.LevelWarn,
		// SIGTERM, SIGINT and SIGHUP are the shell's own (below): an ordinary quit, which stops the server.
		DisableDefaultSignalHandler: true,
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: uniqueID,
			// A second launch stops inside application.New: it hands its arguments to this app and exits.
			OnSecondInstanceLaunch: sh.secondInstance,
		},
		// Not the system's "quit when the last window closes": AppKit also takes hiding the last window for that, and
		// the window is hidden while the error question is up. Closing the window quits the app (window.go).
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		// WebView2 keeps the pages' storage where the Tauri shell's WebView2 kept it (wry: the local profile's folder
		// for the identifier, EBWebView), so a person signed in before the switch is still signed in after it.
		Windows:      application.WindowsOptions{WebviewUserDataPath: webviewDataPath()},
		OnShutdown:   sh.shutdown,
		PostShutdown: sh.afterShutdown,
	})

	// Any custom event a page manages to raise would be seen here (none can: AllowSimpleEventEmit is off).
	for _, name := range []string{"pwned", "pwned-invoke", "pwned-runtime"} {
		sh.app.Event.On(name, func(e *application.CustomEvent) { note("EVENT REACHED THE APP: %s", e.Name) })
	}

	sh.updater = update.New(update.BuildConfig(), &host{sh: sh}, opts.Update)
	sh.menu = buildMenus(sh)
	sh.app.Menu.Set(sh.menu.root)
	autoDialogsOnMainThread(sh.dialogs)
	sh.updater.Init()

	if runtime.GOOS == "darwin" {
		// macOS hands over links and files as events, not arguments.
		sh.app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
			sh.focus()
			sh.open(deeplink.Classify(e.Context().URL()))
		})
		sh.app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) {
			sh.focus()
			sh.open(deeplink.Classify(e.Context().Filename()))
		})
	}
	sh.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		// Dialogs and windows need the running application, so nothing starts before this.
		sh.clearDownloads()
		sh.startInBackground()
		go sh.watch()
	})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() {
		<-sig
		note("asked to stop by a signal")
		sh.app.Quit()
	}()

	if err := sh.app.Run(); err != nil {
		note("the app ended with an error: %v", err)
		return 1
	}
	return 0
}

// logSink is where Wails' own warnings go: standard error in a development build (the smoke script reads them), nowhere
// in a release build.
func logSink() *os.File {
	if devBuild {
		return os.Stderr
	}
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return os.Stderr
	}
	return f
}

// secondInstance is a second launch's arguments, handed over (the program name first).
func (sh *shell) secondInstance(data application.SecondInstanceData) {
	args := data.Args
	if len(args) > 0 {
		args = args[1:]
	}
	args, _ = deeplink.TextArgs(args)
	second, rest := parseOptions(args)
	sh.focus()
	if second.PressRestart {
		sh.restart()
	}
	if second.PressQuit {
		sh.app.Quit()
		return
	}
	if second.CloseWindow {
		if w := sh.mainWindow(); w != nil {
			w.Close()
		}
		return
	}
	if second.NoteURL {
		if w := sh.mainWindow(); w != nil {
			note("url: %s", pageURL(w))
		}
	}
	if second.NoteWindows {
		note("windows: wails=%d %s", len(sh.app.Window.GetAll()), nativeWindows())
	}
	if second.Press != "" {
		sh.press(second.Press)
	}
	if second.GoTo != "" {
		if !strings.HasPrefix(second.GoTo, "/") {
			note("command refused: go needs a path")
		} else {
			sh.goTo(second.GoTo)
		}
	}
	sh.open(deeplink.FirstOpen(rest))
}

// shutdown runs when the app quits, whatever the way out: the menu, the last window closing, the Dock, a signal, a
// restart for an update.
func (sh *shell) shutdown() {
	sh.stopServer()
	sh.clearDownloads()
}

// afterShutdown runs once the app has let go of everything, the single-instance lock included: a restart for an update
// starts the new app only now, or it would hand its arguments to this one and exit.
func (sh *shell) afterShutdown() {
	sh.mu.Lock()
	again := sh.relaunch
	sh.mu.Unlock()
	if again {
		if err := relaunch(); err != nil {
			note("the app could not be started again: %v", err)
		}
	}
}

func (sh *shell) mainWindow() *application.WebviewWindow {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	return sh.window
}

// focus brings the window forward. Not while the server is not running: the window is hidden behind the error
// question then, and showing it would show a page with nothing behind it.
func (sh *shell) focus() {
	sh.mu.Lock()
	w := sh.window
	up := sh.phase == running
	sh.mu.Unlock()
	if w != nil && up {
		w.UnMinimise()
		w.Show()
		w.Focus()
	}
}

// ownDir is the shell's own folder for the little it keeps: the "said once" markers (configuration) and downloads on
// their way to where the person wants them (cache). A development build keeps both in the temporary folder so that it
// leaves nothing in the places the installed app uses.
func ownDir(cache bool) (string, bool) {
	if devBuild {
		return datadir.DevOwnDir(cache), true
	}
	return datadir.OwnDir(datadir.System(), cache)
}

// webviewDataPath is WebView2's folder on Windows: <own configuration folder>\EBWebView, which on Windows is
// %LocalAppData%\app.scriobh, as wry used. Elsewhere the webview keeps its storage by the bundle identifier or the
// program's name, and this is not read.
func webviewDataPath() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	d, ok := ownDir(false)
	if !ok {
		return ""
	}
	return filepath.Join(d, "EBWebView")
}

func (sh *shell) downloadsDir() (string, bool) {
	d, ok := ownDir(true)
	if !ok {
		return "", false
	}
	return downloads.Dir(d), true
}

func (sh *shell) clearDownloads() {
	if d, ok := sh.downloadsDir(); ok {
		_ = downloads.Clear(d)
	}
}

// dataDir is the data folder: the development switch, or the system's rule.
func (sh *shell) dataDir() (string, bool) {
	if sh.opts.DataDir != "" {
		return sh.opts.DataDir, true
	}
	return datadir.SystemDataDir()
}

// sidecarPath is the server program inside the app: next to the shell's own executable, where the package puts it.
func sidecarPath() string {
	name := "scriobh-desktop-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe, err := os.Executable()
	if err != nil {
		return name
	}
	return filepath.Join(filepath.Dir(exe), name)
}

// printable keeps the printable ASCII of a text that is only noted.
func printable(s string) string {
	b := make([]rune, 0, len(s))
	for _, c := range s {
		if c > ' ' && c < 0x7f {
			b = append(b, c)
		}
	}
	return string(b)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
