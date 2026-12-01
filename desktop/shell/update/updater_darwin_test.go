package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

type tarEntry struct {
	name, body, link string
	typ              byte
	mode             int64
}

// goTarGz writes a .app.tar.gz with Go's archive/tar, laid out as the Tauri bundler lays it out.
func goTarGz(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Linkname: e.link, ModTime: time.Now()}
		if e.typ == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

func plist(version string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleExecutable</key><string>scriobh-desktop</string><key>CFBundleIdentifier</key><string>app.scriobh</string><key>CFBundleShortVersionString</key><string>` + version + `</string></dict></plist>`
}

func tauriAppTarGz(t *testing.T, version string) []byte {
	return goTarGz(t, []tarEntry{
		{name: "Scriobh.app/", typ: tar.TypeDir, mode: 0o755},
		{name: "Scriobh.app/Contents/", typ: tar.TypeDir, mode: 0o755},
		{name: "Scriobh.app/Contents/Info.plist", typ: tar.TypeReg, mode: 0o644, body: plist(version)},
		{name: "Scriobh.app/Contents/MacOS/", typ: tar.TypeDir, mode: 0o755},
		{name: "Scriobh.app/Contents/MacOS/scriobh-desktop", typ: tar.TypeReg, mode: 0o755, body: "#!/bin/sh\necho " + version + "\n"},
		{name: "Scriobh.app/Contents/MacOS/scriobh-desktop-server", typ: tar.TypeReg, mode: 0o755, body: "server " + version},
	})
}

// bsdTarGz makes the archive the way docs/plans/DESKTOP-WAILS.md W3 says the Wails package is made:
// `COPYFILE_DISABLE=1 tar -C <dir> -czf … Scriobh.app`.
func bsdTarGz(t *testing.T, version string) []byte {
	t.Helper()
	dir := t.TempDir()
	app := filepath.Join(dir, "Scriobh.app")
	writeApp(t, app, version)
	out := filepath.Join(t.TempDir(), "pkg.app.tar.gz")
	cmd := exec.Command("/usr/bin/tar", "-C", dir, "-czf", out, "Scriobh.app")
	cmd.Env = append(os.Environ(), "COPYFILE_DISABLE=1")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeApp(t *testing.T, app, version string) {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755))
	must(os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist(version)), 0o644))
	must(os.WriteFile(filepath.Join(app, "Contents", "MacOS", "scriobh-desktop"), []byte("#!/bin/sh\necho "+version+"\n"), 0o755))
	must(os.WriteFile(filepath.Join(app, "Contents", "MacOS", "scriobh-desktop-server"), []byte("server "+version), 0o755))
}

func installedVersion(t *testing.T, app string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "<key>CFBundleShortVersionString</key><string>")
	s = s[i+len("<key>CFBundleShortVersionString</key><string>"):]
	return s[:strings.Index(s, "<")]
}

// rollbackSetup is a fake installed Scriobh.app of 2.3.0 in a folder of its own, an updater that runs from it, and the
// system's temporary folder pointed at a folder the test can look into.
func rollbackSetup(t *testing.T) (app, tmp string, g *githubStandIn, h *fakeHost, r testRelease, u *Updater) {
	t.Helper()
	apps := t.TempDir()
	app = filepath.Join(apps, "Scriobh.app")
	writeApp(t, app, "2.3.0")
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", "only-in-2.3.0"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp = t.TempDir()
	t.Setenv("TMPDIR", tmp)
	g, h, r = newStandIn(t), newFakeHost(), newRelease(t)
	u = testUpdater(t, g, h, Config{Endpoint: testEndpoint, PublicKey: r.pubText, Version: "2.3.0", Bundle: policy.App, OS: policy.Macos, Arch: runtime.GOARCH})
	u.executable = func() (string, error) { return filepath.Join(app, "Contents", "MacOS", "scriobh-desktop"), nil }
	u.args = func() []string { return nil }
	yes(t, u)
	return
}

func publishFor(t *testing.T, g *githubStandIn, r testRelease, version string, pkg []byte) {
	t.Helper()
	key := policy.PlatformKey(policy.Macos, runtime.GOARCH, policy.App)
	url := assetURL(version, "Scriobh_"+version+"_aarch64.app.tar.gz")
	g.serveBytes(hostPath(testEndpoint), manifestJSON(t, version, map[string][2]string{key: {url, r.sig(t, pkg, version)}}))
	g.serveBytes(hostPath(url), pkg)
}

func TestTheGoUpdaterInstallsATauriFormatAppOfAHigherVersion(t *testing.T) {
	for name, make := range map[string]func(*testing.T, string) []byte{"tauri bundler layout": tauriAppTarGz, "tar -C dir -czf": bsdTarGz} {
		t.Run(name, func(t *testing.T) {
			app, tmp, g, h, r, u := rollbackSetup(t)
			publishFor(t, g, r, "9.9.9", make(t, "9.9.9"))
			u.manualRun()
			if p := u.Phase(); p.Stage != policy.Ready || p.Version != "9.9.9" {
				t.Fatalf("%+v %v", p, h.all())
			}
			if !u.doRestart(false) {
				t.Fatalf("the restart stopped: %v", h.all())
			}
			select {
			case <-h.restarted:
			case <-time.After(5 * time.Second):
				t.Fatal("never restarted")
			}
			// the new bundle is in place
			if v := installedVersion(t, app); v != "9.9.9" {
				t.Fatalf("installed %s", v)
			}
			if _, err := os.Stat(filepath.Join(app, "Contents", "MacOS", "only-in-2.3.0")); err == nil {
				t.Fatal("the old bundle's file is in the new one")
			}
			// and the old one is gone, as the Tauri plugin leaves it: it went with the temporary folders; nothing of
			// either is left beside the app or in the temporary folder
			if entries, _ := os.ReadDir(filepath.Dir(app)); len(entries) != 1 {
				t.Fatalf("beside the app: %v", entries)
			}
			if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
				t.Fatalf("left in the temporary folder: %v", entries)
			}
			// the kept package is gone and no failure waits to be said
			if _, ok := u.cache.Load(); ok || u.markers.FailurePending() {
				t.Fatal("the cache or a failure is left")
			}
			// in this order: the question, save now, the server, the windows, the restart
			var steps []string
			for _, e := range h.all() {
				for _, s := range []string{"ask: Restart to update", "save-now", "stop-server", "hide-windows", "restart"} {
					if strings.HasPrefix(e, s) {
						steps = append(steps, s)
					}
				}
			}
			if strings.Join(steps, ",") != "ask: Restart to update,save-now,stop-server,hide-windows,restart" {
				t.Fatal(steps)
			}
			// the new program runs
			out, err := exec.Command(filepath.Join(app, "Contents", "MacOS", "scriobh-desktop")).Output()
			if err != nil || strings.TrimSpace(string(out)) != "9.9.9" {
				t.Fatal(string(out), err)
			}
		})
	}
}

func TestAnInstallThatFailsLeavesTheOldAppAndIsSaidOnceAtTheNextStart(t *testing.T) {
	app, _, g, h, r, u := rollbackSetup(t)
	// signed, so it passes every check, but it cannot be extracted here (a path that leaves its folder)
	bad := goTarGz(t, []tarEntry{
		{name: "Scriobh.app/", typ: tar.TypeDir, mode: 0o755},
		{name: "Scriobh.app/../../escaped", typ: tar.TypeReg, mode: 0o644, body: "x"},
	})
	publishFor(t, g, r, "9.9.9", bad)
	u.manualRun()
	if !u.doRestart(true) {
		t.Fatal(h.all())
	}
	<-h.restarted
	if v := installedVersion(t, app); v != "2.3.0" {
		t.Fatalf("installed %s", v)
	}
	if !u.markers.FailurePending() {
		t.Fatal("the failure is not kept")
	}
	h2 := newFakeHost()
	u2 := testUpdater(t, nil, h2, Config{Endpoint: testEndpoint, PublicKey: r.pubText, Version: "2.3.0", Bundle: policy.App, OS: policy.Macos, Arch: runtime.GOARCH, MarkersDir: u.cfg.MarkersDir, CacheDir: u.cfg.CacheDir})
	u2.sayWhatIsDue()
	u2.sayWhatIsDue()
	n := 0
	for _, i := range h2.infoList() {
		if strings.HasPrefix(i, "The update could not be installed") && strings.Contains(i, "https://github.com/someone/scriobh/releases/latest") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("said %d times: %v", n, h2.infoList())
	}
}

func TestAnAppThatCannotBeReplacedWhereItIsIsToldAndNotChanged(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	app := filepath.Join(t.TempDir(), "AppTranslocation", "ABC", "d", "Scriobh.app")
	writeApp(t, app, "2.3.0")
	u := testUpdater(t, g, h, Config{Endpoint: testEndpoint, PublicKey: r.pubText, Version: "2.3.0", Bundle: policy.App, OS: policy.Macos, Arch: runtime.GOARCH})
	u.executable = func() (string, error) { return filepath.Join(app, "Contents", "MacOS", "scriobh-desktop"), nil }
	yes(t, u)
	publishFor(t, g, r, "9.9.9", tauriAppTarGz(t, "9.9.9"))
	u.manualRun()
	if u.doRestart(false) || !h.said("Scríobh cannot update from here") || h.has("stop-server") || h.has("ask: Restart") {
		t.Fatal(h.all())
	}
	if installedVersion(t, app) != "2.3.0" {
		t.Fatal("changed")
	}
}

func TestTextThatMayNotBeSavedIsAskedAboutWithKeepWritingFirst(t *testing.T) {
	app, _, g, h, r, u := rollbackSetup(t)
	publishFor(t, g, r, "9.9.9", tauriAppTarGz(t, "9.9.9"))
	u.manualRun()
	// a writing page is open and nobody could be asked: the person is asked, and a close keeps writing
	h.paths = []string{"/p/the-salt-road/d/doc_1"}
	var buttons []string
	h.askSafe = func(title, safe, other string) string { buttons = []string{safe, other}; return "" }
	if u.doRestart(false) || h.has("stop-server") {
		t.Fatal(h.all())
	}
	if strings.Join(buttons, ",") != "Keep Writing,Update Anyway" || installedVersion(t, app) != "2.3.0" {
		t.Fatal(buttons)
	}
	// "Update Anyway", explicitly, goes on
	h.askSafe = func(title, safe, other string) string { return other }
	if !u.doRestart(false) {
		t.Fatal(h.all())
	}
	<-h.restarted
	if installedVersion(t, app) != "9.9.9" {
		t.Fatal("not installed")
	}
}
