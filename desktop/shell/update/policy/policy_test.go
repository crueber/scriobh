package policy

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func tm(secs int64) time.Time { return time.Unix(1_800_000_000+secs, 0) }

// ---- kind

func TestOnlyAPackageThatCanReplaceItselfInstalls(t *testing.T) {
	allBundles := []Bundle{App, Nsis, Msi, AppImage, Deb, Rpm, Unknown}
	allOS := []OS{Macos, Windows, Linux, Other}
	type pair struct {
		o OS
		b Bundle
	}
	var installing []pair
	for _, o := range allOS {
		for _, b := range allBundles {
			p, ok := NewInstallPermit(o, b)
			if KindOf(o, b) == Install {
				installing = append(installing, pair{o, b})
				if !ok || !p.Valid() || p.Bundle() != b || p.OS() != o {
					t.Fatalf("%v %v installs but got no permit", o, b)
				}
			} else if ok || p.Valid() {
				t.Fatalf("%v %v must never reach the installer", o, b)
			}
		}
	}
	want := []pair{{Macos, App}, {Windows, Nsis}, {Linux, AppImage}}
	if !reflect.DeepEqual(installing, want) {
		t.Fatalf("installing %v", installing)
	}
	// The three packages that must only notify: a .deb (and the Arch package made from it), an .rpm, an unknown binary,
	// whatever system they run on.
	for _, o := range allOS {
		for _, b := range []Bundle{Deb, Rpm, Unknown} {
			if KindOf(o, b) != Notify {
				t.Fatalf("%v %v", o, b)
			}
		}
	}
	// An AppImage on macOS or an NSIS installer on Linux is not something that exists; neither installs.
	if KindOf(Macos, AppImage) != Notify || KindOf(Linux, Nsis) != Notify {
		t.Fatal("a package of another system installs")
	}
	if KindOf(Windows, Msi) != Notify {
		t.Fatal("there is no .msi; one would be told, not installed")
	}
	// The zero value a package outside this one can write is not a permit.
	var forged InstallPermit
	if forged.Valid() || forged.Bundle() != Unknown {
		t.Fatal("the zero permit is valid")
	}
}

func TestTheStampedBundleKindIsReadExactly(t *testing.T) {
	for s, b := range map[string]Bundle{"app": App, "nsis": Nsis, "msi": Msi, "appimage": AppImage, "deb": Deb, "rpm": Rpm} {
		if ParseBundle(s) != b || b.String() != s {
			t.Fatalf("%q", s)
		}
	}
	for _, s := range []string{"", "App", "APPIMAGE", "dmg", " deb", "deb ", "unknown"} {
		if ParseBundle(s) != Unknown {
			t.Fatalf("%q is a bundle kind", s)
		}
	}
}

func TestThePlatformKeyIsTheBundlesNeverABareOsArch(t *testing.T) {
	cases := []struct {
		o    OS
		arch string
		b    Bundle
		want string
	}{
		{Macos, "arm64", App, "darwin-aarch64-app"},
		{Macos, "amd64", App, "darwin-x86_64-app"},
		{Windows, "amd64", Nsis, "windows-x86_64-nsis"},
		{Linux, "amd64", AppImage, "linux-x86_64-appimage"},
		{Linux, "amd64", Deb, "linux-x86_64-deb"},
		{Linux, "amd64", Unknown, ""},
		{Macos, "arm64", Unknown, ""},
		{Windows, "amd64", Unknown, ""},
		{Other, "amd64", App, ""},
		{Linux, "mips", AppImage, ""},
	}
	for _, c := range cases {
		if got := PlatformKey(c.o, c.arch, c.b); got != c.want {
			t.Fatalf("%v %s %v: %q, want %q", c.o, c.arch, c.b, got, c.want)
		}
		if got := PlatformKey(c.o, c.arch, c.b); got != "" && strings.Count(got, "-") != 2 {
			t.Fatalf("a bare key: %q", got)
		}
	}
}

// ---- consent

func markers(t *testing.T) Markers {
	return NewMarkers(filepath.Join(t.TempDir(), "config"))
}

func TestConsentIsUnaskedUntilAnsweredAndAnAnswerIsKept(t *testing.T) {
	m := markers(t)
	if m.Consent() != Unasked {
		t.Fatal(m.Consent())
	}
	must(t, m.Answer(false))
	if m.Consent() != No {
		t.Fatal(m.Consent())
	}
	must(t, m.Answer(true))
	if m.Consent() != Yes {
		t.Fatal(m.Consent())
	}
	// The Help switch turns it off again, and the answer stays an answer.
	must(t, m.Answer(false))
	if m.Consent() != No {
		t.Fatal(m.Consent())
	}
	// Another process, another start: the markers are what is kept.
	if NewMarkers(m.Dir()).Consent() != No {
		t.Fatal("not kept")
	}
	// A marker for yes without the one that says it was asked is not a yes.
	m2 := markers(t)
	must(t, os.MkdirAll(m2.Dir(), 0o755))
	must(t, os.WriteFile(filepath.Join(m2.Dir(), markerAutomatic), nil, 0o644))
	if m2.Consent() != Unasked {
		t.Fatal(m2.Consent())
	}
}

func TestAnAnswerThatCannotBeKeptIsNotAYes(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "a-file")
	must(t, os.WriteFile(blocked, []byte("x"), 0o644))
	m := NewMarkers(filepath.Join(blocked, "config"))
	if m.Answer(true) == nil {
		t.Fatal("kept under a file")
	}
	if m.Consent() != Unasked {
		t.Fatal(m.Consent())
	}
}

func TestTheTimeOfTheLastAttemptIsAMarkersModificationTime(t *testing.T) {
	m := markers(t)
	if _, ok := m.LastCheck(); ok {
		t.Fatal("a last check before any")
	}
	must(t, m.RecordAttempt(tm(0)))
	if got, ok := m.LastCheck(); !ok || !got.Equal(tm(0)) {
		t.Fatal(got)
	}
	must(t, m.RecordAttempt(tm(500)))
	if got, ok := m.LastCheck(); !ok || !got.Equal(tm(500)) {
		t.Fatal(got)
	}
}

func TestAFailedInstallIsSaidOnce(t *testing.T) {
	m := markers(t)
	if _, ok := m.TakeFailure(); ok {
		t.Fatal("a failure before any")
	}
	m.NoteFailure("2.3.0")
	if !m.FailurePending() {
		t.Fatal("not pending")
	}
	if v, ok := m.TakeFailure(); !ok || v != "2.3.0" {
		t.Fatal(v)
	}
	if _, ok := m.TakeFailure(); ok {
		t.Fatal("said twice")
	}
}

func TestSwitchingOffThatCannotBeDoneIsAnErrorNotASuccess(t *testing.T) {
	m := markers(t)
	must(t, m.Answer(true))
	// the marker cannot be removed as a file: it is a folder
	auto := filepath.Join(m.Dir(), markerAutomatic)
	must(t, os.Remove(auto))
	must(t, os.Mkdir(auto, 0o755))
	must(t, os.WriteFile(filepath.Join(auto, "x"), nil, 0o644))
	if m.Answer(false) == nil {
		t.Fatal("a no that was not carried out was a success")
	}
}

// ---- the schedule

type fake struct {
	now         time.Time
	consent     Consent
	last        time.Time
	hasLast     bool
	checks      []int64
	origin      time.Time
	stopAfter   time.Duration
	recordWorks bool
	flipAt      int64
	flipTo      Consent
	flip        bool
}

func newFake(c Consent, days int64) *fake {
	return &fake{now: tm(0), consent: c, origin: tm(0), stopAfter: time.Duration(days) * 24 * time.Hour, recordWorks: true}
}

func (f *fake) at() int64                    { return int64(f.now.Sub(f.origin) / time.Second) }
func (f *fake) Consent() Consent             { return f.consent }
func (f *fake) LastCheck() (time.Time, bool) { return f.last, f.hasLast }
func (f *fake) RecordAttempt(at time.Time) {
	if f.recordWorks {
		f.last, f.hasLast = at, true
	}
}
func (f *fake) Now() time.Time { return f.now }
func (f *fake) Wait(d time.Duration) bool {
	f.now = f.now.Add(d)
	if f.flip && f.at() >= f.flipAt {
		f.consent = f.flipTo
		f.flip = false
	}
	return f.now.Sub(f.origin) < f.stopAfter
}
func (f *fake) Check() { f.checks = append(f.checks, f.at()) }

func TestNothingIsCheckedBeforeTheQuestionIsAnsweredOrAfterANo(t *testing.T) {
	for _, c := range []Consent{Unasked, No} {
		env := newFake(c, 10)
		RunSchedule(env)
		if len(env.checks) != 0 || env.hasLast {
			t.Fatalf("%v made a check or recorded an attempt", c)
		}
		if _, ok := WaitBeforeCheck(c, time.Time{}, false, tm(0), 10_000*time.Second); ok {
			t.Fatalf("%v may check", c)
		}
	}
}

func TestAfterAYesTheFirstCheckWaitsForTheWindowAndTheNextForADay(t *testing.T) {
	env := newFake(Yes, 3)
	RunSchedule(env)
	at := env.checks
	if len(at) != 3 {
		t.Fatal(at)
	}
	if at[0] < 30 || at[0] > 60 {
		t.Fatalf("the first check came at %d", at[0])
	}
	for i := 1; i < len(at); i++ {
		if d := at[i] - at[i-1]; d < 86_400 || d > 86_400+60 {
			t.Fatalf("checks %v", at)
		}
	}
}

func TestAStartWithinADayOfTheLastAttemptDoesNotCheck(t *testing.T) {
	env := newFake(Yes, 1)
	env.last, env.hasLast = tm(0).Add(-time.Hour), true
	RunSchedule(env)
	// The last attempt (a failed one counts) was an hour before the start: the next is due 23 hours after it.
	if len(env.checks) != 1 || env.checks[0] < 82_800 || env.checks[0] > 82_860 {
		t.Fatal(env.checks)
	}
}

func TestAWrongClockCannotSilenceChecksForMoreThanADay(t *testing.T) {
	d, ok := WaitBeforeCheck(Yes, tm(0).Add(365*24*time.Hour), true, tm(0), 99*time.Second)
	if !ok || d != Interval {
		t.Fatal(d, ok)
	}
}

func TestTheHelpSwitchTakesEffectWithinAPollAndANoStopsItAgain(t *testing.T) {
	env := newFake(No, 3)
	env.flip, env.flipAt, env.flipTo = true, 100_000, Yes
	RunSchedule(env)
	if len(env.checks) == 0 || env.checks[0] < 100_000 || env.checks[0] > 100_060 {
		t.Fatal(env.checks)
	}
	env = newFake(Yes, 3)
	env.flip, env.flipAt, env.flipTo = true, 100_000, No
	RunSchedule(env)
	for _, a := range env.checks {
		if a >= 100_000 {
			t.Fatal(env.checks)
		}
	}
}

func TestAMarkerThatCannotBeWrittenDoesNotMakeACheckEveryPoll(t *testing.T) {
	env := newFake(Yes, 2)
	env.recordWorks = false
	RunSchedule(env)
	if len(env.checks) > 2 {
		t.Fatal(env.checks)
	}
}

// ---- the menu and the words

func TestTheMenuItemSaysWhereAnUpdateStands(t *testing.T) {
	check := func(p Phase, text string, enabled bool) {
		t.Helper()
		if gt, ge := Label(p); gt != text || ge != enabled {
			t.Fatalf("%v: %q %v", p, gt, ge)
		}
	}
	check(Phase{}, "Check for Updates…", true)
	check(Phase{Stage: Downloading, Version: "2.3.0"}, "Downloading Scríobh 2.3.0…", false)
	check(Phase{Stage: Ready, Version: "2.3.0"}, "Restart to Update to 2.3.0…", true)
	check(Phase{Stage: DownloadFailed, Version: "2.3.0"}, "Download of Scríobh 2.3.0 Failed. Try Again…", true)
	check(Phase{Stage: Available, Version: "2.3.0", Why: NotByItself}, "Scríobh 2.3.0 Is Available…", true)
	// A version from outside is cleaned before it is put in a menu.
	if text, _ := Label(Phase{Stage: Ready, Version: "9\n‮x"}); text != "Restart to Update to 9x…" {
		t.Fatal(text)
	}
}

func TestTextFromTheUpdateServerIsCutAndCleaned(t *testing.T) {
	if got := Shown("2.1.0\n\x1b[31m", 40, false); got != "2.1.0[31m" {
		t.Fatal(got)
	}
	if got := Shown("a\nb‮c", 40, true); got != "a\nbc" {
		t.Fatal(got)
	}
	if got := Shown(strings.Repeat("x", 100), 10, false); len([]rune(got)) != 11 {
		t.Fatal(got)
	}
}

func TestAnUnstampedBuildHasNoUpdateSource(t *testing.T) {
	// The Rust test read tauri.conf.json; the Go shell's source is its -ldflags -X values, which are empty unless the
	// release workflow stamps them (the update package tests the unstamped build itself).
	if _, ok := UpdateSource("", ""); ok {
		t.Fatal("an empty build has a source")
	}
}

func TestARealKeyAndAnHttpsAddressNameTheHost(t *testing.T) {
	host, ok := UpdateSource("dW50cnVzdGVkIGNvbW1lbnQ6IG1pbmlzaWduIHB1YmxpYyBrZXk6IDMwMDQ5MEI2OTYzNDUyQjY=", "https://github.com/someone/scriobh/releases/latest/download/latest.json")
	if !ok || host != "github.com" {
		t.Fatal(host, ok)
	}
}

func TestPlaceholdersPlainHttpAndMissingPartsAreNotASource(t *testing.T) {
	for _, c := range []struct{ key, ep string }{
		{"REPLACE-ME", "https://releases.example.org/x"},
		{"", "https://releases.example.org/x"},
		{"  ", "https://releases.example.org/x"},
		{"abc", "http://releases.example.org/x"},
		{"abc", "https://releases.scriobh.invalid/x"},
		{"abc", "https://releases.scriobh.example/x"},
		{"abc", ""},
		{"", ""},
		{"abc", "not a url"},
		{"abc", "https:///x"},
	} {
		if _, ok := UpdateSource(c.key, c.ep); ok {
			t.Fatalf("%+v is a source", c)
		}
	}
}

func TestTheReleasePageIsDerivedFromTheUpdateAddressAndNothingElse(t *testing.T) {
	if p, ok := ReleasesPage("https://github.com/someone/scriobh/releases/latest/download/latest.json"); !ok || p != "https://github.com/someone/scriobh/releases/latest" {
		t.Fatal(p)
	}
	for _, bad := range []string{
		"https://evil.example/someone/scriobh/releases/latest/download/latest.json",
		"http://github.com/someone/scriobh/releases/latest/download/latest.json",
		"https://github.com/someone/scriobh/releases/download/v1/latest.json",
		"https://github.com/a b/scriobh/releases/latest/download/latest.json",
		"https://github.com/someone/scriobh/releases/latest/download/other.json",
		"https://github.com.evil.example/o/r/releases/latest/download/latest.json",
		"https://github.com/../scriobh/releases/latest/download/latest.json",
		"not a url",
	} {
		if p, ok := ReleasesPage(bad); ok {
			t.Fatalf("%s gave %s", bad, p)
		}
	}
}

func TestAPackageMayOnlyComeFromTheProjectsOwnReleaseAtItsTag(t *testing.T) {
	ep := "https://github.com/someone/scriobh/releases/latest/download/latest.json"
	ok := func(u, v string) bool { return PackageSourceOK(ep, u, v) }
	base := "https://github.com/someone/scriobh/releases/download/v2.3.0/"
	if !ok(base+"Scriobh_2.3.0_aarch64.app.tar.gz", "2.3.0") || !ok(base+"scriobh-desktop-v2.3.0-windows-amd64-setup.exe", "2.3.0") {
		t.Fatal("the project's own packages are refused")
	}
	for _, bad := range []string{
		"http://github.com/someone/scriobh/releases/download/v2.3.0/x.tar.gz",
		"https://github.com.evil.example/someone/scriobh/releases/download/v2.3.0/x.tar.gz",
		"https://evil.example/someone/scriobh/releases/download/v2.3.0/x.tar.gz",
		"https://github.com:8443/someone/scriobh/releases/download/v2.3.0/x.tar.gz",
		"https://user:pw@github.com/someone/scriobh/releases/download/v2.3.0/x.tar.gz",
		"https://github.com/other/scriobh/releases/download/v2.3.0/x.tar.gz",
		"https://github.com/someone/other/releases/download/v2.3.0/x.tar.gz",
		"https://github.com/someone/scriobh/releases/latest/download/x.tar.gz",
		"https://github.com/someone/scriobh/releases/download/v9.9.9/x.tar.gz",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/x.tar.gz?token=1",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/x.tar.gz#frag",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/a/x.tar.gz",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/",
		"https://github.com/someone/scriobh/archive/v2.3.0.tar.gz",
		"file:///tmp/x",
		// encoded slashes and dots, a host that only looks like github.com, a trailing dot, user information, another case of the owner
		"https://github.com/someone/scriobh/releases/download/v2.3.0/a%2Fb",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/%2e%2e",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/..%2F..%2Fx",
		"https://github.com/someone/scriobh/releases/download/v2.3.0%2Fx/y",
		"https://gıthub.com/someone/scriobh/releases/download/v2.3.0/x",
		"https://github.com./someone/scriobh/releases/download/v2.3.0/x",
		"https://github.com@evil.example/someone/scriobh/releases/download/v2.3.0/x",
		"https://evil.example@github.com/someone/scriobh/releases/download/v2.3.0/x",
		"https://github.com:443@github.com/someone/scriobh/releases/download/v2.3.0/x",
		"https://github.com/Someone/scriobh/releases/download/v2.3.0/x",
		"https://github.com/someone/scriobh/releases/download/V2.3.0/x",
		"https://github.com//someone/scriobh/releases/download/v2.3.0/x",
		// the parser in Go does not remove dot segments as the URL standard does, so they are refused here
		"https://github.com/someone/scriobh/releases/download/v2.3.0/..",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/.",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/x?",
		"https://github.com/someone/scriobh/releases/download/v2.3.0/x#",
		"https://@github.com/someone/scriobh/releases/download/v2.3.0/x",
		"https://github.com:/someone/scriobh/releases/download/v2.3.0/x",
		"https://github.com\\@evil.example/someone/scriobh/releases/download/v2.3.0/x",
	} {
		if ok(bad, "2.3.0") {
			t.Fatalf("%s was allowed", bad)
		}
	}
	// The host is compared as the URL parser normalises it: the same host in capitals is the same host.
	if !ok("https://GITHUB.COM/someone/scriobh/releases/download/v2.3.0/x", "2.3.0") {
		t.Fatal("capitals")
	}
	if !ok("https://github.com:443/someone/scriobh/releases/download/v2.3.0/x", "2.3.0") {
		t.Fatal("the default port is no port")
	}
	if ok(base+"x", "2.3.1") {
		t.Fatal("the tag must be the announced version's")
	}
	// An update address that is not the project's GitHub one names no source at all.
	if PackageSourceOK("https://releases.example.org/latest.json", base+"x", "2.3.0") {
		t.Fatal("another update address")
	}
}

// ---- where the app is

func TestTheAppIsFoundFromItsProgramAndJudgedByWhereItIs(t *testing.T) {
	app, ok := AppBundleOf("/Applications/Scriobh.app/Contents/MacOS/scriobh-desktop")
	if !ok || app != "/Applications/Scriobh.app" {
		t.Fatal(app)
	}
	if _, ok := AppBundleOf("/usr/bin/scriobh-desktop"); ok {
		t.Fatal("a bundle outside a bundle")
	}
	if MacLocation(app, false) != Fine {
		t.Fatal("/Applications: the installer asks for the rights itself")
	}
	if MacLocation("/Users/me/Apps/Scriobh.app", true) != Fine || MacLocation("/Users/me/Apps/Scriobh.app", false) != NotWritable {
		t.Fatal("writable")
	}
	if MacLocation("/Volumes/Scriobh 2.3.0/Scriobh.app", true) != OnADiskImage {
		t.Fatal("disk image")
	}
	if MacLocation("/private/var/folders/x/AppTranslocation/ABC/d/Scriobh.app", true) != Translocated {
		t.Fatal("translocated")
	}
	// Each says what to do and where the app is.
	for _, loc := range []Location{OnADiskImage, Translocated, NotWritable} {
		title, body := CannotReplace(loc, "/Users/me/Apps/Scriobh.app")
		if !strings.Contains(title, "cannot update") || !strings.Contains(body, "Applications folder") {
			t.Fatalf("%v: %s", loc, body)
		}
	}
	if _, body := CannotReplace(NotWritable, "/Users/me/Apps/Scriobh.app"); !strings.Contains(body, "/Users/me/Apps") {
		t.Fatal(body)
	}
	if !CanWrite(t.TempDir()) {
		t.Fatal("a temporary folder is not writable")
	}
	if CanWrite("/definitely/not/a/folder") {
		t.Fatal("a missing folder is writable")
	}
}

// ---- save now

type statusResult struct {
	s   SaveStatus
	err error
}

func runWait(t *testing.T, pages *uint32, statuses []statusResult) (SaveOutcome, []time.Duration, int) {
	var slept []time.Duration
	polled := 0
	out := WaitForPages(
		func() (SaveRound, error) {
			if pages == nil {
				return SaveRound{}, errors.New("no server")
			}
			return SaveRound{N: 7, Pages: *pages}, nil
		},
		func(n int64) (SaveStatus, error) {
			if n != 7 {
				t.Fatalf("round %d", n)
			}
			polled++
			if len(statuses) == 0 {
				return SaveStatus{Pending: 1}, nil
			}
			r := statuses[0]
			statuses = statuses[1:]
			return r.s, r.err
		},
		func(d time.Duration) { slept = append(slept, d) },
		10*time.Second, 250*time.Millisecond,
	)
	return out, slept, polled
}

func pg(n uint32) *uint32 { return &n }

func st(pending, unsaved uint32) statusResult {
	return statusResult{s: SaveStatus{Pending: pending, Unsaved: unsaved}}
}

func TestTheWaitForThePagesEndsOnTheirAnswersOrOnTheLimit(t *testing.T) {
	// nobody is asked: nothing to wait for (and not "unsaved")
	if o, _, _ := runWait(t, pg(0), nil); o != (SaveOutcome{Saved, 0}) {
		t.Fatal(o)
	}
	// the server cannot be asked
	if o, _, _ := runWait(t, nil, nil); o.Result != NotAsked {
		t.Fatal(o)
	}
	// answered at once
	if o, slept, polled := runWait(t, pg(1), []statusResult{st(0, 0)}); o != (SaveOutcome{Saved, 1}) || len(slept) != 0 || polled != 1 {
		t.Fatal(o, slept, polled)
	}
	// answered on the third look
	if o, slept, _ := runWait(t, pg(2), []statusResult{st(2, 0), st(1, 0), st(0, 0)}); o != (SaveOutcome{Saved, 2}) || len(slept) != 2 {
		t.Fatal(o, slept)
	}
	// a page that could not save
	if o, _, _ := runWait(t, pg(1), []statusResult{st(1, 0), st(0, 1)}); o != (SaveOutcome{TextLeft, 1}) {
		t.Fatal(o)
	}
	// a page whose connection closed before it answered is not "saved"
	if o, _, _ := runWait(t, pg(2), []statusResult{{s: SaveStatus{Pending: 1, Gone: 1}}, {s: SaveStatus{Gone: 1}}}); o != (SaveOutcome{PageGone, 1}) {
		t.Fatal(o)
	}
	// text left outranks a page that is gone
	if o, _, _ := runWait(t, pg(2), []statusResult{{s: SaveStatus{Unsaved: 1, Gone: 1}}}); o != (SaveOutcome{TextLeft, 1}) {
		t.Fatal(o)
	}
	// never answered: ten seconds, and no more
	o, slept, polled := runWait(t, pg(1), nil)
	var sum time.Duration
	for _, d := range slept {
		sum += d
	}
	if o != (SaveOutcome{TimedOut, 1}) || sum != 10*time.Second || polled != 41 {
		t.Fatal(o, sum, polled)
	}
	// a status that fails now and then is waited out, not taken for an answer
	if o, _, _ := runWait(t, pg(1), []statusResult{{err: errors.New("busy")}, st(0, 0)}); o != (SaveOutcome{Saved, 1}) {
		t.Fatal(o)
	}
}

func TestWhatIsNotConfirmedSavedIsToldToThePerson(t *testing.T) {
	open := true
	cases := []struct {
		o    SaveOutcome
		open bool
		want Unconfirmed
	}{
		{SaveOutcome{Saved, 2}, open, Confirmed},
		{SaveOutcome{Saved, 0}, false, Confirmed},      // no writing page open: nothing to lose
		{SaveOutcome{Saved, 0}, open, NobodyListening}, // a writing page is open and nobody was asked
		{SaveOutcome{TextLeft, 1}, false, UnconfirmedTextLeft},
		{SaveOutcome{TimedOut, 1}, false, UnconfirmedTimedOut},
		{SaveOutcome{PageGone, 1}, false, UnconfirmedPageGone},
		{SaveOutcome{NotAsked, 0}, false, UnconfirmedNotAsked},
		{SaveOutcome{NotAsked, 0}, open, UnconfirmedNotAsked},
	}
	for _, c := range cases {
		if got := UnconfirmedOf(c.o, c.open); got != c.want {
			t.Fatalf("%+v %v: %v", c.o, c.open, got)
		}
	}
	// and each says only what is true: it is not promised that the text comes back
	for _, why := range []Unconfirmed{UnconfirmedTextLeft, UnconfirmedTimedOut, UnconfirmedPageGone, NobodyListening, UnconfirmedNotAsked} {
		title, body := UnconfirmedText(why)
		if !strings.Contains(title, "could not confirm") || !strings.Contains(body, "cannot promise") || !strings.Contains(body, "same local address") {
			t.Fatalf("%v: %s", why, body)
		}
		if strings.Contains(body, "put back when Scríobh reopens") {
			t.Fatal(body)
		}
	}
}

// ---- the words that matter

func TestTheRestartQuestionExplainsTheMacosKeychainPromptOnlyOnAMac(t *testing.T) {
	_, mac := RestartQuestion("2.3.0", true)
	if !strings.Contains(mac, "Always Allow") || !strings.Contains(mac, "login password") || !strings.Contains(mac, "save your writing") {
		t.Fatal(mac)
	}
	_, other := RestartQuestion("2.3.0", false)
	if strings.Contains(other, "Always Allow") || !strings.Contains(other, "save your writing") {
		t.Fatal(other)
	}
}

func TestTheFirstQuestionSaysWhatIsAskedOfWhomAndExactlyWhatIsRevealed(t *testing.T) {
	title, body := FirstRunQuestion("github.com")
	if title != "Check for updates automatically?" {
		t.Fatal(title)
	}
	for _, word := range []string{"github.com", "once a day", "the same request for everyone", "does not say who you are", "what you have written", "which version you have", "internet address", "which kind", "Restart to Update", "Help menu"} {
		if !strings.Contains(strings.ToLower(body), strings.ToLower(word)) {
			t.Fatalf("the question does not say %q: %s", word, body)
		}
	}
	// It must not claim that a download reveals nothing.
	if strings.Contains(body, "sends nothing") {
		t.Fatal(body)
	}
}

func TestOnlyTheExplicitLabelOfTheOtherButtonIsConsent(t *testing.T) {
	// dialogs.rs: an_answer_is_consent_only_when_it_is_the_explicit_label_of_the_other_button
	safe, other := "Only When I Ask", "Check Automatically"
	if !IsExplicitOther(other, safe, other) {
		t.Fatal("the other button is not the other answer")
	}
	for _, not := range []string{safe, "", "check automatically", "Check Automatically ", "Ok", "OK", "Cancel", "Yes", "No"} {
		if IsExplicitOther(not, safe, other) {
			t.Fatalf("%q was taken for consent", not)
		}
	}
	// two buttons that carry one label cannot tell which was pressed
	if IsExplicitOther("Same", "Same", "Same") || IsExplicitOther("", "x", "") {
		t.Fatal("an ambiguous answer was consent")
	}
}

func TestTheAppimageMustBeAFileThisPersonCanReplace(t *testing.T) {
	img := "/home/me/Apps/Scriobh.AppImage"
	if AppImageProblemOf(img, true, true) != NoAppImageProblem {
		t.Fatal("fine is refused")
	}
	if AppImageProblemOf("", true, true) != NotRunAsAnAppImage {
		t.Fatal("unset")
	}
	if AppImageProblemOf(img, false, true) != AppImageNotWritable || AppImageProblemOf(img, true, false) != AppImageNotWritable {
		t.Fatal("not writable")
	}
	for _, p := range []AppImageProblem{NotRunAsAnAppImage, AppImageNotWritable} {
		if _, body := CannotReplaceAppImage(p); !strings.Contains(body, "Nothing was changed") {
			t.Fatal(body)
		}
	}
}

func TestTheQuestionWaitsForAPageWithNoPlaceToType(t *testing.T) {
	for _, calm := range []string{"/", "/compendiums"} {
		if !CalmPage(calm) {
			t.Fatal(calm)
		}
	}
	for _, busy := range []string{"/settings", "/settings/ai", "/import", "/import/git", "/search", "/desktop/identity", "/desktop/local-model", "/compendiums/new", "/compendiums/cmp_1", "/p/the-salt-road/d/doc_1", "/p/the-salt-road", "/desktop/profile", "/desktop/start", "/auth/login", "/settingsx", "/importer", "/desktop-idp/authorize", "//", ""} {
		if CalmPage(busy) {
			t.Fatal(busy)
		}
	}
	// Every window counts: one on a chapter makes the app not calm, and a writing page in any window is a writing window.
	if !AllCalm([]string{"/"}) || !AllCalm([]string{"/", "/compendiums"}) {
		t.Fatal("calm")
	}
	if AllCalm(nil) {
		t.Fatal("no window is not a calm window")
	}
	if AllCalm([]string{"/", "/p/a/d/doc_1"}) || AllCalm([]string{"/settings", "/"}) {
		t.Fatal("not calm")
	}
	if !AnyWriting([]string{"/", "/p/a/d/doc_1"}) || AnyWriting([]string{"/", "/settings"}) || AnyWriting(nil) {
		t.Fatal("writing")
	}
	if !IsWritingPath("/p/the-salt-road/d/doc_01ABC") || !IsWritingPath("/p/the-salt-road/d/doc_01ABC/") {
		t.Fatal("writing path")
	}
	for _, not := range []string{"/", "/p/the-salt-road", "/p/the-salt-road/outline", "/p//d/x", "/p/a/d/"} {
		if IsWritingPath(not) {
			t.Fatal(not)
		}
	}
}

// ---- where the markers are

func TestTheMarkersAndTheCacheAreWhereTheTauriShellKeptThem(t *testing.T) {
	m, err := MarkersDir()
	must(t, err)
	c, err := CacheDir()
	must(t, err)
	home, err := os.UserHomeDir()
	must(t, err)
	switch runtime.GOOS {
	case "darwin":
		if m != filepath.Join(home, "Library", "Application Support", "app.scriobh") || c != filepath.Join(home, "Library", "Caches", "app.scriobh") {
			t.Fatal(m, c)
		}
	case "linux":
		t.Setenv("XDG_CONFIG_HOME", "relative/is/ignored")
		t.Setenv("XDG_CACHE_HOME", "/xdg/cache")
		m, _ = MarkersDir()
		c, _ = CacheDir()
		if m != filepath.Join(home, ".config", "app.scriobh") || c != "/xdg/cache/app.scriobh" {
			t.Fatal(m, c)
		}
	case "windows":
		if filepath.Base(m) != "app.scriobh" || m != c || strings.Contains(strings.ToLower(m), "roaming") {
			t.Fatal(m, c)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
