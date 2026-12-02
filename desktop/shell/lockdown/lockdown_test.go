// Package lockdown pins the shell's promises about what a page can reach, and about the one way an update is installed,
// as tests on the files that would have to change to break them. It replaces desktop/src-tauri/tests/lockdown.rs. These
// read the repository (and ask `go list` which files a build takes); they need no display and start nothing.
package lockdown

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// shell is desktop/shell, from this package's folder.
const shell = ".."

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(shell, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// codeOf is a Go file without its comments: comments may name what the shell does not do.
func codeOf(t *testing.T, path string) string {
	t.Helper()
	src := read(t, path)
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	b := []byte(src)
	for _, cg := range f.Comments {
		for i := fset.Position(cg.Pos()).Offset; i < fset.Position(cg.End()).Offset; i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
	// Build constraints stay: they are comments that decide what is built.
	return string(b)
}

// shellSources is every non-test Go file of the shell's own code (not the generated Wails copy, not the spike, not the
// IPC probe).
func shellSources(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(shell, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(shell, p)
		if d.IsDir() {
			if rel == ".wails" || rel == filepath.Join("cmd", "spike") || rel == filepath.Join("cmd", "ipcprobe") || rel == "build" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go") {
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	if len(out) < 40 {
		t.Fatalf("only %d sources found: %v", len(out), out)
	}
	return out
}

func appSources(t *testing.T) []string {
	var out []string
	for _, p := range shellSources(t) {
		if strings.HasPrefix(p, "app"+string(filepath.Separator)) || strings.HasPrefix(p, filepath.Join("cmd", "scriobh-desktop")) {
			out = append(out, p)
		}
	}
	if len(out) < 10 {
		t.Fatalf("the app's sources: %v", out)
	}
	return out
}

// lockdown.rs no_capability_grants_anything_or_names_a_remote_origin, and the_shells_own_page_has_no_inline_script_or_style_
// and_loads_nothing_from_elsewhere: nothing is bound for a page to call, there is no raw message handler, and the shell
// serves no page of its own: Wails' asset server, which is registered on every window and cannot be turned off, answers
// every request with 403.
func TestNoServiceIsBoundAndTheAssetServerAnswersNothing(t *testing.T) {
	app := codeOf(t, "app/shell.go")
	for _, want := range []string{
		"Services:          nil,",
		"RawMessageHandler: nil,",
		`http.Error(w, "no", http.StatusForbidden)`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app/shell.go no longer says %q", want)
		}
	}
	mw := app[strings.Index(app, "Middleware:"):]
	mw = mw[:strings.Index(mw, "Logger:")]
	if strings.Contains(mw, "next") || strings.Contains(mw, ".ServeHTTP(") || regexp.MustCompile(`func\(\w+ http\.Handler\)`).MatchString(mw) {
		t.Errorf("the asset middleware passes requests on:\n%s", mw)
	}
	for _, p := range appSources(t) {
		code := codeOf(t, p)
		for _, f := range []string{"NewService(", "Services: []", "RawMessageHandler: func", "//go:embed", "embed.FS", "BindAliases", "Transport:", "application.ServerOptions"} {
			if strings.Contains(code, f) {
				t.Errorf("%s uses %s", p, f)
			}
		}
		if regexp.MustCompile(`(^|[^A-Za-z])Handler:`).MatchString(code) {
			t.Errorf("%s gives Wails' asset server a handler", p)
		}
	}
	// No page of the shell's own: no HTML, script or style in the shell's tree.
	_ = filepath.WalkDir(shell, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(shell, p)
		if d.IsDir() && (rel == ".wails" || rel == "build") {
			return filepath.SkipDir
		}
		switch filepath.Ext(p) {
		case ".html", ".htm", ".js", ".mjs", ".css":
			t.Errorf("the shell has a page of its own: %s", rel)
		}
		return nil
	})
}

// lockdown.rs the_configuration_exposes_no_api_to_pages_and_declares_no_window: no page may emit an event, every permission
// a page can ask for is denied, no inspector, no script or style is added to a page, and the window is made in code with
// its policy attached.
func TestTheWindowLetsNoPageEmitAndDeniesEveryPermission(t *testing.T) {
	w := codeOf(t, "app/window.go")
	for _, want := range []string{
		"AllowSimpleEventEmit: false,",
		"DevToolsEnabled:    false,",
		"Permissions:        deny,",
		"OnBeforeNavigate:   sh.onBeforeNavigate,",
		"OnDownloadStarting: sh.onDownloadStarting,",
		"OnDownloadFinished: sh.onDownloadFinished,",
		"OnTitleChanged:     sh.onTitleChanged,",
		"ZoomControlEnabled: false,",
		"EnableFileDrop: false,",
		"MinWidth:  390,",
		"MinHeight: 480,",
	} {
		if !strings.Contains(w, want) {
			t.Errorf("app/window.go no longer says %q", want)
		}
	}
	for _, p := range []string{"Microphone", "Camera", "Geolocation", "Notifications", "ClipboardRead"} {
		if !strings.Contains(w, "application.Permission"+p+":") || !regexp.MustCompile(`application\.Permission`+p+`:\s+application\.PermissionDeny,`).MatchString(w) {
			t.Errorf("the permission %s is not denied", p)
		}
	}
	if strings.Contains(w, "PermissionAllow") {
		t.Error("a permission is allowed")
	}
	for _, p := range appSources(t) {
		code := codeOf(t, p)
		for _, f := range []string{"AllowSimpleEventEmit: true", "DevToolsEnabled: true", "OpenInspectorOnStartup", "JS:", "CSS:", "HTML:", "OpenDevTools", "UseApplicationMenu", "KeyBindings"} {
			if strings.Contains(code, f) {
				t.Errorf("%s uses %s", p, f)
			}
		}
		if strings.Count(code, "Window.NewWithOptions(") > 0 && p != filepath.Join("app", "window.go") {
			t.Errorf("%s makes a window; the one window is made in app/window.go", p)
		}
	}
	if n := strings.Count(w, "Window.NewWithOptions("); n != 1 {
		t.Errorf("app/window.go makes %d windows", n)
	}
}

// lockdown.rs the_shell_registers_no_command_injects_no_script_and_serves_no_protocol: no script is run in a page, no event
// is sent to one, no protocol is served, and a dialog is put up only through the one queue, so none can be shown inside
// a webview callback by accident.
func TestTheShellRunsNoScriptInAPageAndShowsDialogsOnlyThroughTheQueue(t *testing.T) {
	forbidden := []string{
		"ExecJS", ".EmitEvent(", "Event.Emit(", "Event.EmitEvent(", "DispatchWailsEvent", "SetHTML(", "RegisterHook(",
		"CustomProtocol", "OpenDevTools", "OpenInspector", "AttachModal", "application.NewServiceWithOptions",
	}
	for _, p := range shellSources(t) {
		code := codeOf(t, p)
		for _, f := range forbidden {
			if strings.Contains(code, f) {
				t.Errorf("%s uses %s", p, f)
			}
		}
	}
	// The development build's --press (the smoke's click, macOS and Linux) is the one script run in a page, in a file a
	// release build does not take (TestAReleaseBuildHasNoDevelopmentSwitch checks the file lists): WKWebView's
	// evaluateJavaScript on macOS, WebKitGTK's webkit_web_view_evaluate_javascript (or run_javascript) on Linux.
	pressFiles := map[string]struct{ header, call string }{
		filepath.Join("app", "press_darwin.go"): {"//go:build darwin && dev\n", "evaluateJavaScript"},
		filepath.Join("app", "press_linux.go"):  {"//go:build linux && dev && gtk3\n", "webkit_web_view_evaluate_javascript"},
	}
	for _, p := range shellSources(t) {
		raw := read(t, p)
		calls := strings.Count(raw, "evaluateJavaScript") + strings.Count(raw, "webkit_web_view_evaluate_javascript") +
			strings.Count(raw, "webkit_web_view_run_javascript") + strings.Count(raw, "evaluate_javascript")
		if calls == 0 {
			continue
		}
		want, ok := pressFiles[p]
		if !ok || !strings.HasPrefix(raw, want.header) || strings.Count(raw, want.call) != 1 ||
			strings.Count(raw, "webkit_web_view_run_javascript") != 0 || !strings.Contains(codeOf(t, p), "pressable.MatchString(id)") {
			t.Errorf("%s runs a script in a page", p)
		}
	}
	for _, p := range appSources(t) {
		code := codeOf(t, p)
		if p != filepath.Join("app", "backend.go") && regexp.MustCompile(`\.Dialog\b`).MatchString(code) {
			t.Errorf("%s puts up a dialog itself; dialogs go through desktop/shell/dialogs", p)
		}
		// InvokeSync runs at once when it is called on the main thread, where the webview's callbacks are. (The
		// development build's window count, which the second-launch handler asks for off the main thread, and its
		// automatic dialog answers, noted from the dialog queue's goroutine, are the exceptions; neither is in a
		// release build.)
		for _, f := range []string{"application.InvokeSync", "application.InvokeAsync"} {
			if p == filepath.Join("app", "windows_darwin.go") && strings.HasPrefix(read(t, p), "//go:build darwin && dev\n") {
				continue
			}
			if p == filepath.Join("app", "windows_linux.go") && strings.HasPrefix(read(t, p), "//go:build linux && dev && gtk3\n") {
				continue
			}
			// The development build's automatic dialog answers are noted on the main thread; the dialogs call it from
			// their queue's goroutine only. Not in a release build.
			if p == filepath.Join("app", "autodialogs_dev.go") && strings.HasPrefix(read(t, p), "//go:build dev\n") {
				continue
			}
			if strings.Contains(code, f) {
				t.Errorf("%s calls %s: it may run inside a webview callback", p, f)
			}
		}
	}
	// The webview's callbacks answer at once and never ask the person anything: they reach the dialogs only through the
	// queue, whose requests return at once.
	for file, fns := range map[string][]string{
		"app/window.go":    {"onBeforeNavigate", "onTitleChanged"},
		"app/downloads.go": {"onDownloadStarting", "onDownloadFinished"},
	} {
		for _, fn := range fns {
			body := funcBody(t, file, fn)
			for _, f := range []string{"Wait(", "AskWait", "InfoWait", "AskSafeFirstLabel", "<-", "time.Sleep", ".Show()", ".Focus()"} {
				if strings.Contains(body, f) {
					t.Errorf("%s waits or shows something inside the webview callback (%s)", fn, f)
				}
			}
		}
	}
}

// funcBody is the source of a function or method, comments out.
func funcBody(t *testing.T, path, name string) string {
	t.Helper()
	src := codeOf(t, path)
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == name {
			return src[fset.Position(fd.Pos()).Offset:fset.Position(fd.End()).Offset]
		}
	}
	t.Fatalf("%s has no func %s", path, name)
	return ""
}

// lockdown.rs the_shell_depends_on_no_plugin_that_talks_to_pages: the module requires what it did when this was reviewed,
// and the Wails it builds against is v3.1.0 with the six reviewed patches and no other.
func TestTheShellDependsOnNothingNewAndWailsCarriesOnlyTheReviewedPatches(t *testing.T) {
	mod := read(t, "go.mod")
	direct := regexp.MustCompile(`(?m)^\t(\S+) v\S+$`)
	block := mod[strings.Index(mod, "require ("):]
	block = block[:strings.Index(block, ")")]
	var deps []string
	for _, m := range direct.FindAllStringSubmatch(block, -1) {
		deps = append(deps, m[1])
	}
	want := []string{"aead.dev/minisign", "github.com/crueber/scriobh", "github.com/danieljoos/wincred", "github.com/godbus/dbus/v5", "github.com/wailsapp/wails/v3", "golang.org/x/net", "golang.org/x/sys"}
	if strings.Join(deps, " ") != strings.Join(want, " ") {
		t.Errorf("the shell's direct dependencies are\n %v\nwant\n %v\n(a new one is reviewed, then added here)", deps, want)
	}
	if !strings.Contains(mod, "github.com/wailsapp/wails/v3 v3.1.0") || !strings.Contains(mod, "replace github.com/wailsapp/wails/v3 => ./.wails/v3") {
		t.Error("Wails is not v3.1.0 through the patched copy")
	}
	entries, err := os.ReadDir(filepath.Join(shell, "wails", "patches"))
	if err != nil {
		t.Fatal(err)
	}
	var patches []string
	for _, e := range entries {
		patches = append(patches, e.Name())
	}
	wantPatches := []string{
		"0001-navigation-policy-pr6300.patch", "0002-new-windows-never-opened.patch", "0003-downloads-macos.patch",
		"0004-title-and-url-macos.patch", "0005-windows-new-windows-downloads-title-url.patch", "0006-linux-gtk3-uncompiled.patch",
		"0007-linux-gtk3-quit-closes-dialogs.patch",
		"0008-linux-gtk3-website-data-directory.patch",
	}
	if strings.Join(patches, " ") != strings.Join(wantPatches, " ") {
		t.Errorf("the Wails patches are %v", patches)
	}
	fork := read(t, "wails/fork.sh")
	if !strings.Contains(fork, `version="v3.1.0"`) || !strings.Contains(fork, `tree="h1:`) {
		t.Error("fork.sh no longer pins v3.1.0 by its tree hash")
	}
	// The build scripts build no Wails feature that talks to pages: no devtools tag, no server mode.
	for _, s := range []string{"scripts/build-macos.sh", "scripts/build-linux.sh", "scripts/smoke.sh"} {
		code := read(t, s)
		if regexp.MustCompile(`-tags "?[a-z0-9 ]*\b(server|devtools)\b`).MatchString(code) {
			t.Errorf("%s builds with a page-facing Wails feature", s)
		}
	}
}

// No server binary, built package or key is tracked, and the key files are ignored.
func TestTheServerBinaryAndKeysAreNotInTheRepository(t *testing.T) {
	ignore := read(t, "../.gitignore")
	for _, needed := range []string{"*.key", "*.key.pub", "*.pem", "*.p12"} {
		if !hasLine(ignore, needed) {
			t.Errorf("desktop/.gitignore must list %s", needed)
		}
	}
	if !hasLine(read(t, ".gitignore"), "/.wails/") && !hasLine(read(t, ".gitignore"), ".wails/") {
		t.Error("desktop/shell/.gitignore must list the generated Wails copy")
	}
	out, err := exec.Command("git", "-C", shell, "ls-files").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		base := filepath.Base(f)
		if strings.HasSuffix(base, ".key") || strings.HasPrefix(base, "scriobh-desktop-server") || base == "scriobh-desktop" || strings.HasSuffix(base, ".dmg") || strings.HasSuffix(base, ".tar.gz") {
			t.Errorf("%s is tracked", f)
		}
	}
}

func hasLine(text, line string) bool {
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
}

// lockdown.rs a_package_is_installed_by_one_call_that_needs_the_proof_and_by_nothing_else, and the updater builder's
// checks: install.Package is called only in update/updater.go, policy.NewInstallPermit only there too, the one call takes
// the permit, and the restart takes the permit before it stops anything, then saves the pages, stops the server
// cleanly, hides the windows and installs, in that order.
func TestAPackageIsInstalledByOneCallThatNeedsThePermit(t *testing.T) {
	calls := map[string][]string{}
	for _, p := range shellSources(t) {
		code := codeOf(t, p)
		for _, pat := range []string{"install.Package(", "policy.NewInstallPermit(", "NewInstallPermit(", ".installPackage("} {
			for range strings.Count(code, pat) {
				calls[pat] = append(calls[pat], p)
			}
		}
	}
	upd := filepath.Join("update", "updater.go")
	if got := calls["install.Package("]; len(got) != 1 || got[0] != upd {
		t.Errorf("install.Package is called in %v; it must be once, in update/updater.go", got)
	}
	if got := calls["policy.NewInstallPermit("]; len(got) != 1 || got[0] != upd {
		t.Errorf("policy.NewInstallPermit is called in %v; it must be once, in update/updater.go", got)
	}
	// NewInstallPermit( also matches its definition in update/policy.
	for _, p := range calls["NewInstallPermit("] {
		if p != upd && p != filepath.Join("update", "policy", "policy.go") {
			t.Errorf("%s names NewInstallPermit", p)
		}
	}
	if got := calls[".installPackage("]; len(got) != 1 || got[0] != upd {
		t.Errorf("installPackage is called in %v", got)
	}
	ip := funcBody(t, "update/updater.go", "installPackage")
	if !strings.Contains(ip, "permit policy.InstallPermit") || !strings.Contains(ip, "Permit: permit") || !strings.Contains(ip, "return install.Package(req)") {
		t.Errorf("the install call does not take the permit:\n%s", ip)
	}
	restart := funcBody(t, "update/updater.go", "doRestart")
	order := []string{"policy.NewInstallPermit(", "u.savePages()", "u.host.StopServer()", "u.host.HideWindows()", "u.installPackage(permit", "u.host.Restart()"}
	last := -1
	for _, m := range order {
		i := strings.Index(restart, m)
		if i < 0 {
			t.Fatalf("doRestart has no %s", m)
		}
		if i < last {
			t.Errorf("the restart's order changed at %s", m)
		}
		last = i
	}
	if strings.Count(restart, "u.installPackage(") != 1 {
		t.Error("doRestart installs more than once")
	}
}

// The updater builder's check: StopServer is called before install on every restart path, and before the app starts
// again on the paths that do not install: the app's own Restart stops the server before it quits, and the new app is
// started only after this one has let go of everything.
func TestTheServerIsStoppedBeforeEveryRestart(t *testing.T) {
	r := funcBody(t, "app/host.go", "Restart")
	stop, quit := strings.Index(r, "h.sh.stopServer()"), strings.Index(r, "h.sh.app.Quit()")
	if stop < 0 || quit < 0 || stop > quit || !strings.Contains(r, "h.sh.relaunch = true") {
		t.Errorf("host.Restart does not stop the server before it quits:\n%s", r)
	}
	if strings.Contains(r, "relaunch()") {
		t.Error("host.Restart starts the new app itself, while this one still holds the single-instance lock")
	}
	after := funcBody(t, "app/shell.go", "afterShutdown")
	if !strings.Contains(after, "relaunch()") {
		t.Error("the new app is not started after the shutdown")
	}
	shut := funcBody(t, "app/shell.go", "shutdown")
	if !strings.Contains(shut, "sh.stopServer()") {
		t.Error("the shutdown does not stop the server")
	}
	if !strings.Contains(codeOf(t, "app/shell.go"), "OnShutdown:   sh.shutdown,") || !strings.Contains(codeOf(t, "app/shell.go"), "PostShutdown: sh.afterShutdown,") {
		t.Error("the shutdown hooks are not wired")
	}
	// Every restart path in the updater ends in host.Restart, and the one that installs stops the server first.
	upd := codeOf(t, "update/updater.go")
	if strings.Count(upd, "u.host.Restart()") != 2 {
		t.Errorf("the updater restarts the app in %d places; each is checked here", strings.Count(upd, "u.host.Restart()"))
	}
}

// lockdown.rs no_code_path_reads_an_update_source_from_anywhere_but_the_configuration, and the updater builder's check:
// update.New is called once in the shell, and is given only update.BuildConfig(), the linker's values.
func TestTheUpdaterIsGivenOnlyTheBuildsConfiguration(t *testing.T) {
	var news []string
	for _, p := range shellSources(t) {
		code := codeOf(t, p)
		for _, m := range regexp.MustCompile(`update\.New\(([^,]*),`).FindAllStringSubmatch(code, -1) {
			news = append(news, p+": "+m[1])
		}
		if strings.Contains(code, "update.Config{") {
			t.Errorf("%s makes an update configuration of its own", p)
		}
		if !strings.HasPrefix(p, "update"+string(filepath.Separator)) {
			for _, f := range []string{"update.endpoint", "update.publicKey", "Endpoint:", "PublicKey:"} {
				if strings.Contains(code, f) {
					t.Errorf("%s names the update source (%s)", p, f)
				}
			}
		}
	}
	if len(news) != 1 || news[0] != filepath.Join("app", "shell.go")+": update.BuildConfig()" {
		t.Errorf("update.New is called as %v; once, with update.BuildConfig() only", news)
	}
	build := codeOf(t, "update/build.go")
	if !regexp.MustCompile(`(?s)var \(\s*endpoint\s+string\s+publicKey\s+string\s+bundle\s+string\s+version\s+string\s*\)`).MatchString(build) {
		t.Error("the build's values are not four unexported strings set only by the linker")
	}
	for _, p := range shellSources(t) {
		code := codeOf(t, p)
		if p == filepath.Join("update", "build.go") {
			continue
		}
		if regexp.MustCompile(`\b(endpoint|publicKey)\s*=`).MatchString(code) && strings.HasPrefix(p, "update"+string(filepath.Separator)) && !strings.Contains(p, "policy") && !strings.Contains(p, "net") {
			t.Errorf("%s assigns the update source", p)
		}
	}
	// The local build stamps no endpoint: the build scripts pass one only when they are given one, over https.
	for _, s := range []string{"scripts/build-macos.sh", "scripts/build-linux.sh"} {
		script := read(t, s)
		if !strings.Contains(script, "UPDATE_ENDPOINT") || !strings.Contains(script, `https://*)`) {
			t.Errorf("%s does not keep the endpoint to an explicit https value", s)
		}
		if regexp.MustCompile(`update\.endpoint=https?://`).MatchString(script) {
			t.Errorf("%s stamps a fixed endpoint", s)
		}
	}
}

// lockdown.rs a_release_build_has_no_switch_that_starts_or_answers_an_update: the files a release build takes (go list
// with -tags production, without dev) hold none of the development switches, and the development build's do.
func TestAReleaseBuildHasNoDevelopmentSwitch(t *testing.T) {
	switches := []string{"--sidecar", "--data-dir", "--keychain-service", "--auto-dialogs", "--press-restart", "--press-quit", "--close-window", "--update-now", "--update-restart", "--restart-now", "--note-url", "--note-windows", "--go", "--no-netlock", "--record-browser", "--answer-signin", "--press"}
	files := func(goos, tags string) []string {
		// The cgo files too (press, the window count, the page dialogs and the network lock are cgo): .GoFiles alone
		// leaves them out.
		cmd := exec.Command("go", "list", "-tags", tags, "-f", `{{join .GoFiles " "}} {{join .CgoFiles " "}}`, "./app", "./update", "./cmd/scriobh-desktop")
		cmd.Dir = shell
		// Asked for each system the shell is packaged for, whatever this one is: go list compiles nothing.
		cmd.Env = append(os.Environ(), "GOOS="+goos, "CGO_ENABLED=1")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("GOOS=%s go list -tags %s: %v", goos, tags, err)
		}
		return strings.Fields(string(out))
	}
	// The development build's files that click in a page, count windows and answer a page's own dialogs.
	devOnly := []string{"options_dev.go", "build_dev.go", "press_darwin.go", "press_linux.go", "windows_darwin.go", "windows_linux.go", "pagedialogs_linux.go"}
	var release, dev []string
	for _, b := range []struct{ goos, tags string }{{"darwin", ""}, {"linux", " gtk3"}, {"windows", ""}} {
		r, d := files(b.goos, "production"+b.tags), files(b.goos, "production dev"+b.tags)
		for _, f := range devOnly {
			if contains(r, f) {
				t.Fatalf("a %s release build takes %s: %v", b.goos, f, r)
			}
		}
		if !contains(r, "options_release.go") {
			t.Fatalf("a %s release build takes %v", b.goos, r)
		}
		if !contains(d, "options_dev.go") || contains(d, "options_release.go") || !contains(d, "build_dev.go") {
			t.Fatalf("a %s development build takes %v", b.goos, d)
		}
		if b.goos == "linux" && (!contains(d, "press_linux.go") || !contains(d, "windows_linux.go") || !contains(d, "pagedialogs_linux.go") || !contains(r, "netlock_linux.go")) {
			t.Fatalf("the Linux builds do not take their own files: release %v, development %v", r, d)
		}
		release = append(release, r...)
		dev = append(dev, d...)
	}
	var all []string
	for _, p := range []string{"app", "update", filepath.Join("cmd", "scriobh-desktop")} {
		entries, _ := os.ReadDir(filepath.Join(shell, p))
		for _, e := range entries {
			if contains(release, e.Name()) {
				all = append(all, filepath.Join(p, e.Name()))
			}
		}
	}
	for _, p := range all {
		code := codeOf(t, p)
		for _, s := range switches {
			if strings.Contains(code, `"`+s+`"`) {
				t.Errorf("%s, in a release build, reads %s", p, s)
			}
		}
	}
	devCode := codeOf(t, "app/options_dev.go")
	for _, s := range switches {
		if !strings.Contains(devCode, `"`+s+`"`) {
			t.Errorf("the development build lost %s", s)
		}
	}
	if !strings.HasPrefix(read(t, "app/options_dev.go"), "//go:build dev\n") || !strings.HasPrefix(read(t, "app/options_release.go"), "//go:build !dev\n") {
		t.Error("the switches are not behind the dev build tag")
	}
	rel := codeOf(t, "app/options_release.go")
	if !strings.Contains(rel, "return Options{KeychainService: keychain.Service}, args") {
		t.Errorf("the release options changed:\n%s", rel)
	}
	// The packaging scripts build a release without the dev tag (Linux adds gtk3, the toolkit the shell is built for).
	for s, tags := range map[string]string{"scripts/build-macos.sh": `tags="production${APP_TAGS:+ $APP_TAGS}"`, "scripts/build-linux.sh": `tags="production gtk3${APP_TAGS:+ $APP_TAGS}"`} {
		script := read(t, s)
		if !strings.Contains(script, tags) || !strings.Contains(script, `-tags "$tags"`) || strings.Contains(script, "production dev") || strings.Contains(script, "gtk3 dev") {
			t.Errorf("%s does not build a release with -tags production alone", s)
		}
		if !strings.Contains(script, `*" dev "*) [ -z "$endpoint" ] || die`) {
			t.Errorf("%s may stamp an update source into a development build", s)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// lockdown.rs the_daily_check_and_the_background_download_show_nothing_and_take_no_focus: the updater's background path
// asks nothing, shows nothing and moves nothing; the only dialogs that come unasked are the notice of a failed install and
// the first question, which waits for a calm page and has the safe button first.
func TestTheBackgroundCheckShowsNothingAndTakesNoFocus(t *testing.T) {
	var bg strings.Builder
	for _, fn := range []string{"background", "keepOrNote", "noteAvailable", "downloadAndKeep", "schedule", "fetch", "restoreKept", "restore"} {
		bg.WriteString(funcBody(t, "update/updater.go", fn))
	}
	b := bg.String()
	for _, f := range []string{"u.host.Ask", "u.host.Info", "u.host.AskSafeFirst", "u.say(", "u.sayThen(", "OfferOutside", "Restart", "StopServer", "HideWindows"} {
		if strings.Contains(b, f) {
			t.Errorf("the background path uses %s", f)
		}
	}
	due := funcBody(t, "update/updater.go", "sayWhatIsDue")
	calm, ask := strings.Index(due, "u.waitUntilCalm()"), strings.Index(due, "u.host.AskSafeFirst(")
	if calm < 0 || ask < 0 || calm > ask || strings.Contains(due, "u.host.Ask(") || !strings.Contains(due, "policy.IsExplicitOther(") || !strings.Contains(due, "policy.Unasked") {
		t.Errorf("the first question changed:\n%s", due)
	}
	up := funcBody(t, "update/updater.go", "WindowIsUp")
	if strings.Contains(up, "u.host.Ask") || strings.Contains(up, "FirstRunQuestion") || !strings.Contains(up, "go u.sayWhatIsDue()") {
		t.Error("the question is asked from the start-up path")
	}
	// The app's side of it: the menu items the updater sets change text and state only; nothing there shows or focuses.
	for _, fn := range []string{"setUpdateItem", "setAutomaticItem"} {
		body := funcBody(t, "app/menu.go", fn)
		for _, f := range []string{"Show", "Focus", "dialogs", "SetURL"} {
			if strings.Contains(body, f) {
				t.Errorf("%s uses %s", fn, f)
			}
		}
	}
	for _, fn := range []string{"SetUpdateItem", "SetAutomaticItem", "MainPaths", "Quitting", "SaveNow", "SaveStatus", "Note"} {
		body := funcBody(t, "app/host.go", fn)
		for _, f := range []string{"Show", "Focus", "dialogs.", "SetURL"} {
			if strings.Contains(body, f) {
				t.Errorf("host.%s uses %s", fn, f)
			}
		}
	}
}

// lockdown.rs the_public_update_key_is_committed_and_is_a_public_key: and it reaches the program only through the
// linker, never through a source file.
func TestThePublicUpdateKeyIsCommittedAndIsAPublicKey(t *testing.T) {
	key := strings.TrimSpace(read(t, "../updater.pub"))
	if !regexp.MustCompile(`^[A-Za-z0-9+/=]+$`).MatchString(key) {
		t.Fatal("not one line of base64")
	}
	// base64 of "untrusted comment: minisign public key: "; a private key's comment is another text
	if !strings.HasPrefix(key, "dW50cnVzdGVkIGNvbW1lbnQ6IG1pbmlzaWduIHB1YmxpYyBrZXk6") {
		t.Fatal("desktop/updater.pub is not a minisign public key")
	}
	if len(key) >= 200 {
		t.Fatal("a public key is short; this is not one")
	}
	for _, p := range shellSources(t) {
		if bytes.Contains([]byte(read(t, p)), []byte(key)) {
			t.Errorf("%s holds the public key; it is stamped at build time", p)
		}
	}
}

// lockdown.rs a_new_dialog_backend_is_reviewed_before_it_can_answer_the_first_question. rfd's backends decided what a
// closed dialog reported; here there is one backend, Wails' own dialogs, and its answer can only be the label of a
// button that was pressed (each button's callback sends its own label). A second backend fails this test until someone
// has looked at what it reports for a closed dialog.
func TestANewDialogBackendIsReviewedBeforeItCanAnswerTheFirstQuestion(t *testing.T) {
	var impls []string
	for _, p := range shellSources(t) {
		code := codeOf(t, p)
		for _, m := range regexp.MustCompile(`func \((\w+ )?\*?(\w+)\) Ask\(title, body, first, second string\) string`).FindAllStringSubmatch(code, -1) {
			impls = append(impls, p+":"+m[2])
		}
	}
	if len(impls) != 1 || impls[0] != filepath.Join("app", "backend.go")+":wailsDialogs" {
		t.Fatalf("the dialog backends are %v; a new one is reviewed, then added here", impls)
	}
	ask := funcBody(t, "app/backend.go", "Ask")
	sends := regexp.MustCompile(`answer <- (\w+)`).FindAllStringSubmatch(ask, -1)
	if len(sends) != 2 || sends[0][1] != "second" || sends[1][1] != "first" {
		t.Errorf("the backend answers with something other than the pressed button's label:\n%s", ask)
	}
	safe := funcBody(t, "dialogs/dialogs.go", "AskSafeFirst")
	if !strings.Contains(safe, "outside.IsExplicitOther(a, safe, other)") {
		t.Errorf("AskSafeFirst does not use the explicit mapping:\n%s", safe)
	}
	if !strings.Contains(codeOf(t, "outside/outside.go"), "other != safe && a.Kind == Custom && a.Label == other") {
		t.Error("IsExplicitOther changed")
	}
}

// The network lock of the spike is in the app, on the main thread, before the first window, and its result is said.
func TestTheWebviewNetworkIsLockedBeforeAnyWindow(t *testing.T) {
	code := codeOf(t, "app/shell.go")
	lock, newApp := strings.Index(code, `lockWebViewNetwork("9")`), strings.Index(code, "application.New(")
	if lock < 0 || newApp < 0 || lock > newApp {
		t.Error("the network lock is not set before the application is made")
	}
	nl := read(t, "app/netlock_darwin.go") // the Objective-C is in the cgo preamble, a comment
	for _, want := range []string{"nw_proxy_config_create_socksv5", `nw_proxy_config_add_excluded_domain(proxy, "127.0.0.1")`, "@available(macOS 14.0, *)", "proxyConfigurations"} {
		if !strings.Contains(nl, want) {
			t.Errorf("the network lock lost %s", want)
		}
	}
}

// The Linux webview keeps its storage and its cookies where the Tauri shell's did, in a context made before the network
// lock (which is set on that context) and before the application: otherwise WebKitGTK's default context keeps the
// storage in folders named after the program and the cookies in memory, and the drafts and the sign-in are lost.
func TestTheLinuxWebviewKeepsItsDataWhereTheTauriShellDid(t *testing.T) {
	code := codeOf(t, "app/shell.go")
	data, lock, newApp := strings.Index(code, "useWebviewData()"), strings.Index(code, `lockWebViewNetwork("9")`), strings.Index(code, "application.New(")
	if data < 0 || lock < 0 || newApp < 0 || data > lock || data > newApp {
		t.Error("the webview's data folder is not set before the network lock and the application")
	}
	body := funcBody(t, "app/webviewdata_linux.go", "useWebviewData")
	for _, want := range []string{"datadir.WebviewDir(datadir.System())", "application.UseWebsiteDataDirectory(dir)", `filepath.Join(dir, "cookies")`, "C.keepCookies("} {
		if !strings.Contains(body, want) {
			t.Errorf("useWebviewData lost %s", want)
		}
	}
	pre := read(t, "app/webviewdata_linux.go")
	if !strings.Contains(pre, "WEBKIT_COOKIE_PERSISTENT_STORAGE_TEXT") {
		t.Error("the cookies are not kept in the text form the Tauri shell wrote")
	}
	nl := read(t, "app/netlock_linux.go")
	if !strings.Contains(nl, "lockWebViewNetworkToLoopback((*C.WebKitWebContext)(webContext), p)") {
		t.Error("the Linux network lock is not set on the context the webview is made in")
	}
}

// The Windows webview keeps its storage where the Tauri shell's did, so a person stays signed in across the switch.
func TestTheWindowsWebviewDataPathIsTheTauriShells(t *testing.T) {
	code := codeOf(t, "app/shell.go")
	if !strings.Contains(code, "WebviewUserDataPath: webviewDataPath()") || !strings.Contains(funcBody(t, "app/shell.go", "webviewDataPath"), `"EBWebView"`) {
		t.Error("the WebView2 data path is not set to the Tauri shell's")
	}
}

// The package carries no camera or microphone usage description: macOS asks before WebKit asks the shell, so the deny
// policy could not stop the system's prompt; without a description, navigator.mediaDevices stays absent.
func TestThePackageAsksForNoCameraOrMicrophone(t *testing.T) {
	plist := read(t, "build/darwin/Info.plist")
	for _, f := range []string{"NSCameraUsageDescription", "NSMicrophoneUsageDescription", "NSLocationUsageDescription", "NSLocationWhenInUseUsageDescription", "NSContactsUsageDescription", "com.apple.security"} {
		if strings.Contains(plist, f) {
			t.Errorf("Info.plist has %s", f)
		}
	}
	for _, want := range []string{"<string>app.scriobh</string>", "<string>scriobh-desktop</string>", "<string>scriobh</string>", "<string>13.0</string>", "<string>md</string>", "<string>markdown</string>", "<string>epub</string>"} {
		if !strings.Contains(plist, want) {
			t.Errorf("Info.plist lacks %s", want)
		}
	}
}

// docs/plans/DESKTOP-IPC.md: the shell's own requests of its server go over the server's socket, and the window's port
// is asked one thing only, /healthz with a fresh challenge, the proof of which program holds the port before the
// window is sent the launch token there. The shell's key never goes to the port.
func TestTheShellsKeyGoesOnlyOverTheSocketAndThePortIsAskedOnlyForItsProof(t *testing.T) {
	loop := codeOf(t, "launch/loopback.go")
	call := loop[strings.Index(loop, "func shellCall("):]
	call = call[:strings.Index(call, "\n}\n")]
	if !strings.Contains(call, "request(endpoint{socket: socket}") || strings.Contains(call, "port") {
		t.Errorf("shellCall does not go over the socket alone:\n%s", call)
	}
	for _, p := range []string{"launch/launch.go", "launch/loopback.go", "app/server.go", "app/host.go"} {
		code := codeOf(t, p)
		if n := strings.Count(code, "X-Scriobh-Shell"); (p == "launch/loopback.go") != (n == 1) {
			t.Errorf("%s names the shell's key header %d times; only shellCall may send it", p, n)
		}
	}
	launch := codeOf(t, "launch/launch.go")
	for _, m := range regexp.MustCompile(`request\(endpoint\{port[^)]*\)[^\n]*`).FindAllString(launch, -1) {
		t.Errorf("launch.go asks the window's port something directly: %s", m)
	}
	if !regexp.MustCompile(`healthz\(endpoint\{socket: r\.Socket\}`).MatchString(launch) || !regexp.MustCompile(`healthz\(endpoint\{port: r\.Port\}`).MatchString(launch) {
		t.Error("the launch no longer asks /healthz over the socket and proves the port holder over TCP")
	}
	hz := launch[strings.Index(launch, "func healthz("):]
	hz = hz[:strings.Index(hz, "\n}\n")]
	if !strings.Contains(hz, `"/healthz", desktopidp.ChallengeHeader+": "+nonce`) {
		t.Errorf("healthz does not send a fresh challenge:\n%s", hz)
	}
}

// TestTheSystemBrowserIsOpenedOnlyAfterTheQuestionAndOnlyForWhatThePolicyOffers: the shell hands an address to the
// system browser in two places, each behind its question: an ordinary outside link (outside.MayOpen, which never
// takes an address on this computer), and the start address of the server's browser sign-in (outside.OfferSignIn,
// which takes it only on the port the server names over its socket with the shell's key, before the question and
// after the yes). Nothing else opens a browser.
func TestTheSystemBrowserIsOpenedOnlyAfterTheQuestionAndOnlyForWhatThePolicyOffers(t *testing.T) {
	n := 0
	for _, p := range shellSources(t) {
		code := codeOf(t, p)
		if strings.Contains(code, "Browser.OpenURL") {
			t.Errorf("%s opens the browser through Wails, which puts the address on a command line (open, xdg-open, rundll32)", p)
		}
		n += strings.Count(code, "sh.openURL(") + strings.Count(code, "sh.openURL)")
	}
	if n != 2 {
		t.Errorf("the system browser is opened in %d places, want 2 (offerOutside and maybeOfferSignIn)", n)
	}
	win := codeOf(t, "app/window.go")
	outsideFn := win[strings.Index(win, "func (sh *shell) offerOutside("):]
	outsideFn = outsideFn[:strings.Index(outsideFn, "\n}\n")]
	if !strings.Contains(outsideFn, "outside.MayOpen(q, yes)") || !strings.Contains(outsideFn, "sh.openURL(") {
		t.Errorf("offerOutside does not open only after outside.MayOpen:\n%s", outsideFn)
	}
	signIn := win[strings.Index(win, "func (sh *shell) maybeOfferSignIn("):]
	signIn = signIn[:strings.Index(signIn, "\n}\n")]
	if !strings.Contains(signIn, "nav.LooksLikeSignInStart(u, appPort)") || !strings.Contains(signIn, "outside.OfferSignIn(u, sh.currentPort, sh.signInPort,") || !strings.Contains(signIn, "sh.openURL)") {
		t.Errorf("maybeOfferSignIn does not go through outside.OfferSignIn with the server's port:\n%s", signIn)
	}
	port := win[strings.Index(win, "func (sh *shell) signInPort("):]
	port = port[:strings.Index(port, "\n}\n")]
	if !strings.Contains(port, "launch.SignInPort(socket, key)") {
		t.Errorf("the sign-in port is not asked of the server over its socket:\n%s", port)
	}
	off := codeOf(t, "outside/outside.go")
	fn := off[strings.Index(off, "func OfferSignIn("):]
	fn = fn[:strings.Index(fn, "\n}\n")]
	if strings.Count(fn, "portNow()") != 2 || !strings.Contains(fn, "MayOpenSignIn(q, ask(q), appPort(), portNow())") {
		t.Errorf("OfferSignIn does not ask the server's port before the question and again after the answer:\n%s", fn)
	}
	nv := codeOf(t, "nav/nav.go")
	decide := nv[strings.Index(nv, "func Decide("):]
	decide = decide[:strings.Index(decide, "\n}\n")]
	if !strings.Contains(decide, "IsLoopbackHost(u)") {
		t.Errorf("Decide no longer keeps addresses on this computer from the system browser:\n%s", decide)
	}
}

// TestAnAddressIsNeverOpenedOnACommandLine: an address the shell hands the system browser (a sign-in's start address
// carries its ticket) is never an argument of a program the shell runs, where any account on the computer could read
// it (ps, /proc/<pid>/cmdline). The app opens it through package opener: NSWorkspace on macOS, ShellExecuteW on
// Windows, the desktop portal over D-Bus on Linux, whose fallback when there is no portal is the one place that runs
// xdg-open.
func TestAnAddressIsNeverOpenedOnACommandLine(t *testing.T) {
	launcher := regexp.MustCompile(`exec\.Command(Context)?\(\s*(ctx,\s*)?"(open|xdg-open|rundll32|explorer|cmd|gio|kde-open|gnome-open|sensible-browser|x-www-browser)"`)
	for _, p := range shellSources(t) {
		for _, m := range launcher.FindAllString(codeOf(t, p), -1) {
			if p == filepath.Join("opener", "opener_linux.go") && strings.Contains(m, `"xdg-open"`) {
				continue // the fallback when no desktop portal answers, listed in the threat model
			}
			if strings.HasPrefix(p, filepath.Join("app", "reveal_")) {
				continue // Show the Data Folder: a folder the shell computed itself, never an address
			}
			t.Errorf("%s runs %s", p, m)
		}
	}
	win := codeOf(t, "app/window.go")
	if !strings.Contains(win, "opener.OpenURL") {
		t.Error("the app does not open the browser through package opener")
	}
	for _, f := range []string{"opener/opener_darwin.go", "opener/opener_windows.go", "opener/opener_linux.go"} {
		code := codeOf(t, f)
		if strings.Contains(code, "exec.Command") && f != "opener/opener_linux.go" {
			t.Errorf("%s runs a program", f)
		}
	}
	// The Objective-C is in the cgo preamble, which is a comment to Go.
	if !strings.Contains(read(t, "opener/opener_darwin.go"), "[[NSWorkspace sharedWorkspace] openURL:u]") || !strings.Contains(codeOf(t, "opener/opener_darwin.go"), "C.openAddress(") || !strings.Contains(codeOf(t, "opener/opener_windows.go"), "ShellExecute") ||
		!strings.Contains(codeOf(t, "opener/opener_linux.go"), "org.freedesktop.portal.OpenURI.OpenURI") {
		t.Error("an opener does not use its system's call")
	}
}
