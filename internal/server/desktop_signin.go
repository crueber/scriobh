package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/crueber/scriobh/internal/auth"
	"github.com/crueber/scriobh/internal/desktopidp"
	"github.com/crueber/scriobh/internal/domain/desktop"
	"github.com/crueber/scriobh/internal/i18n"
	"github.com/crueber/scriobh/internal/ops"
)

// A desktop instance's browser sign-in (docs/plans/DESKTOP-IPC.md, "An external provider: a port only during a
// browser sign-in"). The window cannot show an external provider's page, which is another site, so the sign-in is done
// in the person's web browser; the window's port answers only the launch cookie's holder, so the browser cannot come
// back to it. The way back is a second loopback listener, open only while one sign-in is under way:
//
//   - The window (it holds the launch cookie) asks for it: POST /desktop/signin to sign in, or the identity page's
//     "prove" action (change 26) to record who the administrator is at a provider before switching to it.
//   - The server binds 127.0.0.1, on the provider's fixed port when its settings name one and otherwise on any port,
//     and makes a ticket: 32 random bytes, good once, for signinTTL, held (hashed) in memory with the sign-in, which
//     is tied to this launch's cookie.
//   - The window is shown the start address, http://127.0.0.1:<port><start path>?ticket=<ticket>. Following it is a
//     navigation to another port, which the shell offers to the system browser after its question (it learns the
//     port from the server over the socket, with its key: GET /desktop/signin-port). The server never opens a browser.
//   - The listener answers that start address (it redirects to the provider with PKCE, state and nonce, kept here in
//     memory, not in a cookie) and the provider's return, /auth/oidc/callback. Everything else is the port check's
//     refusal, and a Host other than 127.0.0.1:<port> is 421. It never sets a cookie and never reads one.
//   - The callback finishes the sign-in with the same relying-party code (auth.OIDC.CompleteFlow) and the same account
//     rule (signInIdentity), shows the browser a page that says to go back, and closes the listener. Nobody is signed
//     in on the browser.
//   - The window polls GET /desktop/signin/status with its launch cookie; once the sign-in is done it is sent to
//     GET /desktop/signin/handoff?h=<one-time>, on its own port, which makes the session there (startSession), once,
//     only for a request with this launch's cookie, and only until the sign-in expires.
//
// At most one sign-in exists at a time: asking again replaces the one before (its listener is closed first), so a
// browser tab closed half way does not keep the person waiting. The listener closes when the sign-in finishes, fails
// or reaches signinTTL, whichever is first.

// signinTTL is how long a browser sign-in may take, from the window's request to the provider's return. The handoff
// expires with it.
const signinTTL = 5 * time.Minute

// The kinds of browser sign-in.
const (
	signinKindSignIn = "signin" // a sign-in on an instance that uses an external provider
	signinKindProve  = "prove"  // the proof of change 26, before a switch
)

// Addresses on the sign-in listener. The callback keeps the application's own path: the registered redirect is
// http://127.0.0.1:<port>/auth/oidc/callback.
const (
	signinStartPath    = "/desktop/signin/start"
	proveStartPath     = "/desktop/identity/verify"
	signinCallbackPath = "/auth/oidc/callback"
)

// Addresses on the window's port (behind the port check, so the launch cookie is already there) and on the socket.
const (
	signinPagePath    = "/desktop/signin"
	signinStatusPath  = "/desktop/signin/status"
	signinHandoffPath = "/desktop/signin/handoff"
	signinPortPath    = "/desktop/signin-port" // the socket, the shell's key: which port the open listener has
)

const signinForm = "signin" // the purpose of the start form's token (tied to the launch cookie, as the profile form's)

const signinHandoffForm = "signin-handoff" // the purpose of the "Continue as" form's token

type signinPhase int

const (
	phaseOpen      signinPhase = iota // the listener waits for the browser at the start address
	phaseStarted                      // the ticket was used; the browser is at the provider
	phaseFinishing                    // the provider came back; the callback is being finished
	phaseDone                         // signed in (or proved); the listener is closed
	phaseFailed                       // ended without a sign-in; the listener is closed
)

// signin is one browser sign-in. Everything in it lives in this process's memory only.
type signin struct {
	kind   string
	launch [32]byte // the launch cookie of the window that asked, hashed
	userID string   // the administrator who asked, for a proof
	ticket [32]byte // the ticket, hashed
	start  string   // the start address, shown to the window that asked
	port   int
	flow   auth.Flow
	auth   string // where the start address sends the browser
	rp     *auth.OIDC
	x      desktop.External // the provider's settings, for a proof's checks

	opened, deadline time.Time
	phase            signinPhase
	problem          string            // why it failed, for the window
	res              auth.SignInResult // the account a sign-in reached
	handoff          [32]byte          // the handoff, hashed (a sign-in that is done)
	handoffRaw       string            // given to the window that asked, in its "Continue as" form
	who, whoEmail    string            // who signed in at the provider, from the verified ID token, shown to the window
	timer            *time.Timer       // ends the sign-in at the deadline
}

// active reports whether the sign-in is still under way (the listener answers it).
func (rec *signin) active() bool {
	return rec.phase == phaseOpen || rec.phase == phaseStarted || rec.phase == phaseFinishing
}

// signinListener is the bound loopback listener of the browser sign-ins. It outlives a sign-in that failed or reached
// its deadline: it stays bound for signinHold, answering its two addresses only with "this sign-in is over", so that no
// other program can take the port and receive the provider's late redirect (the code and the state), and a new sign-in
// takes it over without letting the port go. After a sign-in that succeeded it closes at once: the provider has already
// sent the browser back.
type signinListener struct {
	ln   net.Listener
	srv  *http.Server
	port int
	hold *time.Timer // lets the port go at the end of the hold
}

// signinHold is how long the port stays held after a sign-in failed or reached its deadline.
const signinHold = 10 * time.Minute

// signinHub holds the one sign-in there may be, and the listener.
type signinHub struct {
	mu  sync.Mutex
	cur *signin
	lis *signinListener
	// ttl, hold, now and listen are replaced by the tests.
	ttl    time.Duration
	hold   time.Duration
	now    func() time.Time
	listen func(ctx context.Context, network, address string) (net.Listener, error)
}

func newSigninHub(lc net.ListenConfig) *signinHub {
	return &signinHub{ttl: signinTTL, hold: signinHold, now: time.Now, listen: lc.Listen}
}

func launchDigest(cookie string) [32]byte {
	return sha256.Sum256([]byte("scriobh desktop sign-in launch\x00" + cookie))
}

func secretDigest(v string) [32]byte { return sha256.Sum256([]byte(v)) }

func randomSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// errSigninPortTaken is a fixed port that another program holds.
type errSigninPortTaken struct{ port int }

func (e errSigninPortTaken) Error() string { return fmt.Sprintf("port %d is in use", e.port) }

// signinRequest is what the window asked for.
type signinRequest struct {
	kind   string
	cookie string // the launch cookie the request carried
	userID string // for a proof
	port   int    // the provider's fixed port, 0 for any
	rp     *auth.OIDC
	x      desktop.External
}

// signinOpen makes a sign-in and its ticket on the listener, replacing a sign-in that was under way, and returns the
// start address. A listener that is open or held is taken over when it is on the right port (any port, or the fixed one),
// so the port is never let go in between; otherwise one is bound. A fixed port that another program holds is
// errSigninPortTaken; a provider that cannot be reached is the relying party's error.
func (s *Server) signinOpen(ctx context.Context, q signinRequest) (string, error) {
	h := s.desk.signin
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cur != nil {
		s.signinEndLocked(h.cur, phaseFailed, "replaced", "")
		h.cur = nil
	}
	if h.lis != nil && q.port != 0 && h.lis.port != q.port {
		s.signinCloseListenerLocked("the provider's port changed")
	}
	fresh := h.lis == nil
	if fresh {
		ln, err := h.listen(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(q.port)))
		if err != nil {
			if q.port != 0 && errors.Is(err, syscall.EADDRINUSE) {
				return "", errSigninPortTaken{q.port}
			}
			if q.port != 0 {
				// On some systems a port held by another program is reported otherwise; say so either way.
				s.Log.Warn("desktop: the sign-in listener could not bind the provider's fixed port", "port", q.port, "err", err)
				return "", errSigninPortTaken{q.port}
			}
			return "", err
		}
		lis := &signinListener{ln: ln, port: ln.Addr().(*net.TCPAddr).Port}
		lis.srv = &http.Server{
			Handler:           s.signinHandler(lis),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       5 * time.Second,
			MaxHeaderBytes:    32 << 10,
			ErrorLog:          slog.NewLogLogger(s.Log.Handler(), slog.LevelWarn),
			// "OPTIONS *" is refused like anything else here, not answered by the standard library.
			DisableGeneralOptionsHandler: true,
		}
		lis.srv.SetKeepAlivesEnabled(false) // one request a connection: nothing more is answered on a connection after the callback
		h.lis = lis
		go func() { _ = lis.srv.Serve(ln) }()
	} else if h.lis.hold != nil {
		h.lis.hold.Stop()
		h.lis.hold = nil
	}
	lis := h.lis
	origin := "http://127.0.0.1:" + strconv.Itoa(lis.port)
	fail := func(err error) (string, error) {
		if fresh {
			s.signinCloseListenerLocked("the sign-in could not begin")
		} else {
			s.signinHoldLocked()
		}
		return "", err
	}
	flow, dest, err := q.rp.BeginFlow(ctx, origin+signinCallbackPath)
	if err != nil {
		return fail(err)
	}
	ticket, err := randomSecret()
	if err != nil {
		return fail(err)
	}
	path := signinStartPath
	if q.kind == signinKindProve {
		path = proveStartPath
	}
	now := h.now()
	rec := &signin{kind: q.kind, launch: launchDigest(q.cookie), userID: q.userID, ticket: secretDigest(ticket), port: lis.port,
		start: origin + path + "?ticket=" + url.QueryEscape(ticket), flow: flow, auth: dest, rp: q.rp, x: q.x,
		opened: now, deadline: now.Add(h.ttl)}
	rec.timer = time.AfterFunc(h.ttl, func() { s.signinExpire(rec) })
	h.cur = rec
	s.Log.Info("desktop: a browser sign-in is open", "kind", q.kind, "port", lis.port, "fixed", q.port != 0, "listener", map[bool]string{true: "new", false: "taken over"}[fresh])
	return rec.start, nil
}

// signinEndLocked ends a sign-in with the phase given; why is a word for the log ("done", "failed", "timeout",
// "replaced", "stopped") and problem the window's words for a failure. The record stays (for the window's status and the
// handoff) until it is reported, replaced or expired. After a success the listener closes; after anything else it is
// held (signinHoldLocked). h.mu is held.
func (s *Server) signinEndLocked(rec *signin, phase signinPhase, why, problem string) {
	if rec.active() {
		rec.phase, rec.problem = phase, problem
	}
	if rec.timer != nil {
		rec.timer.Stop()
	}
	s.Log.Info("desktop: a browser sign-in ended", "kind", rec.kind, "why", why)
	switch {
	case why == "replaced": // the next sign-in takes the listener over
	case rec.phase == phaseDone:
		s.signinCloseListenerLocked(why)
	default:
		s.signinHoldLocked()
	}
}

// signinHoldLocked keeps the listener bound, with no sign-in, for the hold; then lets the port go unless a new sign-in
// took it over. h.mu is held.
func (s *Server) signinHoldLocked() {
	h := s.desk.signin
	lis := h.lis
	if lis == nil {
		return
	}
	if lis.hold != nil {
		lis.hold.Stop()
	}
	lis.hold = time.AfterFunc(h.hold, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.lis == lis && (h.cur == nil || !h.cur.active()) {
			s.signinCloseListenerLocked("the hold ended")
		}
	})
}

// signinCloseListenerLocked lets the listener's port go. h.mu is held.
func (s *Server) signinCloseListenerLocked(why string) {
	h := s.desk.signin
	lis := h.lis
	if lis == nil {
		return
	}
	h.lis = nil
	if lis.hold != nil {
		lis.hold.Stop()
	}
	_ = lis.ln.Close() // no new connection from now on
	go func() {
		// The request that ended it (the callback) is answered first; then whatever is left is cut.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if lis.srv.Shutdown(ctx) != nil {
			_ = lis.srv.Close()
		}
	}()
	s.Log.Info("desktop: the browser sign-in listener is closed", "port", lis.port, "why", why)
}

// signinExpire is the deadline: a sign-in that has not come back by then fails; its port is held.
func (s *Server) signinExpire(rec *signin) {
	h := s.desk.signin
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cur == rec && rec.active() {
		s.signinEndLocked(rec, phaseFailed, "timeout", i18n.Default.T("en", "desktop.signin_timeout"))
	}
}

// CloseDesktopSignIn ends a browser sign-in and lets its port go, when the server stops.
func (s *Server) CloseDesktopSignIn() {
	if s.desk == nil {
		return
	}
	h := s.desk.signin
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cur != nil {
		s.signinEndLocked(h.cur, phaseFailed, "stopped", "")
		h.cur = nil
	}
	s.signinCloseListenerLocked("stopped")
}

// signinForLocked returns the sign-in the window asking may see: this launch's, of the kind given, and for a proof the
// administrator who asked. A finished sign-in past its deadline is forgotten here. h.mu is held.
func (s *Server) signinForLocked(r *http.Request, kind, userID string) *signin {
	h := s.desk.signin
	rec := h.cur
	if rec == nil {
		return nil
	}
	if !h.now().Before(rec.deadline) && rec.phase == phaseDone {
		// The handoff expires with the sign-in. (A failure, the deadline's own included, stays to be reported once.)
		h.cur = nil
		return nil
	}
	c, err := r.Cookie(desktopidp.LaunchCookie)
	if err != nil || !s.desk.launch.CookieOK(r) {
		return nil
	}
	d := launchDigest(c.Value)
	if subtle.ConstantTimeCompare(d[:], rec.launch[:]) != 1 || rec.kind != kind || (kind == signinKindProve && rec.userID != userID) {
		return nil
	}
	return rec
}

// ---- the sign-in listener ------------------------------------------------

// noCookies drops any Set-Cookie header before it is sent: the sign-in listener never sets a cookie on the browser.
// Its handlers set none; this is the backstop.
type noCookies struct{ http.ResponseWriter }

func (w noCookies) WriteHeader(code int) {
	w.ResponseWriter.Header().Del("Set-Cookie")
	w.ResponseWriter.WriteHeader(code)
}

func (w noCookies) Write(b []byte) (int, error) {
	w.ResponseWriter.Header().Del("Set-Cookie")
	return w.ResponseWriter.Write(b)
}

// signinHandler is everything the listener answers: the Host check, the start address and the callback of the sign-in
// under way, and the port check's refusal for anything else. While the port is held with no sign-in, both start
// addresses and the callback answer "this sign-in is over".
func (s *Server) signinHandler(lis *signinListener) http.Handler {
	host := "127.0.0.1:" + strconv.Itoa(lis.port)
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w := noCookies{rw}
		r.Header.Del("Cookie") // nothing on this listener reads a cookie: the browser holds none of this instance's
		hd := w.Header()
		hd.Set("Cache-Control", "no-store")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Content-Security-Policy", csp)
		hd.Set("Connection", "close")
		if r.Host != host {
			http.Error(w, http.StatusText(http.StatusMisdirectedRequest), http.StatusMisdirectedRequest)
			return
		}
		path := spelled(r) // as spelled, never the decoded path (desktop_transport.go)
		ours := r.Method == http.MethodGet && (path == signinStartPath || path == proveStartPath || path == signinCallbackPath)
		if !ours {
			refuse(w)
			return
		}
		h := s.desk.signin
		h.mu.Lock()
		rec := h.cur
		if rec != nil && (!rec.active() || h.lis != lis) {
			rec = nil
		}
		h.mu.Unlock()
		switch {
		case rec == nil:
			// The port is held after a sign-in ended: whatever comes back to it is told so.
			s.signinPlain(w, r, http.StatusGone, "desktop.signin_over_h", "desktop.signin_over_p", "")
		case path == signinCallbackPath:
			s.signinCallback(w, r, rec)
		case (path == proveStartPath) == (rec.kind == signinKindProve):
			s.signinStart(w, r, rec)
		default:
			refuse(w)
		}
	})
}

// signinStart is the start address: the ticket, once, then the provider. Another site's page cannot use or spend it.
func (s *Server) signinStart(w http.ResponseWriter, r *http.Request, rec *signin) {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		refuse(w)
		return
	}
	t := r.URL.Query()["ticket"]
	h := s.desk.signin
	h.mu.Lock()
	ok := len(t) == 1 && len(t[0]) <= 128 && h.cur == rec && rec.phase == phaseOpen && h.now().Before(rec.deadline)
	if ok {
		d := secretDigest(t[0])
		ok = subtle.ConstantTimeCompare(d[:], rec.ticket[:]) == 1
	}
	if ok {
		rec.phase = phaseStarted
	}
	dest := rec.auth
	h.mu.Unlock()
	if !ok {
		s.signinPlain(w, r, http.StatusForbidden, "desktop.signin_bad_h", "desktop.signin_bad_p", "")
		return
	}
	http.Redirect(w, r, dest, http.StatusFound)
}

// signinCallback is the provider's return. Only a callback that carries this sign-in's state (compared in constant
// time, before anything else is read) is this sign-in's; any other, a provider error with no state or another state
// among them, is an unknown address and ends nothing, so a stranger cannot end the sign-in to free the port. This
// sign-in's callback ends it whatever it brings: done, or failed with the reason (the provider refused, the code is
// refused, the identity is refused).
func (s *Server) signinCallback(w http.ResponseWriter, r *http.Request, rec *signin) {
	h := s.desk.signin
	h.mu.Lock()
	states := r.URL.Query()["state"]
	mine := len(states) == 1 && subtle.ConstantTimeCompare([]byte(states[0]), []byte(rec.flow.State)) == 1
	if h.cur != rec || rec.phase != phaseStarted || !mine {
		// Not begun here, already over, or not this sign-in's: an unknown address.
		h.mu.Unlock()
		refuse(w)
		return
	}
	rec.phase = phaseFinishing
	h.mu.Unlock()

	end := func(phase signinPhase, problem string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.cur == rec {
			rec.phase = phaseFinishing // so signinEndLocked records this ending, not a race's
			why := "done"
			if phase == phaseFailed {
				why = "failed"
			}
			s.signinEndLocked(rec, phase, why, problem)
		}
	}
	cl, issuer, err := rec.rp.CompleteFlow(r.Context(), rec.flow, r)
	if err != nil {
		var denied *auth.DeniedError
		msg := s.tr(r, "desktop.id_err_unreachable")
		if errors.As(err, &denied) {
			msg = denied.Reason
		}
		s.Log.Warn("desktop: the browser sign-in at the provider did not complete", "kind", rec.kind, "err", err)
		end(phaseFailed, msg)
		s.signinPlain(w, r, http.StatusForbidden, "desktop.signin_failed_h", "", msg)
		return
	}
	if rec.kind == signinKindProve {
		s.signinProve(w, r, rec, cl, issuer, end)
		return
	}
	res, err := s.signInIdentity(r, issuer, cl)
	if err != nil {
		msg := s.tr(r, "desktop.signin_refused")
		var denied *auth.DeniedError
		if errors.As(err, &denied) {
			msg = denied.Reason
		}
		end(phaseFailed, msg)
		s.signinPlain(w, r, http.StatusForbidden, "desktop.signin_failed_h", "", msg)
		return
	}
	handoff, err := randomSecret()
	if err != nil {
		end(phaseFailed, s.tr(r, "desktop.signin_refused"))
		s.fail(w, r, err)
		return
	}
	h.mu.Lock()
	if h.cur == rec {
		rec.res, rec.handoff, rec.handoffRaw = res, secretDigest(handoff), handoff
		rec.who, rec.whoEmail = strings.TrimSpace(cl.Name), strings.TrimSpace(cl.Email)
		if rec.who == "" {
			rec.who = rec.whoEmail
		}
		rec.phase = phaseFinishing
		s.signinEndLocked(rec, phaseDone, "done", "")
	}
	h.mu.Unlock()
	s.signinPlain(w, r, http.StatusOK, "desktop.signin_done_h", "desktop.signin_done_p", "")
}

// signinProve records who the administrator is at the provider being switched to (change 20, through
// desktop.idp.verify as that administrator). It signs nobody in, on the browser or anywhere.
func (s *Server) signinProve(w http.ResponseWriter, r *http.Request, rec *signin, cl auth.Claims, issuer string, end func(signinPhase, string)) {
	refused := func(msg string) {
		end(phaseFailed, msg)
		s.signinPlain(w, r, http.StatusForbidden, "desktop.signin_failed_h", "", msg)
	}
	u, err := s.Users.Get(r.Context(), rec.userID)
	if err != nil || u.Role != ops.RoleAdmin {
		refused(s.tr(r, "desktop.signin_refused"))
		return
	}
	switch {
	case cl.Subject == "" || cl.Email == "" || !cl.EmailVerified:
		// Sign-in after the switch needs a verified address, as on any instance: say so now, not after the restart.
		refused(s.tr(r, "desktop.id_err_email"))
		return
	case rec.x.AdminGroup != "" && !contains(cl.Groups, rec.x.AdminGroup):
		refused(s.tr(r, "desktop.id_err_group"))
		return
	}
	p := ops.Principal{UserID: u.ID, Email: u.Email, Name: u.DisplayName, Role: u.Role, Via: "session"}
	proof, err := s.desk.svc.SealProof(r.Context(), s.DB, p.UserID, desktop.Identity{Issuer: issuer, Subject: cl.Subject, Email: strings.ToLower(strings.TrimSpace(cl.Email)), Name: cl.Name}, rec.x)
	if err == nil {
		_, err = s.Reg.Call(r.Context(), p, "desktop.idp.verify", desktop.VerifyIn{Proof: proof})
	}
	if err != nil {
		refused(ops.AsError(err).Message)
		return
	}
	end(phaseDone, "")
	s.signinPlain(w, r, http.StatusOK, "desktop.id_ticket_done_h", "desktop.id_ticket_done_p", "")
}

// signinPlainStyle is the one inline style block of the plain page. The listener serves no stylesheet, font or picture, so the
// page carries its own few rules: system fonts, and the kit's paper, ink, quiet ink and accent copied in as colours, with the
// dark pair under prefers-color-scheme. The response's Content-Security-Policy allows exactly this block, by its hash, and
// nothing else inline (signinPlainCSP). Change a byte here and the hash follows; a test pins both.
const signinPlainStyle = `:root{color-scheme:light dark}
body{margin:0;background:#f4eddd;color:#2a251d;font:18px/1.55 Georgia,"Times New Roman",serif}
main{max-width:30rem;margin:16vh auto 0;padding:2rem 1.5rem 0;border-top:2px solid #33623f}
h1{font-weight:400;font-size:2rem;line-height:1.15;letter-spacing:-.01em;margin:0 0 .7rem;overflow-wrap:anywhere}
p{margin:0;color:#665d4c}
@media (prefers-color-scheme:dark){body{background:#1b1814;color:#dbd2bf}main{border-top-color:#93bfa0}p{color:#a39a87}}
`

// signinPlainCSP is the listener's policy for the plain page: the same as every other answer's, except that style-src names
// the hash of signinPlainStyle in place of 'self'. No script, font or picture is allowed, as before.
var signinPlainCSP = func() string {
	sum := sha256.Sum256([]byte(signinPlainStyle))
	return strings.Replace(csp, "style-src 'self'", "style-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'", 1)
}()

// signinPlainPage is the whole of what the listener shows a browser: a heading and a sentence, with nothing loaded
// from anywhere (the listener serves no stylesheet, script or picture).
var signinPlainPage = template.Must(template.New("signin").Parse(`<!doctype html>
<html lang="{{.Lang}}"{{if eq .Dir "rtl"}} dir="rtl"{{end}}>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="referrer" content="no-referrer">
<meta name="robots" content="noindex, nofollow">
<title>{{.Heading}}</title>
<style>` + signinPlainStyle + `</style>
</head>
<body>
<main>
<h1>{{.Heading}}</h1>
<p>{{.Message}}</p>
</main>
</body>
</html>
`))

// signinPlain answers the browser with a plain page: a heading key, and a message key or a message.
func (s *Server) signinPlain(w http.ResponseWriter, r *http.Request, status int, headingKey, messageKey, message string) {
	lang, dir := sharePageLang(r, s.testLocales())
	if messageKey != "" {
		message = i18n.Default.T(lang, messageKey)
	}
	var b strings.Builder
	_ = signinPlainPage.Execute(&b, map[string]string{"Lang": lang, "Dir": dir, "Heading": i18n.Default.T(lang, headingKey), "Message": message})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", signinPlainCSP)
	w.WriteHeader(status)
	_, _ = w.Write([]byte(b.String()))
}

// ---- the window's side ---------------------------------------------------

// signinView is the part of a page that shows a browser sign-in: the start form, the wait, the result.
type signinView struct {
	Kind    string
	Phase   string // "none", "waiting", "failed", "done"
	Start   string // the start address, while waiting
	Problem string // why it failed, or why it could not begin
	Handoff string // the handoff's one-time value, when done: the "Continue as" form posts it
	// Who and WhoEmail are who signed in at the provider (a sign-in that is done), shown before the window takes the
	// session; HandoffToken is the "Continue as" form's token, tied to the launch cookie.
	Who, WhoEmail, HandoffToken string
	Token                       string // the start form's token (a sign-in) or the session's (a proof)
}

// signinViewLocked describes rec for the window. h.mu is held.
func signinViewLocked(rec *signin) signinView {
	v := signinView{Phase: "none"}
	if rec == nil {
		return v
	}
	v.Kind = rec.kind
	switch rec.phase {
	case phaseOpen, phaseStarted, phaseFinishing:
		v.Phase, v.Start = "waiting", rec.start
	case phaseFailed:
		v.Phase, v.Problem = "failed", rec.problem
	case phaseDone:
		v.Phase = "done"
		if rec.kind == signinKindSignIn {
			v.Handoff, v.Who, v.WhoEmail = rec.handoffRaw, rec.who, rec.whoEmail
		}
	}
	return v
}

// signinProblem is the window's words for a sign-in that could not begin.
func (s *Server) signinProblem(r *http.Request, err error) string {
	var taken errSigninPortTaken
	if errors.As(err, &taken) {
		return s.tr(r, "desktop.signin_port_taken", "port", strconv.Itoa(taken.port))
	}
	s.Log.Warn("desktop: a browser sign-in could not begin", "err", err)
	return s.tr(r, "desktop.id_err_unreachable")
}

// signinProviderPort is the fixed port the provider's settings name (0 for none): the stored provider's, which is the
// one in use on an instance switched to it, and the one being proved before a switch.
func (s *Server) signinProviderPort(ctx context.Context) int {
	st, err := desktop.LoadState(ctx, s.DB.Read())
	if err != nil || st.External == nil {
		return 0
	}
	return st.External.Port
}

// desktopSignInOK reports whether a request is a signed-out window of this launch on an instance that signs in through
// an external provider: who may begin a browser sign-in, see its page and be handed its session.
func (s *Server) desktopSignInOK(r *http.Request) bool {
	return s.desk != nil && s.desk.issuer == nil && s.desk.launch.CookieOK(r)
}

// desktopSignInPage is GET /desktop/signin: "Continue in your browser", and then the wait, in the window.
func (s *Server) desktopSignInPage(w http.ResponseWriter, r *http.Request) {
	if !s.desktopSignInOK(r) {
		s.notFound(w, r)
		return
	}
	if s.principal(r).Authenticated() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	h := s.desk.signin
	h.mu.Lock()
	rec := s.signinForLocked(r, signinKindSignIn, "")
	v := signinViewLocked(rec)
	if rec != nil && rec.phase == phaseFailed {
		h.cur = nil // a failure is shown once
	}
	h.mu.Unlock()
	s.desktopExternalRender(w, r, http.StatusOK, v)
}

func (s *Server) desktopExternalRender(w http.ResponseWriter, r *http.Request, status int, v signinView) {
	v.Kind = signinKindSignIn
	v.Token, v.HandoffToken = s.desk.launch.FormToken(signinForm), s.desk.launch.FormToken(signinHandoffForm)
	p := s.page(r, "", v)
	p.Lang, p.UIDir = sharePageLang(r, s.testLocales())
	p.Title = p.T("desktop.ext_title")
	s.render(w, r, status, "desktop-external", p)
}

// desktopSignInBegin is POST /desktop/signin: the window asks for a browser sign-in. Nobody is signed in yet, so the
// form's token is tied to the launch cookie, as the profile form's is; a form posted from another site is refused by
// the cross-origin check before this runs, and carries no launch cookie (SameSite=Strict) either.
func (s *Server) desktopSignInBegin(w http.ResponseWriter, r *http.Request) {
	if !s.desktopSignInOK(r) {
		s.notFound(w, r)
		return
	}
	if s.principal(r).Authenticated() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil || !s.desk.launch.FormTokenOK(signinForm, r.PostFormValue("_csrf")) {
		s.fail(w, r, ops.Forbidden("This form expired. Reload the page and try again."))
		return
	}
	c, _ := r.Cookie(desktopidp.LaunchCookie)
	if _, err := s.signinOpen(r.Context(), signinRequest{kind: signinKindSignIn, cookie: c.Value, port: s.signinProviderPort(r.Context()), rp: s.OIDC}); err != nil {
		// Nobody is signed in, so there is no session to keep a message for over a redirect: the page says it now.
		status := http.StatusBadGateway
		if errors.As(err, new(errSigninPortTaken)) {
			status = http.StatusConflict
		}
		s.desktopExternalRender(w, r, status, signinView{Phase: "none", Problem: s.signinProblem(r, err)})
		return
	}
	http.Redirect(w, r, signinPagePath, http.StatusSeeOther)
}

// desktopSignInStatus is GET /desktop/signin/status, which the window's page polls. It answers the window that asked
// (this launch's cookie, and for a proof the administrator who asked) with the part of the page that shows the sign-in;
// once it is done, a sign-in sends the window to its handoff and a proof back to the identity page.
func (s *Server) desktopSignInStatus(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != signinKindProve {
		kind = signinKindSignIn
	}
	userID := ""
	if kind == signinKindProve {
		p := s.principal(r)
		if !p.Authenticated() || p.Role != ops.RoleAdmin || s.desk.issuer == nil {
			s.notFound(w, r)
			return
		}
		userID = p.UserID
	} else if !s.desktopSignInOK(r) {
		s.notFound(w, r)
		return
	}
	h := s.desk.signin
	h.mu.Lock()
	rec := s.signinForLocked(r, kind, userID)
	v := signinViewLocked(rec)
	if rec != nil && (rec.phase == phaseFailed || (rec.phase == phaseDone && kind == signinKindProve)) {
		h.cur = nil // reported: a failure is shown once, and a proof needs nothing more
	}
	h.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	// A finished sign-in is not taken on its own: the part shows who signed in and "Continue as …" (the handoff form),
	// and stops polling. A finished proof sends the window back to the identity page, which shows who was proved.
	if v.Phase == "done" && kind == signinKindProve {
		w.Header().Set("HX-Redirect", "/desktop/identity?verified=1")
	}
	if kind == signinKindSignIn {
		v.Token, v.HandoffToken = s.desk.launch.FormToken(signinForm), s.desk.launch.FormToken(signinHandoffForm)
	} else {
		v.Token = authFrom(r.Context()).CSRF
	}
	p := s.page(r, "", v)
	if kind == signinKindSignIn {
		p.Lang, p.UIDir = sharePageLang(r, s.testLocales())
	}
	s.fragment(w, r, http.StatusOK, "desktop-signin", "desktop-signin", p)
}

// desktopSignInHandoff is POST /desktop/signin/handoff: the person pressed "Continue as …" after the window showed who
// signed in at the provider, and the session of that finished browser sign-in is made in the window. A form with the
// token tied to the launch cookie (and the cross-origin check), the one-time value, once, for this launch's cookie,
// before the sign-in expires; a navigation or a script's request cannot do it, so a sign-in finished by someone else is
// never taken unseen.
func (s *Server) desktopSignInHandoff(w http.ResponseWriter, r *http.Request) {
	if !s.desktopSignInOK(r) {
		s.notFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil || !s.desk.launch.FormTokenOK(signinHandoffForm, r.PostFormValue("_csrf")) {
		s.fail(w, r, ops.Forbidden("This form expired. Reload the page and try again."))
		return
	}
	hv := r.PostForm["h"]
	h := s.desk.signin
	h.mu.Lock()
	rec := s.signinForLocked(r, signinKindSignIn, "")
	ok := rec != nil && rec.phase == phaseDone && len(hv) == 1 && len(hv[0]) <= 128
	if ok {
		d := secretDigest(hv[0])
		ok = subtle.ConstantTimeCompare(d[:], rec.handoff[:]) == 1
	}
	var res auth.SignInResult
	if ok {
		res = rec.res
		h.cur = nil // good once
	}
	h.mu.Unlock()
	if !ok {
		s.notFound(w, r)
		return
	}
	dest, err := s.startSession(w, r, res)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if dest == "" {
		dest = "/"
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

// desktopSignInPort is GET /desktop/signin-port on the socket, for the shell, with its key: the port of the sign-in
// listener that is open now, or 0. The shell offers the system browser an address on that port, and on no other
// loopback port, only while it is open (desktop/shell/nav).
func (s *Server) desktopSignInPort(w http.ResponseWriter, r *http.Request) {
	if r.Context().Value(keySocket) != true || !s.desk.launch.ShellOK(r) {
		refuse(w)
		return
	}
	port := 0
	h := s.desk.signin
	h.mu.Lock()
	if rec := h.cur; rec != nil && rec.active() && h.lis != nil {
		port = rec.port
	}
	h.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, `{"port":%d}`, port)
}

// desktopProveBegin is the identity page's "prove" action (change 26): the same listener and the same ticket, for a
// sign-in that records who the administrator is at the provider. It goes back to the identity page, which shows the
// start address and waits.
func (s *Server) desktopProveBegin(w http.ResponseWriter, r *http.Request, p ops.Principal) {
	if s.desk.issuer == nil {
		s.notFound(w, r)
		return
	}
	c, err := r.Cookie(desktopidp.LaunchCookie)
	if err != nil || !s.desk.launch.CookieOK(r) {
		s.notFound(w, r)
		return
	}
	rp, x, err := s.desktopCandidate(r.Context())
	if err != nil {
		s.desktopIdentityBack(w, r, ops.AsError(err).Message, nil)
		return
	}
	if _, err := s.signinOpen(r.Context(), signinRequest{kind: signinKindProve, cookie: c.Value, userID: p.UserID, port: x.Port, rp: rp, x: x}); err != nil {
		s.desktopIdentityBack(w, r, s.signinProblem(r, err), nil)
		return
	}
	http.Redirect(w, r, "/desktop/identity#di-switch", http.StatusSeeOther)
}

// desktopProveView is the proof under way for the identity page, if the administrator asking began one in this window.
// A finished proof shows itself (the page shows who was proved) and a failed one is shown once; both are then forgotten.
func (s *Server) desktopProveView(r *http.Request, userID string) signinView {
	h := s.desk.signin
	h.mu.Lock()
	defer h.mu.Unlock()
	rec := s.signinForLocked(r, signinKindProve, userID)
	v := signinViewLocked(rec)
	if rec != nil && (rec.phase == phaseDone || rec.phase == phaseFailed) {
		h.cur = nil
	}
	if v.Phase == "done" {
		v = signinView{Phase: "none"}
	}
	return v
}
