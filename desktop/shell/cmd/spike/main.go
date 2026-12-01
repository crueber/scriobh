// Command spike is the first step of the Wails shell: one window on the stand-in server's origin, held there by the
// patched Wails' navigation policy, with downloads written into a private folder and then moved to a destination
// given on the command line instead of through a save dialog. It is not the shell. It writes notes on standard error
// the way a development build of the Tauri shell does, for desktop/shell/scripts/spike.sh to check, and takes
// commands on standard input:
//
//	go <path>   load http://127.0.0.1:<port><path> in the window
//	url         note the address the window shows
//	windows     note how many windows exist, as Wails, AppKit and the window server see them
//	quit        stop the server and quit
//
//	spike --standin <binary> --data-dir <dir> --save-dir <dir> [--downloads-dir <dir>]
package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/crueber/scriobh/desktop/shell/downloads"
	"github.com/crueber/scriobh/desktop/shell/filename"
	"github.com/crueber/scriobh/desktop/shell/nav"
	"github.com/crueber/scriobh/desktop/shell/outside"
)

const appName = nav.AppName

var noteMu sync.Mutex

// note writes one line for the test script, as dialogs::note does in a development build of the Tauri shell.
func note(format string, args ...any) {
	noteMu.Lock()
	defer noteMu.Unlock()
	fmt.Fprintf(os.Stderr, "shell: "+format+"\n", args...)
}

// The downloads in flight: at most four, as in downloads.rs.
const maxInFlight = downloads.MaxInFlight

type shell struct {
	port         int
	saveDir      string
	downloadsDir string
	window       *application.WebviewWindow
	inFlight     atomic.Int32
	asking       outside.Asking
}

func main() {
	standin := flag.String("standin", "", "the stand-in server binary")
	dataDir := flag.String("data-dir", "", "the server's data folder")
	saveDir := flag.String("save-dir", "", "where finished downloads are moved (instead of a save dialog)")
	downloadsDir := flag.String("downloads-dir", "", "the private folder downloads are written to first (default: a new temporary folder)")
	flag.Parse()
	if *standin == "" || *dataDir == "" || *saveDir == "" {
		fmt.Fprintln(os.Stderr, "usage: spike --standin <binary> --data-dir <dir> --save-dir <dir> [--downloads-dir <dir>]")
		os.Exit(2)
	}
	if err := run(*standin, *dataDir, *saveDir, *downloadsDir); err != nil {
		note("error: %v", err)
		os.Exit(1)
	}
}

func run(standin, dataDir, saveDir, downloadsDir string) error {
	if downloadsDir == "" {
		d, err := os.MkdirTemp("", "scriobh-spike-downloads-")
		if err != nil {
			return err
		}
		downloadsDir = d
		defer os.RemoveAll(d)
	}
	if err := os.MkdirAll(downloadsDir, 0o700); err != nil {
		return err
	}
	// Emptied at start, as the Tauri shell empties its downloads folder.
	if entries, err := os.ReadDir(downloadsDir); err == nil {
		for _, e := range entries {
			os.RemoveAll(filepath.Join(downloadsDir, e.Name()))
		}
	}

	srv, err := startServer(standin, dataDir)
	if err != nil {
		note("the server did not start: %v", err)
		return err
	}
	defer srv.stop()
	note("server ready on port %d", srv.port)

	sh := &shell{port: srv.port, saveDir: saveDir, downloadsDir: downloadsDir}

	if os.Getenv("SPIKE_NO_NETLOCK") != "1" {
		// Port 9 (discard): nothing listens there, so a connection through the proxy fails at once, on loopback.
		// On the main thread: Wails keeps the main goroutine there on macOS, and nothing runs yet.
		note("webview network locked to loopback: %v", lockWebViewNetwork("9"))
	}

	app := application.New(application.Options{
		Name: appName,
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
		Logger:   slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		LogLevel: slog.LevelWarn,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// Any custom event a page manages to raise would be seen here.
	for _, name := range []string{"pwned", "pwned-invoke", "pwned-runtime"} {
		app.Event.On(name, func(e *application.CustomEvent) { note("EVENT REACHED THE APP: %s", e.Name) })
	}

	deny := map[application.PermissionType]application.Permission{
		application.PermissionMicrophone:    application.PermissionDeny,
		application.PermissionCamera:        application.PermissionDeny,
		application.PermissionGeolocation:   application.PermissionDeny,
		application.PermissionNotifications: application.PermissionDeny,
		application.PermissionClipboardRead: application.PermissionDeny,
	}
	var mac application.MacWebviewPreferences
	// window.open from a script reaches the UI delegate (which refuses it and says so) instead of being dropped by
	// WebKit's pop-up blocker before the shell hears of it.
	mac.JavaScriptCanOpenWindowsAutomatically.Set(true)

	sh.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                 "main",
		Title:                appName,
		URL:                  srv.startURL(),
		Width:                1180,
		Height:               820,
		MinWidth:             390,
		MinHeight:            480,
		AllowSimpleEventEmit: false,
		EnableFileDrop:       false,
		Permissions:          deny,
		DevToolsEnabled:      false,
		Mac:                  application.MacWindow{WebviewPreferences: mac},
		OnBeforeNavigate:     sh.onBeforeNavigate,
		OnDownloadStarting:   sh.onDownloadStarting,
		OnDownloadFinished:   sh.onDownloadFinished,
		OnTitleChanged:       sh.onTitleChanged,
	})
	sh.window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { note("wails runtime ready") })

	go sh.commands(app, os.Stdin)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() {
		<-sig
		note("asked to stop by a signal")
		app.Quit()
	}()

	err = app.Run()
	note("window closed")
	return err
}

// onBeforeNavigate is nav.rs's decision, answered at once on the main thread. A question is never put from here.
func (sh *shell) onBeforeNavigate(_ application.Window, r application.NavigationRequest) bool {
	d := nav.DecideString(r.URL, sh.port)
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
			url := r.URL
			application.InvokeAsync(func() { sh.window.SetURL(url) })
		case nav.OfferExternal:
			sh.offerOutside(r.URL)
		}
		return false
	}
	switch d {
	case nav.Allow:
		return true
	case nav.OfferExternal:
		sh.offerOutside(r.URL)
		note("navigation refused, offered outside: %s %s", scheme(r.URL), hostOf(r.URL))
	default:
		note("navigation refused: scheme %s", scheme(r.URL))
	}
	return false
}

// offerOutside would ask whether to open the address in the browser. The question is put later, off the webview's
// callback, one at a time; here it is only noted, and answered no.
func (sh *shell) offerOutside(raw string) {
	u, err := nav.Parse(raw)
	if err != nil {
		return
	}
	q, ok := outside.Prepare(u, sh.port)
	if !ok || !sh.asking.Start() {
		return
	}
	go func() {
		defer sh.asking.Done()
		application.InvokeSync(func() {})
		note("question (not shown, answered no): %s %s at %s", q.Title, nav.Display(q.URL), nav.DisplayHost(q.URL))
	}()
}

func (sh *shell) onTitleChanged(w application.Window, title string) {
	t := nav.WindowTitle(title)
	note("page title: %s", t)
	w.SetTitle(t)
}

// onDownloadStarting answers on the main thread with a path in a fresh private folder, or refuses.
func (sh *shell) onDownloadStarting(_ application.Window, r application.DownloadRequest) string {
	if !nav.IsAppDownloadString(r.URL, sh.port) {
		note("download refused: scheme %s", scheme(r.URL))
		return ""
	}
	if sh.inFlight.Add(1) > maxInFlight {
		sh.inFlight.Add(-1)
		note("download refused: too many in flight")
		return ""
	}
	name := filename.Sanitise(r.SuggestedFilename)
	id := make([]byte, 8)
	rand.Read(id)
	dir := filepath.Join(sh.downloadsDir, hex.EncodeToString(id))
	if err := os.Mkdir(dir, 0o700); err != nil {
		sh.inFlight.Add(-1)
		note("download refused: %v", err)
		return ""
	}
	note("download started: suggested %q, kept as %q", r.SuggestedFilename, name)
	return filepath.Join(dir, name)
}

// onDownloadFinished moves the file where the save dialog would have put it, off the main thread.
func (sh *shell) onDownloadFinished(_ application.Window, r application.DownloadResult) {
	go func() {
		defer sh.inFlight.Add(-1)
		defer os.RemoveAll(filepath.Dir(r.Path))
		if !r.Success {
			note("download did not finish: %s", clip(printable(r.Error), 160))
			return
		}
		if fi, err := os.Lstat(r.Path); err != nil || !fi.Mode().IsRegular() {
			note("download did not finish: no file")
			return
		}
		dest := filepath.Join(sh.saveDir, filepath.Base(r.Path))
		err := moveFile(r.Path, dest)
		note("download placed: %v %s", err == nil, filepath.Base(dest))
	}()
}

func moveFile(from, to string) error {
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(to)
		return err
	}
	return errors.Join(out.Close(), os.Remove(from))
}

func (sh *shell) commands(app *application.App, in io.Reader) {
	s := bufio.NewScanner(in)
	for s.Scan() {
		cmd, arg, _ := strings.Cut(strings.TrimSpace(s.Text()), " ")
		switch cmd {
		case "go":
			if !strings.HasPrefix(arg, "/") {
				note("command refused: go needs a path")
				continue
			}
			sh.window.SetURL(fmt.Sprintf("http://127.0.0.1:%d%s", sh.port, arg))
		case "url":
			note("url: %s", sh.window.URL())
		case "windows":
			note("windows: wails=%d %s", len(app.Window.GetAll()), nativeWindows())
		case "quit":
			app.Quit()
			return
		case "":
		default:
			note("command refused: %s", clip(printable(cmd), 40))
		}
	}
	note("standard input closed")
	app.Quit()
}

// scheme is the address's scheme, for the notes.
func scheme(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return strings.ToLower(u.Scheme)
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

// printable keeps the printable ASCII of a text that is only noted.
func printable(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c > ' ' && c < 0x7f {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
