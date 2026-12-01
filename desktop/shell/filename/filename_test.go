package filename

import (
	"strings"
	"testing"
)

// Review. Windows reserves COM¹, COM², COM³, LPT¹, LPT² and LPT³ as well as the ASCII digits.
func TestTheSuperscriptDeviceNamesAreReservedToo(t *testing.T) {
	for _, raw := range []string{"COM\u00b9.txt", "lpt\u00b2", "COM\u00b3.tar.gz"} {
		if got := Sanitise(raw); !strings.HasPrefix(got, "_") {
			t.Errorf("%q became %q", raw, got)
		}
	}
}

func TestKeepsAnOrdinaryName(t *testing.T) {
	eq(t, Sanitise("An Leabhar Mór.epub"), "An Leabhar Mór.epub")
	eq(t, Sanitise("draft-3.docx"), "draft-3.docx")
}

func TestKeepsOnlyTheLastComponent(t *testing.T) {
	eq(t, Sanitise("../../etc/passwd"), "passwd")
	eq(t, Sanitise("/Users/x/Library/Preferences/a.plist"), "a.plist")
	eq(t, Sanitise(`C:\Windows\System32\drivers\etc\hosts`), "hosts")
	eq(t, Sanitise(`..\..\boot.ini`), "boot.ini")
	eq(t, Sanitise("book.epub:Zone.Identifier"), "Zone.Identifier")
}

func TestANameThatIsOnlyDotsOrSeparatorsBecomesTheFallback(t *testing.T) {
	for _, raw := range []string{"", ".", "..", "...", "/", `\`, "../", `..\..\`, " ", ". .", "\u202E", "\n\r\t"} {
		if got := Sanitise(raw); got != "download" {
			t.Errorf("%q gave %q", raw, got)
		}
	}
}

func TestDropsLeadingDotsSoNothingIsSavedHidden(t *testing.T) {
	eq(t, Sanitise(".bashrc"), "bashrc")
	eq(t, Sanitise("..hidden.txt"), "hidden.txt")
}

func TestRemovesControlAndDirectionCharacters(t *testing.T) {
	eq(t, Sanitise("a\u0000b\u0007c\nd\re\tf.txt"), "abcdef.txt")
	// Right-to-left override: shown as "annexe-fdp.exe", really ending in ".pdf" reversed.
	eq(t, Sanitise("annexe-\u202Efdp.exe"), "annexe-fdp.exe")
	eq(t, Sanitise("a\u2066b\u2069c\u200Fd\uFEFFe\u200B.md"), "abcde.md")
	eq(t, Sanitise("x\u0085y\u009Fz"), "xyz")
	for _, c := range Sanitise("q\u202A\u202B\u202C\u202D\u202E\u2067\u2068\u061C\u2028\u2029w") {
		if c != 'q' && c != 'w' {
			t.Errorf("%q was kept", c)
		}
	}
}

func TestReplacesCharactersWindowsForbids(t *testing.T) {
	eq(t, Sanitise(`what?<is>"this"|*.txt`), "what__is__this___.txt")
}

func TestDefusesReservedWindowsNames(t *testing.T) {
	for _, raw := range []string{"CON", "con", "NUL.txt", "aux.epub", "COM1", "com9.md", "LPT3.tar.gz", "PRN .txt", "CONIN$"} {
		if got := Sanitise(raw); !strings.HasPrefix(got, "_") {
			t.Errorf("%q gave %q", raw, got)
		}
	}
	eq(t, Sanitise("console.txt"), "console.txt")
	eq(t, Sanitise("COM10.txt"), "COM10.txt")
	eq(t, Sanitise("comet.md"), "comet.md")
}

func TestDropsTrailingDotsAndSpaces(t *testing.T) {
	eq(t, Sanitise("report. . "), "report")
	eq(t, Sanitise("  spaced.txt  "), "spaced.txt")
}

func TestCutsAnOverlongNameAndKeepsTheExtension(t *testing.T) {
	got := Sanitise(strings.Repeat("é", 400) + ".epub")
	if len(got) > MaxNameBytes {
		t.Errorf("%d bytes", len(got))
	}
	if !strings.HasSuffix(got, ".epub") || !strings.HasPrefix(got, "é") {
		t.Errorf("%q", got)
	}
	if n := len(Sanitise(strings.Repeat("x", 1000))); n != MaxNameBytes {
		t.Errorf("no extension: %d bytes", n)
	}
	// An "extension" that is itself enormous is not kept.
	if n := len(Sanitise("a." + strings.Repeat("b", 500))); n > MaxNameBytes {
		t.Errorf("silly extension: %d bytes", n)
	}
}

func TestTheResultIsAlwaysAPlainName(t *testing.T) {
	hostile := []string{
		"..",
		"a/..",
		"a/../b",
		`\\server\share\x`,
		"x\u0000/y",
		"%2e%2e%2f",
		"~",
		"-rf",
		"a\u202Eb/c",
		"CON/..",
		"nul",
		" . ",
		"ok.txt\u0000.exe",
	}
	for _, raw := range hostile {
		got := Sanitise(raw)
		if got == "" {
			t.Errorf("%q gave nothing", raw)
		}
		if strings.ContainsAny(got, `/\:`) || got == "." || got == ".." || strings.HasPrefix(got, ".") {
			t.Errorf("%q gave %q", raw, got)
		}
		for _, c := range got {
			if IsControl(c) || IsDeceptive(c) {
				t.Errorf("%q gave %q", raw, got)
			}
		}
		if len(got) > MaxNameBytes {
			t.Errorf("%q gave %d bytes", raw, len(got))
		}
	}
}

func eq(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
