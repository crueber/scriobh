package update

import (
	"strconv"
	"strings"
)

// semver is a strict Semantic Versioning 2.0 version, as the Rust `semver` crate the Tauri plugin uses parses one:
// MAJOR.MINOR.PATCH, numbers without leading zeros, an optional pre-release and build metadata.
type semver struct {
	major, minor, patch uint64
	pre                 []string
	build               string
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func identOK(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-') {
			return false
		}
	}
	return true
}

func number(s string) (uint64, bool) {
	if !isNumeric(s) || len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

func parseSemver(s string) (semver, bool) {
	var v semver
	if i := strings.IndexByte(s, '+'); i >= 0 {
		v.build = s[i+1:]
		for _, id := range strings.Split(v.build, ".") {
			if !identOK(id) {
				return semver{}, false
			}
		}
		s = s[:i]
	}
	if i := strings.IndexByte(s, '-'); i >= 0 {
		for _, id := range strings.Split(s[i+1:], ".") {
			if !identOK(id) || isNumeric(id) && len(id) > 1 && id[0] == '0' {
				return semver{}, false
			}
			v.pre = append(v.pre, id)
		}
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var ok bool
	if v.major, ok = number(parts[0]); !ok {
		return semver{}, false
	}
	if v.minor, ok = number(parts[1]); !ok {
		return semver{}, false
	}
	if v.patch, ok = number(parts[2]); !ok {
		return semver{}, false
	}
	return v, true
}

// parseManifestVersion reads a version as the plugin's parse_version does: every leading "v" trimmed, then strict.
func parseManifestVersion(s string) (semver, bool) { return parseSemver(strings.TrimLeft(s, "v")) }

func (v semver) String() string {
	s := strconv.FormatUint(v.major, 10) + "." + strconv.FormatUint(v.minor, 10) + "." + strconv.FormatUint(v.patch, 10)
	if len(v.pre) > 0 {
		s += "-" + strings.Join(v.pre, ".")
	}
	if v.build != "" {
		s += "+" + v.build
	}
	return s
}

func cmpUint(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// compare orders as semver: numbers, then a pre-release below its release, pre-release identifiers numerically or in
// ASCII order (numbers below words), and, last, the build metadata as text (the Rust crate also breaks a tie on it;
// the release script refuses a version with build metadata, so it never decides anything here).
func (v semver) compare(o semver) int {
	if c := cmpUint(v.major, o.major); c != 0 {
		return c
	}
	if c := cmpUint(v.minor, o.minor); c != 0 {
		return c
	}
	if c := cmpUint(v.patch, o.patch); c != 0 {
		return c
	}
	switch {
	case len(v.pre) == 0 && len(o.pre) > 0:
		return 1
	case len(v.pre) > 0 && len(o.pre) == 0:
		return -1
	}
	for i := 0; i < len(v.pre) && i < len(o.pre); i++ {
		a, b := v.pre[i], o.pre[i]
		an, bn := isNumeric(a), isNumeric(b)
		switch {
		case an && bn:
			x, _ := strconv.ParseUint(a, 10, 64)
			y, _ := strconv.ParseUint(b, 10, 64)
			if c := cmpUint(x, y); c != 0 {
				return c
			}
		case an:
			return -1
		case bn:
			return 1
		default:
			if c := strings.Compare(a, b); c != 0 {
				return c
			}
		}
	}
	if c := cmpUint(uint64(len(v.pre)), uint64(len(o.pre))); c != 0 {
		return c
	}
	return strings.Compare(v.build, o.build)
}

// sameVersion is the plugin's check of the signed version against the announced one: equal as semver once a leading
// "v" is trimmed, and compared as text when either is not semver.
func sameVersion(signed, announced string) bool {
	a, okA := parseManifestVersion(signed)
	b, okB := parseManifestVersion(announced)
	if okA && okB {
		return a.compare(b) == 0
	}
	return signed == announced
}
