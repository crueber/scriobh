package main

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aead.dev/minisign"
)

func runIt(t *testing.T, env map[string]string, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, func(k string) string { return env[k] }, &out, &errb)
	return code, out.String() + errb.String()
}

// A key made by generate signs a package that verify accepts for its version and refuses for any other, after a
// changed byte, and in the legacy unhashed form.
func TestSignAndVerifyTheWayTheUpdatersDo(t *testing.T) {
	if raceDetector {
		t.Skip("the key's scrypt under the race detector needs more memory than a CI container has; the plain run (make desktop-test-core, every push) covers this")
	}
	dir := t.TempDir()
	env := map[string]string{"TAURI_SIGNING_PRIVATE_KEY_PASSWORD": "pw"}
	if code, msg := runIt(t, env, "generate", "--out", filepath.Join(dir, "k")); code != 0 {
		t.Fatal(msg)
	}
	key, err := os.ReadFile(filepath.Join(dir, "k.key"))
	if err != nil {
		t.Fatal(err)
	}
	env["TAURI_SIGNING_PRIVATE_KEY"] = string(key)
	pkg := filepath.Join(dir, "Scriobh_2.7.0_aarch64.app.tar.gz")
	if err := os.WriteFile(pkg, bytes.Repeat([]byte("package "), 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, msg := runIt(t, env, "sign", "--version", "2.7.0", pkg); code != 0 {
		t.Fatal(msg)
	}
	sig, _ := os.ReadFile(pkg + ".sig")
	text, _ := base64.StdEncoding.DecodeString(string(sig))
	if !strings.Contains(string(text), "untrusted comment: signature from tauri secret key\n") ||
		!strings.Contains(string(text), "\tfile:Scriobh_2.7.0_aarch64.app.tar.gz\tversion:2.7.0\n") {
		t.Fatalf("not the Tauri layout:\n%s", text)
	}
	pub := filepath.Join(dir, "k.key.pub")
	if code, msg := runIt(t, nil, "verify", "--version", "2.7.0", "--pubkey", pub, pkg); code != 0 {
		t.Fatal(msg)
	}
	if code, _ := runIt(t, nil, "verify", "--version", "2.7.1", "--pubkey", pub, pkg); code == 0 {
		t.Error("a signature for 2.7.0 verified as 2.7.1")
	}
	// The wrong password is refused, and no key is taken from a missing variable.
	if code, _ := runIt(t, map[string]string{"TAURI_SIGNING_PRIVATE_KEY": string(key), "TAURI_SIGNING_PRIVATE_KEY_PASSWORD": "no"}, "sign", "--version", "2.7.0", pkg); code == 0 {
		t.Error("signed with the wrong password")
	}
	if code, _ := runIt(t, nil, "sign", "--version", "2.7.0", pkg); code == 0 {
		t.Error("signed with no key")
	}
	// One changed byte.
	b, _ := os.ReadFile(pkg)
	b[100] ^= 1
	_ = os.WriteFile(pkg, b, 0o644)
	if code, _ := runIt(t, nil, "verify", "--version", "2.7.0", "--pubkey", pub, pkg); code == 0 {
		t.Error("a changed package verified")
	}
	b[100] ^= 1
	_ = os.WriteFile(pkg, b, 0o644)
	// The legacy unhashed form, made with the same key, is refused.
	priv, err := loadKey("", string(key), "pw")
	if err != nil {
		t.Fatal(err)
	}
	legacy := minisign.SignWithComments(priv, b, "timestamp:1\tfile:x\tversion:2.7.0", untrustedComment)
	_ = os.WriteFile(pkg+".sig", []byte(base64.StdEncoding.EncodeToString(legacy)), 0o644)
	if code, msg := runIt(t, nil, "verify", "--version", "2.7.0", "--pubkey", pub, pkg); code == 0 || !strings.Contains(msg, "legacy") {
		t.Errorf("the legacy form verified: %s", msg)
	}
}

// The release key's committed public key parses (the file every install trusts).
func TestTheCommittedPublicKeyParses(t *testing.T) {
	raw, err := os.ReadFile("../../../updater.pub")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsePublicKey(string(raw)); err != nil {
		t.Fatal(err)
	}
}
