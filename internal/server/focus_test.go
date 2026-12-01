package server

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// Focus mode (UX-FIXES batch B, card 2): the cookie scriobh_focus=1 is drawn as the focus-mode class on the body before the page is
// painted, so going to another chapter stays in it; any other value is not. The header has the Focus button (hidden until the script
// wires it) and the Leave focus control, which is shown only in focus mode.
func TestFocusModeIsDrawnFromTheCookie(t *testing.T) {
	e := newWriteEnv(t)
	get := func(cookie string) string {
		req := httptest.NewRequest("GET", "/p/"+e.slug+"/d/"+e.chap, nil)
		req.AddCookie(e.owner.cookie)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "scriobh_focus", Value: cookie})
		}
		rec := httptest.NewRecorder()
		e.s.Handler().ServeHTTP(rec, req)
		return rec.Body.String()
	}
	bodyTag := regexp.MustCompile(`<body class="[^"]*"`)
	if b := get(""); strings.Contains(bodyTag.FindString(b), "focus-mode") {
		t.Error("focus mode is on without being asked")
	}
	if b := get("1"); !strings.Contains(bodyTag.FindString(b), "focus-mode") {
		t.Errorf("focus mode is not drawn for the cookie: %s", bodyTag.FindString(b))
	}
	if b := get("yes"); strings.Contains(bodyTag.FindString(b), "focus-mode") {
		t.Error("an unknown focus cookie turned focus mode on")
	}
	html := get("")
	focus := regexp.MustCompile(`<button[^>]*id="focus-open"[^>]*>`).FindString(html)
	if focus == "" || !strings.Contains(focus, `aria-label="Focus"`) || !strings.Contains(focus, "hidden") {
		t.Errorf("the writing header has no hidden labelled Focus button (id focus-open): %q", focus)
	}
	leave := regexp.MustCompile(`<button[^>]*id="focus-leave"[^>]*>`).FindString(html)
	if leave == "" || !strings.Contains(leave, "Leave focus") {
		t.Errorf("the writing view has no Leave focus control (id focus-leave): %q", leave)
	}
}
