// The Windows Credential Manager format of keyring 4.2, in plain Go so that its tests run on every platform.

package keychain

import (
	"encoding/binary"
	"unicode/utf16"
)

// encodeUTF16LE is a password as keyring's Windows store writes it: UTF-16, little-endian, no terminator.
func encodeUTF16LE(s string) []byte {
	units := utf16.Encode([]rune(s))
	b := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(b[2*i:], u)
	}
	return b
}

// decodeUTF16LE reads it back as keyring does: an odd length, or a surrogate without its pair, is not a password.
func decodeUTF16LE(b []byte) (string, bool) {
	if len(b)%2 != 0 {
		return "", false
	}
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	for i := 0; i < len(units); i++ {
		u := units[i]
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			if i+1 >= len(units) || units[i+1] < 0xDC00 || units[i+1] > 0xDFFF {
				return "", false
			}
			i++
		case u >= 0xDC00 && u <= 0xDFFF:
			return "", false
		}
	}
	return string(utf16.Decode(units)), true
}

// target is the credential's target name on Windows: keyring's default "<user>.<service>", with no prefix or suffix.
func target(service string) string { return Account + "." + service }
