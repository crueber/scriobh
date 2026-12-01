// Package filename makes names that came from somewhere else safe: the server's suggested download name and the
// name of a file the operating system asked the app to open. Both are shown to the person and one becomes the
// default in a save dialog, so neither may carry a path, a control or direction-changing character, or a name
// Windows reserves.
//
// A port of desktop/src-tauri/src/filename.rs.
package filename

import "strings"

// MaxNameBytes is the longest name kept, in bytes. Long enough for any book title, short enough for every filesystem.
const MaxNameBytes = 150

const fallback = "download"

// IsDeceptive reports characters that change the direction or the joining of the text around them, or are
// invisible. A name that reads "annexe-fdp.exe" on screen must not be "annexe-exe.pdf" on disk.
func IsDeceptive(c rune) bool {
	switch {
	case c == 0x00AD, c == 0x061C, c == 0x180E,
		c >= 0x200B && c <= 0x200F,
		c >= 0x202A && c <= 0x202E,
		c == 0x2028, c == 0x2029,
		c >= 0x2060 && c <= 0x2069,
		c == 0xFEFF,
		c >= 0xFFF9 && c <= 0xFFFB,
		c >= 0xE0000 && c <= 0xE007F:
		return true
	}
	return false
}

// IsControl is Rust's char::is_control: the Unicode control characters (general category Cc), U+0000 to U+001F
// and U+007F to U+009F.
func IsControl(c rune) bool { return c <= 0x1F || (c >= 0x7F && c <= 0x9F) }

// asciiUpper upper-cases ASCII letters only, as Rust's to_ascii_uppercase does: no other character changes.
func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

func isReservedWindows(stem string) bool {
	s := asciiUpper(strings.TrimRight(stem, " ."))
	switch s {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	// COM1 to COM9 and LPT1 to LPT9, and the superscript digits Windows reserves as well (COM¹, LPT²).
	r := []rune(s)
	if (strings.HasPrefix(s, "COM") || strings.HasPrefix(s, "LPT")) && len(r) == 4 {
		d := r[3]
		return (d >= '0' && d <= '9') || d == '¹' || d == '²' || d == '³'
	}
	return false
}

// Sanitise makes a suggested file name safe to show and to offer in a save dialog.
//
// Only the last path component is kept (after /, \ and :), control and deceptive characters are removed,
// characters Windows forbids become _, leading dots and trailing dots and spaces are dropped, a reserved Windows
// device name gets a _ prefix, and the result is cut to MaxNameBytes keeping the extension. An empty result
// becomes "download". Bytes that are not UTF-8 (a Go string may hold any) become U+FFFD, as Rust's lossy
// conversion of an OS string does.
func Sanitise(raw string) string {
	last := raw
	if i := strings.LastIndexAny(raw, `/\:`); i >= 0 {
		last = raw[i+1:]
	}
	var b strings.Builder
	b.Grow(len(last))
	for _, c := range strings.ToValidUTF8(last, "�") {
		switch {
		case IsControl(c) || IsDeceptive(c):
		case strings.ContainsRune(`<>"|?*`, c):
			b.WriteByte('_')
		default:
			b.WriteRune(c)
		}
	}
	trimmed := strings.TrimSpace(strings.TrimRight(strings.TrimLeft(strings.TrimSpace(b.String()), "."), " ."))
	if trimmed == "" {
		return fallback
	}
	name := trimmed
	stem, _, _ := strings.Cut(name, ".")
	if isReservedWindows(stem) {
		name = "_" + name
	}
	return truncate(name)
}

func truncate(name string) string {
	if len(name) <= MaxNameBytes {
		return name
	}
	// Keep a short extension; cut the stem on a character boundary.
	stem, ext := name, ""
	if i := strings.LastIndexByte(name, '.'); i > 0 && len(name)-i <= 16 {
		stem, ext = name[:i], name[i:]
	}
	cut := min(max(MaxNameBytes-len(ext), 0), len(stem))
	for cut > 0 && !IsCharBoundary(stem, cut) {
		cut--
	}
	stem = strings.TrimRight(stem[:cut], " .")
	if stem == "" {
		return fallback
	}
	return stem + ext
}

// IsCharBoundary is Rust's str::is_char_boundary for an index from 0 to len(s).
func IsCharBoundary(s string, i int) bool {
	return i == 0 || i == len(s) || (i > 0 && i < len(s) && s[i]&0xC0 != 0x80)
}
