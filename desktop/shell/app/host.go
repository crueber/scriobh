package app

import (
	"os"
	"os/exec"
	"runtime"

	"github.com/crueber/scriobh/desktop/shell/launch"
	"github.com/crueber/scriobh/desktop/shell/update"
	"github.com/crueber/scriobh/desktop/shell/update/install"
	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

// host is what the app does for the updater (update.Host): the dialogs, the menu, the pages, the server and the
// restart. Every method is called from a goroutine of the updater's, never from the main thread.
type host struct{ sh *shell }

var _ update.Host = (*host)(nil)

func (h *host) Info(title, body string) { h.sh.dialogs.InfoWait(title, body) }

func (h *host) Ask(title, body, yes, no string) bool {
	return h.sh.dialogs.AskWait(title, body, yes, no)
}

func (h *host) AskSafeFirst(title, body, safe, other string) string {
	return h.sh.dialogs.AskSafeFirstLabel(title, body, safe, other)
}

func (h *host) Note(line string) { note("%s", line) }

func (h *host) SetUpdateItem(text string, enabled bool) { h.sh.menu.setUpdateItem(text, enabled) }

func (h *host) SetAutomaticItem(checked, enabled bool) { h.sh.menu.setAutomaticItem(checked, enabled) }

func (h *host) MainPaths() []string { return h.sh.mainPaths() }

func (h *host) Quitting() bool {
	h.sh.mu.Lock()
	defer h.sh.mu.Unlock()
	return h.sh.phase == quitting
}

// SaveNow asks the running server, over its socket with the key derived from the launch token, to have its open writing
// pages save.
func (h *host) SaveNow() (policy.SaveRound, error) {
	socket, key, ok := h.sh.serverAccess()
	if !ok {
		return policy.SaveRound{}, errNoServer
	}
	r, err := launch.SaveNow(socket, key)
	return policy.SaveRound{N: r.N, Pages: r.Pages}, err
}

func (h *host) SaveStatus(round int64) (policy.SaveStatus, error) {
	socket, key, ok := h.sh.serverAccess()
	if !ok {
		return policy.SaveStatus{}, errNoServer
	}
	s, err := launch.SaveStatusOf(socket, key, round)
	return policy.SaveStatus{Pending: s.Pending, Unsaved: s.Unsaved, Gone: s.Gone}, err
}

func (h *host) StopServer() { h.sh.stopServer() }

// HideWindows hides the window without closing it: closing the last one would end the app in the middle of an
// install.
func (h *host) HideWindows() {
	if w := h.sh.mainWindow(); w != nil {
		w.Hide()
	}
}

func (h *host) OfferOutside(address string) { h.sh.offerOutside(address) }

// Restart quits and starts the app again. The server is stopped first, cleanly; the new app is started only once this
// one has let go of its single-instance lock (afterShutdown).
func (h *host) Restart() {
	h.sh.stopServer()
	h.sh.mu.Lock()
	h.sh.relaunch = true
	h.sh.mu.Unlock()
	h.sh.app.Quit()
}

type noServer struct{}

func (noServer) Error() string { return "the server is not running" }

var errNoServer error = noServer{}

// relaunch starts this app again: the .app bundle through Launch Services on macOS, the AppImage or the program
// elsewhere.
func relaunch() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// A development build keeps its switches (its data folder, its server); a release build is started plain.
	var args []string
	if devBuild {
		args = os.Args[1:]
	}
	if runtime.GOOS == "darwin" {
		if bundle, ok := policy.AppBundleOf(exe); ok {
			return install.Relaunch(bundle, args)
		}
		cmd := exec.Command(exe, args...)
		cmd.SysProcAttr = detached()
		return cmd.Start()
	}
	if image := policy.AppImagePath(); runtime.GOOS == "linux" && image != "" {
		return install.Relaunch(image, args)
	}
	return install.Relaunch(exe, args)
}

// versionText is the version stamped into this build.
func versionText() string {
	if v := update.BuildVersion(); v != "" {
		return v
	}
	return "(development build)"
}
