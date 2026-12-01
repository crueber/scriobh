package nav

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func u(t *testing.T, s string) *URL {
	t.Helper()
	p, err := Parse(s)
	if err != nil {
		t.Fatalf("%q does not parse: %v", s, err)
	}
	return p
}

func TestAMailLinkLosesTheParametersThatAttachFiles(t *testing.T) {
	clean := func(s string) string { return WithoutMailAttachments(u(t, s)).String() }
	for _, c := range [][2]string{
		{"mailto:a@example.com", "mailto:a@example.com"},
		{"mailto:a@example.com?subject=Hi%20there&body=x", "mailto:a@example.com?subject=Hi%20there&body=x"},
		{"mailto:a@example.com?attach=/etc/passwd", "mailto:a@example.com"},
		{"mailto:a@example.com?subject=s&attachment=~/.ssh/id_rsa&body=b", "mailto:a@example.com?subject=s&body=b"},
		{"mailto:a@example.com?ATTACH=x&Attachment=y&subject=s", "mailto:a@example.com?subject=s"},
		{"mailto:a@example.com?att%61ch=x&%41ttachment%3d=y", "mailto:a@example.com"},
		// Only the parameter's name is looked at, not text that merely contains it.
		{"mailto:a@example.com?subject=attach=me", "mailto:a@example.com?subject=attach=me"},
		{"mailto:a@example.com?attachments=1", "mailto:a@example.com?attachments=1"},
		{"https://example.com/?attach=1", "https://example.com/?attach=1"},
	} {
		if got := clean(c[0]); got != c[1] {
			t.Errorf("%s gave %s, want %s", c[0], got, c[1])
		}
	}
	// Still an offerable mail address after the cleaning.
	if d := Decide(WithoutMailAttachments(u(t, "mailto:a@example.com?attach=x")), 4321); d != OfferExternal {
		t.Errorf("%v", d)
	}
}

func TestTheAppOriginIs127001Only(t *testing.T) {
	for _, s := range []string{
		"http://127.0.0.1:4321/",
		"http://127.0.0.1:4321/p/book/d/doc_01J?x=1#frag",
		"http://127.0.0.1:4321/desktop/start?t=abc",
	} {
		if d := Decide(u(t, s), 4321); d != Allow {
			t.Errorf("%s: %v", s, d)
		}
	}
}

func TestAnotherPortHostOrSchemeIsNotTheApp(t *testing.T) {
	for _, s := range []string{
		"http://127.0.0.1:4322/",
		"http://127.0.0.1/",
		"https://127.0.0.1:4321/",
		"http://127.0.0.2:4321/",
		"http://[::1]:4321/",
		"http://0.0.0.0:4321/",
		"http://127.0.0.1.example.com:4321/",
		"http://localhost.example.com:4321/",
		// Review: the Go side answers localhost with 421 and the contract copy says it is never the app (localhost
		// may resolve to ::1, where the server does not listen, and something else may).
		"http://localhost:4321/",
		"http://localhost:4321/import",
		"http://LOCALHOST:4321/",
		"http://localhost./",
		"http://example.com:4321/",
		"http://user@127.0.0.1:4321/",
		"http://user:pw@127.0.0.1:4321/",
		"http://127.0.0.1:4321@example.com/",
		"http://2130706433:4322/",
	} {
		if d := Decide(u(t, s), 4321); d == Allow {
			t.Errorf("%s was taken for the app", s)
		}
	}
	// Port 80 is only the app when the app is on port 80.
	if d := Decide(u(t, "http://127.0.0.1/"), 80); d != Allow {
		t.Errorf("port 80: %v", d)
	}
}

func TestTheURLParserNormalisesOddLoopbackSpellingsToTheSameHost(t *testing.T) {
	// These are the same address after parsing, so they are the app; what matters is that nothing else is.
	if !IsAppURL(u(t, "http://0x7f.1:4321/"), 4321) {
		t.Error("0x7f.1")
	}
	if !IsAppURL(u(t, "http://2130706433:4321/"), 4321) {
		t.Error("2130706433")
	}
}

func TestWebAndMailLinksAreOfferedAndNeverLoaded(t *testing.T) {
	for _, s := range []string{
		"https://example.com/a?b#c",
		"http://example.com/",
		"mailto:someone@example.com",
		"https://xn--fsq.example/",
	} {
		if d := Decide(u(t, s), 4321); d != OfferExternal {
			t.Errorf("%s: %v", s, d)
		}
	}
}

func TestEverythingElseIsDropped(t *testing.T) {
	for _, s := range []string{
		"file:///etc/passwd",
		"file://localhost/etc/passwd",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"blob:http://127.0.0.1:4321/0b1c",
		"about:blank",
		"tauri://localhost/error.html",
		"ipc://localhost/x",
		"scriobh://open/import",
		"ftp://example.com/x",
		"ssh://example.com",
		"smb://server/share",
		"vbscript:x",
		"x-apple.systempreferences:com.apple.preference.security",
		"tel:+1",
		"sms:+1",
		"mailto:",
		"https://user:pw@example.com/",
		"https://user@example.com/",
	} {
		if d := Decide(u(t, s), 4321); d != Block {
			t.Errorf("%s: %v", s, d)
		}
	}
	long := "https://example.com/" + strings.Repeat("a", MaxExternalLen)
	if d := Decide(u(t, long), 4321); d != Block {
		t.Errorf("long: %v", d)
	}
}

func TestDownloadsComeOnlyFromTheAppOrItsOwnBlobs(t *testing.T) {
	if !IsAppDownload(u(t, "http://127.0.0.1:4321/p/b/editions/1/download"), 4321) {
		t.Error("the app's own download")
	}
	if !IsAppDownload(u(t, "blob:http://127.0.0.1:4321/5f0c-11"), 4321) {
		t.Error("the app's own blob")
	}
	for _, s := range []string{
		"https://example.com/x.dmg",
		"blob:https://example.com/5f0c",
		"blob:http://127.0.0.1:9/5f0c",
		"blob:http://localhost:4321/5f0c-11",
		"blob:null/5f0c",
		"data:application/octet-stream;base64,AAAA",
		"file:///etc/passwd",
	} {
		if IsAppDownload(u(t, s), 4321) {
			t.Errorf("%s was accepted", s)
		}
	}
}

func TestTheQuestionShowsTheRealHost(t *testing.T) {
	// An international name is shown in its encoded form, which cannot imitate another.
	idn := u(t, "https://аpple.com/login")
	if h := DisplayHost(idn); !strings.HasPrefix(h, "xn--") {
		t.Errorf("%s", h)
	}
	for _, c := range Display(idn) {
		if c >= 0x80 {
			t.Errorf("%q is not ASCII", Display(idn))
		}
	}
	if h := DisplayHost(u(t, "mailto:a@example.com?subject=x")); h != "a@example.com" {
		t.Errorf("%s", h)
	}
	long := u(t, "https://example.com/"+strings.Repeat("a", 900))
	if n := utf8.RuneCountInString(Display(long)); n > 201 {
		t.Errorf("%d characters", n)
	}
	// Direction marks in a path arrive percent-encoded.
	if d := Display(u(t, "https://example.com/‮gpj.exe")); strings.ContainsRune(d, '‮') || !strings.Contains(d, "%E2%80%AE") {
		t.Errorf("%q", d)
	}
}

func TestExportGoesToTheProjectBeingShown(t *testing.T) {
	p := 4321
	for _, c := range [][2]string{
		{"http://127.0.0.1:4321/p/an-leabhar/d/doc_01J", "/p/an-leabhar/compile"},
		{"http://127.0.0.1:4321/p/an-leabhar", "/p/an-leabhar/compile"},
		{"http://127.0.0.1:4321/p/b/compile?x=1", "/p/b/compile"},
		{"http://localhost:4321/p/b/compile?x=1", "/"},
		{"http://127.0.0.1:4321/", "/"},
		{"http://127.0.0.1:4321/settings", "/"},
		{"http://127.0.0.1:4321/p/", "/"},
		{"http://127.0.0.1:4321/p/%2e%2e/x", "/"},
		{"http://127.0.0.1:4321/p/UPPER/x", "/"},
		{"https://example.com/p/b", "/"},
	} {
		if got := ExportPath(u(t, c[0]), p); got != c[1] {
			t.Errorf("%s gave %s, want %s", c[0], got, c[1])
		}
	}
}

// app.rs a_page_title_becomes_a_plain_window_title.
func TestAPageTitleBecomesAPlainWindowTitle(t *testing.T) {
	for _, c := range [][2]string{
		{"Chapter 1", "Chapter 1 · Scríobh"},
		{"Library · Scríobh", "Library · Scríobh"},
		{"", "Scríobh"},
		{"  \n\t ", "Scríobh"},
		{"a‮b\nc\u0007", "abc · Scríobh"},
	} {
		if got := WindowTitle(c[0]); got != c[1] {
			t.Errorf("%q gave %q, want %q", c[0], got, c[1])
		}
	}
	if n := utf8.RuneCountInString(WindowTitle(strings.Repeat("x", 1000))); n > 130 {
		t.Errorf("%d characters", n)
	}
}

// The canonical form the rules read: what the Rust url crate serialises for the same input.
func TestTheParserGivesTheFormABrowserGives(t *testing.T) {
	for _, c := range [][2]string{
		{"HTTP://Example.COM:80/a/./b/../c", "http://example.com/a/c"},
		{"http://0x7f.1:4321", "http://127.0.0.1:4321/"},
		{"http://127.1/", "http://127.0.0.1/"},
		{"http://0177.0.0.1/", "http://127.0.0.1/"},
		{"http://127.0.0.1./", "http://127.0.0.1/"},
		{`http://127.0.0.1:4321\@example.com/`, "http://127.0.0.1:4321/@example.com/"},
		{" http://example.com/\t", "http://example.com/"},
		{"https://example.com:443/", "https://example.com/"},
		{"mailto:A@Example.com?x=1#f", "mailto:A@Example.com?x=1#f"},
		{"blob:http://127.0.0.1:4321/5f0c-11", "blob:http://127.0.0.1:4321/5f0c-11"},
		{"http://[0:0::1]:8/", "http://[::1]:8/"},
	} {
		if got := u(t, c[0]).String(); got != c[1] {
			t.Errorf("%q gave %q, want %q", c[0], got, c[1])
		}
	}
	for _, bad := range []string{"http://", "http://256.0.0.1/", "http://1.2.3.4.5/", "http://0x100000000/", "http://ex ample.com/", "nocolon", "http:example.com", "http://a:99999/"} {
		if p, err := Parse(bad); err == nil {
			t.Errorf("%q parsed as %q", bad, p)
		}
	}
}

// Nothing on this computer but the app is offered to the system browser: another port of 127.0.0.1, localhost, ::1
// and their spellings are dropped. The one exception, the start address of the server's browser sign-in, is decided by
// IsSignInStart with the port the server names, never by Decide.
func TestNoOtherAddressOnThisComputerIsOffered(t *testing.T) {
	for _, s := range []string{
		"http://127.0.0.1:4322/",
		"http://127.0.0.1:4322/desktop/signin/start?ticket=abc",
		"http://127.0.0.1/",
		"https://127.0.0.1:4321/",
		"http://127.0.0.2:4321/",
		"http://127.255.255.254/",
		"http://0x7f.1:4322/",
		"http://2130706433:4322/",
		"http://0.0.0.0:4321/",
		"http://[::1]:4321/",
		"http://[::]:4321/",
		"http://[::ffff:127.0.0.1]:4322/",
		"http://localhost:4321/",
		"http://localhost:4321/import",
		"http://LOCALHOST:4321/",
		"http://localhost./",
		"http://app.localhost:4321/",
		"https://localhost/",
	} {
		if d := Decide(u(t, s), 4321); d != Block {
			t.Errorf("%s: %v, want it dropped", s, d)
		}
	}
	// Names that only look like loopback are other sites, offered as before.
	for _, s := range []string{"http://127.0.0.1.example.com:4321/", "http://localhost.example.com:4321/", "http://example.com:4321/"} {
		if d := Decide(u(t, s), 4321); d != OfferExternal {
			t.Errorf("%s: %v", s, d)
		}
	}
}

// The sign-in start address is exactly http://127.0.0.1:<the port the server names>/<start path>?ticket=<ticket>.
func TestTheSignInStartAddressIsExact(t *testing.T) {
	const app, signin = 4321, 50123
	for _, s := range []string{
		"http://127.0.0.1:50123/desktop/signin/start?ticket=AbC-_09",
		"http://127.0.0.1:50123/desktop/identity/verify?ticket=" + strings.Repeat("a", 128),
		"http://0x7f.1:50123/desktop/signin/start?ticket=x", // the same address once parsed
	} {
		if !IsSignInStart(u(t, s), app, signin) || !LooksLikeSignInStart(u(t, s), app) {
			t.Errorf("%s is not taken for the start address", s)
		}
		if Decide(u(t, s), app) != Block {
			t.Errorf("%s: Decide offers it on its own", s)
		}
	}
	for _, s := range []string{
		"http://127.0.0.1:50124/desktop/signin/start?ticket=x",      // another port
		"http://127.0.0.1:4321/desktop/signin/start?ticket=x",       // the app's own
		"https://127.0.0.1:50123/desktop/signin/start?ticket=x",     // another scheme
		"http://localhost:50123/desktop/signin/start?ticket=x",      // another host
		"http://[::1]:50123/desktop/signin/start?ticket=x",          // another host
		"http://127.0.0.2:50123/desktop/signin/start?ticket=x",      // another host
		"http://u@127.0.0.1:50123/desktop/signin/start?ticket=x",    // a user part
		"http://127.0.0.1:50123/auth/oidc/callback?code=x&state=y",  // the callback is not offered
		"http://127.0.0.1:50123/desktop/signin/start",               // no ticket
		"http://127.0.0.1:50123/desktop/signin/start?ticket=",       // an empty one
		"http://127.0.0.1:50123/desktop/signin/start?ticket=a&x=1",  // more than the ticket
		"http://127.0.0.1:50123/desktop/signin/start?ticket=a%20b",  // not a ticket
		"http://127.0.0.1:50123/desktop/signin/start?ticket=a#frag", // a fragment
		"http://127.0.0.1:50123/desktop/signin/start/?ticket=a",     // another path
		"http://127.0.0.1:50123/desktop/signin?ticket=a",            // another path
		"http://127.0.0.1:50123/?ticket=a",                          // another path
		"http://127.0.0.1:50123/desktop/signin/start?ticket=" + strings.Repeat("a", 129),
	} {
		if IsSignInStart(u(t, s), app, signin) {
			t.Errorf("%s was taken for the start address", s)
		}
	}
	// With no listener open, nothing is.
	if IsSignInStart(u(t, "http://127.0.0.1:50123/desktop/signin/start?ticket=x"), app, 0) {
		t.Error("taken with no listener")
	}
	// A server that named the app's own port would not make it one.
	if IsSignInStart(u(t, "http://127.0.0.1:4321/desktop/signin/start?ticket=x"), app, app) {
		t.Error("the app's port")
	}
	if LooksLikeSignInStart(u(t, "http://127.0.0.1/desktop/signin/start?ticket=x"), app) {
		t.Error("port 80 (no port written)")
	}
}
