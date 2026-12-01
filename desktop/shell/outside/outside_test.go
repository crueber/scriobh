package outside

import (
	"strings"
	"testing"

	"github.com/crueber/scriobh/desktop/shell/nav"
)

// dialogs.rs only_the_explicit_label_of_the_other_button_is_consent.
func TestOnlyTheExplicitLabelOfTheOtherButtonIsConsent(t *testing.T) {
	safe, other := "Only When I Ask", "Check Automatically"
	if !IsExplicitOther(Answer{Custom, other}, safe, other) {
		t.Error("the other button's own label is consent")
	}
	for _, not := range []Answer{
		{Custom, safe},
		{Custom, ""},
		{Custom, "check automatically"},
		{Custom, "Check Automatically "},
		{Custom, "Ok"},
		{Kind: Cancel},
		{Kind: Ok},
		{Kind: Yes},
		{Kind: No},
	} {
		if IsExplicitOther(not, safe, other) {
			t.Errorf("%+v was taken for consent", not)
		}
	}
	// two buttons that carry one label cannot tell which was pressed
	if IsExplicitOther(Answer{Custom, "Same"}, "Same", "Same") {
		t.Error("one label on two buttons")
	}
}

// The rules of offer_outside in app.rs, which has no test of its own: web and mail addresses are offered, a mail
// address loses its attachments before it is shown, the question names the real host, and only a yes opens.
func TestOutsideAddressesAreOfferedCleanedAndOpenedOnlyOnAYes(t *testing.T) {
	parse := func(s string) *nav.URL {
		u, err := nav.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	q, ok := Prepare(parse("mailto:a@example.com?subject=s&attach=/etc/passwd"), 4321)
	if !ok || q.Title != "Write to this address in your mail app?" || q.URL.String() != "mailto:a@example.com?subject=s" {
		t.Fatalf("%+v %v", q, ok)
	}
	if !strings.Contains(q.Body, "at a@example.com.") || strings.Contains(q.Body, "attach") {
		t.Errorf("%q", q.Body)
	}
	q, ok = Prepare(parse("https://аpple.com/login"), 4321)
	if !ok || q.Title != "Open this link in your browser?" || !strings.Contains(q.Body, "at xn--") {
		t.Errorf("%+v", q)
	}
	if MayOpen(q, false) || !MayOpen(q, true) {
		t.Error("only a yes opens")
	}
	for _, s := range []string{"file:///etc/passwd", "javascript:alert(1)", "http://127.0.0.1:4321/", "mailto:", "ftp://x/y"} {
		if _, ok := Prepare(parse(s), 4321); ok {
			t.Errorf("%s was offered", s)
		}
	}
	if IsYes(Answer{Custom, "Cancel"}, "Open") || !IsYes(Answer{Custom, "Open"}, "Open") || !IsYes(Answer{Kind: Ok}, "Open") || IsYes(Answer{Kind: Cancel}, "Open") {
		t.Error("is_yes")
	}
	var a Asking
	if !a.Start() || a.Start() {
		t.Error("one question at a time")
	}
	a.Done()
	if !a.Start() {
		t.Error("a new question after the answer")
	}
}

// The start address of the server's browser sign-in is offered only on the port the server names, before the question
// and again after a yes; nothing else on this computer is. The browser is a stub here: nothing is opened.
func TestOnlyTheServersSignInStartAddressIsOfferedAndOnlyWhileItIsOpen(t *testing.T) {
	parse := func(s string) *nav.URL {
		u, err := nav.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	const app = 4321
	start := parse("http://127.0.0.1:50123/desktop/signin/start?ticket=abc")
	q, ok := PrepareSignIn(start, app, 50123)
	if !ok || q.URL.String() != start.String() || !strings.Contains(q.Body, "http://127.0.0.1:50123/desktop/signin/start\n") || strings.Contains(q.Body, "ticket") || q.Yes != "Open" {
		t.Fatalf("%+v %v", q, ok)
	}
	if _, ok := PrepareSignIn(start, app, 50124); ok {
		t.Error("offered on a port the server did not name")
	}
	if _, ok := PrepareSignIn(start, app, 0); ok {
		t.Error("offered with no listener")
	}
	// Prepare (the ordinary outside question) never offers it, nor any other loopback address.
	for _, s := range []string{start.String(), "http://127.0.0.1:50123/", "http://localhost:50123/", "http://[::1]:50123/"} {
		if _, ok := Prepare(parse(s), app); ok {
			t.Errorf("%s was offered as an ordinary outside link", s)
		}
	}
	if MayOpenSignIn(q, false, app, 50123) || !MayOpenSignIn(q, true, app, 50123) || MayOpenSignIn(q, true, app, 0) || MayOpenSignIn(q, true, app, 50124) {
		t.Error("only a yes, and only while the same listener is open, opens")
	}

	type run struct {
		ports  []int // what the server says, in turn
		answer bool
	}
	try := func(addr string, r run) (opened []string, asked int) {
		i := 0
		portNow := func() int {
			p := r.ports[min(i, len(r.ports)-1)]
			i++
			return p
		}
		OfferSignIn(parse(addr), func() int { return app }, portNow,
			func(Question) bool { asked++; return r.answer },
			func(u string) error { opened = append(opened, u); return nil })
		return opened, asked
	}
	if opened, asked := try(start.String(), run{[]int{50123, 50123}, true}); asked != 1 || len(opened) != 1 || opened[0] != start.String() {
		t.Errorf("a yes for the open listener: asked %d, opened %v", asked, opened)
	}
	if opened, _ := try(start.String(), run{[]int{50123, 50123}, false}); len(opened) != 0 {
		t.Error("a no opened the browser")
	}
	if opened, asked := try(start.String(), run{[]int{0}, true}); asked != 0 || len(opened) != 0 {
		t.Error("asked with no listener open")
	}
	if opened, asked := try(start.String(), run{[]int{50123, 0}, true}); asked != 1 || len(opened) != 0 {
		t.Error("opened after the listener closed while the question was up")
	}
	if opened, asked := try(start.String(), run{[]int{50123, 50999}, true}); asked != 1 || len(opened) != 0 {
		t.Error("opened after the server named another port")
	}
	for _, other := range []string{"http://127.0.0.1:50123/auth/oidc/callback?code=x&state=y", "http://127.0.0.1:50124/desktop/signin/start?ticket=abc", "http://localhost:50123/desktop/signin/start?ticket=abc"} {
		if opened, asked := try(other, run{[]int{50123}, true}); asked != 0 || len(opened) != 0 {
			t.Errorf("%s was offered", other)
		}
	}
}
