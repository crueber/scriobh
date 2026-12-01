package nav

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

// URL is an address as a browser reads it: the shape the Rust shell's `url` crate gives (the WHATWG URL standard),
// which is also what the webview hands over. Go's net/url keeps what it was given; the rules here are written
// against the canonical form, so Parse makes one: the scheme and host in lower case, an international host name in
// its xn-- form, the IPv4 spellings a browser accepts (0x7f.1, 2130706433) as dotted decimal, the scheme's default
// port dropped, dot segments removed from the path, and anything outside printable ASCII percent-encoded.
type URL struct {
	Scheme   string
	Username string
	Password string
	// HasHost is false for an address with no authority (mailto:, blob:, javascript:).
	HasHost bool
	Host    string
	// Port is -1 when none is written, or when it is the scheme's default.
	Port int
	// Path is the serialised path: for an address with an authority it starts with /; for one without, it is the
	// opaque rest (a@example.com in mailto:a@example.com).
	Path        string
	HasQuery    bool
	Query       string
	HasFragment bool
	Fragment    string
}

var defaultPorts = map[string]int{"http": 80, "https": 443, "ws": 80, "wss": 443, "ftp": 21}

func special(scheme string) bool {
	_, ok := defaultPorts[scheme]
	return ok || scheme == "file"
}

// The host profile of the URL standard's "domain to ASCII": UTS 46 non-transitional processing, the bidi and joiner
// checks, no hyphen check, no STD3 rule and no length check.
var hostProfile = idna.New(
	idna.MapForLookup(),
	idna.BidiRule(),
	idna.Transitional(false),
	idna.StrictDomainName(false),
	idna.CheckHyphens(false),
	idna.VerifyDNSLength(false),
)

var errBadURL = errors.New("nav: not an address")

// Parse reads raw as a browser would. Inputs a browser would refuse are an error; a few it would accept but that Go
// cannot read the same way (a host with a backslash-escaped part, say) are an error too, which every caller treats
// as "not the app and not to be offered".
func Parse(raw string) (*URL, error) {
	// The URL standard strips leading and trailing C0 controls and spaces, and every tab and line break.
	s := strings.TrimFunc(raw, func(r rune) bool { return r <= 0x20 })
	s = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(s)
	colon := strings.IndexByte(s, ':')
	if colon <= 0 || !validScheme(s[:colon]) {
		return nil, errBadURL
	}
	scheme := asciiLower(s[:colon])
	rest := s[colon+1:]
	if special(scheme) {
		// A backslash is a slash in a special address, up to the query.
		end := strings.IndexAny(rest, "?#")
		if end < 0 {
			end = len(rest)
		}
		rest = strings.ReplaceAll(rest[:end], `\`, "/") + rest[end:]
	}
	u, err := url.Parse(scheme + ":" + rest)
	if err != nil {
		return nil, errBadURL
	}
	out := &URL{Scheme: scheme, Port: -1}
	if u.Fragment != "" || strings.Contains(rest, "#") {
		out.HasFragment = true
		out.Fragment = encode(u.EscapedFragment(), fragmentSet)
	}
	if u.RawQuery != "" || u.ForceQuery {
		out.HasQuery = true
		set := querySet
		if special(scheme) {
			set = specialQuerySet
		}
		out.Query = encode(u.RawQuery, set)
	}
	if special(scheme) && scheme != "file" && !strings.HasPrefix(rest, "//") {
		// http:example.com and http:/example.com: the standard reads them as http://example.com; that form is not
		// supported here.
		return nil, errBadURL
	}
	if u.Opaque != "" || (u.Host == "" && !strings.HasPrefix(rest, "//")) {
		p := u.Opaque
		if p == "" {
			p = u.EscapedPath()
		}
		out.Path = encode(p, c0Set)
		return out, nil
	}
	out.HasHost = true
	if u.User != nil {
		out.Username = encode(u.User.Username(), userinfoSet)
		if pw, ok := u.User.Password(); ok {
			out.Password = encode(pw, userinfoSet)
		}
	}
	host, err := canonicalHost(u.Hostname(), special(scheme), strings.HasPrefix(u.Host, "["))
	if err != nil {
		return nil, err
	}
	if special(scheme) && scheme != "file" && host == "" {
		return nil, errBadURL
	}
	if scheme == "file" && host == "localhost" {
		host = ""
	}
	out.Host = host
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n > 65535 {
			return nil, errBadURL
		}
		if d, ok := defaultPorts[scheme]; !ok || d != n {
			out.Port = n
		}
	}
	path := encode(u.EscapedPath(), pathSet)
	if special(scheme) {
		path = removeDotSegments(path)
	}
	out.Path = path
	return out, nil
}

func validScheme(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		alpha := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !alpha && (i == 0 || !(c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.')) {
			return false
		}
	}
	return s != ""
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// canonicalHost is the standard's host parser for what net/url has already percent-decoded.
func canonicalHost(h string, isSpecial, bracketed bool) (string, error) {
	if bracketed {
		a, err := netip.ParseAddr(h)
		if err != nil || !a.Is6() || a.Zone() != "" {
			return "", errBadURL
		}
		return "[" + a.String() + "]", nil
	}
	if !isSpecial {
		// An opaque host: kept as written, with what is not printable ASCII encoded.
		return encode(h, c0Set), nil
	}
	if h == "" {
		return "", nil
	}
	ascii, err := hostProfile.ToASCII(h)
	if err != nil {
		return "", errBadURL
	}
	ascii = asciiLower(ascii)
	if strings.ContainsFunc(ascii, forbiddenDomainRune) {
		return "", errBadURL
	}
	if endsInNumber(ascii) {
		v4, ok := parseIPv4(ascii)
		if !ok {
			return "", errBadURL
		}
		return v4, nil
	}
	return ascii, nil
}

func forbiddenDomainRune(r rune) bool {
	return r <= 0x20 || r == 0x7F || strings.ContainsRune("#%/:<>?@[\\]^|", r)
}

// endsInNumber is the standard's "ends in a number" checker.
func endsInNumber(h string) bool {
	parts := strings.Split(h, ".")
	if parts[len(parts)-1] == "" {
		if len(parts) == 1 {
			return false
		}
		parts = parts[:len(parts)-1]
	}
	last := parts[len(parts)-1]
	if last != "" && strings.Trim(last, "0123456789") == "" {
		return true
	}
	_, ok := ipv4Number(last)
	return ok
}

func ipv4Number(s string) (uint64, bool) {
	if s == "" {
		return 0, false
	}
	base := 10
	if len(s) >= 2 && (s[:2] == "0x" || s[:2] == "0X") {
		base, s = 16, s[2:]
	} else if len(s) >= 2 && s[0] == '0' {
		base, s = 8, s[1:]
	}
	if s == "" {
		return 0, true
	}
	n, err := strconv.ParseUint(s, base, 64)
	if err != nil || strings.ContainsAny(s, "+-_") {
		return 0, false
	}
	return n, true
}

// parseIPv4 is the standard's IPv4 parser: up to four parts in decimal, octal or hex, the last filling what is left.
func parseIPv4(h string) (string, bool) {
	parts := strings.Split(h, ".")
	if parts[len(parts)-1] == "" && len(parts) > 1 {
		parts = parts[:len(parts)-1]
	}
	if len(parts) > 4 {
		return "", false
	}
	nums := make([]uint64, len(parts))
	for i, p := range parts {
		n, ok := ipv4Number(p)
		if !ok {
			return "", false
		}
		nums[i] = n
	}
	for _, n := range nums[:len(nums)-1] {
		if n > 255 {
			return "", false
		}
	}
	last := nums[len(nums)-1]
	if last >= uint64(1)<<(8*(5-len(nums))) {
		return "", false
	}
	v := last
	for i, n := range nums[:len(nums)-1] {
		v += n << (8 * (3 - i))
	}
	return strconv.Itoa(int(v>>24&255)) + "." + strconv.Itoa(int(v>>16&255)) + "." +
		strconv.Itoa(int(v>>8&255)) + "." + strconv.Itoa(int(v&255)), true
}

// The standard's percent-encode sets, as "also encode" lists on top of controls, space and non-ASCII.
const (
	c0Set           = ""
	fragmentSet     = " \"<>`"
	querySet        = " \"#<>"
	specialQuerySet = " \"#<>'"
	pathSet         = " \"#<>?`{}"
	userinfoSet     = " \"#<>?`{}/:;=@[\\]^|"
)

// encode percent-encodes the bytes of s that are controls, non-ASCII or in set, and leaves existing escapes alone.
func encode(s, set string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x7F || (c != '%' && strings.IndexByte(set, c) >= 0) {
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&15])
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func isSingleDot(seg string) bool { return seg == "." || asciiLower(seg) == "%2e" }

func isDoubleDot(seg string) bool {
	switch asciiLower(seg) {
	case "..", ".%2e", "%2e.", "%2e%2e":
		return true
	}
	return false
}

// removeDotSegments resolves . and .. in a special address's path, as the standard's path parser does.
func removeDotSegments(p string) string {
	if p == "" {
		return "/"
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	var out []string
	for i, seg := range segs {
		last := i == len(segs)-1
		switch {
		case isDoubleDot(seg):
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			if last {
				out = append(out, "")
			}
		case isSingleDot(seg):
			if last {
				out = append(out, "")
			}
		default:
			out = append(out, seg)
		}
	}
	return "/" + strings.Join(out, "/")
}

// HostPort is the host, with the port when one is written.
func (u *URL) HostPort() string {
	if u.Port >= 0 {
		return u.Host + ":" + strconv.Itoa(u.Port)
	}
	return u.Host
}

// PortOrKnownDefault is the port, or the scheme's default port; -1 when there is neither.
func (u *URL) PortOrKnownDefault() int {
	if u.Port >= 0 {
		return u.Port
	}
	if d, ok := defaultPorts[u.Scheme]; ok {
		return d
	}
	return -1
}

// String is the serialised address.
func (u *URL) String() string {
	var b strings.Builder
	b.WriteString(u.Scheme)
	b.WriteByte(':')
	if u.HasHost {
		b.WriteString("//")
		if u.Username != "" || u.Password != "" {
			b.WriteString(u.Username)
			if u.Password != "" {
				b.WriteByte(':')
				b.WriteString(u.Password)
			}
			b.WriteByte('@')
		}
		b.WriteString(u.HostPort())
	}
	b.WriteString(u.Path)
	if u.HasQuery {
		b.WriteByte('?')
		b.WriteString(u.Query)
	}
	if u.HasFragment {
		b.WriteByte('#')
		b.WriteString(u.Fragment)
	}
	return b.String()
}

// SetQuery replaces the query; an empty q with has false removes it.
func (u *URL) SetQuery(q string, has bool) {
	u.HasQuery = has
	u.Query = ""
	if has {
		set := querySet
		if special(u.Scheme) {
			set = specialQuerySet
		}
		u.Query = encode(q, set)
	}
}

func (u *URL) clone() *URL {
	c := *u
	return &c
}
