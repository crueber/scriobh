package dialogs

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crueber/scriobh/desktop/shell/outside"
)

// fakeDialog stands in for a dialog: open and close are noted around a pause, and the answer is the dialog's number.
func fakeDialog(n int, events *[]string, mu *sync.Mutex, openNow, most *atomic.Int32) func() int {
	return func() int {
		now := openNow.Add(1)
		for {
			m := most.Load()
			if now <= m || most.CompareAndSwap(m, now) {
				break
			}
		}
		mu.Lock()
		*events = append(*events, fmt.Sprintf("open %d", n))
		mu.Unlock()
		// Later requests are shorter, so any overlap or reordering would show.
		time.Sleep(time.Duration(40-8*n) * time.Millisecond)
		mu.Lock()
		*events = append(*events, fmt.Sprintf("close %d", n))
		mu.Unlock()
		openNow.Add(-1)
		return n
	}
}

func recv[T any](t *testing.T, c chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("no answer within 10 s")
	}
	var zero T
	return zero
}

// dialogs.rs dialogs_run_one_at_a_time_in_request_order
func TestDialogsRunOneAtATimeInRequestOrder(t *testing.T) {
	q := NewSerial(nil)
	var mu sync.Mutex
	var events []string
	var openNow, most atomic.Int32
	done := make(chan int, 4)
	for n := range 4 {
		Run(q, fakeDialog(n, &events, &mu, &openNow, &most), func(answer int) {
			mu.Lock()
			events = append(events, fmt.Sprintf("then %d", answer))
			mu.Unlock()
			done <- answer
		})
	}
	var answers []int
	for range 4 {
		answers = append(answers, recv(t, done))
	}
	if fmt.Sprint(answers) != "[0 1 2 3]" {
		t.Fatalf("answers %v", answers)
	}
	if most.Load() != 1 {
		t.Fatalf("%d dialogs were open at once", most.Load())
	}
	var want []string
	for n := range 4 {
		want = append(want, fmt.Sprintf("open %d", n), fmt.Sprintf("close %d", n), fmt.Sprintf("then %d", n))
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(events, ",") != strings.Join(want, ",") {
		t.Fatalf("events\n got %v\nwant %v", events, want)
	}
}

// dialogs.rs a_callback_that_panics_does_not_stop_the_queue
func TestACallbackThatPanicsDoesNotStopTheQueue(t *testing.T) {
	var recovered atomic.Int32
	q := NewSerial(func(any) { recovered.Add(1) })
	done := make(chan int, 1)
	Run(q, func() int { return 1 }, func(int) { panic("a callback went wrong") })
	Run(q, func() int { return 2 }, func(n int) { done <- n })
	if got := recv(t, done); got != 2 {
		t.Fatalf("got %d", got)
	}
	if recovered.Load() != 1 {
		t.Fatalf("the panic was seen %d times", recovered.Load())
	}
}

// dialogs.rs a_callback_may_ask_for_another_dialog
func TestACallbackMayAskForAnotherDialog(t *testing.T) {
	q := NewSerial(nil)
	done := make(chan int, 1)
	Run(q, func() int { return 1 }, func(int) {
		Run(q, func() int { return 2 }, func(n int) { done <- n })
	})
	if got := recv(t, done); got != 2 {
		t.Fatalf("got %d", got)
	}
}

// A request returns at once, whatever is on screen: the caller (a webview callback) never waits for a person.
func TestARequestNeverWaitsForTheDialogBeforeIt(t *testing.T) {
	q := NewSerial(nil)
	release := make(chan struct{})
	Run(q, func() int { <-release; return 1 }, func(int) {})
	returned := make(chan struct{})
	go func() {
		Run(q, func() int { return 2 }, func(int) {})
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("a request waited for the dialog before it")
	}
	close(release)
}

type fakeBackend struct {
	mu     sync.Mutex
	asked  []string
	answer string
	saveTo string
}

func (f *fakeBackend) Info(title, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, "info "+title)
}

func (f *fakeBackend) Ask(title, body, first, second string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, "ask "+title+" ["+first+"|"+second+"]")
	return f.answer
}

func (f *fakeBackend) Save(dir, name string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, "save "+name)
	return f.saveTo, f.saveTo != ""
}

func TestOnlyTheLabelOfTheButtonThatAsksIsAYes(t *testing.T) {
	b := &fakeBackend{}
	d := New(b, nil)
	for _, c := range []struct {
		answer string
		want   bool
	}{{"Open", true}, {"Cancel", false}, {"", false}, {"open", false}} {
		b.answer = c.answer
		if got := d.AskWait("Open this link in your browser?", "x", "Open", "Cancel"); got != c.want {
			t.Errorf("answer %q gave %v", c.answer, got)
		}
	}
	// The safe-first question takes only the other button's own label.
	for _, c := range []struct {
		answer string
		want   bool
	}{{"Check Automatically", true}, {"Only When I Ask", false}, {"", false}, {"Check Automatically ", false}} {
		b.answer = c.answer
		got := make(chan bool, 1)
		d.AskSafeFirst("q", "b", "Only When I Ask", "Check Automatically", func(y bool) { got <- y })
		if v := recv(t, got); v != c.want {
			t.Errorf("safe-first answer %q gave %v", c.answer, v)
		}
	}
	b.answer = "Quit"
	if l := d.AskSafeFirstLabel("q", "b", "Keep Writing", "Update Anyway"); l != "Quit" {
		t.Errorf("label %q", l)
	}
}

func TestTheErrorQuestionRestartsOrQuitsOnlyByItsButtons(t *testing.T) {
	b := &fakeBackend{}
	d := New(b, nil)
	for _, c := range []struct {
		answer string
		want   string
	}{{"Restart", "restart"}, {"Quit", "quit"}, {"", "none"}} {
		b.answer = c.answer
		got := make(chan string, 1)
		d.AskToRestart("Scríobh has stopped", "x", func(restart bool) {
			if restart {
				got <- "restart"
			} else {
				got <- "quit"
			}
		})
		// A question nobody answered calls nothing back; a marker job behind it shows the queue moved on.
		Run(d.queue, func() int { return 0 }, func(int) { got <- "none" })
		if v := recv(t, got); v != c.want {
			t.Errorf("answer %q gave %s", c.answer, v)
		}
	}
	if !strings.Contains(strings.Join(b.asked, ","), "ask Scríobh has stopped [Restart|Quit]") {
		t.Fatalf("asked %v", b.asked)
	}
}

func TestADevelopmentBuildAnswersEveryDialogSafelyAndShowsNone(t *testing.T) {
	b := &fakeBackend{answer: "Open", saveTo: "/should/not/be/used"}
	var mu sync.Mutex
	var notes []string
	d := New(b, func(s string) { mu.Lock(); notes = append(notes, s); mu.Unlock() })
	dir := t.TempDir()
	d.AnswerAutomatically(dir)
	if d.AskWait("Open this link in your browser?", "https://example.com/x\n\nIt opens outside.", "Open", "Cancel") {
		t.Fatal("an automatic answer was a yes")
	}
	d.InfoWait("Scríobh is already running", "x")
	saved := make(chan string, 1)
	d.Save("", "An Leabhar.epub", func(p string, ok bool) {
		if ok {
			saved <- p
		} else {
			saved <- ""
		}
	})
	if p := recv(t, saved); p != filepath.Join(dir, "An Leabhar.epub") {
		t.Fatalf("saved to %q", p)
	}
	restarted := make(chan bool, 1)
	d.AskToRestart("Scríobh could not start", "x", func(r bool) { restarted <- r })
	d.InfoWait("marker", "")
	select {
	case <-restarted:
		t.Fatal("the error question was answered automatically")
	default:
	}
	if len(b.asked) != 0 {
		t.Fatalf("the backend was asked: %v", b.asked)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{
		"question (not shown, answered Cancel, which is the safe answer): Open this link in your browser? https://example.com/x",
		"dialog (not shown): Scríobh is already running",
		"save dialog (not shown): An Leabhar.epub",
		"error question (not shown, left open): Scríobh could not start",
		"dialog (not shown): marker",
	}
	if strings.Join(notes, "\n") != strings.Join(want, "\n") {
		t.Fatalf("notes\n%s", strings.Join(notes, "\n"))
	}
}

// app.rs the_error_address_carries_text_only. There is no address any more (decision 6): what replaces it is that the
// question's text carries the server's last lines as plain text only, cut from the front, with no control character
// but the line break and nothing that reorders or hides text.
func TestTheErrorQuestionCarriesPlainTextOnly(t *testing.T) {
	hostile := "<script>alert(1)</script>&kind=x#y\n\"'%é\x1b[31mred\x07‮gnp.exe​\r\n\tindent"
	title, body := ErrorQuestion("start", hostile)
	if title != "Scríobh could not start" {
		t.Fatal(title)
	}
	for _, c := range body {
		if c != '\n' && (c < 0x20 || (c >= 0x7f && c <= 0x9f)) {
			t.Fatalf("a control character %U in %q", c, body)
		}
		if c == 0x202E || c == 0x200B {
			t.Fatalf("a character that reorders or hides text in %q", body)
		}
	}
	if !strings.Contains(body, "<script>alert(1)</script>&kind=x#y") || !strings.Contains(body, "gnp.exe") {
		t.Fatalf("the text itself is not kept: %q", body)
	}
	// Cut from the front, on a character boundary, to a few lines.
	long := strings.Repeat("é line\n", 3000) + "the end"
	tail := PlainTail(long)
	if !strings.HasSuffix(tail, "the end") || strings.Count(tail, "\n") >= maxTailLines {
		t.Fatalf("%d lines, ends %q", strings.Count(tail, "\n")+1, tail[len(tail)-10:])
	}
	if one := PlainTail(strings.Repeat("x", 5000)); len([]rune(one)) > maxLineRunes+1 {
		t.Fatalf("a line of %d runes", len([]rune(one)))
	}
	// No tail: the explanation alone.
	if _, b := ErrorQuestion("stopped", " \n\x07 "); strings.Contains(b, "said last") {
		t.Fatalf("%q", b)
	}
	// An unknown kind is told "could not start", never nothing.
	if title, _ := ErrorQuestion("no-such-kind", ""); title != "Scríobh could not start" {
		t.Fatal(title)
	}
	// The data folder's path is named as the folder, not as something the server said.
	if _, b := ErrorQuestion("datafolder", "/Users/x/Library/Application Support/Scriobh"); !strings.Contains(b, "The folder:\n/Users/x/") {
		t.Fatalf("%q", b)
	}
}

// app.rs only_the_shells_own_origin_counts_as_its_page, and lockdown.rs
// every_error_kind_the_shell_asks_for_is_in_the_error_page. The Tauri shell had a page of its own, which a link could
// only reach on its own origin; the Go shell has none, so what is left of both is this: every kind the app asks the
// question for has its own words, the words are the ones desktop/ui/error.js has, and no kind is left without them.
func TestEveryErrorKindTheShellAsksForHasItsWords(t *testing.T) {
	src, err := os.ReadDir("../app")
	if err != nil {
		t.Fatal(err)
	}
	kindRe := regexp.MustCompile(`\.fail\("([a-z]+)"`)
	refusal := regexp.MustCompile(`return "([a-z]+)", `)
	kinds := map[string]bool{"stopped": true}
	for _, e := range src {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join("../app", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range kindRe.FindAllStringSubmatch(string(b), -1) {
			kinds[m[1]] = true
		}
	}
	lb, err := os.ReadFile("../launch/launch.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range refusal.FindAllStringSubmatch(string(lb), -1) {
		kinds[m[1]] = true
	}
	var list []string
	for k := range kinds {
		list = append(list, k)
	}
	sort.Strings(list)
	if !kinds["notserver"] || !kinds["timeout"] || !kinds["keychain"] || !kinds["datafolder"] || len(kinds) < 7 {
		t.Fatalf("the kinds found in the app are %v", list)
	}
	js, err := os.ReadFile("../../ui/error.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range list {
		if !HasErrorWords(k) {
			t.Errorf("the error question has no words for the kind %q", k)
			continue
		}
		w := errorWords[k]
		if !strings.Contains(string(js), "    "+k+": [\""+w[0]+"\", \""+w[1]+"\"") {
			t.Errorf("the words for %q are not error.js's", k)
		}
	}
	for _, k := range ErrorKinds() {
		if !kinds[k] {
			t.Errorf("the question has words for %q, which the app never asks", k)
		}
	}
}

// TestAnAutomaticAnswerIsNotedOnTheMainThread: with OnMainThread set, the note of an answer given without showing
// anything is written through it, as a shown dialog is put up on the main thread; the app relies on this for the
// smoke's order check (a refusal noted inside a webview callback comes before the question it offers).
func TestAnAutomaticAnswerIsNotedOnTheMainThread(t *testing.T) {
	var notes []string
	var mu sync.Mutex
	d := New(nil, func(s string) { mu.Lock(); notes = append(notes, s); mu.Unlock() })
	d.AnswerAutomatically(t.TempDir())
	main := make(chan func())
	d.OnMainThread(func(f func()) { done := make(chan struct{}); main <- func() { f(); close(done) }; <-done })
	answered := make(chan struct{})
	d.ask("Open this link in your browser?", "https://example.com/x", "Open", "Cancel", func(outside.Answer) { close(answered) })
	f := <-main // the note waits for the "main thread"
	mu.Lock()
	before := len(notes)
	mu.Unlock()
	if before != 0 {
		t.Fatalf("noted before the main thread ran it: %q", notes)
	}
	f()
	<-answered
	mu.Lock()
	defer mu.Unlock()
	if len(notes) != 1 || !strings.HasPrefix(notes[0], "question (not shown") {
		t.Errorf("notes: %q", notes)
	}
}
