//go:build !dev

package app

import (
	"strings"
	"testing"

	"github.com/crueber/scriobh/desktop/shell/keychain"
)

// A release build takes no switch: every argument is left for deeplink, the data folder is the system's and the
// keychain entry is the app's.
func TestAReleaseBuildTakesNoSwitch(t *testing.T) {
	args := []string{"--sidecar", "/tmp/s", "--data-dir", "/tmp/x", "--keychain-service", "x", "--auto-dialogs", "/tmp/a", "--update-now", "--press-quit", "scriobh://open/"}
	o, rest := parseOptions(args)
	if o != (Options{KeychainService: keychain.Service}) {
		t.Fatalf("%+v", o)
	}
	if strings.Join(rest, " ") != strings.Join(args, " ") {
		t.Fatalf("rest %v", rest)
	}
	if uniqueID != "app.scriobh" || devBuild {
		t.Fatal("a release build is not the app")
	}
}
