package update

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	updnet "github.com/crueber/scriobh/desktop/shell/update/net"
	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

const macKey = "darwin-aarch64-app"

func macConfig(r testRelease) Config {
	return Config{Endpoint: testEndpoint, PublicKey: r.pubText, Version: "2.3.0", Bundle: policy.App, OS: policy.Macos, Arch: "arm64"}
}

func yes(t *testing.T, u *Updater) {
	t.Helper()
	if err := u.markers.Answer(true); err != nil {
		t.Fatal(err)
	}
}

// publish puts a manifest for version on the stand-in naming one package for key, and the package.
func publish(t *testing.T, g *githubStandIn, version, key string, pkg []byte, sig string) string {
	t.Helper()
	url := assetURL(version, "Scriobh_"+version+"_aarch64.app.tar.gz")
	g.serveBytes(hostPath(testEndpoint), manifestJSON(t, version, map[string][2]string{key: {url, sig}}))
	g.serveBytes(hostPath(url), pkg)
	return url
}

// nothingInstalled: the attempt to restart finds nothing to install, says so, and never stops the server.
func nothingInstalled(t *testing.T, u *Updater, h *fakeHost) {
	t.Helper()
	if u.doRestart(true) {
		t.Fatal("a restart went ahead")
	}
	if h.has("stop-server") || h.has("restart") || h.has("hide-windows") {
		t.Fatalf("the app was changed: %v", h.all())
	}
	if _, ok := u.cache.Load(); ok {
		t.Fatal("a package is kept")
	}
}

// ---- the refusals of docs/UPDATES.md "Testing", item 4, against a local manifest server

func TestRefusalAAPackageSignedWithAnotherKey(t *testing.T) {
	g, h, r, other := newStandIn(t), newFakeHost(), newRelease(t), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	pkg := []byte("a package signed with another key")
	url := publish(t, g, "9.9.9", macKey, pkg, other.sig(t, pkg, "9.9.9"))
	u.manualRun()
	if !g.askedFor(hostPath(url)) {
		t.Fatal("the package was never fetched, so the signature was never the reason")
	}
	if p := u.Phase(); p.Stage != policy.DownloadFailed || !h.said("The update was not installed") {
		t.Fatalf("%+v %v", p, h.all())
	}
	nothingInstalled(t, u, h)
}

func TestRefusalBAPackageChangedByOneByteAfterSigning(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	pkg := []byte("the package as it was signed")
	sig := r.sig(t, pkg, "9.9.9")
	changed := append([]byte(nil), pkg...)
	changed[3] ^= 1
	publish(t, g, "9.9.9", macKey, changed, sig)
	u.manualRun()
	if p := u.Phase(); p.Stage != policy.DownloadFailed || !h.said("The update was not installed") {
		t.Fatalf("%+v %v", p, h.all())
	}
	nothingInstalled(t, u, h)
}

func TestRefusalCAManifestAnnouncingALowerVersion(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	for _, v := range []string{"2.2.9", "2.3.0", "2.3.0-rc.1", "1.0.0"} {
		pkg := []byte("an older package " + v)
		url := publish(t, g, v, macKey, pkg, r.sig(t, pkg, v))
		u.manualRun()
		if g.askedFor(hostPath(url)) {
			t.Fatalf("%s: an older package was fetched", v)
		}
		if p := u.Phase(); p.Stage != policy.Idle || !h.said("Scríobh is up to date") {
			t.Fatalf("%s: %+v %v", v, p, h.all())
		}
	}
	nothingInstalled(t, u, h)
}

func TestRefusalDANewerVersionWithTheOldPackageAndSignature(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	// N+1 announced, with N's package and N's genuine signature: refused by the signed version.
	pkg := []byte("the genuine package of 2.3.0")
	url := publish(t, g, "2.3.1", macKey, pkg, r.sig(t, pkg, "2.3.0"))
	u.manualRun()
	if !g.askedFor(hostPath(url)) {
		t.Fatal("never fetched")
	}
	if p := u.Phase(); p.Stage != policy.DownloadFailed || !h.has("note: the downloaded package was refused: "+ErrSignedVersionMismatch.Error()) {
		t.Fatalf("%+v %v", p, h.all())
	}
	nothingInstalled(t, u, h)
}

func TestRefusalEAManifestWithNoEntryForThisPlatform(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	pkg := []byte("a package for another system")
	// darwin-aarch64 (bare) and the other macOS architecture are not this install's key
	g.serveBytes(hostPath(testEndpoint), manifestJSON(t, "9.9.9", map[string][2]string{
		"darwin-aarch64":        {assetURL("9.9.9", "a"), r.sig(t, pkg, "9.9.9")},
		"darwin-x86_64-app":     {assetURL("9.9.9", "b"), r.sig(t, pkg, "9.9.9")},
		"linux-x86_64-appimage": {assetURL("9.9.9", "c"), r.sig(t, pkg, "9.9.9")},
	}))
	u.manualRun()
	if p := u.Phase(); p.Stage != policy.Available || p.Why != policy.NoPackage || !h.said("Version 9.9.9 exists") {
		t.Fatalf("%+v %v", p, h.all())
	}
	if g.askedFor("/v9.9.9/") {
		t.Fatal("a package for another key was fetched")
	}
	nothingInstalled(t, u, h)
}

func TestRefusalFAManifestThatIsNotJSON(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	for _, body := range []string{"<html>not json</html>", `{"version":"9.9.9","platforms":`, `{"platforms":{}}`, `{"version":"9.9.9","url":"https://x","signature":"y"}`, `{"version":"9.9.9","pub_date":"yesterday","platforms":{}}`, `[1,2]`, ``} {
		g.serveBytes(hostPath(testEndpoint), []byte(body))
		u.manualRun()
		if p := u.Phase(); p.Stage != policy.Idle || !h.said("Could not check for updates") {
			t.Fatalf("%q: %+v %v", body, p, h.all())
		}
	}
	nothingInstalled(t, u, h)
}

func TestRefusalGADebIsToldAndNeverInstalls(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	cfg := Config{Endpoint: testEndpoint, PublicKey: r.pubText, Version: "2.3.0", Bundle: policy.Deb, OS: policy.Linux, Arch: "amd64"}
	u := testUpdater(t, g, h, cfg)
	yes(t, u)
	pkg := []byte("!<arch>\ndebian-binary a .deb")
	url := assetURL("9.9.9", "Scriobh_9.9.9_amd64.deb")
	g.serveBytes(hostPath(testEndpoint), manifestJSON(t, "9.9.9", map[string][2]string{"linux-x86_64-deb": {url, r.sig(t, pkg, "9.9.9")}}))
	g.serveBytes(hostPath(url), pkg)
	u.manualRun()
	if p := u.Phase(); p.Stage != policy.Available || p.Why != policy.NotByItself || !h.said("Scríobh 9.9.9 is available") {
		t.Fatalf("%+v %v", p, h.all())
	}
	if o := h.offers(); len(o) != 1 || o[0] != "https://github.com/someone/scriobh/releases/latest" {
		t.Fatal(o)
	}
	u.background(background)
	if g.askedFor(hostPath(url)) {
		t.Fatal("a .deb was downloaded")
	}
	if u.doRestart(true) || h.has("stop-server") || h.has("restart") {
		t.Fatal("a .deb reached the installer")
	}
}

// ---- the build with no endpoint

func TestABuildWithNoEndpointNeverDials(t *testing.T) {
	cfg := BuildConfig()
	if cfg.Endpoint != "" || cfg.PublicKey != "" || BuildVersion() != "" {
		t.Fatalf("the test binary was built with update values: %+v", cfg)
	}
	g, h := newStandIn(t), newFakeHost()
	cfg.MarkersDir, cfg.CacheDir = filepath.Join(t.TempDir(), "config"), filepath.Join(t.TempDir(), "cache")
	var made atomic.Int64
	u := New(cfg, h, Debug{CheckNow: true, RestartWhenReady: true})
	u.newClient = func() *updnet.Client { made.Add(1); return g.client() }
	u.sleep = func(time.Duration) {}
	// even with a yes on record and a package waiting in the cache
	yes(t, u)
	if err := u.cache.Store("9.9.9", []byte(manifestJSON(t, "9.9.9", nil)), []byte("x")); err != nil {
		t.Fatal(err)
	}
	if u.On() {
		t.Fatal("an unstamped build is on")
	}
	u.Init()
	if h.autoItem != [2]bool{false, false} {
		t.Fatal("the switch is offered in a build with no source")
	}
	u.background(background)
	u.background(debugSwitch)
	u.manualRun()
	u.restoreKept()
	u.WindowIsUp()
	u.OnUpdatesItem()
	u.OnAutomaticItem()
	if u.doRestart(true) {
		t.Fatal("restarted")
	}
	time.Sleep(300 * time.Millisecond)
	g.mu.Lock()
	dials := g.dials
	g.mu.Unlock()
	if made.Load() != 0 || dials != 0 || len(g.requests()) != 0 {
		t.Fatalf("a build with no endpoint made a client (%d), dialled (%d) or asked (%v)", made.Load(), dials, g.requests())
	}
	if !h.said("Updates are not set up in this build") {
		t.Fatal(h.all())
	}
	if h.has("ask-safe: Check for updates automatically?") {
		t.Fatal("the first question was asked in a build with no source")
	}
	for _, c := range []Config{
		{Endpoint: testEndpoint, PublicKey: "", Version: "2.3.0"},
		{Endpoint: testEndpoint, PublicKey: "REPLACE-ME", Version: "2.3.0"},
		{Endpoint: testEndpoint, PublicKey: "bm90IGEga2V5", Version: "2.3.0"},
		{Endpoint: "https://releases.scriobh.invalid/latest.json", PublicKey: newRelease(t).pubText, Version: "2.3.0"},
		{Endpoint: testEndpoint, PublicKey: newRelease(t).pubText, Version: "not a version"},
	} {
		if New(c, h, Debug{}).On() {
			t.Fatalf("%+v is on", c)
		}
	}
}

// ---- the rest of what the updater decides

func TestAPackageIsDownloadedVerifiedAndKeptAcrossARedirectToGitHubsAssetHost(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	pkg := []byte("a signed package")
	url := assetURL("9.9.9", "Scriobh_9.9.9_aarch64.app.tar.gz")
	g.serveBytes(hostPath(testEndpoint), manifestJSON(t, "9.9.9", map[string][2]string{macKey: {url, r.sig(t, pkg, "9.9.9")}}))
	g.serve(hostPath(url), func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, "https://release-assets.githubusercontent.com/github-production-release-asset/1?sig=x", http.StatusFound)
	})
	g.serveBytes("release-assets.githubusercontent.com/github-production-release-asset/1", pkg)
	u.manualRun()
	if p := u.Phase(); p.Stage != policy.Ready || p.Version != "9.9.9" || !h.said("Scríobh 9.9.9 has been downloaded") {
		t.Fatalf("%+v %v", p, h.all())
	}
	if text, on := h.item, h.itemOn; text != "Restart to Update to 9.9.9…" || !on {
		t.Fatal(text)
	}
	kept, ok := u.cache.Load()
	if !ok || string(kept.Bytes) != string(pkg) || kept.Version != "9.9.9" {
		t.Fatal("not kept")
	}
	// The next start finds it, verifies it again, and says Restart to Update without a request.
	g2 := newStandIn(t)
	u2 := testUpdater(t, g2, newFakeHost(), Config{Endpoint: testEndpoint, PublicKey: r.pubText, Version: "2.3.0", Bundle: policy.App, OS: policy.Macos, Arch: "arm64", MarkersDir: u.cfg.MarkersDir, CacheDir: u.cfg.CacheDir})
	u2.restoreKept()
	if p := u2.Phase(); p.Stage != policy.Ready || len(g2.requests()) != 0 {
		t.Fatalf("%+v %v", p, g2.requests())
	}
	// A kept package that no longer verifies (another key now) is thrown away.
	u3 := testUpdater(t, nil, newFakeHost(), Config{Endpoint: testEndpoint, PublicKey: newRelease(t).pubText, Version: "2.3.0", Bundle: policy.App, OS: policy.Macos, Arch: "arm64", MarkersDir: u.cfg.MarkersDir, CacheDir: u.cfg.CacheDir})
	u3.restoreKept()
	if _, ok := u3.cache.Load(); ok || u3.Phase().Stage != policy.Idle {
		t.Fatal("a package that does not verify was kept")
	}
}

func TestAPackageAddressThatIsNotTheProjectsReleaseIsNeverFetched(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	pkg := []byte("x")
	for _, url := range []string{
		"https://release-assets.githubusercontent.com/x.tar.gz",
		"https://github.com/other/scriobh/releases/download/v9.9.9/x.tar.gz",
		"https://github.com/someone/scriobh/releases/download/v9.9.8/x.tar.gz",
		"https://github.com/someone/scriobh/releases/download/v9.9.9/x.tar.gz?x=1",
	} {
		g.serveBytes(hostPath(testEndpoint), manifestJSON(t, "9.9.9", map[string][2]string{macKey: {url, r.sig(t, pkg, "9.9.9")}}))
		u.manualRun()
		if g.askedFor("x.tar.gz") || u.Phase().Stage == policy.Ready {
			t.Fatalf("%s was fetched", url)
		}
	}
}

func TestAPackageRedirectedOverPlainHTTPIsRefused(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	pkg := []byte("x")
	url := publish(t, g, "9.9.9", macKey, pkg, r.sig(t, pkg, "9.9.9"))
	g.serve(hostPath(url), func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, "http://release-assets.githubusercontent.com/x", http.StatusFound)
	})
	u.manualRun()
	if u.Phase().Stage != policy.DownloadFailed || g.askedFor("release-assets.githubusercontent.com/x") {
		t.Fatal(u.Phase(), g.requests())
	}
}

func TestTheFirstQuestionTakesOnlyTheExplicitLabelAsConsent(t *testing.T) {
	r := newRelease(t)
	for answer, want := range map[string]policy.Consent{
		"Check Automatically":  policy.Yes,
		"Only When I Ask":      policy.No,
		"":                     policy.No,
		"Cancel":               policy.No,
		"check automatically":  policy.No,
		"Check Automatically ": policy.No,
	} {
		h := newFakeHost()
		h.askSafe = func(title, safe, other string) string {
			if safe != "Only When I Ask" || other != "Check Automatically" {
				t.Errorf("buttons %q %q", safe, other)
			}
			return answer
		}
		u := testUpdater(t, nil, h, macConfig(r))
		u.sayWhatIsDue()
		if got := u.consent(); got != want {
			t.Fatalf("%q: %v", answer, got)
		}
	}
	// It waits for a calm page: with a chapter open, it is not asked.
	h := newFakeHost()
	h.paths = []string{"/", "/p/a/d/doc_1"}
	u := testUpdater(t, nil, h, macConfig(r))
	looks := 0
	u.sleep = func(time.Duration) {
		looks++
		if looks == 5 {
			h.mu.Lock()
			h.paths = []string{"/"}
			h.mu.Unlock()
		}
	}
	u.sayWhatIsDue()
	if looks < 6 {
		t.Fatalf("asked after %d looks", looks)
	}
}

func TestTheSwitchIsReadAgainAndABackgroundDownloadStopsWhenItIsTurnedOff(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	pkg := []byte("x")
	url := publish(t, g, "9.9.9", macKey, pkg, r.sig(t, pkg, "9.9.9"))
	started := make(chan struct{})
	g.serve(hostPath(url), func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(started)
		<-req.Context().Done()
	})
	done := make(chan struct{})
	go func() { u.background(background); close(done) }()
	<-started
	u.OnAutomaticItem() // off
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the download went on after the switch was turned off")
	}
	if u.consent() != policy.No || u.Phase().Stage != policy.Idle || !h.has("note: the download was abandoned") {
		t.Fatal(u.consent(), u.Phase(), h.all())
	}
}

func TestOnlyOneInstallCallAndItTakesAPermit(t *testing.T) {
	// The Rust shell's lockdown test held this for updater.rs; this holds it for the Go updater.
	var calls []string
	err := filepath.Walk(".", func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(b)
		if strings.Contains(src, "install.Package(") {
			calls = append(calls, path)
		}
		if n := strings.Count(src, "install.Package("); n > 1 {
			t.Errorf("%s calls install.Package %d times", path, n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0] != "updater.go" {
		t.Fatalf("install.Package is called from %v", calls)
	}
	b, _ := os.ReadFile("updater.go")
	src := string(b)
	fn := src[strings.Index(src, "func (u *Updater) installPackage("):]
	fn = fn[:strings.Index(fn, "\n}\n")]
	if !strings.Contains(fn, "permit policy.InstallPermit") || !strings.Contains(fn, "verifyPackage(") || !strings.Contains(fn, "install.Package(") {
		t.Fatal(fn)
	}
	if strings.Count(src, "u.installPackage(") != 1 || strings.Count(src, "policy.NewInstallPermit(") != 1 {
		t.Fatal("the permit is made, or the install called, in more than one place")
	}
	// the order of a restart
	restart := src[strings.Index(src, "func (u *Updater) doRestart("):]
	order := []string{"policy.NewInstallPermit(", "u.restore(kept)", "u.host.Ask(", "u.savePages()", "u.host.StopServer()", "u.host.HideWindows()", "u.installPackage(", "u.host.Restart()"}
	last := -1
	for _, step := range order {
		i := strings.Index(restart, step)
		if i < last {
			t.Fatalf("%s is out of order", step)
		}
		last = i
	}
}

func TestTheNetworkRulesLiveInOnePlaceAndNothingReadsAnUpdateSourceFromOutside(t *testing.T) {
	err := filepath.Walk(".", func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(b)
		inNet := strings.HasPrefix(path, "net"+string(filepath.Separator))
		for _, forbidden := range []string{`"net/http"`, "http.Client", "http.Transport", "CheckRedirect", "Timeout:", "http.Get(", "DefaultClient", `"crypto/tls"`} {
			if !inNet && strings.Contains(src, forbidden) {
				t.Errorf("%s uses %s; the update client's rules are in update/net only", path, forbidden)
			}
		}
		for _, forbidden := range []string{"DialContext", "RootCAs"} {
			if !inNet && strings.Contains(src, forbidden) {
				t.Errorf("%s points the update client somewhere (%s)", path, forbidden)
			}
		}
		if path != filepath.Join("policy", "env.go") {
			for _, forbidden := range []string{"os.Getenv", "os.LookupEnv", "os.Environ", `"flag"`, "syscall.Getenv"} {
				if strings.Contains(src, forbidden) {
					t.Errorf("%s reads %s; only policy/env.go reads the environment", path, forbidden)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestADownloadDoesNotWaitForAMessageToBeClosed(t *testing.T) {
	g, h, r := newStandIn(t), newFakeHost(), newRelease(t)
	h.block = make(chan struct{})
	u := testUpdater(t, g, h, macConfig(r))
	yes(t, u)
	pkg := []byte("a signed package")
	publish(t, g, "9.9.9", macKey, pkg, r.sig(t, pkg, "9.9.9"))
	done := make(chan struct{})
	go func() { u.manualRun(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the download waited for the person to close a message")
	}
	if p := u.Phase(); p.Stage != policy.Ready {
		t.Fatalf("%+v", p)
	}
	if u.busy.Load() {
		t.Fatal("the busy flag is held while a message is open")
	}
	close(h.block)
	// both messages were soon after the click, and are shown in order once the person closes them
	var titles []string
	for _, i := range h.infoList() {
		titles = append(titles, strings.SplitN(i, " | ", 2)[0])
	}
	if strings.Join(titles, ",") != "Scríobh 9.9.9 is downloading,Scríobh 9.9.9 has been downloaded" {
		t.Fatal(titles)
	}
}
