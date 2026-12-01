// Package outside holds the rules for offering an outside address to the system: what is asked, what is opened,
// and which answers count. http, https and mailto addresses are offered, one question at a time; a mailto address
// loses the parameters that ask a mail program to attach a file; everything else is dropped. The dialog itself and
// its queue belong to the window.
//
// A port of offer_outside in desktop/src-tauri/src/app.rs and the answer rules of dialogs.rs.
package outside

import (
	"strings"
	"sync/atomic"

	"github.com/crueber/scriobh/desktop/shell/nav"
)

// Question is what the person is asked about an outside address, and what is opened if they say yes.
type Question struct {
	Title string
	Body  string
	Yes   string
	No    string
	// URL is the address as shown in the question; it is the one that is opened.
	URL *nav.URL
}

// Prepare builds the question for an address the app's webview, on port, refused, or false when the address is not
// one to offer. What the question shows is what is opened: a mail link loses the parts that ask a mail app to
// attach a file.
func Prepare(u *nav.URL, port int) (Question, bool) {
	if nav.Decide(u, port) != nav.OfferExternal {
		return Question{}, false
	}
	clean := nav.WithoutMailAttachments(u)
	title := "Open this link in your browser?"
	if clean.Scheme == "mailto" {
		title = "Write to this address in your mail app?"
	}
	body := nav.Display(clean) + "\n\nIt opens outside " + nav.AppName + ", at " + nav.DisplayHost(clean) + "."
	return Question{Title: title, Body: body, Yes: "Open", No: "Cancel", URL: clean}, true
}

// MayOpen is asked again after the answer, of the address that is about to be opened: only a yes, and only an
// address that is still one to offer (asked with port 0, as app.rs does: no port is the app's then).
func MayOpen(q Question, yes bool) bool {
	return yes && q.URL != nil && nav.Decide(q.URL, 0) == nav.OfferExternal
}

// PrepareSignIn builds the question for the start address of the server's browser sign-in, or false when the address
// is not that (nav.IsSignInStart): signInPort is the port the server says its sign-in listener has now. It is the one
// address on this computer, apart from the app, that the system browser is offered.
func PrepareSignIn(u *nav.URL, appPort, signInPort int) (Question, bool) {
	if !nav.IsSignInStart(u, appPort, signInPort) {
		return Question{}, false
	}
	// The question names the address without its ticket, which is no business of a log or a screenshot.
	shown := nav.Display(u)
	if i := strings.IndexByte(shown, '?'); i >= 0 {
		shown = shown[:i]
	}
	body := shown + "\n\nYour browser opens " + nav.AppName + "'s own sign-in address on this computer, which goes on to your identity provider. When you have signed in there, come back to " + nav.AppName + "."
	return Question{Title: "Sign in with your browser?", Body: body, Yes: "Open", No: "Cancel", URL: u}, true
}

// MayOpenSignIn is asked again after the answer: only a yes, and only while the server still names the same port for
// its listener (signInPortNow, asked again).
func MayOpenSignIn(q Question, yes bool, appPort, signInPortNow int) bool {
	return yes && q.URL != nil && nav.IsSignInStart(q.URL, appPort, signInPortNow)
}

// OfferSignIn puts the question for a sign-in start address and opens the system browser on a yes. portNow asks the
// server which port its sign-in listener has (0 for none), before the question and again after a yes; ask puts the
// question and waits for the answer; open hands the address to the system browser. It reports whether the browser was
// asked to open. It blocks: the app runs it off the main thread.
func OfferSignIn(u *nav.URL, appPort func() int, portNow func() int, ask func(Question) bool, open func(string) error) bool {
	q, ok := PrepareSignIn(u, appPort(), portNow())
	if !ok {
		return false
	}
	if !MayOpenSignIn(q, ask(q), appPort(), portNow()) {
		return false
	}
	return open(q.URL.String()) == nil
}

// Asking lets one question about an outside address be on screen at a time: a page that fires a hundred gets one.
type Asking struct{ on atomic.Bool }

// Start reports whether this request may ask; false while another question is on screen.
func (a *Asking) Start() bool { return !a.on.Swap(true) }

// Done is called when the question has been answered.
func (a *Asking) Done() { a.on.Store(false) }

// AnswerKind is how a dialog reported its answer, in the terms rfd uses: the label of a named button, or one of the
// platform's own results.
type AnswerKind int

const (
	Custom AnswerKind = iota
	Ok
	Cancel
	Yes
	No
)

// Answer is a dialog's raw answer.
type Answer struct {
	Kind AnswerKind
	// Label is the button's label for Custom.
	Label string
}

// IsYes is whether a two-button answer means the first button (dialogs.rs is_yes).
func IsYes(a Answer, yes string) bool {
	switch a.Kind {
	case Custom:
		return a.Label == yes
	case Ok, Yes:
		return true
	}
	return false
}

// IsExplicitOther is whether an answer is an explicit choice of the OTHER button: the dialog said, by that button's
// own label, that it was pressed. Nothing else is: not the safe button's label, not Cancel, Ok, Yes, No, an empty or
// differently written label, whatever a backend reports for a window that was closed. So a dialog backend can only
// turn a question into consent by naming the label of the button that asks for it.
func IsExplicitOther(a Answer, safe, other string) bool {
	return other != safe && a.Kind == Custom && a.Label == other
}
