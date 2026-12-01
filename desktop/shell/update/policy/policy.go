// Package policy is what the update feature decides, as functions of plain values, so that every branch is tested on
// one machine whatever it runs on (docs/UPDATES.md): which packages install and which only notify, whether the person
// has said yes, when a check is due, whether the app is somewhere it can be replaced, how long to wait for the pages to
// save, and the words. Nothing here touches the network, the window or an installer.
//
// It is a port of desktop/src-tauri/src/update_policy.rs; desktop/shell/update/TESTS.md maps each Rust test to its Go one.
package policy

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
)

// ---- which package updates how ------------------------------------------------------------------------------

// OS is the operating system, as far as updates care.
type OS int

const (
	Macos OS = iota
	Windows
	Linux
	Other
)

func (o OS) String() string {
	switch o {
	case Macos:
		return "macos"
	case Windows:
		return "windows"
	case Linux:
		return "linux"
	}
	return "other"
}

// CurrentOS is the system this program was built for.
func CurrentOS() OS { return osOf(runtime.GOOS) }

func osOf(goos string) OS {
	switch goos {
	case "darwin":
		return Macos
	case "windows":
		return Windows
	case "linux":
		return Linux
	}
	return Other
}

// Bundle is how this binary was packaged. Tauri's bundler patched it into the binary; the Go shell has it stamped at
// build time (update.bundle, through -ldflags -X).
type Bundle int

const (
	// Unknown is the zero value: not recorded (a development build, a build from source, a package the release scripts
	// did not make), or a kind this shell has no name for.
	Unknown Bundle = iota
	App
	Nsis
	Msi
	AppImage
	Deb
	Rpm
)

// ParseBundle reads the stamped bundle kind. Anything but the exact lower-case names is Unknown.
func ParseBundle(s string) Bundle {
	switch s {
	case "app":
		return App
	case "nsis":
		return Nsis
	case "msi":
		return Msi
	case "appimage":
		return AppImage
	case "deb":
		return Deb
	case "rpm":
		return Rpm
	}
	return Unknown
}

// String is the installer name Tauri appends to a platform key (`app`, `nsis`, …), or "" for Unknown.
func (b Bundle) String() string {
	switch b {
	case App:
		return "app"
	case Nsis:
		return "nsis"
	case Msi:
		return "msi"
	case AppImage:
		return "appimage"
	case Deb:
		return "deb"
	case Rpm:
		return "rpm"
	}
	return ""
}

// Kind is what an update does on this install.
type Kind int

const (
	// Notify: the app says that a newer version exists and never installs it. A .deb is the package manager's to install
	// (the Tauri plugin's own .deb path runs dpkg as root and asks for a password), an .rpm likewise, and a binary whose
	// package is not known has no way to be replaced that this shell can vouch for. Notify is the zero value.
	Notify Kind = iota
	// Install: the app replaces itself.
	Install
)

// KindOf is which kind of update this install gets: a pure function of the system and the bundle.
func KindOf(o OS, b Bundle) Kind {
	switch {
	case o == Macos && b == App, o == Windows && b == Nsis, o == Linux && b == AppImage:
		return Install
	}
	return Notify
}

// InstallPermit is the proof that this install is one that replaces itself. The call that installs a package takes one,
// and the only way to make a valid one is NewInstallPermit, so a .deb, an .rpm or an unknown bundle cannot reach it. The
// zero value, which any package can write, is not valid: install.Package refuses it.
type InstallPermit struct {
	granted *permit
}

type permit struct {
	os     OS
	bundle Bundle
}

// NewInstallPermit gives a permit only when KindOf says Install.
func NewInstallPermit(o OS, b Bundle) (InstallPermit, bool) {
	if KindOf(o, b) != Install {
		return InstallPermit{}, false
	}
	return InstallPermit{granted: &permit{os: o, bundle: b}}, true
}

// Valid is whether the permit was made by NewInstallPermit.
func (p InstallPermit) Valid() bool { return p.granted != nil }

// Bundle is the bundle the permit was given for (Unknown for an invalid permit).
func (p InstallPermit) Bundle() Bundle {
	if p.granted == nil {
		return Unknown
	}
	return p.granted.bundle
}

// OS is the system the permit was given for (Other for an invalid permit).
func (p InstallPermit) OS() OS {
	if p.granted == nil {
		return Other
	}
	return p.granted.os
}

// PlatformKey is the key of latest.json's `platforms` this install reads: `{os}-{arch}-{installer}`, as the Tauri plugin
// names them (`darwin-aarch64-app`, `darwin-x86_64-app`, `windows-x86_64-nsis`, `linux-x86_64-appimage`,
// `linux-x86_64-deb`). Never a bare `{os}-{arch}`: with no bundle kind there is no key, and "" is returned (the plugin
// would fall back to the bare key, and with it to the AppImage installer; docs/UPDATES.md "What the research changed", 1).
// goarch is runtime.GOARCH, so a universal macOS binary reads the key of the slice that runs, as the plugin does.
func PlatformKey(o OS, goarch string, b Bundle) string {
	var osName string
	switch o {
	case Macos:
		osName = "darwin"
	case Windows:
		osName = "windows"
	case Linux:
		osName = "linux"
	default:
		return ""
	}
	var arch string
	switch goarch {
	case "386":
		arch = "i686"
	case "amd64":
		arch = "x86_64"
	case "arm":
		arch = "armv7"
	case "arm64":
		arch = "aarch64"
	case "riscv64":
		arch = "riscv64"
	default:
		return ""
	}
	if b.String() == "" {
		return ""
	}
	return osName + "-" + arch + "-" + b.String()
}

// ---- the person's answer, and the clock ---------------------------------------------------------------------

// Consent is what the person has said about checking by itself. Kept in the shell, as markers in its own configuration
// folder (never in the server: it takes no part in an update, and a page must have no say over a program that installs
// code).
type Consent int

const (
	// Unasked: never asked, or an answer that could not be kept. Nothing is checked by itself.
	Unasked Consent = iota
	Yes
	// No: asked and answered no (or the question was closed). Final until the person turns it on.
	No
)

func (c Consent) String() string {
	switch c {
	case Yes:
		return "yes"
	case No:
		return "no"
	}
	return "unasked"
}

const (
	markerAsked     = "updates-asked"
	markerAutomatic = "updates-automatic"
	markerLastCheck = "updates-last-check"
	markerFailed    = "updates-failed"
)

// Markers are the answer, the time of the last attempt and a failed install, as files in one folder (MarkersDir: the
// same folder the Tauri shell used, so an answer given there carries over).
type Markers struct {
	dir string
}

// NewMarkers keeps the markers in dir.
func NewMarkers(dir string) Markers { return Markers{dir: dir} }

// Dir is the folder the markers are in.
func (m Markers) Dir() string { return m.dir }

func isFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// Consent reads the answer: "asked" and "automatic" is Yes, "asked" alone is No, and no "asked" is Unasked whatever else
// is there.
func (m Markers) Consent() Consent {
	asked := isFile(filepath.Join(m.dir, markerAsked))
	automatic := isFile(filepath.Join(m.dir, markerAutomatic))
	switch {
	case !asked:
		return Unasked
	case automatic:
		return Yes
	}
	return No
}

// Answer keeps the answer. An error means it could not be kept; then nothing is checked by itself. A "no" that could
// not be carried out (the marker could not be removed) is an error too, never a silent success: the caller reads
// Consent again and says what is true.
func (m Markers) Answer(yes bool) error {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}
	if yes {
		// The automatic marker first: a crash between the two files must not leave "asked, no" for a yes.
		if err := os.WriteFile(filepath.Join(m.dir, markerAutomatic), nil, 0o644); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(m.dir, markerAsked), nil, 0o644)
	}
	if err := os.Remove(filepath.Join(m.dir, markerAutomatic)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.WriteFile(filepath.Join(m.dir, markerAsked), nil, 0o644)
}

// LastCheck is when a check was last tried: the modification time of a marker. ok is false if never.
func (m Markers) LastCheck() (time.Time, bool) {
	fi, err := os.Stat(filepath.Join(m.dir, markerLastCheck))
	if err != nil {
		return time.Time{}, false
	}
	return fi.ModTime(), true
}

// RecordAttempt sets the time of the last attempt.
func (m Markers) RecordAttempt(at time.Time) error {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(m.dir, markerLastCheck)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chtimes(path, at, at)
}

// NoteFailure keeps the version of an install that failed after it was started, to be said once at the next start.
func (m Markers) NoteFailure(version string) {
	_ = os.MkdirAll(m.dir, 0o755)
	_ = os.WriteFile(filepath.Join(m.dir, markerFailed), []byte(version), 0o644)
}

// FailurePending is whether a failed install waits to be said.
func (m Markers) FailurePending() bool { return isFile(filepath.Join(m.dir, markerFailed)) }

// TakeFailure reads the failed install's version and forgets it, so it is said once.
func (m Markers) TakeFailure() (string, bool) {
	path := filepath.Join(m.dir, markerFailed)
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	_ = os.Remove(path)
	v := strings.TrimSpace(string(b))
	return v, v != ""
}

const (
	// StartDelay is how soon after the window is up the first check may be made.
	StartDelay = 30 * time.Second
	// Interval is how long between checks.
	Interval = 24 * time.Hour
	// Poll is how often the schedule looks again at the person's answer, so that the Help switch takes effect within this.
	Poll = 30 * time.Second
)

// WaitBeforeCheck is how long until a check by itself is due; ok is false when none may be made: only after a yes, not
// sooner than StartDelay after the start, and not sooner than Interval after the last attempt (made or failed). A last
// attempt that is in the future (the clock was set back) counts for at most a day, so one wrong clock cannot silence
// checks for longer than that.
func WaitBeforeCheck(consent Consent, last time.Time, hasLast bool, now time.Time, sinceStart time.Duration) (time.Duration, bool) {
	if consent != Yes {
		return 0, false
	}
	fromStart := StartDelay - sinceStart
	if fromStart < 0 {
		fromStart = 0
	}
	var fromLast time.Duration
	if hasLast {
		fromLast = last.Add(Interval).Sub(now)
		if fromLast < 0 {
			fromLast = 0
		}
		if fromLast > Interval {
			fromLast = Interval
		}
	}
	return max(fromStart, fromLast), true
}

// ScheduleEnv is what the schedule runs on: the real one is the shell's markers, the system clock and the updater; a
// test's is a clock that moves when it waits.
type ScheduleEnv interface {
	Consent() Consent
	LastCheck() (time.Time, bool)
	RecordAttempt(at time.Time)
	Now() time.Time
	// Wait waits, and says whether to go on (false ends the schedule: the app is quitting).
	Wait(d time.Duration) bool
	Check()
}

// RunSchedule is the loop that makes the daily check. An attempt is recorded before it is made, so one that never
// returns still counts, and it is also kept in memory, so a marker that cannot be written does not turn into a check
// every half minute.
func RunSchedule(env ScheduleEnv) {
	started := env.Now()
	var attempted time.Time
	hasAttempted := false
	for {
		now := env.Now()
		last, hasLast := env.LastCheck()
		if hasAttempted && (!hasLast || attempted.After(last)) {
			last, hasLast = attempted, true
		}
		since := now.Sub(started)
		if since < 0 {
			since = 0
		}
		d, ok := WaitBeforeCheck(env.Consent(), last, hasLast, now, since)
		switch {
		case !ok:
			if !env.Wait(Poll) {
				return
			}
		case d == 0:
			attempted, hasAttempted = now, true
			env.RecordAttempt(now)
			env.Check()
		default:
			if !env.Wait(min(d, Poll)) {
				return
			}
		}
	}
}

// ---- the menu's item ----------------------------------------------------------------------------------------

// Stage is where an update stands.
type Stage int

const (
	Idle Stage = iota
	// Downloading: a newer version is being downloaded in the background.
	Downloading
	// Ready: downloaded and checked against the key; Restart to Update installs it.
	Ready
	// Available: a newer version exists that this install does not install by itself, or that has no download for
	// this computer.
	Available
	// DownloadFailed: the download of this version failed. A failure that came too late to be put in a dialog is told
	// here, in the menu, and the item tries again.
	DownloadFailed
)

// Why an available version is not downloaded and installed by the app.
type Why int

const (
	// NotByItself: this install is a .deb, an Arch package or something whose package is not known: it is told, never
	// changed.
	NotByItself Why = iota
	// NoPackage: the manifest names the version but has no package for this computer.
	NoPackage
)

// Phase is where an update stands, as the menu says it. Version is empty for Idle; Why matters for Available only.
type Phase struct {
	Stage   Stage
	Version string
	Why     Why
}

// Label is the text of the menu's update item and whether it can be chosen. A version is shown cleaned (Shown).
func Label(p Phase) (string, bool) {
	v := Shown(p.Version, 40, false)
	switch p.Stage {
	case Downloading:
		return "Downloading Scríobh " + v + "…", false
	case Ready:
		return "Restart to Update to " + v + "…", true
	case Available:
		return "Scríobh " + v + " Is Available…", true
	case DownloadFailed:
		return "Download of Scríobh " + v + " Failed. Try Again…", true
	}
	return "Check for Updates…", true
}

// isDeceptive is the set of characters that change the direction or the joining of the text around them, or are
// invisible (the same set as filename.rs's is_deceptive, kept here so this package depends on nothing of the shell's).
func isDeceptive(c rune) bool {
	switch {
	case c == 0x00AD, c == 0x061C, c == 0x180E,
		c >= 0x200B && c <= 0x200F,
		c >= 0x202A && c <= 0x202E,
		c == 0x2028, c == 0x2029,
		c >= 0x2060 && c <= 0x2069,
		c == 0xFEFF,
		c >= 0xFFF9 && c <= 0xFFFB,
		c >= 0xE0000 && c <= 0xE007F:
		return true
	}
	return false
}

// Shown is text from outside, made safe to show: printable, one line unless lines, and at most max characters (then
// an ellipsis).
func Shown(text string, max int, lines bool) string {
	var b strings.Builder
	n := 0
	for _, c := range text {
		if (lines && c == '\n') || (!unicode.IsControl(c) && !isDeceptive(c)) {
			b.WriteRune(c)
			n++
		}
	}
	clean := b.String()
	if n <= max {
		return clean
	}
	r := []rune(clean)
	return string(r[:max]) + "…"
}

// UpdateSource is the host updates come from, or ok false when this build has no real update source: an empty or
// placeholder key, or an address that is not https or names a reserved host. Only a release build for a tag has one.
func UpdateSource(pubkey, endpoint string) (string, bool) {
	if strings.TrimSpace(pubkey) == "" || strings.Contains(pubkey, "REPLACE") {
		return "", false
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Opaque != "" {
		return "", false
	}
	host := u.Hostname()
	if host == "" || strings.HasSuffix(host, ".invalid") || strings.HasSuffix(host, ".example") {
		return "", false
	}
	return asciiLower(host)
}

// asciiLower lower-cases an ASCII host; a host with anything else in it is refused (ok false), so that no Unicode case
// mapping can make another host look like the expected one.
func asciiLower(host string) (string, bool) {
	b := []byte(host)
	for i, c := range b {
		if c >= 0x80 {
			return "", false
		}
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b), true
}

// plainName is a GitHub owner, repository or asset name: letters, digits, '-', '_' and '.', and never "." or "..".
// A percent sign is not plain, so an encoded slash or dot can never pass.
func plainName(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.'
		if !ok {
			return false
		}
	}
	return true
}

// strictURL parses an address and refuses what this package never accepts in an update address: anything but https,
// credentials, a query or a fragment (even an empty one), a host that is not plain ASCII, and a port other than the
// default. It returns the lower-cased host and the path segments, as written (not decoded).
func strictURL(raw string) (host string, segments []string, ok bool) {
	if strings.ContainsAny(raw, "?#\\") {
		return "", nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", nil, false
	}
	if p := u.Port(); p != "" && p != "443" {
		return "", nil, false
	}
	if strings.HasSuffix(u.Host, ":") {
		return "", nil, false
	}
	host, ok = asciiLower(u.Hostname())
	if !ok {
		return "", nil, false
	}
	path := u.EscapedPath()
	if !strings.HasPrefix(path, "/") {
		return "", nil, false
	}
	return host, strings.Split(path[1:], "/"), true
}

// GitHubRepoOf is the owner and repository named by the update address
// `https://github.com/<owner>/<repo>/releases/latest/download/latest.json`; ok is false for any other address.
func GitHubRepoOf(endpoint string) (owner, repo string, ok bool) {
	host, seg, ok := strictURL(endpoint)
	if !ok || host != "github.com" || len(seg) != 6 {
		return "", "", false
	}
	if seg[2] != "releases" || seg[3] != "latest" || seg[4] != "download" || seg[5] != "latest.json" {
		return "", "", false
	}
	if !plainName(seg[0]) || !plainName(seg[1]) {
		return "", "", false
	}
	return seg[0], seg[1], true
}

// ReleasesPage is the page of the project's releases that the notice for a .deb offers, from the update address; ok is
// false for any other address.
func ReleasesPage(endpoint string) (string, bool) {
	owner, repo, ok := GitHubRepoOf(endpoint)
	if !ok {
		return "", false
	}
	return "https://github.com/" + owner + "/" + repo + "/releases/latest", true
}

// PackageSourceOK is whether a package may be downloaded from rawURL: only
// `https://github.com/<the update address's owner and repository>/releases/download/v<version>/<one file name>`, with no
// port, credentials, query or fragment. The manifest is read from the update address, but what it names is checked again
// here, before one byte is fetched (the signature protects what is installed; this protects where the app connects, and
// what it is made to fetch).
func PackageSourceOK(endpoint, rawURL, version string) bool {
	owner, repo, ok := GitHubRepoOf(endpoint)
	if !ok {
		return false
	}
	host, seg, ok := strictURL(rawURL)
	if !ok || host != "github.com" || len(seg) != 6 {
		return false
	}
	return seg[0] == owner && seg[1] == repo && seg[2] == "releases" && seg[3] == "download" &&
		seg[4] == "v"+version && plainName(seg[5])
}

// PackageName is the one file name the release publishes for a platform key and version (desktop/scripts/
// updater-manifest.py, legs): a manifest entry naming any other file is not this platform's package. The manifest is not
// signed and every package of a release is signed with the same key and version, so without this check a manifest could
// hand one platform another's package (the Intel app to an Apple-silicon Mac). Empty for a key with no package.
func PackageName(key, version string) string {
	switch key {
	case "darwin-aarch64-app":
		return "Scriobh_" + version + "_aarch64.app.tar.gz"
	case "darwin-x86_64-app":
		return "Scriobh_" + version + "_x86_64.app.tar.gz"
	case "windows-x86_64-nsis":
		return "scriobh-desktop-v" + version + "-windows-amd64-setup.exe"
	case "linux-x86_64-appimage":
		return "Scriobh_" + version + "_amd64.AppImage"
	case "linux-x86_64-deb":
		return "Scriobh_" + version + "_amd64.deb"
	}
	return ""
}

// ---- where the app is (macOS) -------------------------------------------------------------------------------

// AppBundleOf is the .app that holds the running program, from its path
// (`…/Scriobh.app/Contents/MacOS/scriobh-desktop`).
func AppBundleOf(exe string) (string, bool) {
	p := filepath.Clean(exe)
	for {
		if filepath.Ext(p) == ".app" {
			return p, true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return "", false
		}
		p = parent
	}
}

// Location is whether the running .app can be swapped where it is.
type Location int

const (
	// Fine: somewhere the update can replace it.
	Fine Location = iota
	// OnADiskImage: run from a mounted disk image; it cannot be replaced, and it is not where it will live.
	OnADiskImage
	// Translocated: macOS runs a quarantined app opened from Downloads from a randomised read-only copy.
	Translocated
	// NotWritable: the folder that holds it is not one this person can change.
	NotWritable
)

// MacLocation is whether the swap of the running .app can work where the app is (docs/UPDATES.md, "macOS").
// parentWritable is whether the folder that holds the .app can be changed by this person; /Applications is always fine,
// because the installer asks for administrator rights itself there.
func MacLocation(bundle string, parentWritable bool) Location {
	switch {
	case strings.HasPrefix(bundle, "/Volumes/"):
		return OnADiskImage
	case strings.Contains(bundle, "/AppTranslocation/"):
		return Translocated
	case parentWritable || strings.HasPrefix(bundle, "/Applications/"):
		return Fine
	}
	return NotWritable
}

// ---- where the AppImage is (Linux), and which page the person is on -------------------------------------------------

// AppImageProblem is why the AppImage cannot replace itself.
type AppImageProblem int

const (
	// NoAppImageProblem: it can.
	NoAppImageProblem AppImageProblem = iota
	// NotRunAsAnAppImage: $APPIMAGE, which the AppImage runtime sets, is not set: this is not a run of an AppImage, so
	// there is nothing to replace.
	NotRunAsAnAppImage
	// AppImageNotWritable: the file, or the folder that holds it, cannot be changed by this person.
	AppImageNotWritable
)

// AppImageProblemOf is whether the AppImage can replace itself (the new file is written beside the old one and they are
// swapped): checked before the server is stopped, as the macOS location is. path is "" when $APPIMAGE is not set.
func AppImageProblemOf(path string, fileWritable, folderWritable bool) AppImageProblem {
	switch {
	case path == "":
		return NotRunAsAnAppImage
	case !fileWritable || !folderWritable:
		return AppImageNotWritable
	}
	return NoAppImageProblem
}

// IsWritingPath is whether path is a writing page: `/p/<slug>/d/<id>`.
func IsWritingPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) >= 4 && parts[0] == "p" && parts[1] != "" && parts[2] == "d" && parts[3] != ""
}

// CalmPage is whether path is a page with NO place to type, so that a stray key cannot answer a question put over it:
// the library (its search box is not focused) and the Compendium list. Every page with a form or a text field is left
// out on purpose, whatever it is for: settings, import (including /import/git), search (its box is focused), the
// identity page (it has a password field), and every page of a chapter, a project or a Compendium. The first question
// and the notice of a failed install wait for one of these.
func CalmPage(path string) bool { return path == "/" || path == "/compendiums" }

// AllCalm is whether every window of the app shows a calm page (and there is at least one): a question is not put while
// any window is on a page where someone could be typing.
func AllCalm(paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	for _, p := range paths {
		if !CalmPage(p) {
			return false
		}
	}
	return true
}

// AnyWriting is whether any window shows a writing page.
func AnyWriting(paths []string) bool {
	for _, p := range paths {
		if IsWritingPath(p) {
			return true
		}
	}
	return false
}

// ---- save now, and how long to wait ---------------------------------------------------------------------------

// SaveRound is the server's answer to "save now" (contract change 31): the round's number and how many writing pages
// were asked. Zero pages means nobody was asked, which is not the same as everything being saved.
type SaveRound struct {
	N     int64
	Pages uint32
}

// SaveStatus is a round's state: pages that have not answered, that said they still hold text, and whose connection
// closed before they answered.
type SaveStatus struct {
	Pending, Unsaved, Gone uint32
}

// SaveResult is how the wait for the open pages to save ended.
type SaveResult int

const (
	// Saved: every page that was asked has saved (and none was asked, if Count is 0: no writing page is open, or its
	// window is hidden and the page saves itself as it is left).
	Saved SaveResult = iota
	// TextLeft: a page answered that it still holds text it could not save.
	TextLeft
	// PageGone: a page's connection closed before it answered; nothing confirmed that its text was saved.
	PageGone
	// TimedOut: the wait ended with pages that had not answered.
	TimedOut
	// NotAsked: the server could not be asked at all: it is gone, or does not know the request.
	NotAsked
)

// SaveOutcome is a SaveResult and its count (pages saved, unsaved, gone or pending; 0 for NotAsked).
type SaveOutcome struct {
	Result SaveResult
	Count  uint32
}

// WaitForPages asks, then looks every step until nobody is pending or limit has passed. ask and status are the shell's
// calls to the server; sleep is what waits.
func WaitForPages(ask func() (SaveRound, error), status func(n int64) (SaveStatus, error), sleep func(time.Duration), limit, step time.Duration) SaveOutcome {
	round, err := ask()
	if err != nil {
		return SaveOutcome{Result: NotAsked}
	}
	if round.Pages == 0 {
		return SaveOutcome{Result: Saved, Count: 0}
	}
	var waited time.Duration
	lastPending := round.Pages
	for {
		if s, err := status(round.N); err == nil {
			lastPending = s.Pending
			if s.Pending == 0 {
				switch {
				case s.Unsaved > 0:
					return SaveOutcome{Result: TextLeft, Count: s.Unsaved}
				case s.Gone > 0:
					return SaveOutcome{Result: PageGone, Count: s.Gone}
				}
				return SaveOutcome{Result: Saved, Count: round.Pages}
			}
		}
		if waited >= limit {
			return SaveOutcome{Result: TimedOut, Count: lastPending}
		}
		sleep(step)
		waited += step
	}
}

// Unconfirmed is why the app cannot say that everything written is saved.
type Unconfirmed int

const (
	// Confirmed: everything that was asked saved; nothing to tell.
	Confirmed Unconfirmed = iota
	UnconfirmedTextLeft
	UnconfirmedTimedOut
	UnconfirmedPageGone
	// NobodyListening: nobody was asked, and a writing page is open: its window is hidden or its connection is gone.
	NobodyListening
	UnconfirmedNotAsked
)

// UnconfirmedOf is what the wait for the pages means for the person: Confirmed only when every page that was asked saved
// (or no page that holds text is open). Everything else is "not confirmed saved", and the person chooses whether to go on.
func UnconfirmedOf(o SaveOutcome, writingWindowOpen bool) Unconfirmed {
	switch o.Result {
	case Saved:
		if o.Count == 0 && writingWindowOpen {
			return NobodyListening
		}
		return Confirmed
	case TextLeft:
		return UnconfirmedTextLeft
	case TimedOut:
		return UnconfirmedTimedOut
	case PageGone:
		return UnconfirmedPageGone
	}
	return UnconfirmedNotAsked
}

// ---- the first question's answer ------------------------------------------------------------------------------

// IsExplicitOther is whether a question whose first button is the safe one was answered with the OTHER button. Only
// the exact label of the other button is that answer: closing the dialog, Escape, "Cancel", "Ok", an empty answer, an
// unknown or differently written label from any dialog backend are all the safe answer, and two buttons that carry one
// label cannot tell which was pressed (dialogs.rs, is_explicit_other). chosen is the label the dialog reported, "" when
// it reported none.
func IsExplicitOther(chosen, safe, other string) bool {
	return other != "" && other != safe && chosen == other
}
