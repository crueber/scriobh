package cli

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/crueber/scriobh/internal/desktopsock"
)

// A desktop instance takes REST and MCP on its socket only (docs/plans/DESKTOP-IPC.md): its window's port answers
// nobody but its own window. The server address "unix:<path>" names that socket; with no address configured at all,
// the socket of a desktop instance on this computer is found through <data>/desktop/socket. Before a key is sent the
// socket must be the person's own and its folder writable by nobody else.

// unixPrefix starts a server address that names a socket.
const unixPrefix = "unix:"

// socketURL is the URL a socket's requests are made to: the server takes exactly this Host on its socket.
var socketURL = &url.URL{Scheme: "http", Host: desktopsock.Host}

// isSocketAddr reports whether a server address names a socket.
func isSocketAddr(s string) bool { return strings.HasPrefix(s, unixPrefix) }

// socketPath is the path of a "unix:<path>" address, checked for shape.
func socketPath(s string) (string, error) {
	p := strings.TrimPrefix(s, unixPrefix)
	p = strings.TrimPrefix(p, "//") // unix:///path is accepted too
	if p == "" || !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		return "", &UsageError{Msg: "a socket address is unix:<absolute path>", Hint: "For example unix:" + filepath.Join(string(filepath.Separator)+"path", "to", "scriobh.sock") + "; a desktop instance records its own in <data folder>/desktop/socket"}
	}
	return filepath.Clean(p), nil
}

// desktopDataDir is where a desktop instance on this computer keeps its data, by the server's own rule: SCRIOBH_DATA_DIR
// when it is set, otherwise the system's place (desktopsock.DataDir). Empty when it cannot be known.
func (rt *Runtime) desktopDataDir() string {
	if d := rt.Getenv("SCRIOBH_DATA_DIR"); d != "" {
		return d
	}
	d, err := desktopsock.DataDir(runtime.GOOS, func(k string) (string, bool) {
		v := rt.Getenv(k)
		if k == "HOME" && v == "" {
			v = rt.home()
		}
		return v, v != ""
	})
	if err != nil {
		return ""
	}
	return d
}

// desktopSocket is the socket a desktop instance on this computer recorded, when there is one and it exists.
func (rt *Runtime) desktopSocket() string {
	dir := rt.desktopDataDir()
	if dir == "" {
		return ""
	}
	p, err := desktopsock.Find(dir)
	if err != nil {
		return ""
	}
	if _, err := os.Lstat(p); err != nil {
		return ""
	}
	return p
}

// desktopWindowPort reports whether base is the loopback address of a desktop instance's window on this computer:
// the port its data folder remembers. Such an address answers only its own window; the CLI uses the socket.
func (rt *Runtime) desktopWindowPort(base *url.URL) (socket string, yes bool) {
	if base.Scheme != "http" || !isLoopback(base) || base.Port() == "" {
		return "", false
	}
	dir := rt.desktopDataDir()
	if dir == "" {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(dir, desktopsock.Folder, "port"))
	if err != nil || len(raw) > 16 {
		return "", false
	}
	if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err != nil || strconv.Itoa(n) != base.Port() {
		return "", false
	}
	p, _ := desktopsock.Find(dir)
	return p, true
}

// desktopPortFail is the error for a saved address that is a desktop instance's window.
func desktopPortFail(base *url.URL, socket string) *Fail {
	use := "unix:<path>, the path in <data folder>/desktop/socket"
	if socket != "" {
		use = unixPrefix + socket
	}
	return &Fail{Code: "desktop_socket", Exit: ExitUsage,
		Message: base.String() + " is a desktop Scríobh's window, which answers only its own window. The desktop app takes the command line and MCP on its socket.",
		Hint:    "Use --server " + use + " (or set SCRIOBH_URL to it, or log in again with it). With no server configured at all, the CLI finds the desktop app's socket by itself."}
}

// socketClient is hc, made to reach the socket at path whatever a URL names, with no proxy. The socket is checked first:
// it must be the person's own, in a folder nobody else can write to, or no key is sent to it.
func socketClient(hc *http.Client, path string) (*http.Client, error) {
	if err := desktopsock.Check(path); err != nil {
		return nil, &Fail{Code: "socket_refused", Exit: ExitUsage, Message: "The socket " + path + " was not used, so the key was not sent: " + err.Error(),
			Hint: "A desktop Scríobh makes its socket for the person who runs it, in a folder only they can write to."}
	}
	c := *hc
	c.Transport = &http.Transport{
		Proxy: nil,
		// The program listening there must be the person's own (its peer credentials), or the request, and the key in it,
		// is not sent.
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return desktopsock.Dial(ctx, path) },
	}
	return &c, nil
}
