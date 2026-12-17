package server

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// Focus mode (UX-FIXES batch B, card 2): the cookie scriobh_focus=1 is drawn as the focus-mode class on the body before the page is
// painted, so going to another chapter stays in it; any other value is not. The bar has no Focus button since Instrument I2 (F-066);
// the Leave focus control is shown only in focus mode.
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
	// The page at rest is focus (Instrument I2, F-066): the bar has no Focus button; Alt+Shift+F, the palette and the menu reach it.
	if strings.Contains(html, `id="focus-open"`) {
		t.Error("the writing bar still has the Focus button (id focus-open)")
	}
	leave := regexp.MustCompile(`<button[^>]*id="focus-leave"[^>]*>`).FindString(html)
	if leave == "" || !strings.Contains(leave, "Leave focus") {
		t.Errorf("the writing view has no Leave focus control (id focus-leave): %q", leave)
	}
}
