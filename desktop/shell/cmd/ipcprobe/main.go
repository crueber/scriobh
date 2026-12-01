// Command ipcprobe is a development probe for the desktop IPC design: the window loads its pages from the shell's own
// scheme (wails://localhost on macOS) and the shell's asset middleware passes each request, over a Unix socket, to an
// HTTP server that holds no network port. The server here is a throwaway handler (backend.go), not Scríobh. It is not
// the shell and is never packaged.
//
// It writes notes on standard error ("shell: ..." from the shell side, "probe: {json}" from the server side) for
// desktop/shell/scripts/ipcprobe.sh to check, and takes commands on standard input:
//
//	go <path>   load wails://localhost<path> in the window
//	url         note the address the window shows
//	quit        quit
//
//	ipcprobe --sock-dir <dir> --save-dir <dir> [--direct] [--netlock all|loopback|off] [--lock-port 9]
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// origin is the window's one origin: the scheme Wails registers on the webview, and its host.
const (
	appScheme = "wails"
	appHost   = "localhost"
	origin    = appScheme + "://" + appHost
)

var noteMu sync.Mutex

func note(format string, args ...any) {
	noteMu.Lock()
	defer noteMu.Unlock()
	fmt.Fprintf(os.Stderr, "shell: "+format+"\n", args...)
}

func main() {
	sockDir := flag.String("sock-dir", "", "a private folder for the server's socket")
	saveDir := flag.String("save-dir", "", "where downloads are written")
	direct := flag.Bool("direct", false, "serve the probe handler in the middleware itself, without the socket")
	netlock := flag.String("netlock", "all", "the webview's network lock: all (no exclusion), loopback (127.0.0.1 excluded), off")
	lockPort := flag.String("lock-port", "9", "the loopback port the lock's proxy points at")
	flag.Parse()
	if *sockDir == "" || *saveDir == "" {
		fmt.Fprintln(os.Stderr, "usage: ipcprobe --sock-dir <dir> --save-dir <dir> [--direct] [--netlock all|loopback|off]")
		os.Exit(2)
	}
	if err := run(*sockDir, *saveDir, *direct, *netlock, *lockPort); err != nil {
		note("error: %v", err)
		os.Exit(1)
	}
}

func run(sockDir, saveDir string, direct bool, netlock, lockPort string) error {
	backend := newBackend(netlock == "off")
	var proxy http.Handler
	if direct {
		proxy = backend
		note("mode: direct (handler inside the middleware)")
	} else {
		if err := os.MkdirAll(sockDir, 0o700); err != nil {
			return err
		}
		if err := os.Chmod(sockDir, 0o700); err != nil {
			return err
		}
		sock := filepath.Join(sockDir, "s")
		_ = os.Remove(sock)
		ln, err := net.Listen("unix", sock)
		if err != nil {
			return err
		}
		if err := os.Chmod(sock, 0o600); err != nil {
			return err
		}
		srv := &http.Server{Handler: backend, ReadHeaderTimeout: 10 * time.Second}
		go srv.Serve(ln)
		defer srv.Close()
		note("mode: socket %s", sock)
		proxy = socketProxy(sock)
	}

	switch netlock {
	case "all":
		note("webview network locked, nothing excluded: %v", lockWebViewNetwork(lockPort, false))
	case "loopback":
		note("webview network locked, 127.0.0.1 excluded: %v", lockWebViewNetwork(lockPort, true))
	default:
		note("webview network not locked")
	}

	app := application.New(application.Options{
		Name:              "Scriobh IPC probe",
		Services:          nil,
		RawMessageHandler: nil,
		Assets: application.AssetOptions{
			Middleware: func(http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					serveApp(w, r, proxy)
				})
			},
		},
		Logger:   slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		LogLevel: slog.LevelWarn,
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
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
	mac.JavaScriptCanOpenWindowsAutomatically.Set(true)

	var window *application.WebviewWindow
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                 "main",
		Title:                "Scriobh IPC probe",
		URL:                  origin + "/",
		Width:                900,
		Height:               700,
		AllowSimpleEventEmit: false,
		EnableFileDrop:       false,
		Permissions:          deny,
		DevToolsEnabled:      false,
		Mac:                  application.MacWindow{WebviewPreferences: mac},
		OnBeforeNavigate: func(_ application.Window, r application.NavigationRequest) bool {
			ok := ownOrigin(r.URL)
			if !ok {
				note("navigation refused: main=%v new=%v %s", r.IsMainFrame, r.IsNewWindow, clip(r.URL, 100))
			} else if r.IsNewWindow {
				note("new window refused (own origin, loaded in place): %s", clip(r.URL, 100))
				u := r.URL
				application.InvokeAsync(func() { window.SetURL(u) })
				return false
			}
			return ok
		},
		OnDownloadStarting: func(_ application.Window, r application.DownloadRequest) string {
			if !ownOrigin(r.URL) && !strings.HasPrefix(r.URL, "blob:"+origin+"/") {
				note("download refused: %s", clip(r.URL, 100))
				return ""
			}
			name := filepath.Base(filepath.Clean("/" + r.SuggestedFilename))
			if name == "/" || name == "." {
				name = "download"
			}
			p := filepath.Join(saveDir, fmt.Sprintf("%d-%s", r.ID, name))
			note("download started: %s suggested %q", clip(r.URL, 100), r.SuggestedFilename)
			return p
		},
		OnDownloadFinished: func(_ application.Window, r application.DownloadResult) {
			size := int64(-1)
			if fi, err := os.Stat(r.Path); err == nil {
				size = fi.Size()
			}
			note("download finished: success=%v size=%d %s %s", r.Success, size, filepath.Base(r.Path), clip(r.Error, 80))
		},
		OnTitleChanged: func(w application.Window, title string) { note("page title: %s", title) },
	})
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { note("wails runtime ready") })

	go commands(app, window, os.Stdin)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() {
		<-sig
		app.Quit()
	}()
	err := app.Run()
	note("window closed")
	return err
}

// ownOrigin reports whether raw is on the window's own origin: the scheme and host exactly, no user, no port.
func ownOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && strings.EqualFold(u.Scheme, appScheme) && u.Host == appHost && u.User == nil
}

// wailsHeaders are what Wails adds to a request on its way from the webview; none reaches the server.
var wailsHeaders = []string{"X-Wails-Window-Id", "X-Wails-Window-Name", "X-Wails-Request-Id", "X-Wails-Body-Encoding", "X-Wails-Body-Type"}

// serveApp is the asset middleware: the app's requests go to the server, Wails' own routes and other hosts get 403.
func serveApp(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if strings.HasPrefix(r.URL.Path, "/wails/") || r.URL.Path == "/wails" {
		note("asset request for a Wails route refused: %s %s", r.Method, clip(r.URL.Path, 100))
		http.Error(w, "no", http.StatusForbidden)
		return
	}
	if r.Host != appHost {
		note("asset request for another host refused: host=%q %s", r.Host, clip(r.URL.Path, 100))
		http.Error(w, "no", http.StatusForbidden)
		return
	}
	for _, h := range wailsHeaders {
		r.Header.Del(h)
	}
	next.ServeHTTP(w, r)
}

// socketProxy passes a request to the server on the socket and streams the answer back. Nothing is followed, kept or
// rewritten but the address: redirects, cookies and bodies are the webview's and the server's.
func socketProxy(sock string) http.Handler {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
		Proxy:               nil,
		MaxIdleConns:        16,
		IdleConnTimeout:     30 * time.Second,
		DisableCompression:  true,
		ForceAttemptHTTP2:   false,
		MaxIdleConnsPerHost: 16,
	}
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = appHost
			pr.Out.Host = appHost
		},
		Transport:     tr,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return
			}
			note("proxy error: %s %v", clip(r.URL.Path, 80), err)
			http.Error(w, "the server did not answer", http.StatusBadGateway)
		},
	}
}

func commands(app *application.App, w *application.WebviewWindow, in io.Reader) {
	s := bufio.NewScanner(in)
	for s.Scan() {
		cmd, arg, _ := strings.Cut(strings.TrimSpace(s.Text()), " ")
		switch cmd {
		case "go":
			if !strings.HasPrefix(arg, "/") {
				note("command refused: go needs a path")
				continue
			}
			w.SetURL(origin + arg)
		case "url":
			note("url: %s", w.URL())
		case "quit":
			app.Quit()
			return
		case "":
		default:
			note("command refused: %s", clip(cmd, 40))
		}
	}
	app.Quit()
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
