// Package update is the desktop shell's updater, by the person's leave (docs/UPDATES.md). It is a port of
// desktop/src-tauri/src/updater.rs without the window: everything the person sees or the app does around an update is
// behind Host, which the app implements.
//
// Nothing here looks for an update until the person has said yes, once, to one question (or chooses Check for
// Updates…, which asks first), and then about once a day, quietly: one HTTPS request for latest.json, with nothing in
// it about the person, the computer or the version. A newer package is downloaded in the background, checked against
// the key built into the app and the version it was signed for, and kept. The menu then says Restart to Update;
// nothing is installed until the person chooses it, and then in this order: the kept package is checked again, the
// person confirms, the open pages are asked to save, the server is stopped cleanly, the windows are hidden, the package
// is installed and the app starts again. Nothing here takes focus or shows a dialog on its own except the first
// question, once.
//
// Which packages install and which only say that a newer version exists is decided by package policy; the one call that
// installs takes a policy.InstallPermit. The update source is the build's -ldflags -X values and nothing else, and a
// build with no endpoint makes no network call at all.
package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"aead.dev/minisign"

	"github.com/crueber/scriobh/desktop/shell/update/cache"
	"github.com/crueber/scriobh/desktop/shell/update/install"
	updnet "github.com/crueber/scriobh/desktop/shell/update/net"
	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

// Host is what the app does for the updater: the dialogs, the menu, the pages, the server and the restart. Every
// method may be called from a goroutine of the updater's (never from the app's main thread by the updater itself); the
// app queues dialogs one at a time and never shows one inside a webview callback.
type Host interface {
	// Info shows a message and returns when the person has closed it. The updater never waits for it: its messages go
	// through a queue of its own, one at a time and in order, so a download never waits for a message to be closed.
	Info(title, body string)
	// Ask asks a question with two buttons and returns true only when the first (yes) was chosen. It blocks until
	// answered.
	Ask(title, body, yes, no string) bool
	// AskSafeFirst asks a question whose FIRST button, the one a stray Return presses, is the safe one, and returns
	// the label of the button the dialog reported, or "" when it was closed or reported none. The updater takes only
	// the exact label of the other button as that answer (policy.IsExplicitOther).
	AskSafeFirst(title, body, safe, other string) string
	// Note writes one line to the shell's log (standard error).
	Note(line string)
	// SetUpdateItem sets the menu's update item (Check for Updates…, Restart to Update…).
	SetUpdateItem(text string, enabled bool)
	// SetAutomaticItem sets the "Check for Updates Automatically" switch.
	SetAutomaticItem(checked, enabled bool)
	// MainPaths are the paths of the pages every main window shows.
	MainPaths() []string
	// Quitting is whether the app is on its way out.
	Quitting() bool
	// SaveNow asks the server to have its open writing pages save (contract change 31, POST /desktop/save-now).
	SaveNow() (policy.SaveRound, error)
	// SaveStatus asks how a save round stands (GET /desktop/save-status).
	SaveStatus(round int64) (policy.SaveStatus, error)
	// StopServer stops the server cleanly (stdin closed, then SIGTERM, ten seconds, kill). Safe to call twice.
	StopServer()
	// HideWindows hides every window without closing it (closing the last would end the app mid-install).
	HideWindows()
	// OfferOutside offers an outside address through the shell's ordinary "open this address?" question.
	OfferOutside(address string)
	// Restart starts the app again and exits (install.Relaunch is the per-system start: `open -n -g` on macOS, the
	// AppImage on Linux). On Windows after an install it is not reached: the installer restarts the app.
	Restart()
}

// AppleScriptRunner is what a Host may also implement to run the administrator fallback's AppleScript in process (the
// Tauri plugin runs it through osakit on the main thread, so the password prompt names the app). A Host without it
// gets /usr/bin/osascript, whose prompt names osascript.
type AppleScriptRunner interface {
	RunAppleScript(script string) error
}

// Debug is what a development build may be told on its command line (a release build takes none of these).
type Debug struct {
	// CheckNow makes one check now, whatever the person has answered (the unattended test of an update).
	CheckNow bool
	// RestartWhenReady restarts to a ready update without asking.
	RestartWhenReady bool
	// RestartNow restarts the app a few seconds after its window is up.
	RestartNow bool
}

// origin is who asked for a check: the schedule (which a switch turned off must stop, even in flight), the person's
// click (which asked for this one check and download whatever the switch says), or a development build's switch.
type origin int

const (
	background origin = iota
	manual
	debugSwitch
)

// soon: a result that comes later than this after the person's last act is not put in a dialog: it would land on
// whatever they have started doing since. The menu says where an update stands; this is for answers to a click.
const soon = 3 * time.Second

// Updater is the update feature of one running app.
type Updater struct {
	cfg   Config
	host  Host
	debug Debug

	// on is false when the build has no update source (or its key or version cannot be read): then nothing here makes
	// a network call, keeps a marker it does not need, or asks the first question.
	on      bool
	source  string
	key     minisign.PublicKey
	current semver

	markers *policy.Markers
	cache   *cache.Cache

	clientOnce sync.Once
	client     *updnet.Client
	newClient  func() *updnet.Client

	mu         sync.Mutex
	phase      policy.Phase
	saidFailed string

	noticesOnce sync.Once
	notices     chan notice
	pending     sync.WaitGroup

	busy, restarting, started atomic.Bool

	now        func() time.Time
	sleep      func(time.Duration)
	executable func() (string, error)
	appImage   func() string
	args       func() []string
}

// New makes the updater. It reads nothing from the network.
func New(cfg Config, host Host, debug Debug) *Updater {
	u := &Updater{
		cfg: cfg, host: host, debug: debug,
		newClient:  func() *updnet.Client { return updnet.New(updnet.Options{}) },
		now:        time.Now,
		sleep:      time.Sleep,
		executable: os.Executable,
		appImage:   policy.AppImagePath,
		// What the app is started with again after an install (on Windows the installer starts it with these). A release
		// build passes none, as on macOS and Linux: its arguments are only what opened the first instance (a deep link,
		// a file), and NSIS reads quotes in them its own way, so they could reach its own switches. A development build
		// keeps its switches across the restart.
		args: func() []string {
			if !devFolders {
				return nil
			}
			return append([]string(nil), os.Args[1:]...)
		},
	}
	if cfg.MarkersDir != "" {
		m := policy.NewMarkers(cfg.MarkersDir)
		u.markers = &m
	}
	if cfg.CacheDir != "" {
		c := cache.New(filepath.Join(cfg.CacheDir, "update"))
		u.cache = &c
	}
	host2, ok := policy.UpdateSource(cfg.PublicKey, cfg.Endpoint)
	if !ok {
		return u
	}
	key, err := parsePublicKey(cfg.PublicKey)
	if err != nil {
		return u
	}
	cur, ok := parseSemver(cfg.Version)
	if !ok {
		return u
	}
	u.on, u.source, u.key, u.current = true, host2, key, cur
	return u
}

// On is whether this build has an update source.
func (u *Updater) On() bool { return u.on }

// Phase is where an update stands.
func (u *Updater) Phase() policy.Phase {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.phase
}

func (u *Updater) setPhase(p policy.Phase) {
	u.mu.Lock()
	u.phase = p
	u.mu.Unlock()
	text, enabled := policy.Label(p)
	u.host.SetUpdateItem(text, enabled)
}

func (u *Updater) consent() policy.Consent {
	if u.markers == nil {
		return policy.Unasked
	}
	return u.markers.Consent()
}

// notice is a message for the person, and what to do once it is closed.
type notice struct {
	title, body string
	then        func()
}

// say puts a message in the updater's queue and returns at once (Rust's dialogs::info did not wait either).
func (u *Updater) say(title, body string) { u.sayThen(title, body, nil) }

// sayThen is say, with then run after the message is closed (Rust's dialogs::info_then).
func (u *Updater) sayThen(title, body string, then func()) {
	u.noticesOnce.Do(func() {
		u.notices = make(chan notice, 64)
		go func() {
			for n := range u.notices {
				u.host.Info(n.title, n.body)
				if n.then != nil {
					n.then()
				}
				u.pending.Done()
			}
		}()
	})
	u.pending.Add(1)
	u.notices <- notice{title, body, then}
}

// waitForNotices returns when every message put so far has been closed.
func (u *Updater) waitForNotices() { u.pending.Wait() }

// httpClient is made at the first request, which only a build with an update source ever makes.
func (u *Updater) httpClient() *updnet.Client {
	u.clientOnce.Do(func() { u.client = u.newClient() })
	return u.client
}

// Init is called once when the app is set up: the menu says what this build can do.
func (u *Updater) Init() {
	u.host.SetAutomaticItem(u.on && u.consent() == policy.Yes, u.on)
	text, _ := policy.Label(policy.Phase{})
	u.host.SetUpdateItem(text, true)
}

// WindowIsUp is called when the main window is up (only the first call counts). Off the start-up path: it picks up a
// package kept from an earlier run and starts the schedule (nothing there is a request until the person has said
// yes), and, on a goroutine of its own, says what must be said and asks the one question, but only when the person is
// on a page where nobody is typing.
func (u *Updater) WindowIsUp() {
	if u.started.Swap(true) {
		return
	}
	go func() {
		if u.debug.RestartNow {
			u.sleep(4 * time.Second)
			u.host.Note("restarting the app, as asked")
			u.host.Restart()
		}
		go u.sayWhatIsDue()
		if !u.on {
			return
		}
		// A package kept from an earlier run: checked again against the key before it is called ready.
		u.restoreKept()
		if u.debug.CheckNow {
			u.background(debugSwitch)
			if u.debug.RestartWhenReady && u.Phase().Stage == policy.Ready {
				u.RestartToUpdate(true)
			}
		}
		u.schedule()
	}()
}

// sayWhatIsDue: the notice of an install that failed last time, and the first question, once the person is on a calm
// page.
func (u *Updater) sayWhatIsDue() {
	failureDue := u.markers != nil && u.markers.FailurePending()
	questionDue := u.on && u.markers != nil && u.consent() == policy.Unasked
	if !failureDue && !questionDue {
		return
	}
	if !u.waitUntilCalm() {
		return
	}
	if u.markers != nil {
		if v, ok := u.markers.TakeFailure(); ok {
			page, _ := policy.ReleasesPage(u.cfg.Endpoint)
			u.say(policy.InstallFailed(v, page))
		}
	}
	// one question at a time: the notice is closed before the question comes
	u.waitForNotices()
	if !u.on || u.markers == nil || u.consent() != policy.Unasked {
		return
	}
	title, body := policy.FirstRunQuestion(u.source)
	// "Only When I Ask" is the first button, the one a stray Return presses, and closing the dialog is that answer too.
	const safe, other = "Only When I Ask", "Check Automatically"
	yes := policy.IsExplicitOther(u.host.AskSafeFirst(title, body, safe, other), safe, other)
	err := u.markers.Answer(yes)
	// What is reported is what was kept, read again.
	u.host.SetAutomaticItem(u.consent() == policy.Yes, true)
	if err != nil {
		u.host.Note("the answer about updates could not be kept; nothing is checked")
	}
}

// waitUntilCalm waits until every main window shows a page with no place to type, and has for two looks in a row, a
// second apart. False when the app is leaving.
func (u *Updater) waitUntilCalm() bool {
	calm := 0
	for {
		u.sleep(time.Second)
		if u.host.Quitting() {
			return false
		}
		if policy.AllCalm(u.host.MainPaths()) {
			calm++
			if calm >= 2 {
				return true
			}
		} else {
			calm = 0
		}
	}
}

func (u *Updater) restoreKept() {
	if u.cache == nil {
		return
	}
	kept, ok := u.cache.Load()
	if ok {
		if f, ok := u.restore(kept); ok && policy.KindOf(u.cfg.OS, u.cfg.Bundle) == policy.Install {
			u.setPhase(policy.Phase{Stage: policy.Ready, Version: f.Version})
			return
		}
	}
	u.cache.Clear()
}

// restore rebuilds the update from the kept answer, as a check would read it, and checks the kept bytes against the
// key built into the app and the version the signature records.
func (u *Updater) restore(kept cache.Cached) (found, bool) {
	if !u.on {
		return found{}, false
	}
	r, err := parseRelease(kept.Answer)
	if err != nil {
		return found{}, false
	}
	o, f := choose(r, kept.Answer, u.current, u.cfg)
	if o != newer {
		return found{}, false
	}
	if verifyPackage(u.key, kept.Bytes, f.Signature, f.Version) != nil {
		return found{}, false
	}
	return f, true
}

// ---- the schedule

type realSchedule struct{ u *Updater }

func (s realSchedule) Consent() policy.Consent { return s.u.consent() }
func (s realSchedule) LastCheck() (time.Time, bool) {
	if s.u.markers == nil {
		return time.Time{}, false
	}
	return s.u.markers.LastCheck()
}
func (s realSchedule) RecordAttempt(at time.Time) {
	if s.u.markers != nil {
		_ = s.u.markers.RecordAttempt(at)
	}
}
func (s realSchedule) Now() time.Time { return s.u.now() }
func (s realSchedule) Wait(d time.Duration) bool {
	s.u.sleep(d)
	return !s.u.host.Quitting()
}
func (s realSchedule) Check() { s.u.background(background) }

func (u *Updater) schedule() {
	if u.markers == nil {
		return
	}
	policy.RunSchedule(realSchedule{u})
}

// ---- asking the server for an update

// fetch is one request for the manifest.
func (u *Updater) fetch() (outcome, found) {
	if !u.on {
		return failed, found{}
	}
	body, noContent, err := u.httpClient().Manifest(context.Background(), u.cfg.Endpoint)
	if err != nil {
		return failed, found{}
	}
	if noContent {
		return upToDate, found{}
	}
	r, err := parseRelease(body)
	if err != nil {
		return failed, found{}
	}
	return choose(r, append([]byte(nil), body...), u.current, u.cfg)
}

// background is the check made by the schedule or a development switch: silent whatever happens. A switch turned off
// while it runs ends it: the answer is not acted on, and a download is abandoned.
func (u *Updater) background(o origin) {
	if u.busy.Swap(true) {
		return
	}
	defer u.busy.Store(false)
	res, f := u.fetch()
	if o == background && u.consent() != policy.Yes {
		return
	}
	switch res {
	case newer:
		u.keepOrNote(f, o)
	case noPackage:
		u.noteAvailable(f.Version, policy.NoPackage)
	}
}

// keepOrNote: what a newer version leads to on this install: a package that is downloaded and kept, or a note that it
// exists.
func (u *Updater) keepOrNote(f found, o origin) bool {
	if policy.KindOf(u.cfg.OS, u.cfg.Bundle) == policy.Notify {
		u.noteAvailable(f.Version, policy.NotByItself)
		return false
	}
	return u.downloadAndKeep(f, o)
}

// noteAvailable shows an available version in the menu, unless a package is already waiting or downloading (that is
// the better news).
func (u *Updater) noteAvailable(v string, why policy.Why) {
	if s := u.Phase().Stage; s != policy.Ready && s != policy.Downloading {
		u.setPhase(policy.Phase{Stage: policy.Available, Version: v, Why: why})
	}
}

// downloadAndKeep downloads the package and keeps it. Before a byte is fetched the address the manifest named is
// checked: only the project's own release at the announced tag. The package is checked against the key built into the
// app and the version it was made for; package net bounds the size and the time and ends the download if the person
// turns the switch off (for a background one). True when a verified package is waiting.
func (u *Updater) downloadAndKeep(f found, o origin) bool {
	if p := u.Phase(); p.Stage == policy.Ready && p.Version == f.Version {
		return true
	}
	if !u.on || !policy.PackageSourceOK(u.cfg.Endpoint, f.URL, f.Version) {
		u.host.Note("a package address that is not the project's release was refused")
		return false
	}
	// What stands now, to go back to if the download fails: a package that is already waiting is still waiting.
	before := u.Phase()
	u.setPhase(policy.Phase{Stage: policy.Downloading, Version: f.Version})
	cancel := func() bool { return o == background && u.consent() != policy.Yes }
	cancelled, kept := false, false
	data, err := u.httpClient().Download(context.Background(), f.URL, cancel)
	switch {
	case err == nil:
		if verr := verifyPackage(u.key, data, f.Signature, f.Version); verr != nil {
			u.host.Note("the downloaded package was refused: " + verr.Error())
		} else {
			kept = u.cache != nil && u.cache.Store(f.Version, f.Raw, data) == nil
		}
	case errors.Is(err, updnet.ErrTooBig):
		u.host.Note("a package larger than the limit was refused")
	case errors.Is(err, updnet.ErrCancelled):
		u.host.Note("the download was abandoned: automatic checking was turned off")
		cancelled = true
	}
	if kept {
		u.setPhase(policy.Phase{Stage: policy.Ready, Version: f.Version})
		return true
	}
	// Nothing new is kept and nothing was changed; the next check tries again, a day from now.
	next := policy.Phase{Stage: policy.DownloadFailed, Version: f.Version}
	if before.Stage == policy.Ready {
		next = before
	}
	if cancelled {
		// (a download the person cancelled by turning the switch off is not a failure to report)
		next = policy.Phase{}
	}
	u.setPhase(next)
	return false
}

// ---- the menu

// OnUpdatesItem is called when the update item is chosen. It does not block.
func (u *Updater) OnUpdatesItem() {
	p := u.Phase()
	switch p.Stage {
	case policy.Ready:
		u.RestartToUpdate(false)
	case policy.Available:
		u.tellAvailable(p.Version, p.Why)
	case policy.Downloading:
		u.say(policy.DownloadingNotice(p.Version))
	default:
		u.manualCheck()
	}
}

// OnAutomaticItem is called when the switch is chosen. What is shown afterwards is what is true: the answer is read
// again from where it is kept, and a "no" that could not be carried out is said. It does not block.
func (u *Updater) OnAutomaticItem() {
	was := u.consent() == policy.Yes
	if !u.on {
		u.host.SetAutomaticItem(false, false)
		u.say(policy.NotSetUp())
		return
	}
	want := !was
	var written error = errors.New("no folder for the markers")
	if u.markers != nil {
		written = u.markers.Answer(want)
	}
	now := u.consent() == policy.Yes
	u.host.SetAutomaticItem(now, true)
	if now != want || written != nil {
		if now && !want {
			u.say("Automatic checking could not be turned off", "Scríobh could not change its own settings folder, so automatic checking is still ON. Nothing was changed.")
		} else {
			u.say("The choice could not be kept", "Scríobh could not write to its own settings folder, so the setting is unchanged.")
		}
	}
}

// manualCheck is Check for Updates…, chosen by hand. Until the person has said yes to checking by itself it asks first
// and names the host.
func (u *Updater) manualCheck() {
	if !u.on {
		u.say(policy.NotSetUp())
		return
	}
	if u.consent() == policy.Yes {
		go u.manualRun()
		return
	}
	go func() {
		title, body := policy.ManualQuestion(u.source)
		if u.host.Ask(title, body, "Check Now", "Cancel") {
			u.manualRun()
		}
	}()
}

// sayIfSoon shows the message if it is soon enough after since, and says whether it did.
func (u *Updater) sayIfSoon(since time.Time, title, body string) bool {
	if u.now().Sub(since) <= soon {
		u.say(title, body)
		return true
	}
	u.host.Note("not shown, it came too late after the click: " + title)
	return false
}

func (u *Updater) manualRun() {
	if u.busy.Swap(true) {
		u.say("Scríobh is already looking", "A check or a download is already under way.")
		return
	}
	defer u.busy.Store(false)
	since := u.now()
	res, f := u.fetch()
	switch res {
	case upToDate:
		t, b := policy.UpToDate()
		u.sayIfSoon(since, t, b)
	case failed:
		t, b := policy.CheckFailed()
		u.sayIfSoon(since, t, b)
	case noPackage:
		u.noteAvailable(f.Version, policy.NoPackage)
		t, b := policy.NoPackageForThisComputer(f.Version)
		u.sayIfSoon(since, t, b)
	case newer:
		if policy.KindOf(u.cfg.OS, u.cfg.Bundle) == policy.Notify {
			u.noteAvailable(f.Version, policy.NotByItself)
			if u.now().Sub(since) <= soon {
				u.tellAvailable(f.Version, policy.NotByItself)
			}
			return
		}
		// A package is a second request to the same hosts: after a yes to checking by itself it is simply fetched; a
		// person who is checking by hand is asked.
		if u.consent() != policy.Yes {
			t, b := policy.DownloadQuestion(f.Current, f.Version)
			wanted := u.host.Ask(t, b, "Download", "Not Now")
			since = u.now()
			if !wanted {
				return
			}
		}
		t, b := policy.DownloadingNotice(f.Version)
		u.sayIfSoon(since, t, b)
		if u.downloadAndKeep(f, manual) {
			// The menu now says Restart to Update; this is shown only if the download was quick.
			t, b := policy.DownloadedNotice(f.Version)
			u.sayIfSoon(since, t, b)
			return
		}
		// Said once for a version, not at every attempt. A failure is remembered as said only when it was SHOWN: one
		// that came too late for a dialog is in the menu, and the next failure is still told.
		u.mu.Lock()
		repeat := u.saidFailed == f.Version
		u.mu.Unlock()
		t, b = policy.DownloadFailedText()
		if !repeat && u.sayIfSoon(since, t, b) {
			u.mu.Lock()
			u.saidFailed = f.Version
			u.mu.Unlock()
		}
	}
}

// tellAvailable: a newer version that this install does not install by itself, or that has no package here. The release
// page is then offered through the shell's ordinary question about an outside address.
func (u *Updater) tellAvailable(v string, why policy.Why) {
	page, hasPage := policy.ReleasesPage(u.cfg.Endpoint)
	title, body := policy.NoPackageForThisComputer(v)
	if why == policy.NotByItself {
		title, body = policy.NewerExistsButNotByItself(v, hasPage)
	}
	u.sayThen(title, body, func() {
		if hasPage {
			u.host.OfferOutside(page)
		}
	})
}

// ---- Restart to Update

// installPackage is the one call that installs a package. It takes the proof that this install replaces itself, so a
// .deb, an .rpm or a package of unknown kind cannot get here, and it checks the bytes against the key and the signed
// version once more, immediately before (as the plugin's install does). A test holds that it is the only call.
func (u *Updater) installPackage(permit policy.InstallPermit, f found, data []byte, target string) error {
	if err := verifyPackage(u.key, data, f.Signature, f.Version); err != nil {
		return err
	}
	req := install.Request{Permit: permit, Package: data, Version: f.Version, Target: target, Args: u.args()}
	if r, ok := u.host.(AppleScriptRunner); ok {
		req.RunAppleScript = r.RunAppleScript
	}
	return install.Package(req)
}

// RestartToUpdate is Restart to Update, chosen. Everything that waits happens on a goroutine of its own.
func (u *Updater) RestartToUpdate(unattended bool) {
	if u.restarting.Swap(true) {
		return
	}
	go func() {
		if !u.doRestart(unattended) {
			u.restarting.Store(false)
		}
	}()
}

// doRestart is the order of a restart, each step before the next (docs/UPDATES.md): the kept package is checked again,
// the location is judged, the person confirms, the open pages are asked to save while the server still runs, the
// server is stopped cleanly, the windows are hidden, the package is installed and the app starts again. It returns
// false when it stopped before changing anything.
func (u *Updater) doRestart(unattended bool) bool {
	permit, ok := policy.NewInstallPermit(u.cfg.OS, u.cfg.Bundle)
	if !ok || u.markers == nil || u.cache == nil {
		return false
	}
	refuse := func() bool {
		// What was kept is gone, cut short, does not verify or names an address that is not the project's release:
		// it is thrown away and nothing is installed.
		u.cache.Clear()
		u.setPhase(policy.Phase{})
		u.say(policy.DownloadFailedText())
		return false
	}
	kept, ok := u.cache.Load()
	if !ok {
		return refuse()
	}
	f, ok := u.restore(kept)
	if !ok || !policy.PackageSourceOK(u.cfg.Endpoint, f.URL, f.Version) {
		return refuse()
	}
	var target string
	switch u.cfg.OS {
	case policy.Linux:
		image := u.appImage()
		fileOK := image != "" && policy.CanWrite(image)
		folderOK := image != "" && policy.CanWrite(filepath.Dir(image))
		if p := policy.AppImageProblemOf(image, fileOK, folderOK); p != policy.NoAppImageProblem {
			u.say(policy.CannotReplaceAppImage(p))
			return false
		}
		target = image
	case policy.Macos:
		exe, err := u.executable()
		bundle, inBundle := policy.AppBundleOf(exe)
		if err != nil || !inBundle {
			// The Tauri plugin would have replaced the program's own folder; this refuses instead.
			u.host.Note("the program is not inside an .app bundle; nothing is installed")
			u.say(policy.DownloadFailedText())
			return false
		}
		if loc := policy.MacLocation(bundle, policy.CanWrite(filepath.Dir(bundle))); loc != policy.Fine {
			u.say(policy.CannotReplace(loc, bundle))
			return false
		}
		target = bundle
	}
	if !unattended {
		t, b := policy.RestartQuestion(f.Version, u.cfg.OS == policy.Macos)
		if !u.host.Ask(t, b, "Restart Now", "Not Now") {
			return false
		}
	}
	// The pages save while the server still runs. A page saves with the request it always uses; nothing is written here.
	saved := u.savePages()
	u.host.Note("save now: " + saveText(saved))
	if why := policy.UnconfirmedOf(saved, policy.AnyWriting(u.host.MainPaths())); why != policy.Confirmed && !unattended {
		t, b := policy.UnconfirmedText(why)
		// "Keep Writing" is the first button, the one a stray Return presses.
		const safe, other = "Keep Writing", "Update Anyway"
		if !policy.IsExplicitOther(u.host.AskSafeFirst(t, b, safe, other), safe, other) {
			return false
		}
	}
	// From here the old version is going away. The server stops cleanly (the log is checkpointed), then the windows are
	// hidden, not closed.
	u.host.StopServer()
	u.host.HideWindows()
	if err := u.installPackage(permit, f, kept.Bytes, target); err != nil {
		// Nothing sensible is running now; starting again brings back the version that was here, which says once that
		// the update could not be installed.
		u.cache.Clear()
		u.markers.NoteFailure(f.Version)
		u.host.Note("the update could not be installed (" + err.Error() + "); restarting the installed version")
	} else {
		u.cache.Clear()
	}
	u.host.Restart()
	return true
}

func (u *Updater) savePages() policy.SaveOutcome {
	return policy.WaitForPages(u.host.SaveNow, u.host.SaveStatus, u.sleep, 10*time.Second, 250*time.Millisecond)
}

func saveText(o policy.SaveOutcome) string {
	names := map[policy.SaveResult]string{policy.Saved: "saved", policy.TextLeft: "text left", policy.PageGone: "page gone", policy.TimedOut: "timed out", policy.NotAsked: "not asked"}
	return names[o.Result]
}
