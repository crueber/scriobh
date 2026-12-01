// Command scriobh-sign signs the desktop app's update packages and checks those signatures, in the format the
// updaters read: the Go shell's (desktop/shell/update) and the Tauri plugin's, which the installs made before the
// Go shell use for their one update to it. It replaces `tauri signer sign` in the release, so no part of the build
// needs the Tauri command line.
//
//	scriobh-sign sign   --version 2.7.0 FILE...        # writes FILE.sig next to each FILE
//	scriobh-sign verify --version 2.7.0 [--pubkey desktop/updater.pub] FILE...
//	scriobh-sign generate --out PREFIX           # a throwaway key pair for tests: PREFIX.key and PREFIX.key.pub
//
// The format, as the Tauri CLI writes it: the .sig file holds, in base64, a minisign signature made over the BLAKE2b
// hash of the file (the prehashed "ED" form; the legacy "Ed" form is refused by the updaters and by the release), with
// the untrusted comment "signature from tauri secret key" and the trusted comment
// "timestamp:<unix seconds>\tfile:<base name>\tversion:<version>". The version in the trusted comment is what the
// updaters' requireSignedVersion rule compares with the version the manifest announces.
//
// The key: the private key as `tauri signer generate` writes it (a minisign secret key encrypted with scrypt, the
// whole file in base64), from the environment variable named by --key-env (default TAURI_SIGNING_PRIVATE_KEY, the
// release's secret, which keeps its name) or from --key-file, with its password from --password-env (default
// TAURI_SIGNING_PRIVATE_KEY_PASSWORD). The key is never taken from the command line.
//
// verify checks each FILE.sig against the public key (default desktop/updater.pub, the key every install trusts) and
// the version, exactly as the Go updater does before it installs: the release runs it on every package before it
// publishes, so a package the installs would refuse is never published.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"aead.dev/minisign"
)

func main() { os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr)) }

const untrustedComment = "signature from tauri secret key"

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: scriobh-sign sign|verify --version V FILE...")
		return 2
	}
	switch args[0] {
	case "sign":
		return signCmd(args[1:], getenv, stdout, stderr)
	case "verify":
		return verifyCmd(args[1:], stdout, stderr)
	case "generate":
		return generateCmd(args[1:], getenv, stdout, stderr)
	}
	fmt.Fprintln(stderr, "usage: scriobh-sign sign|verify --version V FILE...")
	return 2
}

func signCmd(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("sign", flag.ContinueOnError)
	fl.SetOutput(stderr)
	version := fl.String("version", "", "the app version the packages are for (bound into each signature)")
	keyEnv := fl.String("key-env", "TAURI_SIGNING_PRIVATE_KEY", "the environment variable holding the private key")
	keyFile := fl.String("key-file", "", "a file holding the private key, instead of the environment")
	passEnv := fl.String("password-env", "TAURI_SIGNING_PRIVATE_KEY_PASSWORD", "the environment variable holding the key's password")
	if err := fl.Parse(args); err != nil || fl.NArg() == 0 || !plainVersion(*version) {
		fmt.Fprintln(stderr, "usage: scriobh-sign sign --version V [--key-file F] FILE...")
		return 2
	}
	key, err := loadKey(*keyFile, getenv(*keyEnv), getenv(*passEnv))
	if err != nil {
		fmt.Fprintln(stderr, "scriobh-sign:", err)
		return 1
	}
	for _, f := range fl.Args() {
		sig, err := signFile(key, f, *version, time.Now())
		if err == nil {
			err = os.WriteFile(f+".sig", sig, 0o644)
		}
		if err != nil {
			fmt.Fprintln(stderr, "scriobh-sign:", err)
			return 1
		}
		fmt.Fprintf(stdout, "signed %s for version %s\n", filepath.Base(f), *version)
	}
	return 0
}

func verifyCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("verify", flag.ContinueOnError)
	fl.SetOutput(stderr)
	version := fl.String("version", "", "the version each signature must name")
	pub := fl.String("pubkey", "desktop/updater.pub", "the public key file (as committed: the key's text in base64)")
	if err := fl.Parse(args); err != nil || fl.NArg() == 0 || !plainVersion(*version) {
		fmt.Fprintln(stderr, "usage: scriobh-sign verify --version V [--pubkey F] FILE...")
		return 2
	}
	stamped, err := os.ReadFile(*pub)
	if err != nil {
		fmt.Fprintln(stderr, "scriobh-sign:", err)
		return 1
	}
	key, err := parsePublicKey(string(stamped))
	if err != nil {
		fmt.Fprintln(stderr, "scriobh-sign:", err)
		return 1
	}
	failed := 0
	for _, f := range fl.Args() {
		if err := verifyFile(key, f, *version); err != nil {
			fmt.Fprintf(stderr, "scriobh-sign: %s: %v\n", f, err)
			failed++
			continue
		}
		fmt.Fprintf(stdout, "verified %s for version %s\n", filepath.Base(f), *version)
	}
	if failed > 0 {
		return 1
	}
	return 0
}

// generateCmd writes a key pair in the format `tauri signer generate` writes: PREFIX.key holds the encrypted secret
// key's minisign text in base64, PREFIX.key.pub the public key's minisign text in base64 (the form an app is built with).
// For tests and staging only; the release key was made once and is kept by the owner (docs/UPDATES.md, "Signing").
func generateCmd(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("generate", flag.ContinueOnError)
	fl.SetOutput(stderr)
	out := fl.String("out", "", "the files to write: OUT.key and OUT.key.pub (never overwritten)")
	passEnv := fl.String("password-env", "TAURI_SIGNING_PRIVATE_KEY_PASSWORD", "the environment variable holding the password")
	if err := fl.Parse(args); err != nil || fl.NArg() > 0 || *out == "" {
		fmt.Fprintln(stderr, "usage: scriobh-sign generate --out PREFIX")
		return 2
	}
	pub, priv, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(stderr, "scriobh-sign:", err)
		return 1
	}
	enc, err := minisign.EncryptKey(getenv(*passEnv), priv)
	if err != nil {
		fmt.Fprintln(stderr, "scriobh-sign:", err)
		return 1
	}
	pubText, err := pub.MarshalText()
	if err != nil {
		fmt.Fprintln(stderr, "scriobh-sign:", err)
		return 1
	}
	pubFile := strings.TrimRight(string(pubText), "\n") + "\n" // MarshalText writes the comment line and the key
	for name, body := range map[string]string{
		*out + ".key":     base64.StdEncoding.EncodeToString(enc),
		*out + ".key.pub": base64.StdEncoding.EncodeToString([]byte(pubFile)),
	} {
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_, err = f.WriteString(body)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, "scriobh-sign:", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "wrote %s.key and %s.key.pub (key id %X)\n", *out, *out, pub.ID())
	return 0
}

// plainVersion: the semver core the release uses (2.7.0, 2.7.0-rc.1), nothing that could break the comment's fields.
func plainVersion(v string) bool {
	if v == "" || strings.ContainsAny(v, "\t\r\n: ") {
		return false
	}
	return v[0] >= '0' && v[0] <= '9'
}

// loadKey reads the private key as `tauri signer generate` writes it: the minisign secret key file, encrypted, in
// base64 (a file may also hold the minisign text itself).
func loadKey(file, env, password string) (minisign.PrivateKey, error) {
	raw := []byte(env)
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return minisign.PrivateKey{}, err
		}
		raw = b
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return minisign.PrivateKey{}, errors.New("no private key (set the key's environment variable, or --key-file)")
	}
	text := raw
	if !bytes.HasPrefix(raw, []byte("untrusted comment:")) {
		dec, err := base64.StdEncoding.DecodeString(string(raw))
		if err != nil {
			return minisign.PrivateKey{}, errors.New("the private key is neither minisign text nor base64 of it")
		}
		text = dec
	}
	key, err := minisign.DecryptKey(password, text)
	if err != nil {
		return minisign.PrivateKey{}, fmt.Errorf("the private key could not be opened (wrong password?): %w", err)
	}
	return key, nil
}

// signFile makes the .sig content for one file: the prehashed signature, with Tauri's comments, in base64.
func signFile(key minisign.PrivateKey, path, version string, now time.Time) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := minisign.NewReader(f)
	if _, err := io.Copy(io.Discard, r); err != nil {
		return nil, err
	}
	trusted := "timestamp:" + strconv.FormatInt(now.Unix(), 10) + "\tfile:" + filepath.Base(path) + "\tversion:" + version
	sig := r.SignWithComments(key, trusted, untrustedComment)
	return []byte(base64.StdEncoding.EncodeToString(sig)), nil
}

// parsePublicKey reads desktop/updater.pub: the minisign public key file in base64 (the form Tauri stamps into the app).
func parsePublicKey(stamped string) (minisign.PublicKey, error) {
	var k minisign.PublicKey
	text, err := base64.StdEncoding.DecodeString(strings.TrimSpace(stamped))
	if err != nil {
		return k, errors.New("the public key is not base64")
	}
	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	if err := k.UnmarshalText([]byte(strings.TrimSpace(lines[len(lines)-1]))); err != nil {
		return k, fmt.Errorf("the public key: %w", err)
	}
	return k, nil
}

// verifyFile checks FILE.sig: the prehashed form only, the signature over the file and over the trusted comment, then
// the version the trusted comment names.
func verifyFile(key minisign.PublicKey, path, version string) error {
	sigB64, err := os.ReadFile(path + ".sig")
	if err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
	if err != nil {
		return errors.New("the signature is not base64")
	}
	var sig minisign.Signature
	if err := sig.UnmarshalText(raw); err != nil {
		return fmt.Errorf("the signature: %w", err)
	}
	if sig.Algorithm != minisign.HashEdDSA {
		return errors.New("the signature is the legacy unhashed form")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := minisign.NewReader(f)
	if _, err := io.Copy(io.Discard, r); err != nil {
		return err
	}
	if !r.Verify(key, raw) {
		return errors.New("the signature does not verify against the public key")
	}
	got := ""
	for _, field := range strings.Split(sig.TrustedComment, "\t") {
		if v, ok := strings.CutPrefix(field, "version:"); ok {
			got = v
		}
	}
	if got != version {
		return fmt.Errorf("the signature is for version %q, not %q", got, version)
	}
	return nil
}
