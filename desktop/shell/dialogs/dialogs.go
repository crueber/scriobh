package dialogs

import (
	"path/filepath"
	"strings"

	"github.com/crueber/scriobh/desktop/shell/outside"
)

// Backend draws the dialogs. Each method blocks until the dialog is answered and is called only from the queue's
// goroutine, never from the main thread.
type Backend interface {
	// Info shows a message with one button.
	Info(title, body string)
	// Ask shows a question with two buttons, first being the one a stray Return presses, and returns the label of the
	// button the dialog reported, or "" when it reported none.
	Ask(title, body, first, second string) string
	// Save asks where a file named name should go, starting in dir ("" for the system's choice). False when cancelled.
	Save(dir, name string) (string, bool)
}

// Dialogs is the shell's dialogs: one queue, one backend, and in a development build the switch that answers them
// all without showing anything.
type Dialogs struct {
	queue   *Serial
	backend Backend
	note    func(string)
	// auto is the folder saves go to when nothing is shown (--auto-dialogs in a development build); "" shows them.
	auto string
	// onMain, when set, runs a function on the UI's main thread and waits for it. An answer given without showing
	// anything is noted there, so that it comes when a shown dialog would: after whatever the main thread was doing
	// when the dialog was asked for (a webview callback, typically) has returned. Without it the note is written from
	// the queue's goroutine at once, and races the caller.
	onMain func(func())
}

// New makes the dialogs. note writes a development note (it may do nothing).
func New(backend Backend, note func(string)) *Dialogs {
	if note == nil {
		note = func(string) {}
	}
	return &Dialogs{queue: NewSerial(func(r any) { note("a dialog's callback failed and was dropped") }), backend: backend, note: note}
}

// AnswerAutomatically is for development builds only (--auto-dialogs <dir>): no dialog is shown; a question is answered
// with its safe answer, a save goes to <dir>/<name>, and each is noted. It lets the smoke script drive the app with
// nobody at the keyboard. It must be called before the first dialog is asked for.
func (d *Dialogs) AnswerAutomatically(dir string) { d.auto = dir }

// OnMainThread gives the dialogs the UI's "run this on the main thread and wait". The app sets it once its UI exists.
func (d *Dialogs) OnMainThread(run func(func())) { d.onMain = run }

// autoNote notes an answer given without showing anything, on the main thread when there is one (see onMain).
func (d *Dialogs) autoNote(s string) {
	if d.onMain == nil {
		d.note(s)
		return
	}
	d.onMain(func() { d.note(s) })
}

// Automatic is whether dialogs are answered without being shown.
func (d *Dialogs) Automatic() bool { return d.auto != "" }

// Info says something; the person closes it.
func (d *Dialogs) Info(title, body string) { d.InfoThen(title, body, func() {}) }

// InfoThen says something and runs then when the person has dismissed it.
func (d *Dialogs) InfoThen(title, body string, then func()) {
	Run(d.queue, func() struct{} {
		if d.auto != "" {
			d.autoNote("dialog (not shown): " + title)
		} else {
			d.backend.Info(title, body)
		}
		return struct{}{}
	}, func(struct{}) { then() })
}

// ask puts a two-button question and hands the raw answer to then.
func (d *Dialogs) ask(title, body, first, second string, then func(outside.Answer)) {
	Run(d.queue, func() outside.Answer {
		if d.auto != "" {
			d.autoNote("question (not shown, answered Cancel, which is the safe answer): " + title + " " + clip(firstLine(body), 200))
			return outside.Answer{Kind: outside.Cancel}
		}
		label := d.backend.Ask(title, body, first, second)
		if label == "" {
			return outside.Answer{Kind: outside.Cancel}
		}
		return outside.Answer{Kind: outside.Custom, Label: label}
	}, then)
}

// Ask asks a question with two named buttons, yes being the first. then gets true only for yes.
func (d *Dialogs) Ask(title, body, yes, no string, then func(bool)) {
	d.ask(title, body, yes, no, func(a outside.Answer) { then(outside.IsYes(a, yes)) })
}

// AskSafeFirst asks a question whose first button, the one a stray Return presses, is the safe one. then gets true only
// when the other button was explicitly chosen, by its own label (outside.IsExplicitOther).
func (d *Dialogs) AskSafeFirst(title, body, safe, other string, then func(bool)) {
	d.ask(title, body, safe, other, func(a outside.Answer) { then(outside.IsExplicitOther(a, safe, other)) })
}

// AskSafeFirstLabel is AskSafeFirst for a caller that waits: it returns the label the dialog reported ("" for none),
// which the caller judges itself. It must not be called on the main thread.
func (d *Dialogs) AskSafeFirstLabel(title, body, safe, other string) string {
	done := make(chan string, 1)
	d.ask(title, body, safe, other, func(a outside.Answer) {
		if a.Kind == outside.Custom {
			done <- a.Label
			return
		}
		done <- ""
	})
	return <-done
}

// AskWait is Ask for a caller that waits for the answer. It must not be called on the main thread.
func (d *Dialogs) AskWait(title, body, yes, no string) bool {
	done := make(chan bool, 1)
	d.Ask(title, body, yes, no, func(y bool) { done <- y })
	return <-done
}

// InfoWait is Info for a caller that waits until it is closed. It must not be called on the main thread.
func (d *Dialogs) InfoWait(title, body string) {
	done := make(chan struct{})
	d.InfoThen(title, body, func() { close(done) })
	<-done
}

// AskToRestart is the question the shell asks when its server is not running (decision 6: a native question instead
// of an error page): Restart, the first button, or Quit. Nothing is shown in a development build that answers dialogs
// automatically, and nothing is answered either: the app stays as it is until the smoke script presses Restart or
// stops it.
func (d *Dialogs) AskToRestart(title, body string, then func(restart bool)) {
	Run(d.queue, func() string {
		if d.auto != "" {
			d.autoNote("error question (not shown, left open): " + title)
			return ""
		}
		return d.backend.Ask(title, body, "Restart", "Quit")
	}, func(label string) {
		switch label {
		case "Restart":
			then(true)
		case "Quit":
			then(false)
		}
	})
}

// Save asks where a download should go. then gets the place, or false when the person cancelled.
func (d *Dialogs) Save(dir, name string, then func(string, bool)) {
	type chosen struct {
		path string
		ok   bool
	}
	Run(d.queue, func() chosen {
		if d.auto != "" {
			d.autoNote("save dialog (not shown): " + name)
			return chosen{filepath.Join(d.auto, name), true}
		}
		p, ok := d.backend.Save(dir, name)
		return chosen{p, ok && p != ""}
	}, func(c chosen) { then(c.path, c.ok) })
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
