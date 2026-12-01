package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// The throwaway server: every request is recorded with the headers that decide cookies, CSRF and same-site checks,
// and each route answers one question of the probe.

func record(ev string, fields map[string]any) {
	fields["ev"] = ev
	fields["t"] = time.Now().UnixMilli()
	b, _ := json.Marshal(fields)
	noteMu.Lock()
	defer noteMu.Unlock()
	fmt.Fprintf(os.Stderr, "probe: %s\n", b)
}

// csp is the real app's page policy (internal/server's securityHeaders, reduced to what these pages use).
const csp = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; connect-src 'self'; worker-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

// pattern is the byte at offset i of every generated body, on both sides.
func pattern(i int) byte { return byte(i % 251) }

func checkPattern(b []byte) bool {
	for i, c := range b {
		if c != pattern(i) {
			return false
		}
	}
	return true
}

func newBackend(noExternal bool) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /probe/flags", func(w http.ResponseWriter, r *http.Request) {
		if noExternal {
			io.WriteString(w, "noexternal")
		}
	})
	page := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, pageHTML)
	}
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		// A cookie on the document's own response, as the sign-in's last hop sets the session.
		http.SetCookie(w, cookieShape("doc"))
		page(w, r)
	})
	m.HandleFunc("GET /probe/landed", page)
	m.HandleFunc("GET /probe/leave", page)
	m.HandleFunc("GET /probe/probe.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, probeJS)
	})
	m.HandleFunc("GET /probe/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, `self.addEventListener("fetch", function () {});`)
	})
	m.HandleFunc("GET /probe/report", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		record("report", map[string]any{"k": q.Get("k"), "v": q.Get("v")})
		w.WriteHeader(http.StatusNoContent)
	})
	m.HandleFunc("POST /probe/report", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		record("report", map[string]any{"k": r.URL.Query().Get("k"), "v": string(b)})
		w.WriteHeader(http.StatusNoContent)
	})

	// Cookies: one per response, then several in one response, then deletion.
	m.HandleFunc("GET /probe/cookie/set1", func(w http.ResponseWriter, r *http.Request) {
		c := cookieShape(r.URL.Query().Get("shape"))
		http.SetCookie(w, c)
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, c.String())
	})
	m.HandleFunc("GET /probe/cookie/multi", func(w http.ResponseWriter, r *http.Request) {
		for _, s := range []string{"m_plain", "m_expires", "m_auth", "m_httponly"} {
			http.SetCookie(w, cookieShape(s))
		}
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, strings.Join(w.Header().Values("Set-Cookie"), "\n"))
	})
	m.HandleFunc("GET /probe/cookie/del", func(w http.ResponseWriter, r *http.Request) {
		c := cookieShape(r.URL.Query().Get("shape"))
		c.Value, c.MaxAge, c.Expires = "", -1, time.Time{}
		http.SetCookie(w, c)
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, c.String())
	})
	echo := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, r.Header.Get("Cookie"))
	}
	m.HandleFunc("GET /probe/cookie/echo", echo)
	m.HandleFunc("GET /auth/cookie/echo", echo)

	// Streams.
	m.HandleFunc("GET /probe/sse", func(w http.ResponseWriter, r *http.Request) {
		stream(w, r, "text/event-stream", func(i int) string { return fmt.Sprintf("id: %d\ndata: %d\n\n", i, time.Now().UnixMilli()) })
	})
	m.HandleFunc("GET /probe/stream", func(w http.ResponseWriter, r *http.Request) {
		stream(w, r, "text/plain; charset=utf-8", func(i int) string { return fmt.Sprintf("%d %d\n", i, time.Now().UnixMilli()) })
	})
	m.HandleFunc("GET /probe/hang", func(w http.ResponseWriter, r *http.Request) {
		id, start := r.URL.Query().Get("id"), time.Now()
		select {
		case <-r.Context().Done():
			record("cancel", map[string]any{"id": id, "ms": time.Since(start).Milliseconds()})
		case <-time.After(30 * time.Second):
			record("nocancel", map[string]any{"id": id})
		}
	})

	// Bodies.
	m.HandleFunc("POST /probe/body", func(w http.ResponseWriter, r *http.Request) {
		res := body(r)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(res)
	})
	m.HandleFunc("POST /probe/formpost", func(w http.ResponseWriter, r *http.Request) {
		res := body(r)
		via := r.URL.Query().Get("via")
		if r.URL.Query().Get("redir") == "" {
			page(w, r)
			return
		}
		http.Redirect(w, r, "/probe/landed?via="+via+"&ok="+strconv.FormatBool(res["ok"] == true), http.StatusSeeOther)
	})

	// Redirects, with a cookie set on the way when asked (as the sign-in does).
	m.HandleFunc("/probe/redir", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if s := q.Get("set"); s != "" {
			http.SetCookie(w, &http.Cookie{Name: "c_mid_" + s, Value: "1", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}
		code, _ := strconv.Atoi(q.Get("code"))
		if code < 300 || code > 399 {
			code = http.StatusFound
		}
		to := q.Get("to")
		if !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") {
			to = "/probe/landed?via=bad"
		}
		http.Redirect(w, r, to, code)
	})
	m.HandleFunc("GET /probe/echo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"path": r.URL.RequestURI(), "cookie": r.Header.Get("Cookie")})
	})

	// Downloads.
	m.HandleFunc("GET /probe/download", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="probe-download.txt"`)
		io.WriteString(w, strings.Repeat("downloaded through the socket\n", 100))
	})
	m.HandleFunc("GET /probe/download-pdf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="probe.pdf"`)
		io.WriteString(w, "%PDF-1.4\n%probe\n")
	})

	return logged(m)
}

// logged records every request's method, path and the headers that matter here, before the route runs.
func logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f := map[string]any{"method": r.Method, "path": r.URL.Path, "host": r.Host}
		if r.URL.RawQuery != "" && r.URL.Path != "/probe/report" {
			f["query"] = clip(r.URL.RawQuery, 120)
		}
		for _, h := range []string{"Origin", "Referer", "Sec-Fetch-Site", "Sec-Fetch-Mode", "Sec-Fetch-Dest", "Cookie", "Content-Type", "Content-Length", "User-Agent", "Accept"} {
			if v := r.Header.Values(h); len(v) > 0 {
				f[h] = strings.Join(v, " | ")
			}
		}
		var wails []string
		for k := range r.Header {
			if strings.HasPrefix(strings.ToLower(k), "x-wails") {
				wails = append(wails, k)
			}
		}
		if len(wails) > 0 {
			f["wailsHeaders"] = wails
		}
		f["remote"] = r.RemoteAddr
		if r.URL.Path != "/probe/report" {
			record("req", f)
		}
		next.ServeHTTP(w, r)
	})
}

func cookieShape(s string) *http.Cookie {
	c := &http.Cookie{Name: "c_" + s, Value: "v_" + s, Path: "/"}
	switch s {
	case "plain", "m_plain":
	case "httponly", "m_httponly":
		c.HttpOnly = true
	case "lax":
		c.SameSite = http.SameSiteLaxMode
	case "strict":
		c.SameSite = http.SameSiteStrictMode
	case "auth", "m_auth":
		c.Path, c.HttpOnly, c.SameSite = "/auth", true, http.SameSiteLaxMode
	case "doc":
		c.HttpOnly, c.SameSite = true, http.SameSiteLaxMode
	case "persist":
		c.MaxAge, c.HttpOnly, c.SameSite = 7*24*3600, true, http.SameSiteLaxMode
	case "expires", "m_expires", "session":
		// The session cookie's shape: an Expires date (with its comma), HttpOnly, Lax.
		c.Expires, c.HttpOnly, c.SameSite = time.Now().Add(24*time.Hour), true, http.SameSiteLaxMode
	default:
		c.Name, c.Value = "c_unknown", "1"
	}
	return c
}

// stream writes n pieces gap milliseconds apart, flushing each; forever=1 keeps going until the request ends.
func stream(w http.ResponseWriter, r *http.Request, ctype string, piece func(int) string) {
	q := r.URL.Query()
	n, _ := strconv.Atoi(q.Get("n"))
	gap, _ := strconv.Atoi(q.Get("gap"))
	if gap <= 0 {
		gap = 300
	}
	id, forever, start := q.Get("id"), q.Get("forever") == "1", time.Now()
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	w.WriteHeader(http.StatusOK)
	rc.Flush()
	for i := 0; forever || i < n; i++ {
		select {
		case <-r.Context().Done():
			record("cancel", map[string]any{"id": id, "ms": time.Since(start).Milliseconds(), "sent": i})
			return
		case <-time.After(time.Duration(gap) * time.Millisecond):
		}
		if _, err := io.WriteString(w, piece(i)); err != nil {
			record("cancel", map[string]any{"id": id, "ms": time.Since(start).Milliseconds(), "sent": i, "err": err.Error()})
			return
		}
		if err := rc.Flush(); err != nil {
			record("flusherr", map[string]any{"id": id, "err": err.Error()})
		}
		record("sent", map[string]any{"id": id, "i": i})
	}
	record("streamdone", map[string]any{"id": id})
}

// body reads a request body the way the app does and checks it against what the page says it sent.
func body(r *http.Request) map[string]any {
	start := time.Now()
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind == "" {
		kind = q.Get("via")
	}
	want, _ := strconv.Atoi(q.Get("n"))
	ct := r.Header.Get("Content-Type")
	res := map[string]any{"kind": kind, "ct": ct, "want": want, "cl": r.ContentLength}
	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			res["err"] = err.Error()
			break
		}
		res["x"] = r.PostFormValue("x")
		if kind == "multitext" {
			res["ok"] = r.PostFormValue("x") == "a b&c"
			break
		}
		f, h, err := r.FormFile("f")
		if err != nil {
			res["err"] = "no file: " + err.Error()
			break
		}
		b, _ := io.ReadAll(f)
		f.Close()
		res["filename"], res["len"], res["pattern"] = h.Filename, len(b), checkPattern(b)
		res["ok"] = len(b) == want && checkPattern(b) && r.PostFormValue("x") == "a b&c"
	case strings.HasPrefix(ct, "application/x-www-form-urlencoded"):
		if err := r.ParseForm(); err != nil {
			res["err"] = err.Error()
			break
		}
		x := r.PostFormValue("x")
		res["x"], res["len"] = x, len(r.PostFormValue("big"))
		res["ok"] = x == "a b&c" && len(r.PostFormValue("big")) == want
	case strings.HasPrefix(ct, "application/json"):
		var v struct {
			X   string `json:"x"`
			Big string `json:"big"`
		}
		err := json.NewDecoder(r.Body).Decode(&v)
		res["len"] = len(v.Big)
		res["ok"] = err == nil && v.X == "a b&c" && len(v.Big) == want
		if err != nil {
			res["err"] = err.Error()
		}
	default:
		b, err := io.ReadAll(r.Body)
		res["len"], res["pattern"] = len(b), checkPattern(b)
		res["ok"] = err == nil && len(b) == want && (checkPattern(b) || bytes.Equal(b, []byte(strings.Repeat("s", want))))
		if err != nil {
			res["err"] = err.Error()
		}
	}
	res["ms"] = time.Since(start).Milliseconds()
	record("body", res)
	return res
}
