package update

import (
	"runtime"

	"github.com/crueber/scriobh/desktop/shell/datadir"

	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

// The build's values, set only by the linker:
//
//	go build -ldflags "\
//	  -X github.com/crueber/scriobh/desktop/shell/update.endpoint=https://github.com/<owner>/<repo>/releases/latest/download/latest.json \
//	  -X github.com/crueber/scriobh/desktop/shell/update.publicKey=$(cat desktop/updater.pub) \
//	  -X github.com/crueber/scriobh/desktop/shell/update.bundle=app \
//	  -X github.com/crueber/scriobh/desktop/shell/update.version=2.6.0"
//
// They are unexported so that no code in the program can change them; nothing reads an update source from a flag, a
// variable or a file. An empty endpoint (a local build, a build from source, the forge's builds) means the updater is
// off and makes no request at all. publicKey is the contents of desktop/updater.pub (the base64 of a minisign public
// key file, as Tauri's configuration holds it), or a staging repository's UPDATER_PUBKEY. bundle is the package kind:
// app, nsis, appimage or deb (anything else is unknown, and only told). version is the app's version, the tag's without
// its "v".
var (
	endpoint  string
	publicKey string
	bundle    string
	version   string
)

// BuildVersion is the version stamped into this build ("" when none was).
func BuildVersion() string { return version }

// Config is what an Updater runs on. BuildConfig gives the build's; tests make their own.
type Config struct {
	// Endpoint is the update address. "" means no updater.
	Endpoint string
	// PublicKey is the base64 of the minisign public key file the packages must be signed with.
	PublicKey string
	// Version is the running version.
	Version string
	// Bundle is how this program was packaged.
	Bundle policy.Bundle
	// OS and Arch pick the install path and the manifest's platform key (Arch is a GOARCH).
	OS   policy.OS
	Arch string
	// MarkersDir holds the answer and the clock; CacheDir holds the kept update (in its `update` folder). Either ""
	// means it is not kept, as when the Tauri shell could not resolve its folder: then nothing is checked by itself.
	MarkersDir, CacheDir string
}

// BuildConfig is this build's configuration: the linker's values, this system, and the folders the Tauri shell used. A
// development build (W2's `dev` tag) points the folders somewhere temporary instead, as the Tauri shell did.
func BuildConfig() Config {
	c := Config{
		Endpoint:  endpoint,
		PublicKey: publicKey,
		Version:   version,
		Bundle:    policy.ParseBundle(bundle),
		OS:        policy.CurrentOS(),
		Arch:      runtime.GOARCH,
	}
	if devFolders {
		c.MarkersDir, c.CacheDir = datadir.DevOwnDir(false), datadir.DevOwnDir(true)
		return c
	}
	if d, err := policy.MarkersDir(); err == nil {
		c.MarkersDir = d
	}
	if d, err := policy.CacheDir(); err == nil {
		c.CacheDir = d
	}
	return c
}
