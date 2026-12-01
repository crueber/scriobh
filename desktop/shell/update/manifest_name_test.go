package update

import (
	"testing"

	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

// A manifest entry is taken only when it names this platform's own file: every package of a release is signed with the
// same key and version and sits at the same tag, so another platform's package would pass every other check.
func TestAManifestEntryMustNameThisPlatformsOwnPackage(t *testing.T) {
	cfg := Config{Version: "2.3.0", Bundle: policy.App, OS: policy.Macos, Arch: "arm64"}
	base := "https://github.com/o/r/releases/download/v2.4.0/"
	for file, want := range map[string]outcome{
		"Scriobh_2.4.0_aarch64.app.tar.gz":               newer,
		"Scriobh_2.4.0_x86_64.app.tar.gz":                noPackage, // the Intel app, for an Apple-silicon Mac
		"Scriobh_2.4.1_aarch64.app.tar.gz":               noPackage, // another version's name
		"scriobh-desktop-v2.4.0-windows-amd64-setup.exe": noPackage,
	} {
		body := []byte(`{"version":"2.4.0","platforms":{"darwin-aarch64-app":{"url":"` + base + file + `","signature":"x"}}}`)
		r, err := parseRelease(body)
		if err != nil {
			t.Fatal(err)
		}
		cur, _ := parseSemver("2.3.0")
		if got, _ := choose(r, body, cur, cfg); got != want {
			t.Errorf("%s: outcome %v, want %v", file, got, want)
		}
	}
	for key, name := range map[string]string{
		"darwin-aarch64-app": "Scriobh_2.4.0_aarch64.app.tar.gz", "darwin-x86_64-app": "Scriobh_2.4.0_x86_64.app.tar.gz",
		"windows-x86_64-nsis": "scriobh-desktop-v2.4.0-windows-amd64-setup.exe", "linux-x86_64-appimage": "Scriobh_2.4.0_amd64.AppImage",
		"linux-x86_64-deb": "Scriobh_2.4.0_amd64.deb", "darwin-universal-app": "",
	} {
		if got := policy.PackageName(key, "2.4.0"); got != name {
			t.Errorf("PackageName(%s) = %q, want %q (desktop/scripts/updater-manifest.py's legs)", key, got, name)
		}
	}
}
