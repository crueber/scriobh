package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/oidcstub"
)

// stubAt serves the development issuer under mount on a server of its own, allowing any loopback callback, as an
// organisation's provider that accepts any loopback port does.
func stubAt(t *testing.T, mount string) (*httptest.Server, string) {
	t.Helper()
	var iss string
	stub, err := oidcstub.New(oidcstub.Config{IssuerFunc: func() string { return iss }, ClientID: "c", ClientSecret: "s",
		RedirectAllowed: func(u string) bool {
			return strings.HasPrefix(u, "http://127.0.0.1:") && strings.HasSuffix(u, "/auth/oidc/callback")
		}})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.StripPrefix(mount, stub.Handler()))
	t.Cleanup(ts.Close)
	iss = ts.URL + mount
	return ts, iss
}

// authorizeAs signs in at the stub as sub for the authorization request dest and returns the callback request the
// provider would send the browser to.
func authorizeAs(t *testing.T, dest, sub string) *http.Request {
	t.Helper()
	u, err := url.Parse(dest)
	if err != nil {
		t.Fatal(err)
	}
	form := u.Query()
	form.Set("sub", sub)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.PostForm(u.Scheme+"://"+u.Host+u.Path, form)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	back, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || back.Query().Get("code") == "" {
		t.Fatalf("the provider did not send a code back: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	return httptest.NewRequest("GET", back.RequestURI(), nil)
}

// TestAFlowKeptByTheServerIsTheSameSignIn: BeginFlow and CompleteFlow are Begin and Complete with the state, nonce and
// verifier kept by the caller instead of a cookie, and the redirect address the caller names (a desktop instance's
// browser sign-in listener). The checks are the same.
func TestAFlowKeptByTheServerIsTheSameSignIn(t *testing.T) {
	_, _, _, cfg := setup(t, nil)
	_, iss := stubAt(t, "")
	o := NewOIDCFor(cfg, []byte("0123456789abcdef0123456789abcdef"), Provider{Issuer: iss, ClientID: "c", ClientSecret: "s"})
	ctx := context.Background()
	const redirect = "http://127.0.0.1:45123/auth/oidc/callback"
	f, dest, err := o.BeginFlow(ctx, redirect)
	if err != nil {
		t.Fatal(err)
	}
	q := mustQuery(t, dest)
	if q.Get("redirect_uri") != redirect || q.Get("code_challenge_method") != "S256" || q.Get("state") != f.State || q.Get("nonce") != f.Nonce || f.Verifier == "" {
		t.Fatalf("the authorization request: %s", dest)
	}
	r := authorizeAs(t, dest, "dev-admin")
	cl, issuer, err := o.CompleteFlow(ctx, f, r)
	if err != nil || cl.Subject != "dev-admin" || cl.Email != "admin@dev.scriobh" || issuer != iss {
		t.Fatalf("the flow: %+v %q %v", cl, issuer, err)
	}
	// A code is good once, the state must be the flow's, the flow expires, and a refusal is a refusal.
	if _, _, err := o.CompleteFlow(ctx, f, r); !denied(err) {
		t.Errorf("a code used twice: %v", err)
	}
	f2, dest2, _ := o.BeginFlow(ctx, redirect)
	r2 := authorizeAs(t, dest2, "dev-admin")
	other := f2
	other.State = "another"
	if _, _, err := o.CompleteFlow(ctx, other, r2); !denied(err) || !strings.Contains(err.Error(), "state") {
		t.Errorf("another state: %v", err)
	}
	old := f2
	old.Expires = time.Now().Add(-time.Second)
	if _, _, err := o.CompleteFlow(ctx, old, r2); !denied(err) {
		t.Errorf("an expired flow: %v", err)
	}
	if _, _, err := o.CompleteFlow(ctx, f2, httptest.NewRequest("GET", "/auth/oidc/callback?error=access_denied&state="+f2.State, nil)); !denied(err) {
		t.Errorf("the provider's refusal: %v", err)
	}
	// The redirect address is the flow's: a token request that names another is refused by the provider.
	moved := f2
	moved.Redirect = "http://127.0.0.1:9/auth/oidc/callback"
	if _, _, err := o.CompleteFlow(ctx, moved, r2); err == nil {
		t.Error("the code was exchanged for another redirect address")
	}
}

// TestAFlowNeverYieldsTheIssuerStringsOfThisProgramsOwnIssuers: the strings stored for the embedded and development
// issuers' identities are never what a browser sign-in returns, whatever the relying party is pointed at.
func TestAFlowNeverYieldsTheIssuerStringsOfThisProgramsOwnIssuers(t *testing.T) {
	ts, _ := stubAt(t, StubIssuerPath)
	_, _, _, cfg := setup(t, map[string]string{"SCRIOBH_OIDC_STUB": "1", "SCRIOBH_BASE_URL": ts.URL, "SCRIOBH_OIDC_ISSUER": "", "SCRIOBH_OIDC_CLIENT_ID": "", "SCRIOBH_OIDC_CLIENT_SECRET": ""})
	cfg.OIDCClientID, cfg.OIDCClientSecret = "c", "s" // the stand-in's client, in place of the development one
	o := NewOIDC(cfg, []byte("0123456789abcdef0123456789abcdef"))
	if o.Issuer() != ts.URL+StubIssuerPath {
		t.Fatalf("issuer %q", o.Issuer())
	}
	f, dest, err := o.BeginFlow(context.Background(), "http://127.0.0.1:45123/auth/oidc/callback")
	if err != nil {
		t.Fatal(err)
	}
	r := authorizeAs(t, dest, "dev-admin")
	// Through the configuration's development issuer the identity would be stored under its fixed string, which a
	// flow refuses.
	if _, issuer, err := o.CompleteFlow(context.Background(), f, r); !denied(err) || issuer != "" {
		t.Errorf("a flow returned %q, %v; want the refusal", issuer, err)
	}
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}
