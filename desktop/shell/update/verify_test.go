package update

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aead.dev/minisign"
)

// The fixtures are real signatures made by the Tauri CLI with two throwaway keys (desktop/scripts/testdata, made for
// updater-manifest.py's verifier): the payload signed by key A for version 2.3.0, and the same payload signed by key B.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "scripts", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func fixtureKey(t *testing.T, name string) minisign.PublicKey {
	t.Helper()
	k, err := parsePublicKey(fixture(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestAGoodSignatureForTheAnnouncedVersionIsAccepted(t *testing.T) {
	key := fixtureKey(t, "minisign-test-a.pub")
	payload := []byte(fixture(t, "minisign-payload.txt"))
	sig := strings.TrimSpace(fixture(t, "minisign-payload.txt.sig"))
	if err := verifyPackage(key, payload, sig, "2.3.0"); err != nil {
		t.Fatal(err)
	}
	// the plugin compares as semver once a leading "v" is trimmed
	if err := verifyPackage(key, payload, sig, "v2.3.0"); err != nil {
		t.Fatal(err)
	}
}

func TestASignatureByAnotherKeyIsRefused(t *testing.T) {
	payload := []byte(fixture(t, "minisign-payload.txt"))
	if err := verifyPackage(fixtureKey(t, "minisign-test-b.pub"), payload, strings.TrimSpace(fixture(t, "minisign-payload.txt.sig")), "2.3.0"); !errors.Is(err, ErrBadSignature) {
		t.Fatal(err)
	}
	if err := verifyPackage(fixtureKey(t, "minisign-test-a.pub"), payload, strings.TrimSpace(fixture(t, "minisign-payload.other-key.sig")), "2.3.0"); !errors.Is(err, ErrBadSignature) {
		t.Fatal(err)
	}
	// and the other key's own signature is good under the other key: the check is the key, not the file
	if err := verifyPackage(fixtureKey(t, "minisign-test-b.pub"), payload, strings.TrimSpace(fixture(t, "minisign-payload.other-key.sig")), "2.3.0"); err != nil {
		t.Fatal(err)
	}
}

func TestATamperedPackageIsRefused(t *testing.T) {
	payload := []byte(fixture(t, "minisign-payload.txt"))
	payload[0] ^= 1
	if err := verifyPackage(fixtureKey(t, "minisign-test-a.pub"), payload, strings.TrimSpace(fixture(t, "minisign-payload.txt.sig")), "2.3.0"); !errors.Is(err, ErrBadSignature) {
		t.Fatal(err)
	}
}

func TestAVersionThePackageWasNotSignedForIsRefused(t *testing.T) {
	key := fixtureKey(t, "minisign-test-a.pub")
	payload := []byte(fixture(t, "minisign-payload.txt"))
	sig := strings.TrimSpace(fixture(t, "minisign-payload.txt.sig"))
	for _, v := range []string{"2.3.1", "2.4.0", "2.3.0-rc.1", "9.9.9", ""} {
		if err := verifyPackage(key, payload, sig, v); !errors.Is(err, ErrSignedVersionMismatch) {
			t.Fatalf("%q: %v", v, err)
		}
	}
}

func TestATrustedCommentChangedAfterSigningIsRefused(t *testing.T) {
	key := fixtureKey(t, "minisign-test-a.pub")
	payload := []byte(fixture(t, "minisign-payload.txt"))
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(fixture(t, "minisign-payload.txt.sig")))
	changed := strings.Replace(string(raw), "version:2.3.0", "version:9.9.9", 1)
	if changed == string(raw) {
		t.Fatal("the fixture has no version")
	}
	if err := verifyPackage(key, payload, base64.StdEncoding.EncodeToString([]byte(changed)), "9.9.9"); !errors.Is(err, ErrBadSignature) {
		t.Fatal(err)
	}
}

func TestAMissingOrGarbledSignatureIsRefused(t *testing.T) {
	key := fixtureKey(t, "minisign-test-a.pub")
	payload := []byte(fixture(t, "minisign-payload.txt"))
	sig := strings.TrimSpace(fixture(t, "minisign-payload.txt.sig"))
	raw, _ := base64.StdEncoding.DecodeString(sig)
	for name, s := range map[string]string{
		"empty":            "",
		"not base64":       "not base64 at all!",
		"not minisign":     base64.StdEncoding.EncodeToString([]byte("hello")),
		"raw, not base64":  string(raw),
		"cut short":        sig[:len(sig)/2],
		"with line breaks": sig[:40] + "\n" + sig[40:],
	} {
		if err := verifyPackage(key, payload, s, "2.3.0"); !errors.Is(err, ErrBadSignature) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// sign makes a Tauri-style signature (prehashed, with the trusted comment the Tauri CLI writes) with a throwaway key.
func sign(t *testing.T, priv minisign.PrivateKey, data []byte, trusted string) string {
	t.Helper()
	r := minisign.NewReader(bytes.NewReader(data))
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(r.SignWithComments(priv, trusted, "signature from tauri secret key"))
}

func throwawayKey(t *testing.T) (minisign.PublicKey, minisign.PrivateKey, string) {
	t.Helper()
	pub, priv, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := pub.MarshalText()
	return pub, priv, base64.StdEncoding.EncodeToString(text)
}

func TestASignatureWithNoVersionIsRefused(t *testing.T) {
	pub, priv, _ := throwawayKey(t)
	data := []byte("package")
	if err := verifyPackage(pub, data, sign(t, priv, data, "timestamp:1700000000\tfile:x.tar.gz"), "2.3.0"); !errors.Is(err, ErrMissingSignedVersion) {
		t.Fatal(err)
	}
	if err := verifyPackage(pub, data, sign(t, priv, data, "timestamp:1700000000\tfile:x.tar.gz\tversion:2.3.0"), "2.3.0"); err != nil {
		t.Fatal(err)
	}
	// the plugin compares a version that is not semver as text
	if err := verifyPackage(pub, data, sign(t, priv, data, "version:nightly"), "nightly"); err != nil {
		t.Fatal(err)
	}
	// a legacy (not prehashed) signature verifies too, as the plugin's minisign-verify accepts it (allow_legacy)
	legacy := base64.StdEncoding.EncodeToString(minisign.SignWithComments(priv, data, "version:2.3.0", "legacy"))
	if err := verifyPackage(pub, data, legacy, "2.3.0"); err != nil {
		t.Fatal(err)
	}
}

func TestTheCommittedPublicKeyIsAMinisignKey(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "updater.pub"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsePublicKey(string(b)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "REPLACE-WITH-KEY", base64.StdEncoding.EncodeToString([]byte("untrusted comment: x\nAAAA"))} {
		if _, err := parsePublicKey(bad); err == nil {
			t.Fatalf("%q is a key", bad)
		}
	}
}

func TestVersionsCompareAsSemver(t *testing.T) {
	order := []string{"0.0.1", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "2.3.0", "2.3.1", "2.10.0", "10.0.0"}
	for i := 0; i < len(order); i++ {
		for j := 0; j < len(order); j++ {
			a, _ := parseSemver(order[i])
			b, _ := parseSemver(order[j])
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := a.compare(b); got != want {
				t.Fatalf("%s vs %s: %d", order[i], order[j], got)
			}
		}
	}
	for _, bad := range []string{"", "2", "2.3", "2.3.0.1", "02.3.0", "2.03.0", "2.3.00", "2.3.0-", "2.3.0-01", "2.3.0+", "2.3.0-a..b", " 2.3.0", "2.3.0 ", "v2.3.0", "2.3.x", "-1.0.0"} {
		if _, ok := parseSemver(bad); ok {
			t.Fatalf("%q parsed", bad)
		}
	}
	if v, ok := parseManifestVersion("vv2.3.0"); !ok || v.String() != "2.3.0" {
		t.Fatal("the plugin trims every leading v")
	}
	if v, ok := parseSemver("2.3.0-rc.1+build.5"); !ok || v.String() != "2.3.0-rc.1+build.5" {
		t.Fatal(v)
	}
}
