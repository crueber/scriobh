package server

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/crueber/scriobh/internal/desktopidp"
	"github.com/crueber/scriobh/internal/desktopsock"
)

// A desktop instance's two ways in (docs/plans/DESKTOP-IPC.md, "The design the owner chose"):
//
//   - the window's port, a loopback TCP listener, answers only the holder of this launch's token. Everything on it is
//     answered as an unknown address unless it is the start address, carries the launch cookie, is /healthz with the
//     shell's challenge, or (until the Tauri shell is removed) is the Tauri shell's save-now or save-status with the
//     shell key. This is the port check. It runs before anything else: the Host check, the session, REST, MCP and
//     the static files all come after it, so an API key, a browser tab or another program cannot use the port.
//   - the socket, <data>/desktop/scriobh.sock (internal/desktopsock), owner-only, answers the shell's control routes
//     and REST and MCP with an API key, exactly as on the web. It refuses the pages, the start address and sign-in.
//
// Both go to the same handler and the same op registry behind their checks; nothing is written twice. Outside desktop
// mode neither check exists and the one listener carries every route.

// keySocket marks a request that came over the socket.
const keySocket ctxKey = 100

// Routes the port lets through without the launch cookie, each with what it must carry. They are the only ones.
const (
	portStart      = "/desktop/start"       // GET, the launch token in the query: unchanged
	portHealthz    = "/healthz"             // GET, with the shell's challenge (contract change 30)
	portSaveNow    = "/desktop/save-now"    // POST, with the shell key: the Tauri shell only, until W6 removes it
	portSaveStatus = "/desktop/save-status" // GET, likewise
)

// spelled is the request's path as the request spelled it. Every exception is compared with it, never with the decoded
// path: "/desktop%2Fstart" decodes to an exception's path but is not that route, and would reach the application's page
// of an unknown address, which a session cookie signs.
func spelled(r *http.Request) string { return r.URL.EscapedPath() }

// portAllowed reports whether a request on the window's port gets past the port check.
func (s *Server) portAllowed(r *http.Request) bool {
	l := s.desk.launch
	path := spelled(r)
	switch {
	case r.Method == http.MethodGet && path == portStart:
		return true
	case l.CookieOK(r):
		return true
	case r.Method == http.MethodGet && path == portHealthz:
		c := r.Header.Values(desktopidp.ChallengeHeader)
		if len(c) != 1 {
			return false
		}
		_, ok := l.Proof(c[0])
		return ok
	case (r.Method == http.MethodPost && path == portSaveNow) || (r.Method == http.MethodGet && path == portSaveStatus):
		return l.ShellOK(r)
	}
	return false
}

// socketAllowed reports whether a route is served on the socket: the shell's control routes (with the browser
// sign-in's port, desktop_signin.go) and REST and MCP.
func socketAllowed(r *http.Request) bool {
	p := spelled(r)
	switch {
	case r.Method == http.MethodGet && p == portHealthz:
		return true
	case (r.Method == http.MethodPost && p == portSaveNow) || (r.Method == http.MethodGet && p == portSaveStatus):
		return true
	case r.Method == http.MethodGet && p == signinPortPath: // the shell's key, checked by the handler
		return true
	case strings.HasPrefix(p, "/api/"), isMCPPath(p):
		return true
	}
	return false
}

// portRefusalBody is the whole answer to a refused request, the same for every address and either way in, so a
// refusal tells nothing about what is behind it.
const portRefusalBody = "Not found.\n"

// refuse answers a request the port check or the socket turned away.
func refuse(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", csp)
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(portRefusalBody))
}

// portHandler is the window's port in desktop mode: the Host check (421, as before), then the port check, then the
// application.
func (s *Server) portHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !desktopidp.HostAllowed(r.Host, s.Cfg.BaseURLString()) {
			s.Log.Warn("desktop: a request for another host was refused")
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, http.StatusText(http.StatusMisdirectedRequest), http.StatusMisdirectedRequest)
			return
		}
		if !s.portAllowed(r) {
			s.desk.portRefused(s, r)
			refuse(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// socketHandler is the socket in desktop mode. A socket peer has no address: every request is given the fixed one,
// so the address bucket, the lockouts and the request log all read "local". The Host must be exactly "localhost". A
// cookie is never read here: a principal comes only from an API key, and nobody signs in on the socket.
func (s *Server) socketHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = desktopsock.RemoteAddr
		if r.Host != desktopsock.Host {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, http.StatusText(http.StatusMisdirectedRequest), http.StatusMisdirectedRequest)
			return
		}
		r.Header.Del("Cookie")
		if !socketAllowed(r) {
			refuse(w)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keySocket, true)))
	})
}

// portRefusals counts the port check's refusals, in a development build, and logs each: a whole window session must
// end with none (the Go shell's smoke and e2e-desktop read the log). A production build counts nothing.
type portRefusals struct{ n atomic.Int64 }

func (d *desktopRT) portRefused(s *Server, r *http.Request) {
	if !countPortRefusals {
		return
	}
	n := d.refusals.n.Add(1)
	// How the browser described the request, to tell which of the window's requests went without the cookie.
	s.Log.Warn("desktop: the port check refused a request", "method", r.Method, "route", s.routeOf(r), "count", n,
		"fetch_dest", r.Header.Get("Sec-Fetch-Dest"), "fetch_mode", r.Header.Get("Sec-Fetch-Mode"), "fetch_site", r.Header.Get("Sec-Fetch-Site"),
		"cookies", len(r.Cookies()), "service_worker", r.Header.Get("Service-Worker") != "", "purpose", r.Header.Get("Purpose")+r.Header.Get("Sec-Purpose"))
}

// PortRefusals is how many requests the port check has refused, in a development build (always 0 in a production one).
func (s *Server) PortRefusals() int64 {
	if s.desk == nil {
		return 0
	}
	return s.desk.refusals.n.Load()
}
