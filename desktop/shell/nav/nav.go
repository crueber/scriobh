// Package nav decides where the app's webview may go. It is a window onto one loopback server and nothing else:
// every other address is refused in the webview, and only an ordinary web or mail link is even offered to the
// system browser.
//
// A port of desktop/src-tauri/src/nav.rs, plus the window title rule of app.rs.
package nav

import (
	"net/netip"
	"strconv"
	"strings"

	"github.com/crueber/scriobh/desktop/shell/deeplink"
	"github.com/crueber/scriobh/desktop/shell/filename"
)

// MaxExternalLen is the longest outside address the shell will offer to open.
const MaxExternalLen = 2048

// Decision is what happens to a navigation, a new-window request or a redirect.
type Decision int

const (
	// Allow is the app's own origin: load it.
	Allow Decision = iota
	// OfferExternal is not the app: do not load it here, but it is an http, https or mailto address the person may
	// be asked about.
	OfferExternal
	// Block is not the app and not something to hand to the system: drop it.
	Block
)

func (d Decision) String() string {
	switch d {
	case Allow:
		return "allow"
	case OfferExternal:
		return "offer"
	}
	return "block"
}

// IsAppURL is true for http://127.0.0.1:<port>/… with no user or password part. Not localhost: the server answers
// it with 421 (it can resolve to ::1, where the server does not listen and something else may), so a link to it is
// an ordinary outside link.
func IsAppURL(u *URL, port int) bool {
	return u.Scheme == "http" && u.HasHost && u.Host == "127.0.0.1" && u.PortOrKnownDefault() == port &&
		u.Username == "" && u.Password == ""
}

// Decide is the decision for a navigation, a new-window request or a redirect in the app's webview. An address on
// this computer that is not the app (another port of 127.0.0.1, localhost, ::1) is not offered to the system browser:
// the one loopback address that goes there is the start address of the server's browser sign-in, which is decided by
// IsSignInStart with the port the server names, not here.
func Decide(u *URL, port int) Decision {
	if IsAppURL(u, port) {
		return Allow
	}
	if isOfferable(u) && !((u.Scheme == "http" || u.Scheme == "https") && IsLoopbackHost(u)) {
		return OfferExternal
	}
	return Block
}

// IsLoopbackHost reports whether an address names this computer: 127.0.0.0/8, 0.0.0.0, ::1, ::, an IPv4 loopback
// address written in IPv6, localhost and any name under .localhost (which browsers resolve to loopback themselves).
func IsLoopbackHost(u *URL) bool {
	h := strings.TrimSuffix(u.Host, ".")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	a, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(h, "["), "]"))
	if err != nil {
		return false
	}
	a = a.Unmap()
	return a.IsLoopback() || a.IsUnspecified()
}

// The paths of the start address of the server's browser sign-in (docs/plans/DESKTOP-IPC.md, stage 2): a sign-in on
// an instance that uses an external provider, and the proof of a provider before a switch to it.
var signInStartPaths = map[string]bool{"/desktop/signin/start": true, "/desktop/identity/verify": true}

// IsSignInStart reports whether an address is the start address of the server's browser sign-in, on signInPort, the
// port the server says its sign-in listener has now (0 for none): http://127.0.0.1:<that port>/<a start path>?ticket=
// and nothing more. It is the one address on this computer, apart from the app, that the system browser is offered;
// another port, host, path or shape is not it.
func IsSignInStart(u *URL, appPort, signInPort int) bool {
	return signInPort > 0 && signInPort != appPort && u.Scheme == "http" && u.HasHost && u.Host == "127.0.0.1" && u.Port == signInPort &&
		u.Username == "" && u.Password == "" && signInStartPaths[u.Path] && u.HasQuery && isTicketQuery(u.Query) && !u.HasFragment &&
		len(u.String()) <= MaxExternalLen
}

// LooksLikeSignInStart is IsSignInStart before the server has been asked which port its listener has: the shape, on a
// port that is not the app's. Only the server's answer makes it one (IsSignInStart).
func LooksLikeSignInStart(u *URL, appPort int) bool {
	return u.Port > 0 && IsSignInStart(u, appPort, u.Port)
}

// isTicketQuery is "ticket=" and a ticket: 1 to 128 characters of base64url.
func isTicketQuery(q string) bool {
	t, ok := strings.CutPrefix(q, "ticket=")
	if !ok || t == "" || len(t) > 128 {
		return false
	}
	for _, c := range t {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// DecideString parses raw first. What does not parse is blocked.
func DecideString(raw string, port int) Decision {
	u, err := Parse(raw)
	if err != nil {
		return Block
	}
	return Decide(u, port)
}

func isOfferable(u *URL) bool {
	if len(u.String()) > MaxExternalLen {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.HasHost && u.Host != "" && u.Username == "" && u.Password == ""
	case "mailto":
		return u.Path != ""
	}
	return false
}

// IsAppDownload is true when a download may start: the app's own origin, or a blob: the app's own page made.
func IsAppDownload(u *URL, port int) bool {
	if IsAppURL(u, port) {
		return true
	}
	if u.Scheme == "blob" && !u.HasHost {
		inner, err := Parse(u.Path)
		return err == nil && IsAppURL(inner, port)
	}
	return false
}

// IsAppDownloadString parses raw first. What does not parse is refused.
func IsAppDownloadString(raw string, port int) bool {
	u, err := Parse(raw)
	return err == nil && IsAppDownload(u, port)
}

// Display is the text shown when the person is asked whether to open an outside address. The serialised form is
// ASCII (an international host name is in its xn-- form, which is what should be shown), so nothing here can change
// direction or hide; it is only shortened.
func Display(u *URL) string {
	var b strings.Builder
	for _, c := range []byte(u.String()) {
		if c > 0x20 && c < 0x7F {
			b.WriteByte(c)
		}
	}
	clean := b.String()
	if len(clean) <= 200 {
		return clean
	}
	return clean[:200] + "…"
}

// WithoutMailAttachments takes attach= and attachment= out of a mailto: address. Some mail programs honour them and
// would attach a file from this computer to the message, and a link in a manuscript can ask for that. Names are
// compared after percent-decoding, in any case, before the address is shown or opened. Anything else is as it was.
// Other schemes are returned as they are.
func WithoutMailAttachments(u *URL) *URL {
	if u.Scheme != "mailto" || !u.HasQuery {
		return u.clone()
	}
	var kept []string
	for _, pair := range strings.Split(u.Query, "&") {
		// Decoded whole before it is split, so attach%3Dx is read as a mail program may read it.
		decoded := asciiLower(percentDecode(pair))
		key, _, _ := strings.Cut(decoded, "=")
		if key != "attach" && key != "attachment" {
			kept = append(kept, pair)
		}
	}
	out := u.clone()
	allEmpty := true
	for _, p := range kept {
		if p != "" {
			allEmpty = false
		}
	}
	if allEmpty {
		out.SetQuery("", false)
	} else {
		out.SetQuery(strings.Join(kept, "&"), true)
	}
	return out
}

// percentDecode is nav.rs's own: a % followed by two hex digits is a byte, anything else is kept, and the bytes are
// read as UTF-8 with what is not UTF-8 replaced.
func percentDecode(text string) string {
	hexVal := func(b byte) (byte, bool) {
		switch {
		case b >= '0' && b <= '9':
			return b - '0', true
		case b >= 'a' && b <= 'f':
			return b - 'a' + 10, true
		case b >= 'A' && b <= 'F':
			return b - 'A' + 10, true
		}
		return 0, false
	}
	out := make([]byte, 0, len(text))
	for i := 0; i < len(text); {
		if text[i] == '%' && i+2 < len(text) {
			hi, ok1 := hexVal(text[i+1])
			lo, ok2 := hexVal(text[i+2])
			if ok1 && ok2 {
				out = append(out, hi<<4|lo)
				i += 3
				continue
			}
		}
		out = append(out, text[i])
		i++
	}
	return strings.ToValidUTF8(string(out), "�")
}

// DisplayHost is the host to name in the question, or the address for mailto.
func DisplayHost(u *URL) string {
	if u.Scheme == "mailto" {
		addr, _, _ := strings.Cut(u.Path, "?")
		var b strings.Builder
		n := 0
		for _, c := range addr {
			if c > 0x20 && c < 0x7F {
				if n == 120 {
					break
				}
				b.WriteRune(c)
				n++
			}
		}
		return b.String()
	}
	r := []rune(u.Host)
	if len(r) > 120 {
		r = r[:120]
	}
	return string(r)
}

// ExportPath is where File, Export… goes: the compile page of the project the webview is showing, or the library.
func ExportPath(current *URL, port int) string {
	if !IsAppURL(current, port) {
		return "/"
	}
	parts := strings.Split(current.Path, "/")
	if len(parts) >= 3 && parts[0] == "" && parts[1] == "p" && deeplink.IsSlug(parts[2]) {
		return "/p/" + parts[2] + "/compile"
	}
	return "/"
}

// AppURL is a path on the app's origin. The path starts with /.
func AppURL(port int, path string) string {
	return "http://127.0.0.1:" + strconv.Itoa(port) + path
}

// AppName is the app's name as the person sees it.
const AppName = "Scríobh"

// WindowTitle is a page's title as a window title: printable, one line, not long (app.rs window_title).
func WindowTitle(page string) string {
	var b strings.Builder
	n := 0
	for _, c := range strings.ToValidUTF8(page, "�") {
		if filename.IsControl(c) || filename.IsDeceptive(c) {
			continue
		}
		if n == 120 {
			break
		}
		b.WriteRune(c)
		n++
	}
	clean := strings.TrimSpace(b.String())
	switch {
	case clean == "" || clean == AppName:
		return AppName
	case strings.HasSuffix(clean, AppName):
		return clean
	}
	return clean + " · " + AppName
}
