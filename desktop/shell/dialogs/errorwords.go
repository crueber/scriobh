package dialogs

import (
	"strings"
	"unicode/utf8"

	"github.com/crueber/scriobh/desktop/shell/filename"
	"github.com/crueber/scriobh/desktop/shell/launch"
)

// The words of the question the shell asks when its server is not running, by kind: what the Tauri shell's error page (desktop/ui/error.js, removed) said on
// the Tauri shell's error page. The Wails shell has no page (decision 6): the same words are a native question with
// Restart and Quit, and the server's last lines below them.
var errorWords = map[string][3]string{
	"start":      {"Scríobh could not start", "The part of Scríobh that keeps your writing did not start. Nothing you saved is lost: your writing is in the data folder on this computer."},
	"timeout":    {"Scríobh is taking too long to start", "The part of Scríobh that keeps your writing did not become ready in 30 seconds. Nothing you saved is lost: your writing is in the data folder on this computer."},
	"notserver":  {"Scríobh could not tell its own server apart", "Something answered at the address the server was started on, but it could not show that it is the part of Scríobh that was just started, so nothing was sent to it and the app did not open. Choose Restart. If this keeps happening, quit other programs that may be using local network ports, or restart the computer. Your writing is not affected."},
	"missing":    {"Scríobh is incomplete", "The server program that belongs inside this app could not be started. Installing Scríobh again should put it back. Your writing is not affected."},
	"keychain":   {"Scríobh could not read its key", "The data folder holds your writing, and the key that protects saved AI and Git credentials is kept in the system keychain, which could not be read just now (it may be locked, or access may have been refused). Nothing was started and nothing was changed. Unlock the keychain or allow access, then choose Restart. If macOS asked for your login password just now and you chose Deny, choose Restart and then Always Allow. Your writing is not affected."},
	"datafolder": {"Scríobh cannot look in its data folder", "The data folder could not be read, so Scríobh did not start: it cannot tell whether your writing is there. Nothing was started and nothing was changed. Check that the folder (named below) is there and that you may open it, then choose Restart.", "The folder"},
	"stopped":    {"Scríobh has stopped", "The part of Scríobh that keeps your writing stopped while the app was open. What you typed in the last moments may not have been saved; everything saved before that is in the data folder on this computer."},
}

// ErrorKinds is every kind the question has words for.
func ErrorKinds() []string {
	out := make([]string, 0, len(errorWords))
	for k := range errorWords {
		out = append(out, k)
	}
	return out
}

// HasErrorWords is whether kind has its own words (a kind without them would be told "could not start").
func HasErrorWords(kind string) bool {
	_, ok := errorWords[kind]
	return ok
}

// The most of the server's last lines the question shows: the last lines of at most MaxTailBytes, then at most
// maxTailLines of them, each at most maxLineRunes long. A native dialog is not a log viewer.
const (
	maxTailLines = 12
	maxLineRunes = 200
)

// ErrorQuestion is the question's title and text for kind, with tail (the server's last lines, scrubbed of the token
// and key by launch, or for "datafolder" the folder's path) below the explanation. The tail is made plain text: no
// control character but the line break, no character that reorders or hides text, cut from the front.
func ErrorQuestion(kind, tail string) (title, body string) {
	w, ok := errorWords[kind]
	if !ok {
		w = errorWords["start"]
	}
	title, body = w[0], w[1]
	tail = PlainTail(tail)
	if tail == "" {
		return title, body
	}
	heading := w[2]
	if heading == "" {
		heading = "What the server said last"
	}
	return title, body + "\n\n" + heading + ":\n" + tail
}

// PlainTail is tail as the question shows it (see ErrorQuestion).
func PlainTail(tail string) string {
	tail = launch.LastBytes(tail, launch.MaxTailBytes)
	if !utf8.ValidString(tail) {
		tail = strings.ToValidUTF8(tail, "")
	}
	var lines []string
	for _, line := range strings.Split(tail, "\n") {
		var b strings.Builder
		for _, c := range line {
			if filename.IsControl(c) || filename.IsDeceptive(c) {
				continue
			}
			b.WriteRune(c)
		}
		l := strings.TrimSpace(b.String())
		if r := []rune(l); len(r) > maxLineRunes {
			l = string(r[:maxLineRunes]) + "…"
		}
		if l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > maxTailLines {
		lines = lines[len(lines)-maxTailLines:]
	}
	return strings.Join(lines, "\n")
}
