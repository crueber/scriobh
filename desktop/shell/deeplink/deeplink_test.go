package deeplink

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/crueber/scriobh/desktop/shell/filename"
)

func TestTheListedRoutesParse(t *testing.T) {
	ok := [][2]string{
		{"scriobh://open", "/"},
		{"scriobh://open/", "/"},
		{"scriobh://open/import", "/import"},
		{"scriobh://open/settings", "/settings"},
		{"scriobh://open/p/an-leabhar-mor", "/p/an-leabhar-mor"},
		{"scriobh://open/p/b/d/doc_01JABCDEFGHJKMNPQRSTVWXYZ0", "/p/b/d/doc_01JABCDEFGHJKMNPQRSTVWXYZ0"},
		{"SCRIOBH://OPEN/import", "/import"},
		{"Scriobh://Open/p/book", "/p/book"},
	}
	for _, c := range ok {
		if got, parsed := ParseDeepLink(c[0]); !parsed || got != c[1] {
			t.Errorf("%s gave %q, %v", c[0], got, parsed)
		}
	}
}

func TestHostileAndMalformedLinksNameNothing(t *testing.T) {
	long := "scriobh://open/p/" + strings.Repeat("a", MaxLinkLen)
	bad := []string{
		"scriobh://open/../../x",
		"scriobh://open/p/../settings",
		"scriobh://open/p/book/../../settings",
		"scriobh://open/p/book/d/..",
		"scriobh://open/%2e%2e/%2e%2e/x",
		"scriobh://open/p%2Fbook",
		"scriobh://open/p/book%2Fd%2Fx",
		"scriobh://open/p/book/d/doc%00",
		"scriobh://open//import",
		"scriobh://open/import/",
		"scriobh://open/import?next=https://example.com",
		"scriobh://open/import#x",
		"scriobh://open/settings/ai",
		"scriobh://open/auth/logout",
		"scriobh://open/desktop/start?t=x",
		"scriobh://open/api/v1/projects",
		"scriobh://open/p/",
		"scriobh://open/p//d/x",
		"scriobh://open/p/-book",
		"scriobh://open/p/book-",
		"scriobh://open/p/Book",
		"scriobh://open/p/bo ok",
		"scriobh://open/p/book/d/",
		"scriobh://open/p/book/d/a/b",
		"scriobh://open/p/book/x/doc_1",
		"scriobh://open/p/book/d/doc-1",
		`scriobh://open\import`,
		`scriobh://open/p\book`,
		"scriobh://open/import\n",
		"scriobh://open/import\r\nHost: x",
		"scriobh://open/im\tport",
		"scriobh://open/import\u0000",
		"scriobh://open/p/b\u202Eook",
		"scriobh://open/p/leabhar-mór",
		"scriobh://opener/import",
		"scriobh://open.example.com/import",
		"scriobh://user@open/import",
		"scriobh://open:80/import",
		"scriobh:/open/import",
		"scriobh:open/import",
		"scriobh:///import",
		"scriobh://127.0.0.1/import",
		"scriobh://import",
		"javascript:alert(1)",
		"javascript://open/import",
		"file:///etc/passwd",
		"http://127.0.0.1:1/import",
		"https://example.com/scriobh://open/import",
		" scriobh://open/import",
		"scriobh://open/import ",
		"",
		long,
	}
	for _, raw := range bad {
		if got, ok := ParseDeepLink(raw); ok {
			t.Errorf("%q named %q", raw, got)
		}
	}
}

func TestAParsedRouteIsAlwaysOneOfTheShapes(t *testing.T) {
	// Whatever parses can be appended to the origin as it stands.
	for _, raw := range []string{"scriobh://open/p/a-b-c/d/doc_9", "scriobh://open/p/x", "scriobh://open"} {
		p, ok := ParseDeepLink(raw)
		if !ok {
			t.Fatalf("%s did not parse", raw)
		}
		if !strings.HasPrefix(p, "/") || strings.Contains(p, "//") || strings.Contains(p, "..") {
			t.Errorf("%s gave %q", raw, p)
		}
		for i := 0; i < len(p); i++ {
			c := p[i]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '/' || c == '-' || c == '_') {
				t.Errorf("%s gave %q", raw, p)
			}
		}
	}
}

func TestArgumentsAreClassifiedByShapeAlone(t *testing.T) {
	want := []struct {
		arg  string
		open Open
	}{
		{"scriobh://open/import", Open{Route, "/import"}},
		{"scriobh://open/../x", Open{Kind: BadLink}},
		{"SCRIOBH:whatever", Open{Kind: BadLink}},
		{"/Users/a/Books/An Leabhar.epub", Open{ImportNotice, "An Leabhar.epub"}},
		{"notes.MD", Open{ImportNotice, "notes.MD"}},
		{`C:\Users\a\draft.markdown`, Open{ImportNotice, "draft.markdown"}},
		{"file:///Users/a/My%20Book.epub", Open{ImportNotice, "My Book.epub"}},
	}
	for _, w := range want {
		if got := Classify(w.arg); got != w.open {
			t.Errorf("%q gave %+v, want %+v", w.arg, got, w.open)
		}
	}
	for _, ignored := range []string{
		"--flag",
		"-psn_0_12345",
		"/Users/a/photo.png",
		"/etc/passwd",
		".md",
		"https://example.com/book.epub",
		"javascript:alert(1)//.md",
		"ftp://x/y.md",
		"éé.txt",
		"ééééééé",
		"",
	} {
		if got := Classify(ignored); got.Kind != Ignore {
			t.Errorf("%q gave %+v", ignored, got)
		}
	}
}

func TestAFileNameShownInANoticeIsSanitisedAndShort(t *testing.T) {
	got := Classify("/tmp/evil\u202Ebupe\u0007.md")
	if got.Kind != ImportNotice {
		t.Fatalf("%+v", got)
	}
	for _, c := range got.Text {
		if filename.IsControl(c) || c == '\u202E' {
			t.Errorf("%q", got.Text)
		}
	}
	got = Classify("/tmp/" + strings.Repeat("x", 140) + ".epub")
	if got.Kind != ImportNotice {
		t.Fatalf("%+v", got)
	}
	if n := utf8.RuneCountInString(got.Text); n > 80 {
		t.Errorf("%d characters", n)
	}
}

func TestTheFirstMeaningfulArgumentWins(t *testing.T) {
	if got := FirstOpen([]string{"--x", "a.txt", "scriobh://open/settings", "b.md"}); got != (Open{Route, "/settings"}) {
		t.Errorf("%+v", got)
	}
	if got := FirstOpen(nil); got.Kind != Ignore {
		t.Errorf("%+v", got)
	}
	if got := FirstOpen([]string{"--data-dir", "/tmp/x"}); got.Kind != Ignore {
		t.Errorf("%+v", got)
	}
}

// tests/review_args.rs: a launch argument that is not valid UTF-8 must not stop the app (a file handed over by the
// system can be named anything on Linux). The Rust test runs the shell; the shell's part is TextArgs and FirstOpen,
// asked here with the same argument. The whole-process check comes with the window (W2).
func TestALaunchArgumentThatIsNotUTF8DoesNotPanic(t *testing.T) {
	args := []string{"--data-dir", "/tmp/x/data", "--sidecar", "/nonexistent/scriobh", "--auto-dialogs", "/tmp/x", "/tmp/caf\xe9.md"}
	text, dropped := TextArgs(args)
	if dropped != 1 || len(text) != len(args)-1 {
		t.Fatalf("kept %q, dropped %d", text, dropped)
	}
	for _, a := range text {
		if strings.Contains(a, "caf") {
			t.Errorf("the argument that is not text was kept: %q", a)
		}
	}
	if got := FirstOpen(text); got.Kind != Ignore {
		t.Errorf("%+v", got)
	}
	// Asked directly, the classifier does not fail on it either.
	if got := Classify("/tmp/caf\xe9.md"); got.Kind != ImportNotice || !utf8.ValidString(got.Text) {
		t.Errorf("%+v", got)
	}
}
