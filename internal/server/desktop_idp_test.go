//go:build !prod

package server

import (
	"context"
	"github.com/crueber/scriobh/internal/desktopidp"
	"html"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/domain/desktop"
	"github.com/crueber/scriobh/internal/oidcstub"
	"github.com/crueber/scriobh/internal/ops"
)

// The switch between the embedded issuer and an external provider (F-390), with the development issuer standing in
// for the external one: it is a separate HTTP server here, as an organisation's provider would be. (This file is not
// in a production build's tests because the stand-in is not in a production build.)

type extIdP struct {
	ts     *httptest.Server
	issuer string
}

// externalIdP starts the stand-in. It accepts whatever callback address the test's servers have (the port changes
// with every restart, as a provider that allows any loopback port does).
func externalIdP(t *testing.T) *extIdP {
	t.Helper()
	x := &extIdP{}
	stub, err := oidcstub.New(oidcstub.Config{IssuerFunc: func() string { return x.issuer }, ClientID: "scriobh-at-corp", ClientSecret: "corp-client-secret-0123456789",
		RedirectAllowed: func(u string) bool {
			return strings.HasPrefix(u, "http://127.0.0.1:") && strings.HasSuffix(u, "/auth/oidc/callback")
		}})
	if err != nil {
		t.Fatal(err)
	}
	x.ts = httptest.NewServer(stub.Handler())
	t.Cleanup(x.ts.Close)
	x.issuer = x.ts.URL
	return x
}

// signInAt drives the provider's page: the window is at the provider's authorization page (a form per test user);
// it submits the form for sub and follows the redirect back to the application.
func (win *window) signInAt(x *extIdP, p page, sub string) page {
	win.w.t.Helper()
	if !strings.HasPrefix(p.url, x.issuer+"/authorize") {
		win.w.t.Fatalf("the window is at %s (%d), not at the provider:\n%.300s", p.url, p.status, p.body)
	}
	u, _ := url.Parse(p.url)
	form := u.Query()
	form.Set("sub", sub)
	return win.do("POST", x.issuer+"/authorize", form, nil)
}

// ---- the browser sign-in (desktop_signin.go), driven as a person does it ----------

// startRE is the start address the window is shown, on the sign-in listener.
var startRE = regexp.MustCompile(`id="dx-open" href="([^"]+)"`)

func startOf(t *testing.T, body string) string {
	t.Helper()
	m := startRE.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("the page shows no start address:\n%.600s", body)
	}
	return html.UnescapeString(m[1])
}

// cookieWatch notes every Set-Cookie a client is sent, with the address that sent it.
type cookieWatch struct {
	base http.RoundTripper
	mu   sync.Mutex
	got  []string
}

func (c *cookieWatch) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := c.base.RoundTrip(r)
	if err == nil {
		c.mu.Lock()
		for _, v := range resp.Header.Values("Set-Cookie") {
			c.got = append(c.got, r.URL.Host+r.URL.Path+": "+v)
		}
		c.mu.Unlock()
	}
	return resp, err
}

// setBy is the Set-Cookie headers sent from host (127.0.0.1:<port>).
func (c *cookieWatch) setBy(host string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, g := range c.got {
		if strings.HasPrefix(g, host+"/") {
			out = append(out, g)
		}
	}
	return out
}

// browser is the person's web browser: a client of its own, with none of the window's cookies, that follows
// redirects (to the provider and back) and notes every cookie it is sent.
type browser struct {
	*window
	watch *cookieWatch
}

func (w *deskWorld) browser() *browser {
	win := w.window()
	cw := &cookieWatch{base: win.c.Transport}
	win.c.Transport = cw
	return &browser{window: win, watch: cw}
}

// beginSignIn is the window's "Continue in your browser" (POST /desktop/signin), from the page that offers it.
func (win *window) beginSignIn() page {
	win.w.t.Helper()
	p := win.get("/desktop/signin")
	if p.status != 200 || !strings.Contains(p.body, `id="dx-continue"`) {
		win.w.t.Fatalf("/desktop/signin: %d, no \"Continue in your browser\":\n%.400s", p.status, p.body)
	}
	return win.do("POST", "/desktop/signin", url.Values{"_csrf": {csrfOf(win.w.t, p.body)}}, nil)
}

// beginProof is the identity page's "sign in at the provider in your browser" (change 26).
func (win *window) beginProof() page {
	win.w.t.Helper()
	return win.identityForm("ticket", url.Values{})
}

// inBrowser opens the start address in a new browser and signs in at the provider there as sub. It returns the page
// the browser ends on (the sign-in listener's) and the browser.
func (w *deskWorld) inBrowser(x *extIdP, start, sub string) (page, *browser) {
	w.t.Helper()
	b := w.browser()
	return b.signInAt(x, b.get(start), sub), b
}

// signInThroughBrowser is the whole sign-in on an instance that uses an external provider: the window asks, the
// browser signs in at the provider, the window polls and is handed its session. It returns the window's last page.
func (win *window) signInThroughBrowser(x *extIdP, sub string) page {
	t := win.w.t
	t.Helper()
	start := startOf(t, win.beginSignIn().body)
	p, b := win.w.inBrowser(x, start, sub)
	if p.status != 200 || !strings.Contains(p.body, "Signed in. Go back to Scr") {
		t.Fatalf("the browser after the provider: %s %d\n%.400s", p.url, p.status, p.body)
	}
	if got := b.watch.setBy(hostOf(t, start)); len(got) != 0 {
		t.Fatalf("the sign-in listener set a cookie on the browser: %v", got)
	}
	st := win.get("/desktop/signin/status")
	if st.status != 200 || !strings.Contains(st.body, `id="dx-continue-as"`) {
		t.Fatalf("the window's status after the sign-in: %d\n%.300s", st.status, st.body)
	}
	return win.continueAs()
}

var continueAsRE = regexp.MustCompile(`(?s)<form method="post" action="/desktop/signin/handoff"><input type="hidden" name="_csrf" value="([^"]+)"><input type="hidden" name="h" value="([^"]+)">`)

// continueAs is the window's "Continue as …" after a finished browser sign-in: the form on its page, posted.
func (win *window) continueAs() page {
	t := win.w.t
	t.Helper()
	m := continueAsRE.FindStringSubmatch(win.get("/desktop/signin").body)
	if m == nil {
		t.Fatal("the window offers no \"Continue as\"")
	}
	return win.do("POST", "/desktop/signin/handoff", url.Values{"_csrf": {html.UnescapeString(m[1])}, "h": {html.UnescapeString(m[2])}}, nil)
}

// proveInBrowser proves the provider as sub through the browser; it returns the browser's last page.
func (win *window) proveInBrowser(x *extIdP, sub string) page {
	t := win.w.t
	t.Helper()
	start := startOf(t, win.beginProof().body)
	p, b := win.w.inBrowser(x, start, sub)
	if got := b.watch.setBy(hostOf(t, start)); len(got) != 0 {
		t.Fatalf("the sign-in listener set a cookie on the browser: %v", got)
	}
	return p
}

func hostOf(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}

func (w *deskWorld) idpState() desktop.State {
	st, err := desktop.LoadState(context.Background(), w.d.Read())
	if err != nil {
		w.t.Fatal(err)
	}
	return st
}

func (win *window) identityForm(action string, form url.Values) page {
	win.w.t.Helper()
	p := win.get("/desktop/identity")
	if p.status != 200 {
		win.w.t.Fatalf("/desktop/identity: %d", p.status)
	}
	form.Set("_csrf", csrfOf(win.w.t, p.body))
	if m := identityFieldRE.FindStringSubmatch(p.body); m != nil && action == "switch" && form.Get("identity") == "" {
		form.Set("identity", m[1]) // what the page showed, as the browser would send it
	}
	return win.do("POST", "/ui/desktop/identity/"+action, form, nil)
}

var identityFieldRE = regexp.MustCompile(`name="identity" value="([0-9a-f]+)"`)

// TestDesktopTheSwitchBindsTheIdentityThePageShowed: a second sign-in at the provider recorded after the page was drawn
// replaces who was proved. The confirmation carries the fingerprint of the identity the page showed, and a switch
// whose fingerprint is not the recorded one is refused, so the account is never handed to an identity nobody looked at.
func TestDesktopTheSwitchBindsTheIdentityThePageShowed(t *testing.T) {
	x := externalIdP(t)
	w := newDesk(t, nil)
	win := w.firstRun("Ada Local", "")
	if st, _ := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"`+x.issuer+`","client_id":"scriobh-at-corp","client_secret":"corp-client-secret-0123456789"}`); st != 200 {
		t.Fatal("set")
	}
	win.proveInBrowser(x, "dev-writer")
	shown := win.get("/desktop/identity")
	m := identityFieldRE.FindStringSubmatch(shown.body)
	if m == nil || !strings.Contains(shown.body, "writer@dev.scriobh") {
		t.Fatalf("the page does not carry the identity it shows:\n%.400s", shown.body)
	}
	if strings.Contains(shown.body, "dev-writer") {
		t.Error("the page shows the subject")
	}
	// Another identity is proved after the page was drawn.
	win.proveInBrowser(x, "dev-admin")
	if st := w.idpState(); st.Verified == nil || st.Verified.Subject != "dev-admin" {
		t.Fatalf("the second proof was not recorded: %+v", st.Verified)
	}
	stale := url.Values{"_csrf": {csrfOf(t, shown.body)}, "confirm": {x.issuer}, "identity": {m[1]}}
	p := win.do("POST", "/ui/desktop/identity/switch", stale, nil)
	if w.idpState().Pending != nil || !strings.Contains(p.body, `role="alert"`) {
		t.Fatalf("a switch confirmed against the identity that was shown first was made (pending %+v)", w.idpState().Pending)
	}
	// Over the API: missing, and wrong.
	for _, body := range []string{`{"to":"external","confirm":"` + x.issuer + `"}`, `{"to":"external","confirm":"` + x.issuer + `","identity":"` + m[1] + `"}`} {
		if st, out := win.json("POST", "/api/v1/desktop/idp/switch", body); st != http.StatusConflict {
			t.Errorf("%s: %d %v", body, st, out)
		}
	}
	if w.idpState().Pending != nil {
		t.Fatal("a switch was recorded without the identity being confirmed")
	}
	// The page as it is now carries the identity now recorded, and its confirmation is accepted.
	win.identityForm("switch", url.Values{"confirm": {x.issuer}})
	if w.idpState().Pending == nil {
		t.Error("the switch with the current fingerprint was refused")
	}
}

func TestDesktopSwitchToAnExternalProviderAndBack(t *testing.T) {
	x := externalIdP(t)
	w := newDesk(t, nil)
	win := w.firstRun("Ada Local", "admin@dev.scriobh") // the same address the provider's dev-admin has: it must not matter
	local := w.users()[0]
	st, proj := win.json("POST", "/api/v1/projects", `{"title":"Before the switch","kind":"blank"}`)
	pid := findString(proj, "id")
	if st != 201 {
		t.Fatalf("project.create: %d", st)
	}

	// The page, before anything is entered.
	p := win.get("/desktop/identity")
	lint(t, "desktop-identity", p.body)
	structure(t, "desktop-identity", p.body)
	if !strings.Contains(p.body, `data-mode="embedded"`) || strings.Contains(p.body, `id="di-switch"`) {
		t.Error("the identity page before any settings")
	}

	// A switch with nothing proved is refused, whatever is typed.
	if st, out := win.json("POST", "/api/v1/desktop/idp/switch", `{"to":"external","confirm":"`+x.issuer+`"}`); st != http.StatusConflict {
		t.Errorf("a switch with no provider: %d %v", st, out)
	}

	// Save the provider. The secret is sealed and never comes back.
	p = win.identityForm("save", url.Values{"issuer": {x.issuer}, "client_id": {"scriobh-at-corp"}, "client_secret": {"corp-client-secret-0123456789"}})
	if !strings.Contains(p.url, "saved=1") {
		t.Fatalf("save: %s %d", p.url, p.status)
	}
	if strings.Contains(p.body, "corp-client-secret") {
		t.Error("the page shows the client secret")
	}
	if raw := w.idpState(); raw.External == nil || raw.External.Secret == "" || strings.Contains(raw.External.Secret, "corp-client-secret") {
		t.Errorf("the stored provider: %+v", raw.External)
	}
	_, got := win.json("GET", "/api/v1/desktop/idp", "")
	if ext, _ := got["external"].(map[string]any); ext == nil || ext["secret_set"] != true || ext["client_secret"] != nil || ext["secret"] != nil {
		t.Errorf("desktop.idp.get: %v", got)
	}
	if st, _ := win.json("POST", "/api/v1/desktop/idp/switch", `{"to":"external","confirm":"`+x.issuer+`"}`); st != http.StatusConflict {
		t.Errorf("a switch before signing in at the provider: %d", st)
	}
	// A proof nobody made.
	for _, proof := range []string{"x", "v1.AAAA.BBBB", strings.Repeat("A", 200)} {
		if st, _ := win.json("POST", "/api/v1/desktop/idp/verify", `{"proof":"`+proof+`"}`); st != http.StatusUnprocessableEntity && st != http.StatusBadRequest {
			t.Errorf("a forged proof: %d", st)
		}
	}
	if w.idpState().Verified != nil {
		t.Fatal("a forged proof was recorded")
	}

	// Prove it: sign in at the provider as dev-writer (another address than the local profile's), in the browser.
	p = win.proveInBrowser(x, "dev-writer")
	if p.status != 200 || !strings.Contains(p.body, "Go back to Scríobh") || strings.Contains(p.body, "signed-in") {
		t.Fatalf("the browser after the sign-in at the provider: %s %d\n%.300s", p.url, p.status, p.body)
	}
	// The window polls and is sent back to the identity page, which shows who was proved.
	if st := win.get("/desktop/signin/status?kind=prove"); st.header.Get("HX-Redirect") != "/desktop/identity?verified=1" {
		t.Errorf("the window's status after the proof: %d %q", st.status, st.header.Get("HX-Redirect"))
	}
	p = win.get("/desktop/identity?verified=1")
	if !strings.Contains(p.body, "writer@dev.scriobh") {
		t.Fatalf("the identity page after the proof:\n%.300s", p.body)
	}
	if us := w.users(); len(us) != 1 || us[0]["issuer"] != local["issuer"] {
		t.Fatalf("proving the provider changed the accounts: %v", us)
	}
	// The typed confirmation is exact.
	p = win.identityForm("switch", url.Values{"confirm": {x.issuer + "/"}})
	if !strings.Contains(p.body, `role="alert"`) || w.idpState().Pending != nil {
		t.Error("a wrong confirmation was accepted")
	}
	p = win.identityForm("switch", url.Values{"confirm": {x.issuer}})
	if w.idpState().Pending == nil || !strings.Contains(p.body, `id="di-pending"`) {
		t.Fatalf("the switch was not recorded: %s", p.url)
	}
	// Until the restart nothing has changed: the issuer is still there and the account is still the local one.
	if p := win.get("/desktop-idp/jwks"); p.status != 200 {
		t.Errorf("the embedded issuer before the restart: %d", p.status)
	}
	if us := w.users(); us[0]["issuer"] != local["issuer"] || us[0]["sub"] != local["sub"] {
		t.Errorf("the account moved before the restart: %v", us)
	}
	// Changing the settings while a switch waits is refused.
	if st, _ := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"https://other.example","client_id":"c"}`); st != http.StatusConflict {
		t.Errorf("desktop.idp.set while a switch waits: %d", st)
	}

	// ---- restart: the external provider ------------------------------------
	w.restart("aa" + deskToken[2:])
	if !w.cfg.DesktopExternal || w.s.desk.issuer != nil {
		t.Fatal("after the restart the instance is not in external mode")
	}
	us := w.users()
	if len(us) != 1 || us[0]["id"] != local["id"] || us[0]["issuer"] != x.issuer || us[0]["sub"] != "dev-writer" || us[0]["role"] != ops.RoleAdmin {
		t.Fatalf("after the switch: %v", us)
	}
	for _, path := range []string{"/desktop-idp/jwks", "/desktop-idp/.well-known/openid-configuration", "/desktop-idp/authorize", "/desktop/profile"} {
		if p := win.get(path); p.status != 404 {
			t.Errorf("%s in external mode: %d, want 404 (the embedded issuer is not mounted)", path, p.status)
		}
	}
	win2 := w.window()
	// The shell's window cannot show the provider's page: the start address sends a signed-out window to "Continue in
	// your browser".
	p = win2.get("/desktop/start?t=" + w.env["SCRIOBH_LAUNCH_TOKEN"])
	// The session survived the restart: the first window, given this launch's cookie as a reopened window is, still has
	// its account and its book. Without this launch's cookie the port answers it nothing.
	if st, _ := win.json("GET", "/api/v1/projects/"+pid, ""); st != http.StatusNotFound {
		t.Errorf("the old session with the last launch's cookie: %d, want the port check's refusal", st)
	}
	baseURL, _ := url.Parse(w.base)
	win.c.Jar.SetCookies(baseURL, []*http.Cookie{{Name: desktopidp.LaunchCookie, Value: w.cookieValue}})
	if st, _ := win.json("GET", "/api/v1/projects/"+pid, ""); st != 200 {
		t.Errorf("the old session after the restart: %d", st)
	}
	if p.status != 200 || p.url != w.base+"/desktop/signin" || !strings.Contains(p.body, `id="dx-continue"`) || strings.Contains(p.body, "signed-in") {
		t.Fatalf("in external mode the start address must offer the browser sign-in: %s %d", p.url, p.status)
	}
	lint(t, "desktop-external", p.body)
	structure(t, "desktop-external", p.body)
	if p := w.window().get("/desktop/start?t=" + w.env["SCRIOBH_LAUNCH_TOKEN"]); !p.refused() {
		t.Errorf("the page is shown for a used token: %d", p.status)
	}
	// A web browser, with no launch cookie, gets nothing from the window's port: not the page, not a sign-in.
	for _, path := range []string{"/desktop/signin", "/auth/login", "/"} {
		if p := w.browser().get(path); !p.refused() {
			t.Errorf("a web browser at %s on the window's port: %d, want the port check's refusal", path, p.status)
		}
	}
	if p := w.window().get("/desktop/start?t=" + strings.Repeat("9", 64)); p.status != 404 || strings.Contains(p.body, "dx-continue") {
		t.Errorf("the page is shown without the launch token: %d", p.status)
	}
	// The window's own sign-in address, and its library, send it to the browser sign-in; the provider is never asked
	// from the window.
	for _, path := range []string{"/auth/login", "/"} {
		if p := win2.get(path); p.url != w.base+"/desktop/signin" {
			t.Errorf("the signed-out window at %s ends at %s", path, p.url)
		}
	}
	p = win2.signInThroughBrowser(x, "dev-writer")
	if p.url != w.base+"/" || !strings.Contains(p.body, "Before the switch") {
		t.Fatalf("signing in at the provider: %s %d", p.url, p.status)
	}
	if us := w.users(); len(us) != 1 || us[0]["id"] != local["id"] || us[0]["role"] != ops.RoleAdmin || us[0]["email"] != "writer@dev.scriobh" {
		t.Errorf("after signing in at the provider: %v", us)
	}
	// Another identity at the provider is another account, and never the profile's, whatever its address.
	win3 := w.launchOnly()
	p = win3.signInThroughBrowser(x, "dev-reader")
	if strings.Contains(p.body, "Before the switch") {
		t.Error("another identity sees the profile's project")
	}
	us = w.users()
	if len(us) != 2 || us[1]["id"] == local["id"] || us[1]["role"] != ops.RoleReader {
		t.Errorf("another identity at the provider: %v", us)
	}
	// The way back needs an administrator's session: the reader is told there is nothing there.
	if p := win3.get("/desktop/identity"); p.status != 404 {
		t.Errorf("the identity page as a reader: %d", p.status)
	}
	if st, _ := win3.json("POST", "/api/v1/desktop/idp/switch", `{"to":"embedded","confirm":"Ada Local"}`); st != 404 {
		t.Errorf("desktop.idp.switch as a reader: %d", st)
	}
	p = win2.get("/desktop/identity")
	lint(t, "desktop-identity external", p.body)
	if !strings.Contains(p.body, `data-mode="external"`) || !strings.Contains(p.body, `id="di-back"`) || strings.Contains(p.body, `action="/ui/desktop/identity/save"`) {
		t.Error("the identity page in external mode")
	}
	if st, _ := win2.json("PUT", "/api/v1/desktop/idp", `{"issuer":"https://other.example","client_id":"c"}`); st != http.StatusConflict {
		t.Errorf("desktop.idp.set in external mode: %d", st)
	}
	p = win2.identityForm("back", url.Values{"confirm": {"ada local"}})
	if w.idpState().Pending != nil {
		t.Error("a wrong name was accepted as the confirmation")
	}
	win2.identityForm("back", url.Values{"confirm": {"Ada Local"}})
	if pd := w.idpState().Pending; pd == nil || pd.To != desktop.ModeEmbedded {
		t.Fatal("the way back was not recorded")
	}
	// Cancel, and ask again.
	win2.identityForm("cancel", url.Values{})
	if w.idpState().Pending != nil {
		t.Fatal("the cancel did not cancel")
	}
	win2.identityForm("back", url.Values{"confirm": {"Ada Local"}})

	// ---- restart: the local profile again -----------------------------------
	w.restart("bb" + deskToken[2:])
	if w.cfg.DesktopExternal || w.s.desk.issuer == nil {
		t.Fatal("after going back the instance is not embedded")
	}
	win4 := w.window()
	p = win4.get("/desktop/start?t=" + w.env["SCRIOBH_LAUNCH_TOKEN"])
	if p.url != w.base+"/" || !strings.Contains(p.body, "Before the switch") {
		t.Fatalf("the local profile after going back: %s", p.url)
	}
	us = w.users()
	if us[0]["id"] != local["id"] || us[0]["issuer"] != local["issuer"] || us[0]["sub"] != local["sub"] || us[0]["role"] != ops.RoleAdmin {
		t.Errorf("after going back: %v", us)
	}
	var applied int
	_ = w.d.Read().QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'desktop.idp.applied'`).Scan(&applied)
	if applied != 2 {
		t.Errorf("%d switches are in the audit log, want 2", applied)
	}
	if logs := w.logs.String(); strings.Contains(logs, "corp-client-secret") {
		t.Error("the client secret is in the log")
	}
}

// TestDesktopSwitchCannotLockTheAdministratorOut: the checks made when the provider is proved, before any switch.
func TestDesktopSwitchCannotLockTheAdministratorOut(t *testing.T) {
	x := externalIdP(t)
	w := newDesk(t, nil)
	win := w.firstRun("Ada Local", "")
	save := func(extra string) {
		t.Helper()
		if st, out := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"`+x.issuer+`","client_id":"scriobh-at-corp","client_secret":"corp-client-secret-0123456789"`+extra+`}`); st != 200 {
			t.Fatalf("desktop.idp.set: %d %v", st, out)
		}
	}
	// An administrators' group the identity is not in: the proof is refused, with the reason, in the browser and in
	// the window.
	save(`,"admin_group":"scriobh-admins"`)
	p := win.proveInBrowser(x, "dev-writer")
	if w.idpState().Verified != nil || p.status != http.StatusForbidden || !strings.Contains(p.body, "administrators") {
		t.Errorf("an identity outside the administrators' group was accepted: %s %d", p.url, p.status)
	}
	if st := win.get("/desktop/signin/status?kind=prove"); !strings.Contains(st.body, `role="alert"`) || !strings.Contains(st.body, "administrators") || st.header.Get("HX-Redirect") != "" {
		t.Errorf("the window is not told why the proof failed: %d\n%.300s", st.status, st.body)
	}
	// In it: accepted.
	p = win.proveInBrowser(x, "dev-admin")
	if w.idpState().Verified == nil {
		t.Fatalf("an identity in the administrators' group was refused: %s\n%.300s", p.url, p.body)
	}
	// Changing the settings discards the proof.
	save(`,"admin_group":"scriobh-admins","port":45999`)
	if w.idpState().Verified != nil {
		t.Error("the proof outlived a change of settings")
	}
	if st, _ := win.json("POST", "/api/v1/desktop/idp/switch", `{"to":"external","confirm":"`+x.issuer+`"}`); st != http.StatusConflict {
		t.Errorf("a switch after the settings changed: %d", st)
	}
	// A wrong client secret: the provider refuses the exchange, nothing is recorded, and the window says so.
	if st, _ := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"`+x.issuer+`","client_id":"scriobh-at-corp","client_secret":"wrong"}`); st != 200 {
		t.Fatal("set")
	}
	p = win.proveInBrowser(x, "dev-admin")
	if w.idpState().Verified != nil || p.status != http.StatusForbidden {
		t.Errorf("a provider that refused the client was accepted: %s %d", p.url, p.status)
	}
	if p := win.get("/desktop/identity"); !strings.Contains(p.body, `role="alert"`) || !strings.Contains(p.body, `data-phase="failed"`) {
		t.Errorf("the identity page does not say the proof failed:\n%.300s", p.body)
	}
	// A provider that is not there: the window is told at once, and no listener is opened.
	if st, _ := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"http://127.0.0.1:1","client_id":"c"}`); st != 200 {
		t.Fatal("set")
	}
	if p := win.beginProof(); !strings.Contains(p.url, "/desktop/identity") || !strings.Contains(p.body, `role="alert"`) || startRE.MatchString(p.body) {
		t.Errorf("an unreachable provider: %s", p.url)
	}
	if code, body, _ := w.onSocket("GET", "/desktop/signin-port", "", map[string]string{"X-Scriobh-Shell": shellKey(deskToken)}); code != 200 || body != `{"port":0}` {
		t.Errorf("a listener is open after the provider could not be reached: %d %s", code, body)
	}
	// The start address is not spent by another site's page.
	save("")
	start := startOf(t, win.beginProof().body)
	if p := w.browser().hop("GET", start, nil, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); !p.refused() {
		t.Errorf("another site's page at the start address: %d", p.status)
	}
	b := w.browser()
	if p := b.signInAt(x, b.get(start), "dev-writer"); p.status != 200 {
		t.Errorf("the start address after another site's page asked for it: %d", p.status)
	}
	// A proof is for the administrator who made it, for five minutes.
	if w.idpState().Verified == nil {
		t.Fatal("control: the proof was not recorded")
	}
	svc := w.s.desk.svc
	now := *w.idpState().External
	proof, err := svc.SealProof(context.Background(), w.d, "usr_someone_else", desktop.Identity{Issuer: x.issuer, Subject: "dev-admin", Email: "a@b.c"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := win.json("POST", "/api/v1/desktop/idp/verify", `{"proof":"`+proof+`"}`); st == 200 {
		t.Error("a proof made for another administrator was accepted")
	}
	me := w.users()[0]["id"]
	proof, _ = svc.SealProof(context.Background(), w.d, me, desktop.Identity{Issuer: x.issuer, Subject: "dev-admin", Email: "a@b.c"}, now)
	svc.Now = func() time.Time { return time.Now().Add(desktop.ProofTTL + time.Second) }
	if st, _ := win.json("POST", "/api/v1/desktop/idp/verify", `{"proof":"`+proof+`"}`); st == 200 {
		t.Error("an old proof was accepted")
	}
	svc.Now = nil
	if st, out := win.json("POST", "/api/v1/desktop/idp/verify", `{"proof":"`+proof+`"}`); st != 200 {
		t.Errorf("control: a fresh proof for this administrator: %d %v", st, out)
	}
	// Bad settings are refused with the field.
	for _, body := range []string{`{"issuer":"http://idp.example.org","client_id":"c"}`, `{"issuer":"https://idp.example.org","client_id":""}`,
		`{"issuer":"https://idp.example.org","client_id":"c","port":80}`, `{"issuer":"https://u:p@idp.example.org","client_id":"c"}`} {
		if st, _ := win.json("PUT", "/api/v1/desktop/idp", body); st != http.StatusUnprocessableEntity && st != http.StatusBadRequest {
			t.Errorf("%s: %d", body, st)
		}
	}
}

// TestDesktopRecoveryFromTheCommandLine: the provider is gone and nobody is signed in; the recovery puts the
// instance back on its local profile with the same account.
func TestDesktopRecoveryFromTheCommandLine(t *testing.T) {
	x := externalIdP(t)
	w := newDesk(t, nil)
	win := w.firstRun("Ada Local", "")
	local := w.users()[0]
	if st, _ := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"`+x.issuer+`","client_id":"scriobh-at-corp","client_secret":"corp-client-secret-0123456789"}`); st != 200 {
		t.Fatal("set")
	}
	win.proveInBrowser(x, "dev-writer")
	win.identityForm("switch", url.Values{"confirm": {x.issuer}})
	w.restart("cc" + deskToken[2:])
	x.ts.Close() // the provider is gone
	stranded := w.window()
	stranded.get("/desktop/start?t=" + w.env["SCRIOBH_LAUNCH_TOKEN"])
	if p := stranded.beginSignIn(); p.status != http.StatusBadGateway || !strings.Contains(p.body, `role="alert"`) {
		t.Fatalf("signing in with the provider gone: %d, want the page with the reason", p.status)
	}
	w.stop()
	if changed, err := desktop.RequestEmbedded(context.Background(), w.d); err != nil || !changed {
		t.Fatalf("recovery: %v %v", changed, err)
	}
	w.restart("dd" + deskToken[2:])
	back := w.window()
	p := back.get("/desktop/start?t=" + w.env["SCRIOBH_LAUNCH_TOKEN"])
	if p.url != w.base+"/" || !strings.Contains(p.body, "signed-in") {
		t.Fatalf("after the recovery: %s", p.url)
	}
	if us := w.users(); len(us) != 1 || us[0]["id"] != local["id"] || us[0]["issuer"] != local["issuer"] || us[0]["role"] != ops.RoleAdmin {
		t.Errorf("after the recovery: %v", us)
	}
}

// TestDesktopProveTheProviderFromAWebBrowser (change 26): the application's window does not open another site's page,
// so the sign-in that proves the provider is done in the person's browser, through the browser sign-in's listener,
// with a start address the window asked for. The browser has no session and no launch cookie. It records who the
// administrator is at the provider and signs nobody in, on the browser or in the window.
func TestDesktopProveTheProviderFromAWebBrowser(t *testing.T) {
	x := externalIdP(t)
	w := newDesk(t, nil)
	win := w.firstRun("Ada Local", "")
	if st, _ := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"`+x.issuer+`","client_id":"scriobh-at-corp","client_secret":"corp-client-secret-0123456789"}`); st != 200 {
		t.Fatal("set")
	}
	// Before the window asks, there is no listener.
	shell := map[string]string{"X-Scriobh-Shell": shellKey(deskToken)}
	if code, body, _ := w.onSocket("GET", "/desktop/signin-port", "", shell); code != 200 || body != `{"port":0}` {
		t.Fatalf("the sign-in port before any request: %d %s", code, body)
	}
	p := win.beginProof()
	lint(t, "desktop-identity with a start address", p.body)
	start := startOf(t, p.body)
	su, _ := url.Parse(start)
	if su.Hostname() != "127.0.0.1" || su.Port() == "" || su.Port() == mustURL(t, w.base).Port() || su.Path != "/desktop/identity/verify" || len(su.Query()["ticket"]) != 1 {
		t.Fatalf("the start address: %s", start)
	}
	if code, body, _ := w.onSocket("GET", "/desktop/signin-port", "", shell); code != 200 || body != `{"port":`+su.Port()+`}` {
		t.Errorf("the shell is not told the listener's port: %d %s", code, body)
	}
	// The window's page polls while the browser signs in, and shows the start address again on a reload.
	if p := win.get("/desktop/identity"); startOf(t, p.body) != start || !strings.Contains(p.body, `hx-get="/desktop/signin/status?kind=prove"`) {
		t.Error("the identity page does not wait for the proof")
	}
	// The address on the window's port is gone: the proof is never begun there.
	if p := win.get("/desktop/identity/verify?ticket=" + su.Query().Get("ticket")); p.status != 404 {
		t.Errorf("the proving address on the window's port: %d", p.status)
	}

	p, b := w.inBrowser(x, start, "dev-writer")
	if p.status != 200 || !strings.Contains(p.body, "Go back to Scríobh") || strings.Contains(p.body, "signed-in") {
		t.Fatalf("after the sign-in in the browser: %s %d\n%.300s", p.url, p.status, p.body)
	}
	if got := b.watch.setBy(su.Host); len(got) != 0 {
		t.Errorf("the listener set cookies on the browser: %v", got)
	}
	v := w.idpState().Verified
	if v == nil || v.Subject != "dev-writer" || v.UserID != w.users()[0]["id"] {
		t.Fatalf("the proof recorded: %+v", v)
	}
	// The listener closed with the proof.
	if c, err := net.DialTimeout("tcp", su.Host, time.Second); err == nil {
		c.Close()
		t.Error("the listener is still open after the proof")
	}
	if code, body, _ := w.onSocket("GET", "/desktop/signin-port", "", shell); code != 200 || body != `{"port":0}` {
		t.Errorf("the sign-in port after the proof: %d %s", code, body)
	}
	// The window sees it and can confirm the switch.
	if st := win.get("/desktop/signin/status?kind=prove"); st.header.Get("HX-Redirect") != "/desktop/identity?verified=1" {
		t.Errorf("the window's status after the proof: %q", st.header.Get("HX-Redirect"))
	}
	if p := win.get("/desktop/identity"); !strings.Contains(p.body, "writer@dev.scriobh") || startRE.MatchString(p.body) {
		t.Error("the window does not show who was proved")
	}
	win.identityForm("switch", url.Values{"confirm": {x.issuer}})
	if w.idpState().Pending == nil {
		t.Error("the switch could not be confirmed after a proof made in a browser")
	}
	win.identityForm("cancel", url.Values{})

	// A ticket is good once: a second use of the same address is refused (and the listener is gone anyway).
	start = startOf(t, win.beginProof().body)
	b = w.browser()
	first := b.get(start)
	if !strings.HasPrefix(first.url, x.issuer+"/authorize") {
		t.Fatalf("the start address did not go to the provider: %s", first.url)
	}
	if p := w.browser().get(start); p.status != http.StatusForbidden || !strings.Contains(p.body, "cannot be used") {
		t.Errorf("a used ticket: %d", p.status)
	}
	// A forged one, and one of the wrong length.
	fu, _ := url.Parse(start)
	for _, forged := range []string{"x", strings.Repeat("A", 43), strings.Repeat("A", 5000)} {
		if p := w.browser().get("http://" + fu.Host + fu.Path + "?ticket=" + url.QueryEscape(forged)); p.status != http.StatusForbidden && p.status != 431 {
			t.Errorf("a forged ticket: %d", p.status)
		}
	}
	// A ticket begun and then abandoned for another identity: whoever finishes the sign-in is who is recorded, and
	// the window shows the name before anything is confirmed. An identity the checks refuse is not recorded.
	if st, _ := win.json("PUT", "/api/v1/desktop/idp", `{"issuer":"`+x.issuer+`","client_id":"scriobh-at-corp","client_secret":"corp-client-secret-0123456789","admin_group":"scriobh-admins"}`); st != 200 {
		t.Fatal("set")
	}
	if p := win.proveInBrowser(x, "dev-reader"); w.idpState().Verified != nil || p.status != http.StatusForbidden || !strings.Contains(p.body, "administrators") {
		t.Errorf("an identity outside the administrators' group was recorded through a ticket: %d", p.status)
	}
	// A proof is begun only by an administrator's own page, in a window of this launch.
	if p := w.browser().get("/ui/desktop/identity/ticket"); !p.refused() {
		t.Errorf("the proving action from a browser: %d", p.status)
	}
}

// TestDesktopRestoredServerDatabaseHasAWayIn: a data directory that came from a server instance has accounts of another
// provider and none for the local profile. The window is refused, and says in words that fit desktop mode what happened
// and which command settles it; the command binds the profile to the administrator the person names, and then the same
// window signs in as that account, with its role and its address untouched.
func TestDesktopRestoredServerDatabaseHasAWayIn(t *testing.T) {
	w := newDesk(t, nil)
	now := db.Now()
	for _, u := range [][]string{{"usr_old", "admin", "old@example.org", "sub-1"}, {"usr_w", "writer", "w@example.org", "sub-2"}} {
		if _, err := w.d.Writer().Exec(`INSERT INTO users(id, oidc_issuer, oidc_sub, email, display_name, avatar_color, role, created_at, updated_at, last_seen_at)
			VALUES (?,?,?,?,?,'#000000',?,?,?,?)`, u[0], "https://idp.example.org", u[3], u[2], "Old "+u[0], u[1], now, now, now); err != nil {
			t.Fatal(err)
		}
	}
	win := w.window()
	p := win.get("/desktop/start?t=" + deskToken)
	p = win.do("POST", "/desktop/profile", url.Values{"_csrf": {csrfOf(t, p.body)}, "name": {"Me"}, "email": {"me@example.org"}}, nil)
	if p.status != http.StatusForbidden {
		t.Fatalf("the refusal: %d", p.status)
	}
	for _, want := range []string{"came from a Scríobh server", "scriobh desktop use-local-profile --adopt-admin"} {
		if !strings.Contains(p.body, want) {
			t.Errorf("the refusal does not say %q:\n%.500s", want, p.body)
		}
	}
	if strings.Contains(p.body, "scriobh-writers") || strings.Contains(p.body, "add you to") {
		t.Error("the refusal still talks about provider groups")
	}
	if n := len(w.users()); n != 2 {
		t.Fatalf("the refused sign-in made an account: %d users", n)
	}
	// The person runs the command (the application is stopped in real life; the effect is on the database alone).
	if _, err := desktop.AdoptAdmin(context.Background(), w.d, "usr_w"); err == nil {
		t.Fatal("a writer was adopted")
	}
	if _, err := desktop.AdoptAdmin(context.Background(), w.d, "old@example.org"); err != nil {
		t.Fatal(err)
	}
	p = win.get("/")
	if p.status != 200 || !strings.Contains(p.body, `class="signed-in`) {
		t.Fatalf("after the command the window ends at %s (%d):\n%.300s", p.url, p.status, p.body)
	}
	var role, email, name string
	if err := w.d.Read().QueryRow(`SELECT role, email, display_name FROM users WHERE id = 'usr_old'`).Scan(&role, &email, &name); err != nil {
		t.Fatal(err)
	}
	if role != "admin" || name != "Old usr_old" {
		t.Errorf("the account after the first sign-in: %s %q", role, name)
	}
	if email != "old@example.org" {
		t.Errorf("the account's address changed to %q: the profile must take the account's, not the other way", email)
	}
	if n := len(w.users()); n != 2 {
		t.Errorf("a sign-in made an account: %d users", n)
	}
	// The other account is as it was, and the profile cannot be taken by a second.
	for _, u := range w.users() {
		if u["id"] == "usr_w" && (u["issuer"] != "https://idp.example.org" || u["role"] != "writer") {
			t.Errorf("the other account changed: %v", u)
		}
	}
}
