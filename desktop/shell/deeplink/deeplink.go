// Package deeplink reads deep links and files the operating system asks the app to open.
//
// Both can only move the webview to an ordinary page of the app. A deep link names one of a few routes and is
// checked character by character; a file is never read by the shell: the webview goes to the import page and the
// person picks the file there, through the page's own file input, after signing in like anyone else.
//
// A port of desktop/src-tauri/src/deeplink.rs.
package deeplink

import (
	"net/url"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/crueber/scriobh/desktop/shell/filename"
)

// MaxLinkLen is the longest deep link read.
const MaxLinkLen = 512

const prefix = "scriobh://open"

// Kind is what an argument asks for.
type Kind int

const (
	// Ignore is not for us (a flag, an unknown file type).
	Ignore Kind = iota
	// Route is a path on the app's origin to go to.
	Route
	// ImportNotice is the import page, with the person told to choose this file there. The name is for display only.
	ImportNotice
	// BadLink is a scriobh: address that names nothing the app opens.
	BadLink
)

// Open is one thing to open: a kind and, for Route and ImportNotice, its text.
type Open struct {
	Kind Kind
	// Path for a Route, the file's display name for an ImportNotice.
	Text string
}

// IsSlug is a project slug as the server makes them: lower-case ASCII letters, digits and single hyphens.
func IsSlug(s string) bool {
	if s == "" || len(s) > 80 || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// isID is a document id as the server makes them: a short prefix, an underscore and a ULID.
func isID(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

// hasPrefixFold is a case-insensitive comparison of ASCII letters only, as Rust's eq_ignore_ascii_case.
func hasPrefixFold(s, p string) bool {
	if len(s) < len(p) {
		return false
	}
	for i := 0; i < len(p); i++ {
		a, b := s[i], p[i]
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		if a != b {
			return false
		}
	}
	return true
}

// ParseDeepLink reads scriobh://open/<path> and returns the app path it names, or false.
//
// The link is compared as written: nothing is decoded, normalised or resolved, so .., %2f, a backslash, a query, a
// fragment, a space or a line break can only fail to match. The routes are /, /import, /settings, /p/<slug> and
// /p/<slug>/d/<id>.
func ParseDeepLink(raw string) (string, bool) {
	if len(raw) > MaxLinkLen {
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] <= 0x20 || raw[i] >= 0x7F {
			return "", false
		}
	}
	if !hasPrefixFold(raw, prefix) {
		return "", false
	}
	path := raw[len(prefix):]
	switch path {
	case "", "/":
		return "/", true
	case "/import":
		return "/import", true
	case "/settings":
		return "/settings", true
	}
	rest, ok := strings.CutPrefix(path, "/p/")
	if !ok {
		return "", false
	}
	parts := strings.Split(rest, "/")
	slug := parts[0]
	if !IsSlug(slug) {
		return "", false
	}
	switch {
	case len(parts) == 1:
		return "/p/" + slug, true
	case len(parts) == 3 && parts[1] == "d" && isID(parts[2]):
		return "/p/" + slug + "/d/" + parts[2], true
	}
	return "", false
}

func hasImportExtension(name string) bool {
	lower := []byte(name)
	for i, c := range lower {
		if c >= 'A' && c <= 'Z' {
			lower[i] = c + 'a' - 'A'
		}
	}
	for _, e := range []string{".md", ".markdown", ".epub"} {
		if strings.HasSuffix(string(lower), e) && len(lower) > len(e) {
			return true
		}
	}
	return false
}

// fileURLName is the file name of a file:// address, as the url crate's to_file_path and Path::file_name give it,
// or false when the address is not a local file.
func fileURLName(arg string) (string, bool) {
	u, err := url.Parse(arg)
	if err != nil || u.Opaque != "" {
		return "", false
	}
	if runtime.GOOS != "windows" && u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", false
	}
	p := strings.TrimRight(u.Path, "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		p = p[i+1:]
	}
	if p == ".." || p == "." {
		p = ""
	}
	return p, true
}

// Classify reads one argument of a launch, or one address the operating system handed over. A file is recognised
// by its name alone: the shell does not look at the disk.
func Classify(arg string) Open {
	if hasPrefixFold(arg, "scriobh:") {
		if path, ok := ParseDeepLink(arg); ok {
			return Open{Kind: Route, Text: path}
		}
		return Open{Kind: BadLink}
	}
	if strings.HasPrefix(arg, "-") || len(arg) > 4096 {
		return Open{Kind: Ignore}
	}
	var name string
	switch {
	case hasPrefixFold(arg, "file://"):
		n, ok := fileURLName(arg)
		if !ok {
			return Open{Kind: Ignore}
		}
		name = n
	case strings.Contains(arg, "://"):
		return Open{Kind: Ignore}
	default:
		name = arg
		if i := strings.LastIndexAny(arg, `/\`); i >= 0 {
			name = arg[i+1:]
		}
	}
	if !hasImportExtension(name) {
		return Open{Kind: Ignore}
	}
	shown := filename.Sanitise(name)
	if utf8.RuneCountInString(shown) > 80 {
		shown = string([]rune(shown)[:79]) + "…"
	}
	return Open{Kind: ImportNotice, Text: shown}
}

// FirstOpen is the first thing to open among a launch's arguments (the program name excluded by the caller).
func FirstOpen(args []string) Open {
	for _, a := range args {
		if o := Classify(a); o.Kind != Ignore {
			return o
		}
	}
	return Open{Kind: Ignore}
}

// TextArgs keeps the arguments that are text. A file handed over by the system can be named anything on Linux, and
// with a lone surrogate on Windows; the shell reads text only, and what it cannot read it cannot open, so such an
// argument is left out (app.rs run, which skips what std::env::args_os cannot turn into a String). The second
// result counts what was left out, for the development note.
func TextArgs(args []string) ([]string, int) {
	out := make([]string, 0, len(args))
	dropped := 0
	for _, a := range args {
		if !utf8.ValidString(a) {
			dropped++
			continue
		}
		out = append(out, a)
	}
	return out, dropped
}
