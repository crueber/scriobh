package update

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf8"

	"aead.dev/minisign"
)

var (
	ErrBadKey                = errors.New("update: the public key is not a minisign public key")
	ErrBadSignature          = errors.New("update: the signature does not match the package and the key")
	ErrMissingSignedVersion  = errors.New("update: the signature names no version")
	ErrSignedVersionMismatch = errors.New("update: the package was signed for another version")
)

// decodeBase64 is base64 as the plugin decodes it: standard alphabet, padded, and nothing else (Go's decoder would
// skip line breaks; the Rust one refuses them), and the result must be UTF-8 text.
func decodeBase64(s string) ([]byte, bool) {
	if strings.ContainsAny(s, " \t\r\n") {
		return nil, false
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || !utf8.Valid(b) {
		return nil, false
	}
	return b, true
}

// parsePublicKey reads the stamped key: the base64 of a minisign public key file (desktop/updater.pub).
func parsePublicKey(stamped string) (minisign.PublicKey, error) {
	var k minisign.PublicKey
	raw, ok := decodeBase64(strings.TrimSpace(stamped))
	if !ok {
		return k, ErrBadKey
	}
	if err := k.UnmarshalText(raw); err != nil {
		return k, ErrBadKey
	}
	return k, nil
}

// signedVersion reads the `version` field out of a signature's trusted comment, which the Tauri CLI writes as
// tab-separated key:value pairs (`timestamp:1700000000\tfile:app.tar.gz\tversion:1.2.3`).
func signedVersion(trustedComment string) (string, bool) {
	for _, field := range strings.Split(trustedComment, "\t") {
		if v, ok := strings.CutPrefix(field, "version:"); ok {
			return v, true
		}
	}
	return "", false
}

// verifyPackage is the plugin's verify_signature with requireSignedVersion on, as the Tauri shell had it (and as the
// plugin forces for a restored update): the manifest's signature is the base64 of a whole minisign .sig; Verify checks
// the signature of the file and the global signature over the trusted comment (and the key id); only then is the
// trusted comment read, and its version must be the announced one.
func verifyPackage(key minisign.PublicKey, data []byte, signatureB64, announced string) error {
	raw, ok := decodeBase64(signatureB64)
	if !ok {
		return ErrBadSignature
	}
	var sig minisign.Signature
	if err := sig.UnmarshalText(raw); err != nil {
		return ErrBadSignature
	}
	if !minisign.Verify(key, data, raw) {
		return ErrBadSignature
	}
	signed, ok := signedVersion(sig.TrustedComment)
	if !ok {
		return ErrMissingSignedVersion
	}
	if !sameVersion(signed, announced) {
		return ErrSignedVersionMismatch
	}
	return nil
}
