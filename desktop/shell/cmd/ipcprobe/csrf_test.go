package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/crueber/scriobh/internal/desktopidp"
)

// The header sets WebKit sent from a wails://localhost page in the probe (macOS 26.6, scripts/ipcprobe.sh), replayed
// through the server's own checks: the standard library's cross-origin protection (internal/server/middleware.go) and
// the embedded issuer's guards (internal/desktopidp/guard.go), with the Host the shell's proxy sends.
func TestTheServersChecksOnWhatWebKitSendsFromTheScheme(t *testing.T) {
	const base = "wails://localhost"
	cases := []struct {
		name    string
		method  string
		headers map[string]string
	}{
		{"fetch POST", "POST", map[string]string{"Referer": "wails://localhost/"}},
		{"XMLHttpRequest POST", "POST", nil},
		{"native form POST", "POST", map[string]string{"Origin": "wails://localhost"}},
		{"navigation GET", "GET", nil},
	}
	cop := http.NewCrossOriginProtection()
	for _, c := range cases {
		r := httptest.NewRequest(c.method, "http://localhost/ui/x", nil)
		r.Host = appHost
		for k, v := range c.headers {
			r.Header.Set(k, v)
		}
		if err := cop.Check(r); err != nil {
			t.Errorf("%s: the cross-origin protection refuses it: %v", c.name, err)
		}
		if !desktopidp.OwnNavigation(r, base) {
			t.Errorf("%s: OwnNavigation refuses it", c.name)
		}
	}
	// The Host check is written for a loopback address and port, and refuses the scheme's host as it stands.
	if desktopidp.HostAllowed(appHost, base) {
		t.Error("HostAllowed now accepts the scheme's host; the write-up says it does not")
	}
	// With no Sec-Fetch-Site at all, only Origin is left to judge by: a form posted with another origin is still refused
	// when the Host does not match it.
	r := httptest.NewRequest("POST", "http://localhost/ui/x", nil)
	r.Host = appHost
	r.Header.Set("Origin", "https://example.com")
	if cop.Check(r) == nil {
		t.Error("a foreign Origin passed the cross-origin protection")
	}
}
