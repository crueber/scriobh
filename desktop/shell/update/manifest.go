package update

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

// release is latest.json as the Tauri plugin reads it (RemoteRelease): `version` (or its alias `name`), optional
// `notes` and `pub_date` (RFC 3339), and `platforms`, each `{url, signature}`. Only the static form with `platforms` is
// read: the release script writes nothing else, and the plugin's "dynamic" form (one url and signature at the top) is
// refused here.
type release struct {
	version   semver
	platforms map[string]platform
}

type platform struct {
	URL       string
	Signature string
}

var errManifest = errors.New("update: the update server's answer is not a release manifest")

func parseRelease(body []byte) (release, error) {
	var raw struct {
		Version   *string                     `json:"version"`
		Name      *string                     `json:"name"`
		Notes     *string                     `json:"notes"`
		PubDate   *string                     `json:"pub_date"`
		Platforms map[string]*json.RawMessage `json:"platforms"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&raw); err != nil {
		return release{}, errManifest
	}
	if dec.More() {
		return release{}, errManifest
	}
	v := raw.Version
	if v == nil {
		v = raw.Name
	} else if raw.Name != nil {
		return release{}, errManifest // serde refuses a field given twice under its alias
	}
	if v == nil {
		return release{}, errManifest
	}
	ver, ok := parseManifestVersion(*v)
	if !ok {
		return release{}, errManifest
	}
	if raw.PubDate != nil {
		if _, err := time.Parse(time.RFC3339, *raw.PubDate); err != nil {
			return release{}, errManifest
		}
	}
	if raw.Platforms == nil {
		return release{}, errManifest
	}
	r := release{version: ver, platforms: map[string]platform{}}
	for key, msg := range raw.Platforms {
		if msg == nil {
			return release{}, errManifest
		}
		var p struct {
			URL       *string `json:"url"`
			Signature *string `json:"signature"`
		}
		if err := json.Unmarshal(*msg, &p); err != nil || p.URL == nil || p.Signature == nil {
			return release{}, errManifest
		}
		if u, err := url.Parse(*p.URL); err != nil || !u.IsAbs() {
			return release{}, errManifest
		}
		r.platforms[key] = platform{URL: *p.URL, Signature: *p.Signature}
	}
	return r, nil
}

// found is an update this install may take: the announced version, the package's address and signature, and the
// answer it came in (kept with the package, to be rebuilt from at the next start).
type found struct {
	Version   string
	Current   string
	URL       string
	Signature string
	Raw       json.RawMessage
}

type outcome int

const (
	upToDate outcome = iota
	newer
	noPackage
	failed
)

// choose is the plugin's update_from_release: not newer is no update (even with no entry for this computer); newer
// with no entry for this computer's key is "no package" (the plugin's TargetsNotFound, with the version the Tauri
// shell noted in its comparator); otherwise the entry.
func choose(r release, raw json.RawMessage, current semver, cfg Config) (outcome, found) {
	f := found{Version: r.version.String(), Current: current.String(), Raw: raw}
	if r.version.compare(current) <= 0 {
		return upToDate, f
	}
	key := policy.PlatformKey(cfg.OS, cfg.Arch, cfg.Bundle)
	p, ok := r.platforms[key]
	if key == "" || !ok {
		return noPackage, f
	}
	// Only this platform's own file (policy.PackageName): another platform's package, signed and at the right tag,
	// would pass every other check.
	if want := policy.PackageName(key, f.Version); want == "" || !strings.HasSuffix(p.URL, "/"+want) {
		return noPackage, f
	}
	f.URL, f.Signature = p.URL, p.Signature
	return newer, f
}
