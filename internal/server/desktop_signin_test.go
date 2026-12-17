//go:build !prod

package server

import (
	"crypto/sha256"
	"encoding/base64"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/desktopidp"
)

// The browser sign-in of an instance that uses an external provider (desktop_signin.go; docs/plans/DESKTOP-IPC.md,
// "Tests the build owes", 3), with the development issuer standing in for the provider. The browser half is a plain
// client with no launch cookie and no cookie of the window's.

// switched is a desktop world switched to the stand-in provider, with settings (JSON members added to the provider's),
// and a signed-out window of the new launch that has redeemed its token.
func switched(t *testing.T, x *extIdP, settings string) (*deskWorld, *window) {
	t.Helper()
	w := newDesk(t, nil)
	win := w.firstRun("Ada Local", "")
	if st, out := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"`+x.issuer+`","client_id":"scriobh-at-corp","client_secret":"corp-client-secret-0123456789"`+settings+`}`); st != 200 {
		t.Fatalf("desktop.idp.set: %d %v", st, out)
	}
	if p := win.proveInBrowser(x, "dev-writer"); p.status != 200 {
		t.Fatalf("the proof: %d\n%.300s", p.status, p.body)
	}
	win.identityForm("switch", url.Values{"confirm": {x.issuer}})
	w.restart("aa" + deskToken[2:])
	if w.s.desk.issuer != nil {
		t.Fatal("the instance is not on the external provider")
	}
	win2 := w.window()
	if p := win2.get("/desktop/start?t=" + w.env["SCRIOBH_LAUNCH_TOKEN"]); p.url != w.base+"/desktop/signin" {
		t.Fatalf("the start address on an external instance ends at %s", p.url)
	}
	return w, win2
}

// signinPort is what the shell is told over the socket: the open listener's port, or 0.
func (w *deskWorld) signinPort() int {
	w.t.Helper()
	code, body, _ := w.onSocket("GET", "/desktop/signin-port", "", map[string]string{desktopidp.ShellHeader: shellKey(w.env["SCRIOBH_LAUNCH_TOKEN"])})
	var n int
	if code != 200 || !strings.HasPrefix(body, `{"port":`) {
		w.t.Fatalf("the sign-in port: %d %s", code, body)
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(body, `{"port":`), "}"))
	if err != nil {
		w.t.Fatalf("the sign-in port: %s", body)
	}
	return n
}

// closed reports whether nothing listens at host now. A listener is closed before the request that ended it is
// answered, so this is asked at once.
func closed(host string) bool {
	c, err := net.DialTimeout("tcp", host, time.Second)
	if err == nil {
		c.Close()
		return false
	}
	return true
}

// raw is one request to the listener with a plain client: no cookie, no redirect followed.
func raw(t *testing.T, method, rawURL string, edit func(*http.Request)) page {
	t.Helper()
	req, err := http.NewRequest(method, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(req)
	}
	c := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, rawURL, err)
	}
	defer resp.Body.Close()
	b := new(strings.Builder)
	buf := make([]byte, 4096)
	for {
		n, rerr := resp.Body.Read(buf)
		b.Write(buf[:n])
		if rerr != nil {
			break
		}
	}
	return page{status: resp.StatusCode, url: rawURL, body: b.String(), header: resp.Header}
}

func TestDesktopSignInListenerOpensOnRequestAndAnswersOnlyItsTwoAddresses(t *testing.T) {
	x := externalIdP(t)
	w, win := switched(t, x, "")
	// Nothing is open until the window asks.
	if n := w.signinPort(); n != 0 {
		t.Fatalf("a listener is open before any request: %d", n)
	}
	p := win.beginSignIn()
	lint(t, "desktop-external, waiting", p.body)
	structure(t, "desktop-external, waiting", p.body)
	start := startOf(t, p.body)
	su, _ := url.Parse(start)
	port, _ := strconv.Atoi(su.Port())
	if su.Hostname() != "127.0.0.1" || port == 0 || su.Port() == mustURL(t, w.base).Port() || su.Path != signinStartPath || len(su.Query()["ticket"]) != 1 {
		t.Fatalf("the start address: %s", start)
	}
	if n := w.signinPort(); n != port {
		t.Fatalf("the shell is told port %d, the listener is on %d", n, port)
	}
	if !strings.Contains(p.body, `hx-get="/desktop/signin/status"`) || !strings.Contains(p.body, `hx-trigger="every 2s"`) {
		t.Error("the window's page does not poll while it waits")
	}
	origin := "http://" + su.Host

	// Every route of the application, and some that are no route at all, with every method they have: the answer of
	// an unknown address, and no cookie. The two addresses it does answer are asked below.
	routes := sweepRoutes(t, w.s)
	junk := []string{"GET /", "GET /favicon.ico", "GET /static/css/app.css", "GET /desktop/signin/start/", "GET /auth/oidc/callback/x", "GET /DESKTOP/SIGNIN/START",
		"GET " + proveStartPath, "HEAD " + signinStartPath, "POST " + signinStartPath, "POST " + signinCallbackPath, "PUT " + signinCallbackPath, "OPTIONS " + signinStartPath,
		"GET //desktop/signin/start", "GET /desktop/signin/start%2F", "GET /desktop/signin", "GET /desktop/signin/status", "GET /desktop/signin/handoff", "GET /desktop/signin-port"}
	for _, route := range append(routes, junk...) {
		method, path := fillAny(route)
		if method == http.MethodGet && (path == signinStartPath || path == signinCallbackPath) {
			continue
		}
		got := raw(t, method, origin+path, func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: desktopidp.LaunchCookie, Value: w.cookieValue}) // not even the window's cookie opens anything here
		})
		if method == http.MethodHead {
			if got.status != http.StatusNotFound || len(got.header.Values("Set-Cookie")) != 0 {
				t.Errorf("%s on the sign-in listener: %d", route, got.status)
			}
			continue
		}
		if !got.refused() {
			t.Errorf("%s on the sign-in listener: %d %.80q, want the answer of an unknown address", route, got.status, got.body)
		}
	}
	// Encoded spellings of its two addresses are not those addresses.
	for _, path := range []string{"/desktop%2Fsignin%2Fstart?ticket=" + su.Query().Get("ticket"), "/desktop/signin/%73tart?ticket=" + su.Query().Get("ticket"),
		"/desktop%252Fsignin/start?ticket=x", "/auth%2Foidc%2Fcallback?code=x&state=y", "/auth/oidc/%63allback?code=x&state=y", "/auth/oidc%2fcallback"} {
		if got := raw(t, "GET", origin+path, nil); !got.refused() {
			t.Errorf("%s on the sign-in listener: %d %.80q", path, got.status, got.body)
		}
	}
	// The callback before the browser has been to the start address is nobody's: refused, and nothing ends.
	if got := raw(t, "GET", origin+signinCallbackPath+"?code=x&state=y", nil); !got.refused() {
		t.Errorf("the callback before the start: %d", got.status)
	}
	// The Host check: only 127.0.0.1:<this port>.
	for _, host := range []string{"localhost:" + su.Port(), mustURL(t, w.base).Host, "127.0.0.1", "[::1]:" + su.Port(), "example.com"} {
		if got := raw(t, "GET", start, func(r *http.Request) { r.Host = host }); got.status != http.StatusMisdirectedRequest || len(got.header.Values("Set-Cookie")) != 0 {
			t.Errorf("the start address with Host %s: %d", host, got.status)
		}
	}
	if closed(su.Host) {
		t.Fatal("the sweep closed the listener")
	}
	// The start address without a ticket, or with another, is refused and spends nothing.
	for _, q := range []string{"", "?ticket=", "?ticket=nope", "?ticket=a&ticket=b"} {
		if got := raw(t, "GET", origin+signinStartPath+q, nil); got.status != http.StatusForbidden || len(got.header.Values("Set-Cookie")) != 0 {
			t.Errorf("the start address with %q: %d", q, got.status)
		}
	}
	// Then the real thing still works: the window is signed in.
	p, b := w.inBrowser(x, start, "dev-writer")
	if p.status != 200 || !strings.Contains(p.body, "Signed in. Go back to Scríobh.") || strings.Contains(p.body, "<link") || strings.Contains(p.body, "<script") {
		t.Fatalf("the browser's last page: %d\n%.400s", p.status, p.body)
	}
	if got := b.watch.setBy(su.Host); len(got) != 0 {
		t.Errorf("the listener set cookies on the browser: %v", got)
	}
	plainPageAllowsOnlyItsOwnStyle(t, p)
	if !closed(su.Host) || w.signinPort() != 0 {
		t.Error("the listener is still open after the sign-in")
	}
	if p := win.continueAs(); p.url != w.base+"/" || !strings.Contains(p.body, `class="signed-in`) {
		t.Fatalf("the window after the handoff: %s %d", p.url, p.status)
	}
	// Signed in, the window is not offered the sign-in again.
	if p := win.get("/desktop/signin"); p.url != w.base+"/" {
		t.Errorf("a signed-in window at /desktop/signin ends at %s", p.url)
	}
}

func TestDesktopSignInListenerClosesOnEveryEnding(t *testing.T) {
	x := externalIdP(t)
	w, win := switched(t, x, "")
	usersBefore := len(w.users())
	atProvider := func() (start string, state string, b *browser) {
		t.Helper()
		start = startOf(t, win.beginSignIn().body)
		b = w.browser()
		p := b.get(start)
		if !strings.HasPrefix(p.url, x.issuer+"/authorize") {
			t.Fatalf("the start address did not go to the provider: %s", p.url)
		}
		u, _ := url.Parse(p.url)
		if u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("nonce") == "" || u.Query().Get("redirect_uri") != "http://"+hostOf(t, start)+"/auth/oidc/callback" {
			t.Errorf("the authorization request: %s", p.url)
		}
		return start, u.Query().Get("state"), b
	}
	failed := func(name, start string, p page, want string) {
		t.Helper()
		if p.status != http.StatusForbidden || !strings.Contains(p.body, want) || len(p.header.Values("Set-Cookie")) != 0 {
			t.Errorf("%s: the browser's page: %d\n%.300s", name, p.status, p.body)
		}
		// The sign-in is over, but its port is held: what comes back to it is told so.
		if closed(hostOf(t, start)) || w.signinPort() != 0 {
			t.Errorf("%s: the port was let go, or the sign-in is still open", name)
		}
		if got := raw(t, "GET", start, nil); got.status != http.StatusGone {
			t.Errorf("%s: the start address while the port is held: %d", name, got.status)
		}
		st := win.get("/desktop/signin/status")
		if !strings.Contains(st.body, `data-phase="failed"`) || !strings.Contains(st.body, `role="alert"`) || st.header.Get("HX-Redirect") != "" {
			t.Errorf("%s: the window's status: %d\n%.300s", name, st.status, st.body)
		}
		if again := win.get("/desktop/signin/status"); !strings.Contains(again.body, `data-phase="none"`) {
			t.Errorf("%s: a failure is reported more than once", name)
		}
		if p := win.get("/"); p.url != w.base+"/desktop/signin" {
			t.Errorf("%s: the window is signed in: %s", name, p.url)
		}
		if n := len(w.users()); n != usersBefore {
			t.Errorf("%s: %d accounts, want %d", name, n, usersBefore)
		}
	}

	// The provider refused (the person said no there).
	start, state, b := atProvider()
	failed("a refusal at the provider", start, b.get("http://"+hostOf(t, start)+"/auth/oidc/callback?error=access_denied&state="+url.QueryEscape(state)), "refused")
	// A state that is not this sign-in's is not its callback: refused, and nothing ends (TestACallbackThatIsNotThisSignInsEndsNothing).
	start, _, b = atProvider()
	if p := b.get("http://" + hostOf(t, start) + "/auth/oidc/callback?code=abc&state=not-the-state"); !p.refused() || w.signinPort() == 0 {
		t.Errorf("a state mismatch: %d, or it ended the sign-in", p.status)
	}
	// A code the provider never gave.
	start, state, b = atProvider()
	failed("a forged code", start, b.get("http://"+hostOf(t, start)+"/auth/oidc/callback?code=forged&state="+url.QueryEscape(state)), "code")

	// The wrong identity: an account here already has the address the provider gives dev-reader, bound to another
	// identity. It is refused, nothing is changed, and nobody is signed in: an account is never matched by address.
	now := db.Now()
	if _, err := w.d.Writer().Exec(`INSERT INTO users(id, oidc_issuer, oidc_sub, email, display_name, avatar_color, role, created_at, updated_at, last_seen_at)
		VALUES ('usr_other', ?, 'someone-else', 'reader@dev.scriobh', 'Other', '#000000', 'writer', ?, ?, ?)`, x.issuer, now, now, now); err != nil {
		t.Fatal(err)
	}
	usersBefore = len(w.users())
	before := w.users()
	start = startOf(t, win.beginSignIn().body)
	p, b := w.inBrowser(x, start, "dev-reader")
	failed("the wrong identity", start, p, "different account")
	if got := b.watch.setBy(hostOf(t, start)); len(got) != 0 {
		t.Errorf("cookies on the browser: %v", got)
	}
	for i, u := range w.users() {
		for k, v := range u {
			if before[i][k] != v {
				t.Errorf("the wrong identity changed %s of %s: %q, was %q", k, u["id"], v, before[i][k])
			}
		}
	}
	var denied int
	_ = w.d.Read().QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'auth.denied'`).Scan(&denied)
	if denied == 0 {
		t.Error("the refusal is not in the audit log")
	}

	// The deadline: a sign-in nobody finishes closes by itself.
	w.s.desk.signin.mu.Lock()
	w.s.desk.signin.ttl = 300 * time.Millisecond
	w.s.desk.signin.mu.Unlock()
	start = startOf(t, win.beginSignIn().body)
	for until := time.Now().Add(10 * time.Second); w.signinPort() != 0 && time.Now().Before(until); {
		time.Sleep(20 * time.Millisecond)
	}
	if closed(hostOf(t, start)) || w.signinPort() != 0 {
		t.Fatal("at the deadline the sign-in is not over, or its port was let go")
	}
	st := win.get("/desktop/signin/status")
	if !strings.Contains(st.body, `data-phase="failed"`) || !strings.Contains(st.body, "five minutes") {
		t.Errorf("the window after the deadline:\n%.300s", st.body)
	}
	if !strings.Contains(w.logs.String(), `"why":"timeout"`) {
		t.Error("the deadline's closing is not logged")
	}
}

func TestDesktopSignInIsOneAtATimeAndTicketsAreGoodOnce(t *testing.T) {
	x := externalIdP(t)
	w, win := switched(t, x, "")
	first := startOf(t, win.beginSignIn().body)
	second := startOf(t, win.beginSignIn().body)
	if first == second {
		t.Fatal("asking again gave the same start address")
	}
	// Asking again replaced the first: its listener is gone (or, on the same port, its ticket is no use).
	if hostOf(t, first) != hostOf(t, second) && !closed(hostOf(t, first)) {
		t.Error("two listeners are open at once")
	}
	if n, _ := strconv.Atoi(mustURL(t, second).Port()); w.signinPort() != n {
		t.Error("the shell is told another port than the open listener's")
	}
	if hostOf(t, first) == hostOf(t, second) {
		if p := raw(t, "GET", first, nil); p.status != http.StatusForbidden {
			t.Errorf("the replaced sign-in's ticket: %d", p.status)
		}
	}
	// A ticket is good once.
	b := w.browser()
	if p := b.get(second); !strings.HasPrefix(p.url, x.issuer+"/authorize") {
		t.Fatalf("the start address: %s", p.url)
	}
	if p := raw(t, "GET", second, nil); p.status != http.StatusForbidden || !strings.Contains(p.body, "cannot be used") {
		t.Errorf("a ticket used twice: %d", p.status)
	}
	// The ticket belongs to this launch: a window whose cookie is not the one that asked is shown nothing of it.
	h := w.s.desk.signin
	h.mu.Lock()
	keep := h.cur.launch
	h.cur.launch = launchDigest("another launch's cookie")
	h.mu.Unlock()
	if st := win.get("/desktop/signin/status"); !strings.Contains(st.body, `data-phase="none"`) || strings.Contains(st.body, "ticket=") {
		t.Errorf("another launch's sign-in is shown to this window:\n%.300s", st.body)
	}
	h.mu.Lock()
	h.cur.launch = keep
	h.mu.Unlock()
}

func TestDesktopSignInHandoffIsOnceForThisLaunchAndExpires(t *testing.T) {
	x := externalIdP(t)
	w, win := switched(t, x, "")
	type form struct{ token, h string }
	done := func() form {
		t.Helper()
		start := startOf(t, win.beginSignIn().body)
		if p, _ := w.inBrowser(x, start, "dev-writer"); p.status != 200 {
			t.Fatalf("the browser: %d", p.status)
		}
		m := continueAsRE.FindStringSubmatch(win.get("/desktop/signin").body)
		if m == nil {
			t.Fatal("no \"Continue as\"")
		}
		return form{html.UnescapeString(m[1]), html.UnescapeString(m[2])}
	}
	post := func(c *window, f form) page {
		return c.hop("POST", signinHandoffPath, url.Values{"_csrf": {f.token}, "h": {f.h}}, nil)
	}
	f := done()
	// Not without the launch cookie (the port check), not with a wrong value, not twice.
	if p := post(w.browser().window, f); !p.refused() {
		t.Errorf("the handoff without the launch cookie: %d", p.status)
	}
	if p := post(win, form{f.token, "nope"}); p.status != 404 || len(p.header.Values("Set-Cookie")) != 0 {
		t.Errorf("a wrong handoff: %d", p.status)
	}
	if p := post(win, form{f.token, ""}); p.status != 404 {
		t.Errorf("a handoff with no value: %d", p.status)
	}
	other := w.launchOnly()
	p := post(win, f)
	if p.status != http.StatusSeeOther || !strings.Contains(strings.Join(p.header.Values("Set-Cookie"), "\n"), "scriobh_session=") {
		t.Fatalf("the handoff: %d %v", p.status, p.header.Values("Set-Cookie"))
	}
	if p := post(other, f); p.status != 404 || len(p.header.Values("Set-Cookie")) != 0 {
		t.Errorf("the handoff a second time: %d", p.status)
	}
	var logins int
	_ = w.d.Read().QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'auth.login'`).Scan(&logins)
	if logins == 0 {
		t.Error("the handoff's sign-in is not in the audit log")
	}
	// It expires with the sign-in: a finished sign-in nobody continues within five minutes is gone.
	win = w.launchOnly()
	f = done()
	w.s.desk.signin.mu.Lock()
	w.s.desk.signin.now = func() time.Time { return time.Now().Add(signinTTL + time.Second) }
	w.s.desk.signin.mu.Unlock()
	if p := post(win, f); p.status != 404 || len(p.header.Values("Set-Cookie")) != 0 {
		t.Errorf("an expired handoff: %d", p.status)
	}
	w.s.desk.signin.mu.Lock()
	w.s.desk.signin.now = time.Now
	w.s.desk.signin.mu.Unlock()
	if st := win.get("/desktop/signin/status"); !strings.Contains(st.body, `data-phase="none"`) {
		t.Error("an expired sign-in is still reported")
	}
}

func TestDesktopSignInUsesTheFixedPortAndSaysWhenItIsTaken(t *testing.T) {
	x := externalIdP(t)
	// A port below the system's range for "any port", so that no other listener of this run is handed it meanwhile.
	fixed := 0
	for p := 20000 + int(time.Now().UnixNano()%10000); p < 40000 && fixed == 0; p += 7 {
		if free, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p)); err == nil {
			free.Close()
			fixed = p
		}
	}
	if fixed == 0 {
		t.Fatal("no free port below the ephemeral range")
	}
	w, win := switched(t, x, `,"port":`+strconv.Itoa(fixed))
	if mustURL(t, w.base).Port() == strconv.Itoa(fixed) {
		t.Fatal("the window has the provider's port")
	}
	// The proof before the switch used it too (switched proved through it); the sign-in does.
	start := startOf(t, win.beginSignIn().body)
	if hostOf(t, start) != "127.0.0.1:"+strconv.Itoa(fixed) {
		t.Fatalf("the sign-in listener is at %s, not on the fixed port %d", hostOf(t, start), fixed)
	}
	if p := win.get("/desktop/signin"); !strings.Contains(p.body, `data-phase="waiting"`) {
		t.Fatal("control")
	}
	// Another program holds the port: the window is told so, plainly, and nothing is open.
	w.s.CloseDesktopSignIn()
	holder, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(fixed))
	if err != nil {
		t.Fatalf("the fixed port %d is still held after the listener closed: %v", fixed, err)
	}
	p := win.beginSignIn()
	if p.status != http.StatusConflict || !strings.Contains(p.body, `role="alert"`) || !strings.Contains(p.body, strconv.Itoa(fixed)) || startRE.MatchString(p.body) {
		t.Errorf("a taken fixed port: %d\n%.400s", p.status, p.body)
	}
	if w.signinPort() != 0 {
		t.Error("a listener is reported open")
	}
	holder.Close()
	if p := win.signInThroughBrowser(x, "dev-writer"); p.url != w.base+"/" {
		t.Errorf("after the port was freed: %s", p.url)
	}
}

func TestDesktopSignInRoutesAreTheWindowsOnly(t *testing.T) {
	x := externalIdP(t)
	w, win := switched(t, x, "")
	// The start form needs its token, which is tied to the launch cookie.
	p := win.get("/desktop/signin")
	if p := win.do("POST", "/desktop/signin", url.Values{"_csrf": {"nope"}}, nil); p.status != http.StatusForbidden || w.signinPort() != 0 {
		t.Errorf("the start form without its token: %d", p.status)
	}
	if p := win.do("POST", "/desktop/signin", url.Values{"_csrf": {csrfOf(t, p.body)}}, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); p.status != http.StatusForbidden || w.signinPort() != 0 {
		t.Errorf("the start form from another site: %d", p.status)
	}
	// The shell's question over the socket needs the shell's key, and is not on the window's port.
	if code, _, _ := w.onSocket("GET", "/desktop/signin-port", "", nil); code != 404 {
		t.Errorf("the sign-in port without the shell key: %d", code)
	}
	if code, _, _ := w.onSocket("GET", "/desktop/signin-port", "", map[string]string{desktopidp.ShellHeader: shellKey(deskToken)}); code != 404 {
		t.Errorf("the sign-in port with the last launch's key: %d", code)
	}
	if p := win.hop("GET", "/desktop/signin-port", nil, func(r *http.Request) {
		r.Header.Set(desktopidp.ShellHeader, shellKey(w.env["SCRIOBH_LAUNCH_TOKEN"]))
	}); !p.refused() {
		t.Errorf("the sign-in port on the window's port: %d", p.status)
	}
	// A proof's status is an administrator's, in a window that is signed in, on an embedded instance.
	if p := win.get("/desktop/signin/status?kind=prove"); p.status != 404 {
		t.Errorf("a proof's status, signed out: %d", p.status)
	}
	// On an instance on its embedded issuer there is no browser sign-in to begin.
	e := newDesk(t, nil)
	ew := e.firstRun("Ada Local", "")
	if p := ew.get("/desktop/signin"); p.status != 404 {
		t.Errorf("/desktop/signin on the embedded issuer: %d", p.status)
	}
	if p := e.launchOnly().do("POST", "/desktop/signin", url.Values{"_csrf": {"x"}}, nil); p.status != 404 {
		t.Errorf("POST /desktop/signin on the embedded issuer: %d", p.status)
	}
}

// rawRequest sends one request as written over conn and returns the answer's status line and body.
func rawRequest(t *testing.T, conn net.Conn, request string) (string, string) {
	t.Helper()
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte(request)); err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(conn)
	head, body, _ := strings.Cut(string(b), "\r\n\r\n")
	first, _, _ := strings.Cut(head, "\r\n")
	return first, body
}

// TestOptionsStarIsRefusedLikeAnythingElse: "OPTIONS *" is not answered by the standard library ahead of the Host check
// and the port check, on the window's port, on the socket, or on the sign-in listener.
func TestOptionsStarIsRefusedLikeAnythingElse(t *testing.T) {
	x := externalIdP(t)
	w, win := switched(t, x, "")
	start := startOf(t, win.beginSignIn().body)
	listener := hostOf(t, start)
	window := mustURL(t, w.base).Host
	for name, dial := range map[string]func() (net.Conn, error){
		"the window's port":    func() (net.Conn, error) { return net.Dial("tcp", window) },
		"the sign-in listener": func() (net.Conn, error) { return net.Dial("tcp", listener) },
		"the socket":           func() (net.Conn, error) { return net.Dial("unix", w.sock) },
	} {
		host := map[string]string{"the window's port": window, "the sign-in listener": listener, "the socket": "localhost"}[name]
		conn, err := dial()
		if err != nil {
			t.Fatal(err)
		}
		status, body := rawRequest(t, conn, "OPTIONS * HTTP/1.1\r\nHost: "+host+"\r\nConnection: close\r\n\r\n")
		if !strings.Contains(status, " 404 ") || body != portRefusalBody {
			t.Errorf("OPTIONS * on %s: %q %q, want the refusal", name, status, body)
		}
	}
}

// TestAProofIsForTheSettingsItWasBegunWith: the administrators' group is named while a proof is under way, and the
// proof is finished by an identity outside it. The proof was checked against the settings it began with, so it is not
// recorded for the new ones.
func TestAProofIsForTheSettingsItWasBegunWith(t *testing.T) {
	x := externalIdP(t)
	w := newDesk(t, nil)
	win := w.firstRun("Ada Local", "")
	set := func(extra string) {
		t.Helper()
		if st, out := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"`+x.issuer+`","client_id":"scriobh-at-corp","client_secret":"corp-client-secret-0123456789"`+extra+`}`); st != 200 {
			t.Fatalf("desktop.idp.set: %d %v", st, out)
		}
	}
	set("")
	start := startOf(t, win.beginProof().body)
	set(`,"admin_group":"scriobh-admins"`) // while the browser is at the provider
	p, _ := w.inBrowser(x, start, "dev-writer")
	if v := w.idpState().Verified; v != nil {
		t.Fatalf("a proof begun under other settings was recorded for the new ones: %+v (browser %d)", v, p.status)
	}
	if p.status == http.StatusOK {
		t.Errorf("the browser was told the proof was recorded:\n%.300s", p.body)
	}
	if page := win.get("/desktop/identity"); strings.Contains(page.body, `id="di-verified"`) {
		t.Error("the identity page shows a proof for the new settings")
	}
}

// TestACallbackThatIsNotThisSignInsEndsNothing (the review's scenario): a stranger who finds the listener sends it a
// callback with a made-up state, or a provider error with no state. Neither is this sign-in's, so neither ends it or
// frees the port, and the person's real callback still completes it. After the deadline the port stays held for a
// while, so nothing else can take it and receive the provider's late redirect.
func TestACallbackThatIsNotThisSignInsEndsNothing(t *testing.T) {
	x := externalIdP(t)
	w, win := switched(t, x, "")
	start := startOf(t, win.beginSignIn().body)
	host := hostOf(t, start)
	port, _ := strconv.Atoi(strings.Split(host, ":")[1])
	b := w.browser()
	at := b.get(start)
	if !strings.HasPrefix(at.url, x.issuer+"/authorize") {
		t.Fatalf("the start address: %s", at.url)
	}
	for _, q := range []string{"?state=bogus&code=bogus", "?error=access_denied", "?error=access_denied&state=bogus", "?code=x", ""} {
		if got := raw(t, "GET", "http://"+host+"/auth/oidc/callback"+q, nil); !got.refused() {
			t.Errorf("a stranger's callback %q: %d %.80q, want the refusal", q, got.status, got.body)
		}
		if closed(host) || w.signinPort() != port {
			t.Fatalf("a stranger's callback %q ended the sign-in", q)
		}
	}
	if st := win.get("/desktop/signin/status"); !strings.Contains(st.body, `data-phase="waiting"`) {
		t.Errorf("the window after the strangers' callbacks:\n%.300s", st.body)
	}
	if p := b.signInAt(x, at, "dev-writer"); p.status != 200 || !strings.Contains(p.body, "Signed in. Go back to Scr") {
		t.Fatalf("the person's own callback after the strangers': %d\n%.300s", p.status, p.body)
	}
	if p := win.continueAs(); !strings.Contains(p.body, `class="signed-in`) {
		t.Fatal("the handoff did not sign the window in")
	}

	// The deadline: the sign-in is over for the window, but the port stays held, answering its two addresses with
	// "this sign-in is over" and nothing else, until the hold ends.
	h := w.s.desk.signin
	h.mu.Lock()
	h.ttl, h.hold = 200*time.Millisecond, time.Hour
	h.mu.Unlock()
	start = startOf(t, w.launchOnly().beginSignIn().body)
	host = hostOf(t, start)
	for until := time.Now().Add(10 * time.Second); w.signinPort() != 0 && time.Now().Before(until); {
		time.Sleep(20 * time.Millisecond)
	}
	if w.signinPort() != 0 {
		t.Fatal("the sign-in outlived its deadline")
	}
	if closed(host) {
		t.Fatal("the port was let go at the deadline")
	}
	if squat, err := net.Listen("tcp", host); err == nil {
		squat.Close()
		t.Fatal("another program could take the port after the deadline")
	}
	for _, path := range []string{"/desktop/signin/start?ticket=x", start[strings.Index(start, "/desktop"):], "/auth/oidc/callback?code=x&state=y"} {
		got := raw(t, "GET", "http://"+host+path, nil)
		if got.status != http.StatusGone || !strings.Contains(got.body, "Scríobh") || len(got.header.Values("Set-Cookie")) != 0 {
			t.Errorf("%s while the port is held: %d %.120q", path, got.status, got.body)
		}
	}
	if got := raw(t, "GET", "http://"+host+"/elsewhere", nil); !got.refused() {
		t.Errorf("another address while the port is held: %d", got.status)
	}
	// A new sign-in takes the held listener over, on the same port, with no moment in which the port is free.
	again := startOf(t, w.launchOnly().beginSignIn().body)
	if hostOf(t, again) != host || w.signinPort() == 0 {
		t.Errorf("a new sign-in did not take over the held listener: %s, was %s", hostOf(t, again), host)
	}
	// And the hold ends by itself.
	w.s.CloseDesktopSignIn()
	h.mu.Lock()
	h.ttl, h.hold = 200*time.Millisecond, 200*time.Millisecond
	h.mu.Unlock()
	start = startOf(t, w.launchOnly().beginSignIn().body)
	for until := time.Now().Add(10 * time.Second); !closed(hostOf(t, start)) && time.Now().Before(until); {
		time.Sleep(20 * time.Millisecond)
	}
	if !closed(hostOf(t, start)) {
		t.Error("the held port was never let go")
	}
}

// TestTheWindowShowsWhoSignedInBeforeItTakesTheSession: a finished browser sign-in is not taken by the window on its
// own. The window shows who signed in at the provider, and the session is made only when the person presses
// "Continue as …", a form whose token is tied to the launch cookie; a link, a script's navigation or a form without the
// token signs nothing in. So a sign-in someone else finished (their identity) cannot land in the person's window
// unseen.
func TestTheWindowShowsWhoSignedInBeforeItTakesTheSession(t *testing.T) {
	x := externalIdP(t)
	w, win := switched(t, x, "")
	start := startOf(t, win.beginSignIn().body)
	if p, _ := w.inBrowser(x, start, "dev-writer"); p.status != 200 {
		t.Fatalf("the browser: %d", p.status)
	}
	st := win.get("/desktop/signin/status")
	if st.header.Get("HX-Redirect") != "" {
		t.Errorf("the window is sent on without being asked: %q", st.header.Get("HX-Redirect"))
	}
	if !strings.Contains(st.body, "Wren Writer") || !strings.Contains(st.body, "writer@dev.scriobh") || !strings.Contains(st.body, `id="dx-continue-as"`) || strings.Contains(st.body, "hx-trigger") {
		t.Fatalf("the window does not show who signed in, or still polls:\n%.600s", st.body)
	}
	shown := win.get("/desktop/signin")
	form := regexp.MustCompile(`<form method="post" action="/desktop/signin/handoff">.*?name="_csrf" value="([^"]+)".*?name="h" value="([^"]+)"`).FindStringSubmatch(strings.ReplaceAll(shown.body, "\n", " "))
	if form == nil {
		t.Fatalf("no \"Continue as\" form:\n%.600s", shown.body)
	}
	signedIn := func(p page) bool {
		return strings.Contains(strings.Join(p.header.Values("Set-Cookie"), "\n"), "scriobh_session=")
	}
	if p := win.hop("GET", signinHandoffPath+"?h="+url.QueryEscape(form[2]), nil, nil); signedIn(p) {
		t.Error("a GET of the handoff signed the window in")
	}
	if p := win.hop("POST", signinHandoffPath, url.Values{"h": {form[2]}}, nil); signedIn(p) || p.status != http.StatusForbidden {
		t.Errorf("the handoff without the form's token: %d", p.status)
	}
	if p := win.hop("POST", signinHandoffPath, url.Values{"_csrf": {form[1]}, "h": {"nope"}}, nil); signedIn(p) {
		t.Error("the handoff with a wrong value signed the window in")
	}
	p := win.hop("POST", signinHandoffPath, url.Values{"_csrf": {form[1]}, "h": {form[2]}}, nil)
	if !signedIn(p) || p.status != http.StatusSeeOther {
		t.Fatalf("\"Continue as\": %d %v", p.status, p.header.Values("Set-Cookie"))
	}
	if p := w.launchOnly().hop("POST", signinHandoffPath, url.Values{"_csrf": {form[1]}, "h": {form[2]}}, nil); signedIn(p) {
		t.Error("the handoff was good twice")
	}
}

// plainPageAllowsOnlyItsOwnStyle checks a plain page of the sign-in listener: one inline style block, no style attribute, no
// link, script, font or picture, and a policy that allows that block by its hash and no other inline style.
func plainPageAllowsOnlyItsOwnStyle(t *testing.T, p page) {
	t.Helper()
	m := regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindAllStringSubmatch(p.body, -1)
	if len(m) != 1 {
		t.Fatalf("the plain page has %d style blocks, want exactly one", len(m))
	}
	for _, bad := range []string{" style=", "<link", "<script", "<img", "@import", "url(", "@font-face"} {
		if strings.Contains(p.body, bad) {
			t.Errorf("the plain page contains %q", bad)
		}
	}
	sum := sha256.Sum256([]byte(m[0][1]))
	want := "style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	got := p.header.Get("Content-Security-Policy")
	if !strings.Contains(got, want+";") {
		t.Errorf("the policy %q does not allow the page's own style by its hash (%s)", got, want)
	}
	if strings.Contains(got, "'unsafe-inline'") || strings.Contains(got, "style-src 'self'") || !strings.Contains(got, "script-src 'self'") || !strings.Contains(got, "default-src 'none'") {
		t.Errorf("the plain page's policy is looser than it should be: %q", got)
	}
	if strings.Count(got, "style-src") != 1 {
		t.Errorf("the plain page's policy names style-src %d times: %q", strings.Count(got, "style-src"), got)
	}
}

// Every plain answer of the listener carries the same style block, whatever its words, so one hash covers them all.
func TestSignInPlainPageStyleIsOneBlockForEveryAnswer(t *testing.T) {
	s := newWebServer(t)
	for _, c := range []struct{ h, mk, msg string }{
		{"desktop.signin_over_h", "desktop.signin_over_p", ""}, {"desktop.signin_bad_h", "desktop.signin_bad_p", ""},
		{"desktop.signin_failed_h", "", "It was <b>not</b> finished."}, {"desktop.signin_done_h", "desktop.signin_done_p", ""},
		{"desktop.id_ticket_done_h", "desktop.id_ticket_done_p", ""},
	} {
		rec := httptest.NewRecorder()
		s.signinPlain(rec, httptest.NewRequest("GET", "/", nil), http.StatusOK, c.h, c.mk, c.msg)
		res := rec.Result()
		body, _ := io.ReadAll(res.Body)
		plainPageAllowsOnlyItsOwnStyle(t, page{status: res.StatusCode, body: string(body), header: res.Header})
		if strings.Contains(string(body), "<b>") {
			t.Errorf("%s: a message is written as text, not markup", c.h)
		}
	}
}
