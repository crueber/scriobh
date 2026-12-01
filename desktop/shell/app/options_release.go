//go:build !dev

package app

import "github.com/crueber/scriobh/desktop/shell/keychain"

// devBuild is false in a release build: no switch, no note, the system's folders.
const devBuild = false

// uniqueID is the single-instance name: the bundle identifier.
const uniqueID = "app.scriobh"

// parseOptions takes nothing from the command line in a release build: every argument is left for deeplink.
func parseOptions(args []string) (Options, []string) {
	return Options{KeychainService: keychain.Service}, args
}
