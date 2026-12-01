package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/desktopidp"
	"github.com/crueber/scriobh/internal/desktopsock"
	"github.com/crueber/scriobh/internal/ops"
)

// The port check and the socket (desktop_transport.go; docs/plans/DESKTOP-IPC.md, "Tests the build owes", 1 and 2).

// portExceptions are the routes the port lets through without the launch cookie, and what each must carry. This is
// the whole list: every other route of the application needs the cookie (portClass).
var portExceptions = map[string]string{
	"GET /desktop/start":       "the launch token, once (unchanged)",
	"GET /healthz":             "the shell's challenge (contract change 30)",
	"POST /desktop/save-now":   "the shell key: the Tauri shell only, until W6 removes it (the Go shell uses the socket)",
	"GET /desktop/save-status": "the shell key: likewise",
}

// socketRoutes are the routes the socket serves besides REST (/api/...) and MCP: the shell's control routes.
var socketRoutes = map[string]bool{"GET /healthz": true, "POST /desktop/save-now": true, "GET /desktop/save-status": true, "GET /desktop/signin-port": true}

// portClass is how the port treats a route: one of the exceptions, or the window's (the launch cookie).
func portClass(pattern string) string {
	if why, ok := portExceptions[pattern]; ok {
		return why
	}
	return "the window's: the launch cookie"
}

// onSocketClass reports whether the socket serves a route.
func onSocketClass(pattern string) bool {
	_, path, _ := strings.Cut(pattern, " ")
	return socketRoutes[pattern] || strings.HasPrefix(path, "/api/") || path == mcpPath
}

// sweepRoutes is every route a desktop server registers, as METHOD /path: the literal registrations in the source
// (scanRoutes, shared with the gate's sweep and not changed by this one), every op's REST route, MCP, the embedded
// issuer's endpoints, and the catch-alls registered with a computed pattern.
func sweepRoutes(t *testing.T, s *Server) []string {
	t.Helper()
	set := map[string]bool{}
	for _, p := range scanRoutes(t).patterns {
		if !strings.Contains(p, " ") {
			p = "GET " + p
		}
		set[p] = true
	}
	for _, e := range s.Reg.Entries() {
		set[e.Op.Method+" "+e.Op.Path] = true
	}
	for _, p := range []string{"POST /mcp", "GET /mcp", "GET /desktop-idp/.well-known/openid-configuration", "GET /desktop-idp/jwks", "GET /desktop-idp/authorize",
		"POST /desktop-idp/token", "GET /no/such/page", "GET /api/v1/no-such-op", "GET /s/sometoken", "GET /card/somecard", "GET /dev-idp/.well-known/openid-configuration"} {
		set[p] = true
	}
	var out []string
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// encodedSpellings are spellings of the exceptions' paths (and of the socket's prefixes) that decode to them: an
// encoded slash in either case, an encoded letter, and a doubled encoding.
func encodedSpellings() []string {
	return []string{"/desktop%2Fstart", "/desktop%2fstart", "/desktop/%73tart", "/%64esktop/start", "/desktop%252Fstart", "/healthz%2F", "/%68ealthz",
		"/desktop%2Fsave-now", "/desktop/save%2Dstatus?n=1", "/desktop%2Fsignin", "/desktop%2Fsignin%2Fstart?ticket=x", "/auth%2Foidc%2Fcallback",
		"/%61pi/v1/projects", "/api%2Fv1%2Fprojects", "/%6dcp"}
}

// fillAny gives every parameter of a route pattern a value.
func fillAny(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	for {
		i := strings.Index(path, "{")
		if i < 0 {
			break
		}
		j := strings.Index(path[i:], "}")
		v := "x0"
		if path[i:i+j+1] == "{$}" {
			v = ""
		}
		path = path[:i] + v + path[i+j+1:]
	}
	if strings.HasSuffix(path, "/...") {
		path = strings.TrimSuffix(path, "...") + "x"
	}
	return method, path
}

// TestEveryRouteIsClassifiedForThePortCheck is the port check's sweep. Every route of a desktop server is classified
// (portClass: one of four exceptions, or the window's), and every one, asked on the window's port without this
// launch's cookie, is answered exactly as an unknown address is: with nothing, with a valid API key, and with a valid
// session cookie. With the cookie the window works as before. It is not the passphrase gate's sweep
// (TestEveryRouteIsClassifiedForTheGate), which is unchanged.
func TestEveryRouteIsClassifiedForThePortCheck(t *testing.T) {
	w := newDesk(t, nil)
	win := w.firstRun("Owner", "")
	admin := caller{name: "owner"}
	for _, c := range win.c.Jar.Cookies(mustURL(t, w.base)) {
		if c.Name == "scriobh_session" {
			admin.cookie = c
		}
	}
	if admin.cookie == nil {
		t.Fatal("the window holds no session to test with")
	}
	st, key := win.json("POST", "/api/v1/keys", `{"name":"k","scope":"admin"}`)
	secret := findString(key, "secret")
	if st >= 300 || secret == "" {
		t.Fatalf("making a key: %d %v", st, key)
	}
	routes := sweepRoutes(t, w.s)
	if len(routes) < 300 {
		t.Fatalf("only %d routes were found; the sweep would prove little", len(routes))
	}
	for p := range portExceptions {
		found := false
		for _, r := range routes {
			found = found || r == p
		}
		if !found {
			t.Errorf("the exception %q is not a route", p)
		}
	}
	before := w.s.PortRefusals()
	asked := 0 // refusals the port check itself makes (the start address's own refusal of a missing token is the handler's)
	for _, route := range routes {
		_ = portClass(route) // every route has a class: an exception, or the window's
		method, path := fillAny(route)
		for name, edit := range map[string]func(*http.Request){
			"nothing":               func(*http.Request) {},
			"a valid API key":       func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+secret) },
			"a valid session":       func(r *http.Request) { r.AddCookie(admin.cookie) },
			"a key and the session": func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+secret); r.AddCookie(admin.cookie) },
		} {
			p := w.window().hop(method, path, nil, edit)
			if route != "GET /desktop/start" {
				asked++
			}
			if !p.refused() {
				t.Errorf("%s (%s) with %s, without the launch cookie: %d %.80q; want the answer of an unknown address", route, portClass(route), name, p.status, p.body)
			}
		}
	}
	// The exceptions are compared as the request spells them: an encoded spelling of an exception's path is not that
	// exception, and gets the refusal (not the application's page of an unknown address, which a session would sign).
	for _, path := range encodedSpellings() {
		for name, edit := range map[string]func(*http.Request){
			"nothing":         func(*http.Request) {},
			"a valid session": func(r *http.Request) { r.AddCookie(admin.cookie) },
		} {
			for _, method := range []string{"GET", "POST"} {
				p := w.window().hop(method, path, nil, edit)
				if p.status != http.StatusNotFound || p.body != portRefusalBody || len(p.header.Values("Set-Cookie")) != 0 {
					t.Errorf("%s %s with %s, without the launch cookie: %d %.120q; want exactly the refusal", method, path, name, p.status, p.body)
				}
			}
		}
	}
	// The window, with its cookie, works as before.
	for _, path := range []string{"/", "/settings", "/healthz", "/api/v1/projects"} {
		if p := win.get(path); p.status != 200 {
			t.Errorf("the window at %s: %d", path, p.status)
		}
	}
	// A development build counts and logs every refusal, with the route and never the path or query.
	if got := w.s.PortRefusals() - before; countPortRefusals && got < int64(asked) {
		t.Errorf("%d refusals were counted, want at least %d", got, asked)
	}
	// A browser's preflight for /mcp, which the MCP origin rule would otherwise answer, is refused before it.
	if p := w.window().hop("OPTIONS", "/mcp", nil, func(r *http.Request) {
		r.Header.Set("Origin", "https://agent.example")
		r.Header.Set("Access-Control-Request-Method", "POST")
	}); !p.refused() || p.header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("an MCP preflight without the launch cookie: %d %v", p.status, p.header)
	}
	if !countPortRefusals {
		return // a production build counts and logs nothing
	}
	logs := w.logs.String()
	if !strings.Contains(logs, "the port check refused a request") || strings.Contains(logs, "x0") || strings.Contains(logs, secret) {
		t.Error("the refusals are not logged by route alone")
	}
}

// TestThePortCheckExceptions: what gets through without the cookie, and only with what it must carry.
func TestThePortCheckExceptions(t *testing.T) {
	w := newDesk(t, nil)
	stranger := w.window()
	nonce := strings.Repeat("0123456789abcdef", 4)
	challenge := func(v ...string) func(*http.Request) {
		return func(r *http.Request) {
			for _, x := range v {
				r.Header.Add(desktopidp.ChallengeHeader, x)
			}
		}
	}
	if p := stranger.hop("GET", "/healthz", nil, challenge(nonce)); p.status != 200 || p.header.Get(desktopidp.ProofHeader) == "" {
		t.Errorf("/healthz with the challenge: %d, proof %q", p.status, p.header.Get(desktopidp.ProofHeader))
	}
	for name, edit := range map[string]func(*http.Request){
		"no challenge": challenge(), "a doubled challenge": challenge(nonce, nonce), "a short one": challenge(nonce[:63]), "upper case": challenge(strings.ToUpper(nonce)),
	} {
		if p := stranger.hop("GET", "/healthz", nil, edit); !p.refused() {
			t.Errorf("/healthz with %s: %d, want the port check's refusal", name, p.status)
		}
	}
	if p := stranger.hop("HEAD", "/healthz", nil, challenge(nonce)); p.status != http.StatusNotFound {
		t.Errorf("HEAD /healthz with the challenge: %d", p.status)
	}
	// The challenge opens /healthz and nothing else.
	for _, path := range []string{"/", "/api/v1/projects", "/readyz", "/static/css/app.css"} {
		if p := stranger.hop("GET", path, nil, challenge(nonce)); !p.refused() {
			t.Errorf("%s with the challenge: %d", path, p.status)
		}
	}
	// The shell's save routes are the socket's (the Go shell asks them there): on the port even the shell key is refused.
	shellKey := func() string {
		m := hmac.New(sha256.New, []byte(deskToken))
		m.Write([]byte(desktopidp.ShellKeyLabel))
		return hex.EncodeToString(m.Sum(nil))
	}()
	shell := func(r *http.Request) { r.Header.Set(desktopidp.ShellHeader, shellKey) }
	if p := stranger.hop("POST", "/desktop/save-now", nil, shell); !p.refused() {
		t.Errorf("save-now with the shell key on the port: %d", p.status)
	}
	if p := stranger.hop("GET", "/desktop/save-status?n=1", nil, shell); !p.refused() {
		t.Errorf("save-status with the shell key on the port: %d", p.status)
	}
	for _, path := range []string{"/", "/api/v1/projects", "/desktop/saved"} {
		if p := stranger.hop("GET", path, nil, shell); !p.refused() {
			t.Errorf("%s with the shell key: %d", path, p.status)
		}
	}
	if p := stranger.hop("POST", "/desktop/save-now", nil, func(r *http.Request) { r.Header.Set(desktopidp.ShellHeader, strings.Repeat("0", 64)) }); !p.refused() {
		t.Errorf("save-now with another key: %d", p.status)
	}
	// The start address: unchanged, and once.
	if p := stranger.hop("GET", "/desktop/start?t="+deskToken, nil, nil); p.status != http.StatusSeeOther {
		t.Errorf("the start address: %d", p.status)
	}
	if p := w.window().hop("POST", "/desktop/start?t="+deskToken, nil, nil); !p.refused() {
		t.Errorf("POST to the start address: %d", p.status)
	}
}

// TestTheSocket: REST, MCP and the shell's routes over the socket; the pages, sign-in and the start address refused;
// the address, the Host and the cookies; the file modes and the record.
func TestTheSocket(t *testing.T) {
	w := newDesk(t, nil)
	win := w.firstRun("Owner", "")
	st, key := win.json("POST", "/api/v1/keys", `{"name":"k","scope":"write"}`)
	secret := findString(key, "secret")
	if st >= 300 || secret == "" {
		t.Fatalf("making a key: %d %v", st, key)
	}
	bearer := map[string]string{"Authorization": "Bearer " + secret}

	// REST, with an API key, as on the web: the same handler and the same registry.
	code, body, _ := w.onSocket("POST", "/api/v1/projects", `{"title":"Over the socket","kind":"novel"}`, bearer)
	if code != 201 {
		t.Fatalf("project.create over the socket: %d %s", code, body)
	}
	if code, body, _ := w.onSocket("GET", "/api/v1/projects", "", bearer); code != 200 || !strings.Contains(body, "Over the socket") {
		t.Errorf("project.list over the socket: %d", code)
	}
	if code, _, _ := w.onSocket("GET", "/api/v1/projects", "", nil); code != http.StatusUnauthorized {
		t.Errorf("REST over the socket without a key: %d, want 401", code)
	}
	// MCP, with the key.
	mcpHdr := map[string]string{"Authorization": "Bearer " + secret, "Accept": "application/json, text/event-stream"}
	if code, body, _ := w.onSocket("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, mcpHdr); code != 200 || !strings.Contains(body, `"tools"`) {
		t.Errorf("MCP over the socket: %d %.200s", code, body)
	}
	// A session cookie is not read on the socket: a principal comes only from an API key.
	var sess *http.Cookie
	for _, c := range win.c.Jar.Cookies(mustURL(t, w.base)) {
		if c.Name == "scriobh_session" {
			sess = c
		}
	}
	if code, _, _ := w.onSocket("GET", "/api/v1/projects", "", map[string]string{"Cookie": sess.Name + "=" + sess.Value + "; " + desktopidp.LaunchCookie + "=" + w.cookieValue}); code != http.StatusUnauthorized {
		t.Errorf("a session cookie over the socket: %d, want 401", code)
	}
	// /healthz, plain and with the challenge.
	if code, body, h := w.onSocket("GET", "/healthz", "", nil); code != 200 || !strings.Contains(body, `"status":"ok"`) || h.Get(desktopidp.ProofHeader) != "" {
		t.Errorf("plain /healthz over the socket: %d %s", code, body)
	}
	if code, _, h := w.onSocket("GET", "/healthz", "", map[string]string{desktopidp.ChallengeHeader: strings.Repeat("ab", 32)}); code != 200 || len(h.Get(desktopidp.ProofHeader)) != 64 {
		t.Errorf("/healthz with the challenge over the socket: %d", code)
	}
	// The shell's save routes, with the shell key and not without it.
	m := hmac.New(sha256.New, []byte(deskToken))
	m.Write([]byte(desktopidp.ShellKeyLabel))
	shell := map[string]string{desktopidp.ShellHeader: hex.EncodeToString(m.Sum(nil))}
	if code, body, _ := w.onSocket("POST", "/desktop/save-now", "", shell); code != 200 || !strings.Contains(body, `"pages"`) {
		t.Errorf("save-now over the socket: %d %s", code, body)
	}
	if code, _, _ := w.onSocket("GET", "/desktop/save-status?n=1", "", shell); code != 200 {
		t.Errorf("save-status over the socket: %d", code)
	}
	if code, body, h := w.onSocket("POST", "/desktop/save-now", "", nil); !refused(code, body, h) {
		t.Errorf("save-now over the socket without the key: %d", code)
	}
	// Refused: the pages, the start address, sign-in, the issuer, the static files, a page's own post.
	for _, path := range []string{"/", "/settings", "/p/x/d/y", "/desktop/start?t=" + deskToken, "/auth/login", "/auth/oidc/callback", "/desktop-idp/jwks",
		"/desktop-idp/.well-known/openid-configuration", "/desktop/profile", "/static/css/app.css", "/sw.js", "/manifest.webmanifest", "/readyz", "/files/x", "/desktop/identity", "/s/x"} {
		if code, body, h := w.onSocket("GET", path, "", bearer); !refused(code, body, h) {
			t.Errorf("GET %s over the socket: %d %.80q, want the refusal", path, code, body)
		}
	}
	if code, body, h := w.onSocket("POST", "/desktop/saved", `{}`, bearer); !refused(code, body, h) {
		t.Errorf("POST /desktop/saved over the socket: %d", code)
	}
	// The token was not spent by the socket: it is still good once for the window (it was redeemed at the first run).
	// The Host is exactly localhost.
	for _, host := range []string{"localhost:80", "127.0.0.1", strings.TrimPrefix(w.base, "http://"), "evil.example"} {
		if code, _, _ := w.onSocket("GET", "/healthz", "", map[string]string{"Host": host}); code != http.StatusMisdirectedRequest {
			t.Errorf("Host %q over the socket: %d, want 421", host, code)
		}
	}
	// Every reader of the remote address gets "local": a wrong key is counted in the bucket of that address.
	w.onSocket("GET", "/api/v1/projects", "", map[string]string{"Authorization": "Bearer scr_wrong"})
	w.s.limiter.mu.Lock()
	_, local := w.s.limiter.m["badkey:"+desktopsock.RemoteAddr]
	w.s.limiter.mu.Unlock()
	if !local {
		t.Error("a request over the socket was not given the address \"local\"")
	}
	// The socket is the owner's alone, and recorded.
	fi, err := os.Lstat(w.sock)
	if err != nil || fi.Mode()&os.ModeSocket == 0 || fi.Mode().Perm() != 0o600 {
		t.Errorf("the socket's mode: %v %v", fi.Mode(), err)
	}
	if di, err := os.Stat(filepath.Dir(w.sock)); err != nil || di.Mode().Perm() != 0o700 {
		t.Errorf("the socket's folder: %v %v", di.Mode(), err)
	}
	if rec, err := desktopsock.Find(w.dir); err != nil || rec != w.sock {
		t.Errorf("the record: %q %v", rec, err)
	}
	// And the port answers that key nothing.
	if p := w.window().hop("GET", "/api/v1/projects", nil, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+secret) }); !p.refused() {
		t.Errorf("the API key on the port: %d", p.status)
	}
}

// TestOutsideDesktopModeThereIsNoSocket: the web version has one listener with every route, and no socket at all.
func TestOutsideDesktopModeThereIsNoSocket(t *testing.T) {
	s := newAuthzServer(t)
	if s.SocketHandler() != nil {
		t.Error("a server outside desktop mode has a socket handler")
	}
	if err := s.ServeDesktop(t.Context(), nil, &nopListener{}, "/x.sock"); err == nil {
		t.Error("a server outside desktop mode served a socket")
	}
	admin := s.newCaller(t, "admin", ops.RoleAdmin)
	if rec := s.do(admin, "GET", "/settings", ""); rec.Code != 200 {
		t.Errorf("the web version's pages: %d", rec.Code)
	}
	if rec := s.do(caller{}, "GET", "/healthz", ""); rec.Code != 200 {
		t.Errorf("the web version's plain /healthz: %d", rec.Code)
	}
}

// TestTheManifestIsFetchedWithTheLaunchCookie: a browser fetches <link rel="manifest"> without credentials unless it
// says otherwise, and the port check would refuse that fetch.
func TestTheManifestIsFetchedWithTheLaunchCookie(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "templates", "layout.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `<link rel="manifest" href="/manifest.webmanifest" crossorigin="use-credentials">`) {
		t.Error(`the layout's manifest link does not say crossorigin="use-credentials"`)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// nopListener is a listener nothing is ever served on.
type nopListener struct{}

func (nopListener) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (nopListener) Close() error              { return nil }
func (nopListener) Addr() net.Addr            { return &net.UnixAddr{Name: "/x.sock", Net: "unix"} }

// TestTheConnectPageOnADesktopInstanceGivesNoWebAddress: the "connect an agent" page of a desktop instance offers the
// stdio proxy, which finds the socket, and no HTTP address: the window's port answers nothing but the window.
func TestTheConnectPageOnADesktopInstanceGivesNoWebAddress(t *testing.T) {
	w := newDesk(t, nil)
	win := w.firstRun("Owner", "")
	p := win.get("/settings/mcp")
	if p.status != 200 {
		t.Fatalf("/settings/mcp: %d", p.status)
	}
	lint(t, "mcp desktop", p.body)
	for _, bad := range []string{w.base + "/mcp", "SCRIOBH_URL", `"type": "remote"`, "Streamable HTTP"} {
		if strings.Contains(p.body, bad) {
			t.Errorf("the desktop connect page offers %q", bad)
		}
	}
	for _, want := range []string{"scriobh-cli", "SCRIOBH_API_KEY", `&#34;type&#34;: &#34;local&#34;`} {
		if !strings.Contains(p.body, want) {
			t.Errorf("the desktop connect page lacks %q", want)
		}
	}
}

// TestASharePageOnADesktopInstanceSendsTheWindowsCookies: the share page's requests send no cookie on the web, but on a
// desktop instance the window's port refuses a request without the launch cookie, so there the page is marked and
// share.js sends this origin's cookies. The server ignores cookies on /s/ either way.
func TestASharePageOnADesktopInstanceSendsTheWindowsCookies(t *testing.T) {
	render := func(s *Server) string {
		rec := httptest.NewRecorder()
		s.renderSharePage(rec, httptest.NewRequest("GET", "/s/x", nil), http.StatusOK, "share", "sh.page_title")
		return rec.Body.String()
	}
	if body := render(newDesk(t, nil).s); !strings.Contains(body, `id="sh" data-state="loading" data-desktop>`) {
		t.Error("the share page on a desktop instance is not marked data-desktop")
	}
	web, _ := newShareServer(t, nil)
	if body := render(web); strings.Contains(body, "data-desktop") {
		t.Error("the share page on the web is marked data-desktop")
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "static", "js", "share.js"))
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	if !strings.Contains(js, `var cred = root.hasAttribute("data-desktop") ? "same-origin" : "omit";`) || strings.Contains(js, `credentials: "omit"`) || strings.Count(js, "credentials: cred") != 2 {
		t.Error(`share.js does not choose its credentials by data-desktop for both of its fetches`)
	}
}

// TestTheSocketComparesThePathAsSpelled: an encoded spelling of a route the socket serves is not that route.
func TestTheSocketComparesThePathAsSpelled(t *testing.T) {
	w := newDesk(t, nil)
	for _, path := range encodedSpellings() {
		if code, body, _ := w.onSocket("GET", path, "", map[string]string{desktopidp.ShellHeader: shellKey(deskToken)}); code != http.StatusNotFound || body != portRefusalBody {
			t.Errorf("%s over the socket: %d %.80q", path, code, body)
		}
	}
}
