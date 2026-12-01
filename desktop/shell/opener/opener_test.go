package opener

import "testing"

// Only web and mail addresses, printable, are handed to the system; nothing is opened by this test.
func TestOnlyWebAndMailAddressesAreOpenable(t *testing.T) {
	for _, s := range []string{"http://127.0.0.1:50123/desktop/signin/start?ticket=abc", "https://example.com/a?b#c", "mailto:a@example.com", "HTTPS://EXAMPLE.COM/"} {
		if !openable(s) {
			t.Errorf("%s is refused", s)
		}
	}
	for _, s := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "http://a b/", "http://a\nb/", "-a http://x/", "--args", "http://é.example/", "ftp://x/"} {
		if openable(s) {
			t.Errorf("%q is openable", s)
		}
		if err := OpenURL(s); err != ErrNotAnAddress {
			t.Errorf("%q: %v", s, err)
		}
	}
}
