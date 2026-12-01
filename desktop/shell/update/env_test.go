package update

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"math/big"
	stdnet "net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"aead.dev/minisign"

	updnet "github.com/crueber/scriobh/desktop/shell/update/net"
	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

const testEndpoint = "https://github.com/someone/scriobh/releases/latest/download/latest.json"

// githubStandIn is a local HTTPS server that answers for github.com and GitHub's release-asset host, with a
// certificate made for them in the test and trusted only by the test's client. Every connection the updater makes is
// sent to it; nothing reaches the network.
type githubStandIn struct {
	t     *testing.T
	srv   *httptest.Server
	pool  *x509.CertPool
	mu    sync.Mutex
	files map[string]func(w http.ResponseWriter, r *http.Request)
	asked []string
	dials int
}

func newStandIn(t *testing.T) *githubStandIn {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "github.com stand-in"},
		DNSNames:              []string{"github.com", "release-assets.githubusercontent.com"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	g := &githubStandIn{t: t, pool: x509.NewCertPool(), files: map[string]func(http.ResponseWriter, *http.Request){}}
	g.pool.AddCert(cert)
	g.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.asked = append(g.asked, r.Host+r.URL.Path)
		h := g.files[r.Host+r.URL.Path]
		g.mu.Unlock()
		if h == nil {
			http.NotFound(w, r)
			return
		}
		h(w, r)
	}))
	g.srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	g.srv.StartTLS()
	t.Cleanup(g.srv.Close)
	return g
}

func (g *githubStandIn) serve(hostPath string, h func(w http.ResponseWriter, r *http.Request)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.files[hostPath] = h
}

func (g *githubStandIn) serveBytes(hostPath string, b []byte) {
	g.serve(hostPath, func(w http.ResponseWriter, r *http.Request) { w.Write(b) })
}

func (g *githubStandIn) requests() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.asked...)
}

func (g *githubStandIn) askedFor(part string) bool {
	for _, r := range g.requests() {
		if strings.Contains(r, part) {
			return true
		}
	}
	return false
}

func (g *githubStandIn) client() *updnet.Client {
	l := updnet.DefaultLimits()
	l.Check, l.Connect, l.Idle, l.Download, l.WatchEvery = 5*time.Second, 5*time.Second, 5*time.Second, 10*time.Second, 50*time.Millisecond
	addr := g.srv.Listener.Addr().String()
	return updnet.New(updnet.Options{
		Limits:  l,
		RootCAs: g.pool,
		DialContext: func(ctx context.Context, network, _ string) (stdnet.Conn, error) {
			g.mu.Lock()
			g.dials++
			g.mu.Unlock()
			var d stdnet.Dialer
			return d.DialContext(ctx, network, addr)
		},
	})
}

// fakeHost is the app, as the updater sees it.
type fakeHost struct {
	mu        sync.Mutex
	events    []string
	infos     []string
	offered   []string
	item      string
	itemOn    bool
	autoItem  [2]bool
	ask       func(title, yes string) bool
	askSafe   func(title, safe, other string) string
	paths     []string
	saveRound policy.SaveRound
	saveErr   error
	restarted chan struct{}
	// wait is the updater's waitForNotices: what the host is asked about is read after every message has been shown.
	wait func()
	// block, if set, holds every message open until it is closed (a person who has not dismissed it yet).
	block chan struct{}
}

func (h *fakeHost) settle() {
	if h.wait != nil {
		h.wait()
	}
}

func newFakeHost() *fakeHost {
	return &fakeHost{
		ask:       func(string, string) bool { return true },
		askSafe:   func(string, string, string) string { return "" },
		paths:     []string{"/"},
		restarted: make(chan struct{}, 4),
	}
}

func (h *fakeHost) record(e string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, e)
}

func (h *fakeHost) Info(title, body string) {
	if h.block != nil {
		<-h.block
	}
	h.mu.Lock()
	h.infos = append(h.infos, title+" | "+body)
	h.mu.Unlock()
	h.record("info: " + title)
}
func (h *fakeHost) Ask(title, body, yes, no string) bool {
	h.record("ask: " + title)
	return h.ask(title, yes)
}
func (h *fakeHost) AskSafeFirst(title, body, safe, other string) string {
	h.record("ask-safe: " + title)
	return h.askSafe(title, safe, other)
}
func (h *fakeHost) Note(line string) { h.record("note: " + line) }
func (h *fakeHost) SetUpdateItem(text string, enabled bool) {
	h.mu.Lock()
	h.item, h.itemOn = text, enabled
	h.mu.Unlock()
}
func (h *fakeHost) SetAutomaticItem(checked, enabled bool) {
	h.mu.Lock()
	h.autoItem = [2]bool{checked, enabled}
	h.mu.Unlock()
}
func (h *fakeHost) MainPaths() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.paths...)
}
func (h *fakeHost) Quitting() bool { return false }
func (h *fakeHost) SaveNow() (policy.SaveRound, error) {
	h.record("save-now")
	return h.saveRound, h.saveErr
}
func (h *fakeHost) SaveStatus(int64) (policy.SaveStatus, error) { return policy.SaveStatus{}, nil }
func (h *fakeHost) StopServer()                                 { h.record("stop-server") }
func (h *fakeHost) HideWindows()                                { h.record("hide-windows") }
func (h *fakeHost) OfferOutside(address string) {
	h.mu.Lock()
	h.offered = append(h.offered, address)
	h.mu.Unlock()
	h.record("offer: " + address)
}
func (h *fakeHost) Restart() {
	h.record("restart")
	h.restarted <- struct{}{}
}

func (h *fakeHost) said(title string) bool {
	h.settle()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, i := range h.infos {
		if strings.HasPrefix(i, title) {
			return true
		}
	}
	return false
}

func (h *fakeHost) has(event string) bool {
	h.settle()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.events {
		if strings.HasPrefix(e, event) {
			return true
		}
	}
	return false
}

func (h *fakeHost) all() []string {
	h.settle()
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.events...)
}

// release is a signing key and the manifest for one test.
type testRelease struct {
	pub     minisign.PublicKey
	priv    minisign.PrivateKey
	pubText string
}

func newRelease(t *testing.T) testRelease {
	pub, priv, text := throwawayKey(t)
	return testRelease{pub, priv, text}
}

// sig is the manifest's signature of data, signed for version as `tauri signer sign --app-version` does.
func (r testRelease) sig(t *testing.T, data []byte, version string) string {
	return sign(t, r.priv, data, fmt.Sprintf("timestamp:1794952877\tfile:%s\tversion:%s", "Scriobh.app.tar.gz", version))
}

func manifestJSON(t *testing.T, version string, platforms map[string][2]string) []byte {
	t.Helper()
	p := map[string]map[string]string{}
	for k, v := range platforms {
		p[k] = map[string]string{"url": v[0], "signature": v[1]}
	}
	b, err := json.Marshal(map[string]any{
		"version":   version,
		"notes":     "See the assets to download this version and install.",
		"pub_date":  "2026-11-30T12:00:00Z",
		"platforms": p,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func assetURL(version, name string) string {
	return "https://github.com/someone/scriobh/releases/download/v" + version + "/" + name
}

func hostPath(address string) string { return strings.TrimPrefix(address, "https://") }

// testUpdater is an updater on this config, talking only to the stand-in.
func testUpdater(t *testing.T, g *githubStandIn, h Host, cfg Config) *Updater {
	t.Helper()
	if cfg.MarkersDir == "" {
		cfg.MarkersDir = filepath.Join(t.TempDir(), "config")
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = filepath.Join(t.TempDir(), "cache")
	}
	u := New(cfg, h, Debug{})
	if fh, ok := h.(*fakeHost); ok && fh.wait == nil {
		fh.wait = u.waitForNotices
	}
	if g != nil {
		u.newClient = g.client
	}
	u.sleep = func(time.Duration) {}
	return u
}

func (h *fakeHost) infoList() []string {
	h.settle()
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.infos...)
}

func (h *fakeHost) offers() []string {
	h.settle()
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.offered...)
}
