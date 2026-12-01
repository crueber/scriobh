package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/crueber/scriobh/internal/auth"
	"github.com/crueber/scriobh/internal/desktopidp"
	aicore "github.com/crueber/scriobh/internal/domain/ai"
	"github.com/crueber/scriobh/internal/domain/desktop"
	"github.com/crueber/scriobh/internal/i18n"
	"github.com/crueber/scriobh/internal/netguard"
	"github.com/crueber/scriobh/internal/ops"
	"github.com/crueber/scriobh/internal/secrets"
)

// Desktop mode (SCRIOBH_DESKTOP=1): the launch gate, the embedded issuer on this listener, the first-run local
// profile, and the pages for the identity provider and for a model on this computer. With the variable unset none of
// this exists: no route below is registered, the Host check is not in the chain, and s.desk is nil.
//
// Sign-in is the application's ordinary OIDC code path against the issuer at /desktop-idp; there is no header, cookie
// or switch in the session middleware that knows about desktop mode. The launch cookie is read in three places only:
// by the issuer's authorization endpoint, by the profile form, and to decide whether to start the sign-in without
// showing the sign-in page first.

// desktopSignedOut marks a window whose person chose to sign out, so the sign-in page is shown instead of signing
// them straight back in.
const desktopSignedOut = "scriobh_desktop_out"

type desktopRT struct {
	launch *desktopidp.Launch
	// issuer is nil when the instance signs in through an external provider.
	issuer *desktopidp.Server
	svc    *desktop.Service
	// save is the "save now" round the shell starts before it installs an update (desktop_save.go).
	save *saveHub
	// refusals counts the port check's refusals in a development build (desktop_transport.go).
	refusals portRefusals
	// port and socket are the two ways in: the window's port behind the port check, and the socket (desktop_transport.go).
	port, socket http.Handler
	// signin is the browser sign-in and its short-lived listener (desktop_signin.go).
	signin *signinHub
}

// initDesktop builds the desktop parts. It is called by New, before the routes, and only in desktop mode.
func (s *Server) initDesktop(key []byte, lc net.ListenConfig) error {
	rt := &desktopRT{launch: desktopidp.NewLaunch(s.Cfg.LaunchToken), save: newSaveHub(), signin: newSigninHub(lc)}
	rt.svc = &desktop.Service{On: true, Embedded: s.Cfg.DesktopEmbedded(), DataDir: s.Cfg.DataDir, Version: s.Cfg.Version, Box: secrets.New(key)}
	s.Reg.Env().SetService(desktop.ServiceName, rt.svc)
	if s.Cfg.DesktopEmbedded() {
		k, err := desktopidp.LoadKey(s.Cfg.DataDir, s.Cfg.Version, time.Now())
		if err != nil {
			return err
		}
		if k.Rotated {
			s.Log.Info("desktop: a new signing key was made for the embedded issuer")
		}
		rt.issuer, err = desktopidp.New(desktopidp.Config{
			Base: s.Cfg.BaseURLString, RedirectURI: s.Cfg.OIDCCallbackURL, Launch: rt.launch, Key: k, ProfilePath: "/desktop/profile",
			Profile: func(ctx context.Context) (desktopidp.Profile, bool, error) { return desktop.LoadProfile(ctx, s.DB) },
			Refused: func(endpoint, reason string) {
				s.Log.Warn("desktop: the embedded issuer refused a request", "endpoint", endpoint, "reason", reason)
			},
		})
		if err != nil {
			return err
		}
		// The application asks its own issuer in this process, with no connection at all: the window's port answers only
		// the holder of the launch cookie, and these requests (discovery, the key set, the token exchange) carry none.
		s.OIDC.HTTP = auth.InProcessClient(s.Cfg.BaseURLString, desktopidp.MountPath, http.StripPrefix(desktopidp.MountPath, rt.issuer.Handler()))
	}
	s.desk = rt
	return nil
}

// observeOutbound counts this process's outbound connections for desktop.info, while it serves.
func (s *Server) observeOutbound() (stop func()) {
	if s.desk == nil {
		return func() {}
	}
	return netguard.Observe(func(_, address string) {
		s.desk.svc.Outbound.Add(1)
		if !netguard.IsLoopbackAddress(address) {
			s.desk.svc.OutboundElsewhere.Add(1)
		}
	})
}

func (s *Server) registerDesktop(m *http.ServeMux) {
	if s.desk == nil {
		return
	}
	m.HandleFunc("GET /desktop/start", s.desktopStart)
	m.HandleFunc("POST /desktop/save-now", s.desktopSaveNow)
	m.HandleFunc("GET /desktop/save-status", s.desktopSaveStatus)
	m.HandleFunc("POST /desktop/saved", s.desktopSaved)
	m.HandleFunc("GET /desktop/identity", s.desktopIdentityPage)
	// The browser sign-in (desktop_signin.go): the window's side. Its listener's own two addresses are not on this mux.
	m.HandleFunc("GET /desktop/signin", s.desktopSignInPage)
	m.HandleFunc("POST /desktop/signin", s.desktopSignInBegin)
	m.HandleFunc("GET /desktop/signin/status", s.desktopSignInStatus)
	m.HandleFunc("POST /desktop/signin/handoff", s.desktopSignInHandoff)
	m.HandleFunc("GET /desktop/signin-port", s.desktopSignInPort)
	s.uiRoute("POST /ui/desktop/identity/{action}", s.uiDesktopIdentity)
	m.HandleFunc("GET /desktop/local-model", s.desktopLocalModelPage)
	s.uiRoute("POST /ui/desktop/local-model/{action}", s.uiDesktopLocalModel)
	if s.desk.issuer != nil {
		m.HandleFunc("GET /desktop/profile", s.desktopProfilePage)
		m.HandleFunc("POST /desktop/profile", s.desktopProfileSubmit)
		m.Handle(desktopIssuerMount, http.StripPrefix(desktopidp.MountPath, s.desk.issuer.Handler()))
	}
}

// desktopHealthz is `/healthz` in desktop mode: the same answer, plus, when the request carries the shell's
// challenge, the proof that this process holds the launch token (see desktopidp.Launch.Proof). The shell checks it
// before it sends its window the token, so a program that took over the port of a server that died gets nothing.
// A request with no challenge, or a malformed one, is answered as before, with no proof. Outside desktop mode this
// is the plain handler.
func (s *Server) desktopHealthz(next http.Handler) http.Handler {
	if s.desk == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c := r.Header.Values(desktopidp.ChallengeHeader); len(c) == 1 {
			if proof, ok := s.desk.launch.Proof(c[0]); ok {
				w.Header().Set(desktopidp.ProofHeader, proof)
			}
		}
		next.ServeHTTP(w, r)
	})
}

const desktopIssuerMount = desktopidp.MountPath + "/"

// desktopStart is where the shell opens its window: GET /desktop/start?t=<launch token>. The right token, once, is
// exchanged for the launch cookie and the window goes on to the application; anything else is the page an unknown
// address gets. The token is in the query, which no log line of this program carries.
func (s *Server) desktopStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	// Another site's page (an image, a frame, a link) cannot use or spend the token. A request with no Sec-Fetch headers
	// (the shell's webview, curl) is the shell's own.
	// Refused, it is answered exactly as the port check answers an unknown address (desktop_transport.go).
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		refuse(w)
		return
	}
	t := ""
	if v := r.URL.Query()["t"]; len(v) == 1 {
		t = v[0]
	}
	cookie, ok := s.desk.launch.Redeem(t)
	if !ok {
		refuse(w)
		return
	}
	s.desk.launch.SetCookie(w, cookie)
	http.SetCookie(w, &http.Cookie{Name: desktopSignedOut, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	if s.desk.issuer == nil && !s.principal(r).Authenticated() {
		// The instance signs in through an external provider. Its sign-in page is another site, which the shell's
		// window does not open: the sign-in is done in the person's browser and handed to this window
		// (desktop_signin.go). A window that still holds a session goes on to the library and keeps working.
		http.Redirect(w, r, signinPagePath, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// desktopAutoSignIn reports whether a signed-out request for the library should begin the sign-in at once: the
// shell's own window, on an instance that signs in through the embedded issuer, whose person has not just signed out.
func (s *Server) desktopAutoSignIn(r *http.Request) bool {
	if s.desk == nil || s.desk.issuer == nil || !s.desk.launch.CookieOK(r) {
		return false
	}
	_, err := r.Cookie(desktopSignedOut)
	return err != nil
}

// desktopLoginGate answers a sign-in that cannot succeed (the embedded issuer, and a browser that is not the shell's
// window) with words instead of the issuer's bare refusal. It reports whether it answered.
func (s *Server) desktopLoginGate(w http.ResponseWriter, r *http.Request) bool {
	if s.desk == nil {
		return false
	}
	if s.desk.issuer == nil {
		// An external provider: the sign-in is never begun in the window, whose port the provider could not send the
		// browser back to. The window is shown "Continue in your browser" (desktop_signin.go).
		if s.desk.launch.CookieOK(r) {
			http.Redirect(w, r, signinPagePath, http.StatusSeeOther)
		} else {
			s.notFound(w, r)
		}
		return true
	}
	if !s.desk.launch.CookieOK(r) {
		s.render(w, r, http.StatusForbidden, "error", s.page(r, s.tr(r, "desktop.window_h"), map[string]any{
			"Heading": s.tr(r, "desktop.window_h"), "Message": s.tr(r, "desktop.window_p"), "Code": 403}))
		return true
	}
	http.SetCookie(w, &http.Cookie{Name: desktopSignedOut, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	return false
}

// desktopAfterLogout remembers that the person signed out.
func (s *Server) desktopAfterLogout(w http.ResponseWriter) {
	if s.desk != nil && s.desk.issuer != nil {
		http.SetCookie(w, &http.Cookie{Name: desktopSignedOut, Value: "1", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
}

// ---- the local profile ---------------------------------------------------

type desktopProfileData struct {
	Token       string
	Name, Email string
	Field       string // the field that is wrong
	Error       string
}

const desktopProfileForm = "profile"

// desktopProfileGate is what both halves of the profile form check first: the shell's own window (anyone else gets
// the page of an unknown address), and no profile yet (the form only ever makes the first).
func (s *Server) desktopProfileGate(w http.ResponseWriter, r *http.Request) bool {
	if !s.desk.launch.CookieOK(r) {
		s.notFound(w, r)
		return false
	}
	if _, ok, err := desktop.LoadProfile(r.Context(), s.DB); err != nil {
		s.fail(w, r, err)
		return false
	} else if ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return false
	}
	return true
}

func (s *Server) desktopProfileRender(w http.ResponseWriter, r *http.Request, status int, d desktopProfileData) {
	d.Token = s.desk.launch.FormToken(desktopProfileForm)
	p := s.page(r, "", d)
	p.Lang, p.UIDir = sharePageLang(r, s.testLocales())
	p.Title = p.T("desktop.profile_title")
	s.render(w, r, status, "desktop-profile", p)
}

func (s *Server) desktopProfilePage(w http.ResponseWriter, r *http.Request) {
	if !s.desktopProfileGate(w, r) {
		return
	}
	s.desktopProfileRender(w, r, http.StatusOK, desktopProfileData{})
}

// desktopProfileSubmit makes the local profile. Nobody is signed in yet, so the form's token is tied to the launch
// cookie instead of a session; a form posted from another site is refused by the cross-origin check before this runs,
// and does not carry the cookie (SameSite=Strict) either. Then the ordinary sign-in begins.
func (s *Server) desktopProfileSubmit(w http.ResponseWriter, r *http.Request) {
	if !s.desktopProfileGate(w, r) {
		return
	}
	if err := r.ParseForm(); err != nil || !s.desk.launch.FormTokenOK(desktopProfileForm, r.PostFormValue("_csrf")) {
		s.fail(w, r, ops.Forbidden("This form expired. Reload the page and try again."))
		return
	}
	lang, _ := sharePageLang(r, s.testLocales())
	rawName, rawEmail := r.PostFormValue("name"), r.PostFormValue("email")
	name, email, field, problem := desktopidp.CleanProfile(rawName, rawEmail)
	if field != "" {
		if len(rawName) > 400 {
			rawName = rawName[:400]
		}
		if len(rawEmail) > 400 {
			rawEmail = rawEmail[:400]
		}
		s.desktopProfileRender(w, r, http.StatusUnprocessableEntity, desktopProfileData{Name: strings.ToValidUTF8(rawName, ""), Email: strings.ToValidUTF8(rawEmail, ""),
			Field: field, Error: i18n.Default.T(lang, "desktop.profile_err_"+field+"_"+problem)})
		return
	}
	if _, created, err := desktop.CreateProfile(r.Context(), s.DB, name, email); err != nil {
		s.fail(w, r, err)
		return
	} else if created {
		s.Events.Audit(r.Context(), "", ops.AuditEntry{Action: "desktop.profile.created", TargetType: "settings", TargetID: desktop.KeyProfile}, "")
	}
	http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
}

// ---- the identity provider -------------------------------------------------

type desktopIdentityData struct {
	CSRF           string
	S              desktop.IdPOut
	Saved          bool
	Verified       bool
	Error, Field   string
	Issuer, Client string // the form as shown
	Admin, Writer  string
	Reader, Port   string
	// Prove is the browser sign-in that proves the provider (change 26), when this window began one.
	Prove signinView
}

func (s *Server) desktopIdentityPage(w http.ResponseWriter, r *http.Request) {
	p, ok := s.adminOnly(w, r)
	if !ok {
		return
	}
	out, err := s.Reg.Call(r.Context(), p, "desktop.idp.get", struct{}{})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := desktopIdentityData{CSRF: authFrom(r.Context()).CSRF, S: out.(desktop.IdPOut), Saved: r.URL.Query().Get("saved") == "1", Verified: r.URL.Query().Get("verified") == "1"}
	if x := d.S.External; x != nil {
		d.Issuer, d.Client, d.Admin, d.Writer, d.Reader = x.Issuer, x.ClientID, x.AdminGroup, x.WriterGroup, x.ReaderGroup
		if x.Port != 0 {
			d.Port = strconv.Itoa(x.Port)
		}
	}
	if s.desk.issuer != nil {
		d.Prove = s.desktopProveView(r, p.UserID)
	}
	fl := s.flashTake(r)
	if fl != nil && fl["err"] != "" {
		d.Error, d.Field = fl["err"], fl["field"]
		if fl["form"] == "1" {
			d.Issuer, d.Client, d.Admin, d.Writer, d.Reader, d.Port = fl["issuer"], fl["client_id"], fl["admin_group"], fl["writer_group"], fl["reader_group"], fl["port"]
		}
	}
	s.render(w, r, http.StatusOK, "desktop-identity", s.page(r, s.tr(r, "desktop.id_title"), d))
}

func (s *Server) desktopIdentityBack(w http.ResponseWriter, r *http.Request, msg string, extra map[string]string) {
	fl := map[string]string{"err": msg}
	for k, v := range extra {
		fl[k] = v
	}
	s.flashSet(r, fl)
	http.Redirect(w, r, "/desktop/identity", http.StatusSeeOther)
}

func (s *Server) uiDesktopIdentity(w http.ResponseWriter, r *http.Request) {
	p, ok := s.adminOnly(w, r)
	if !ok {
		return
	}
	call := func(op string, in any, done string) {
		if _, err := s.Reg.Call(r.Context(), p, op, in); err != nil {
			e := ops.AsError(err)
			if e.Code != ops.CodeInvalid && e.Code != ops.CodeConflict {
				s.fail(w, r, err)
				return
			}
			s.desktopIdentityBack(w, r, redactPosted(r, e.Message), map[string]string{"field": e.Field})
			return
		}
		http.Redirect(w, r, "/desktop/identity"+done, http.StatusSeeOther)
	}
	switch r.PathValue("action") {
	case "save":
		form := func(k string) string { return strings.TrimSpace(r.PostFormValue(k)) }
		in := desktop.SetIn{Issuer: form("issuer"), ClientID: form("client_id"), AdminGroup: form("admin_group"), WriterGroup: form("writer_group"), ReaderGroup: form("reader_group")}
		if v := r.PostFormValue("client_secret"); v != "" {
			in.ClientSecret = &v
		} else if formBool(r, "no_secret") {
			in.ClientSecret = new(string)
		}
		if v := form("port"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				n = -1
			}
			in.Port = n
		}
		if _, err := s.Reg.Call(r.Context(), p, "desktop.idp.set", in); err != nil {
			e := ops.AsError(err)
			if e.Code != ops.CodeInvalid && e.Code != ops.CodeConflict {
				s.fail(w, r, err)
				return
			}
			// What was typed comes back, except the secret.
			s.desktopIdentityBack(w, r, redactPosted(r, e.Message), map[string]string{"field": e.Field, "form": "1", "issuer": scrubValue(in.Issuer), "client_id": scrubValue(in.ClientID),
				"admin_group": in.AdminGroup, "writer_group": in.WriterGroup, "reader_group": in.ReaderGroup, "port": form("port")})
			return
		}
		http.Redirect(w, r, "/desktop/identity?saved=1", http.StatusSeeOther)
	case "switch":
		call("desktop.idp.switch", desktop.SwitchIn{To: desktop.ModeExternal, Confirm: strings.TrimSpace(r.PostFormValue("confirm")), Identity: strings.TrimSpace(r.PostFormValue("identity"))}, "")
	case "back":
		call("desktop.idp.switch", desktop.SwitchIn{To: desktop.ModeEmbedded, Confirm: strings.TrimSpace(r.PostFormValue("confirm"))}, "")
	case "cancel":
		call("desktop.idp.cancel", struct{}{}, "")
	case "ticket":
		// The application's own window does not open another site's page, and the provider's sign-in is one: it is done
		// in the person's browser, through the browser sign-in's listener (desktop_signin.go).
		s.desktopProveBegin(w, r, p)
	default:
		s.notFound(w, r)
	}
}

// desktopCandidate is the relying party for the provider an administrator entered: the same code as the sign-in,
// pointed at that provider, with its own flow cookie.
func (s *Server) desktopCandidate(ctx context.Context) (*auth.OIDC, desktop.External, error) {
	issuer, clientID, secret, x, err := s.desk.svc.Candidate(ctx, s.DB)
	if err != nil {
		return nil, desktop.External{}, err
	}
	rp := auth.NewOIDCFor(s.Cfg, s.Sess.Key, auth.Provider{Issuer: issuer, ClientID: clientID, ClientSecret: secret})
	rp.Log = s.Log
	return rp, x, nil
}

// ---- a model on this computer ----------------------------------------------

type desktopModelData struct {
	CSRF   string
	Looked bool
	Found  bool
	Models []desktop.Model
	Added  bool
	Error  string
}

func (s *Server) desktopLocalModelPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminOnly(w, r); !ok {
		return
	}
	d := desktopModelData{CSRF: authFrom(r.Context()).CSRF, Added: r.URL.Query().Get("added") == "1"}
	// Nothing is asked of the model server here: the page only shows what the button's request found.
	if fl := s.flashTake(r); fl != nil {
		d.Error = fl["err"]
		if fl["found"] != "" {
			var out desktop.DetectOut
			if json.Unmarshal([]byte(fl["found"]), &out) == nil {
				d.Looked, d.Found, d.Models = true, out.Found, out.Models
			}
		}
	}
	s.render(w, r, http.StatusOK, "desktop-local-model", s.page(r, s.tr(r, "desktop.lm_title"), d))
}

func (s *Server) uiDesktopLocalModel(w http.ResponseWriter, r *http.Request) {
	p, ok := s.adminOnly(w, r)
	if !ok {
		return
	}
	switch r.PathValue("action") {
	case "detect":
		out, err := s.Reg.Call(r.Context(), p, "desktop.localmodel.detect", struct{}{})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if b, err := json.Marshal(out); err == nil {
			s.flashSet(r, map[string]string{"found": string(b)})
		}
		http.Redirect(w, r, "/desktop/local-model#lm-result", http.StatusSeeOther)
	case "use":
		model := strings.TrimSpace(r.PostFormValue("model"))
		if model == "" || len(model) > 200 {
			s.flashSet(r, map[string]string{"err": s.tr(r, "desktop.lm_err_model")})
			http.Redirect(w, r, "/desktop/local-model", http.StatusSeeOther)
			return
		}
		in := aicore.ProviderCreateIn{Name: s.tr(r, "desktop.lm_provider_name"), Kind: "ollama", Scope: "instance", BaseURL: "http://" + desktop.OllamaAddress, Local: true, DefaultModel: model}
		if _, err := s.Reg.Call(r.Context(), p, "ai.provider.create", in); err != nil {
			e := ops.AsError(err)
			if e.Code != ops.CodeInvalid && e.Code != ops.CodeConflict {
				s.fail(w, r, err)
				return
			}
			s.flashSet(r, map[string]string{"err": e.Message})
			http.Redirect(w, r, "/desktop/local-model", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/desktop/local-model?added=1", http.StatusSeeOther)
	default:
		s.notFound(w, r)
	}
}
