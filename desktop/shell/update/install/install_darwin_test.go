package install

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

// oldApp makes a fake installed Scriobh.app saying version.
func oldApp(t *testing.T, dir, version string) string {
	t.Helper()
	app := filepath.Join(dir, "Scriobh.app")
	must(t, os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755))
	must(t, os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte("<plist><dict><key>CFBundleShortVersionString</key><string>"+version+"</string></dict></plist>"), 0o644))
	must(t, os.WriteFile(filepath.Join(app, "Contents", "MacOS", "scriobh-desktop"), []byte("#!/bin/sh\necho "+version+"\n"), 0o755))
	must(t, os.WriteFile(filepath.Join(app, "Contents", "MacOS", "only-in-the-old-one"), []byte("old"), 0o644))
	return app
}

func leftovers(t *testing.T, root string) []string {
	t.Helper()
	var left []string
	entries, err := os.ReadDir(root)
	must(t, err)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "tauri_") {
			left = append(left, e.Name())
		}
	}
	return left
}

func TestTheSwapLeavesTheNewBundleAndTheOldOneGoes(t *testing.T) {
	dir, tmp := t.TempDir(), t.TempDir()
	app := oldApp(t, dir, "2.3.0")
	must(t, installAppAt(app, tauriApp(t, "9.9.9"), []string{tmp, dir}, runPrivileged))
	if got := read(t, filepath.Join(app, "Contents", "Info.plist")); !strings.Contains(got, "9.9.9") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(app, "Contents", "MacOS", "only-in-the-old-one")); err == nil {
		t.Fatal("a file of the old bundle is in the new one")
	}
	fi, err := os.Stat(app)
	must(t, err)
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("the new bundle is %v: other users could not launch it", fi.Mode())
	}
	// The plugin keeps nothing of the previous app after a successful install: it went with the temporary folders.
	if left := leftovers(t, tmp); len(left) != 0 {
		t.Fatal(left)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("beside the app: %v", entries)
	}
}

func TestATempFolderOnAnotherDiskIsNotUsed(t *testing.T) {
	dir := t.TempDir()
	app := oldApp(t, dir, "2.3.0")
	// /dev is devfs, never the disk the app is on: the app's own folder is used instead.
	must(t, installAppAt(app, tauriApp(t, "9.9.9"), []string{"/dev", dir}, runPrivileged))
	if !strings.Contains(read(t, filepath.Join(app, "Contents", "Info.plist")), "9.9.9") {
		t.Fatal("not installed")
	}
	if err := installAppAt(app, tauriApp(t, "9.9.9"), []string{"/dev"}, runPrivileged); !errors.Is(err, ErrTempDirNotOnSameMountPoint) {
		t.Fatal(err)
	}
}

func TestWhereTheSwapIsNotSupportedTwoRenamesAreUsed(t *testing.T) {
	swapBundle = func(string, string) error { return syscall.ENOTSUP }
	t.Cleanup(func() {
		swapBundle = func(target, staged string) error { return renameSwap(staged, target) }
	})
	dir, tmp := t.TempDir(), t.TempDir()
	app := oldApp(t, dir, "2.3.0")
	must(t, installAppAt(app, tauriApp(t, "9.9.9"), []string{tmp}, runPrivileged))
	if !strings.Contains(read(t, filepath.Join(app, "Contents", "Info.plist")), "9.9.9") {
		t.Fatal("not installed")
	}
	if left := leftovers(t, tmp); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestAFolderThatCannotBeChangedAsksForAnAdministrator(t *testing.T) {
	var script string
	swapBundle = func(string, string) error { return syscall.EACCES }
	runPrivileged = func(s string) error { script = s; return errors.New("the person cancelled") }
	t.Cleanup(func() {
		swapBundle = func(target, staged string) error { return renameSwap(staged, target) }
		runPrivileged = defaultRunPrivileged
	})
	dir, tmp := t.TempDir(), t.TempDir()
	app := oldApp(t, dir, "2.3.0")
	err := installAppAt(app, tauriApp(t, "9.9.9"), []string{tmp}, func(s string) error { return runPrivileged(s) })
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatal(err)
	}
	if !strings.HasPrefix(script, `do shell script "case \"$(/usr/bin/osascript -l JavaScript -e `) || !strings.HasSuffix(script, `" with administrator privileges`) {
		t.Fatal(script)
	}
	// Refused: the app is as it was, and nothing is left behind.
	if !strings.Contains(read(t, filepath.Join(app, "Contents", "Info.plist")), "2.3.0") {
		t.Fatal("the app changed")
	}
	if left := leftovers(t, tmp); len(left) != 0 {
		t.Fatal(left)
	}
}

func hostileDir(t *testing.T) string {
	d, err := os.MkdirTemp("", "it's \"a\" \\ $(touch pwned) `dir`\n")
	must(t, err)
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func stagePrivilegedInstall(t *testing.T, dir string) string {
	target := filepath.Join(dir, `Bob's "App".app`)
	staged := filepath.Join(dir, "staged")
	must(t, os.Mkdir(target, 0o755))
	must(t, os.WriteFile(filepath.Join(target, "version"), []byte("old"), 0o644))
	must(t, os.Mkdir(staged, 0o755))
	must(t, os.WriteFile(filepath.Join(staged, "version"), []byte("new"), 0o644))
	return privilegedInstallCommand(target, staged, filepath.Join(dir, "backup"))
}

func assertPrivilegedInstallMoved(t *testing.T, dir string) {
	t.Helper()
	if read(t, filepath.Join(dir, `Bob's "App".app`, "version")) != "new" {
		t.Fatal("not moved")
	}
	for _, n := range []string{"staged", "backup", "pwned"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			t.Fatalf("%s is there", n)
		}
	}
}

func TestThePrivilegedInstallCommandQuotesEveryPath(t *testing.T) {
	dir := hostileDir(t)
	cmd := exec.Command("sh", "-c", stagePrivilegedInstall(t, dir))
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	assertPrivilegedInstallMoved(t, dir)
}

// The command the install runs, wrapped the way it is handed to AppleScript, only without "with administrator
// privileges" so that it runs without a prompt.
func TestThePrivilegedInstallScriptQuotesEveryPath(t *testing.T) {
	dir := hostileDir(t)
	cmd := exec.Command("/usr/bin/osascript", "-e", "do shell script "+applescriptString(stagePrivilegedInstall(t, dir)))
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	assertPrivilegedInstallMoved(t, dir)
}

func TestReplaceBundleMovesAndRestores(t *testing.T) {
	dir := t.TempDir()
	target, staged, backup := filepath.Join(dir, "App.app"), filepath.Join(dir, "staged"), filepath.Join(dir, "backup")
	must(t, os.Mkdir(target, 0o755))
	must(t, os.WriteFile(filepath.Join(target, "version"), []byte("old"), 0o644))
	must(t, os.Mkdir(staged, 0o755))
	must(t, os.WriteFile(filepath.Join(staged, "version"), []byte("new"), 0o644))
	must(t, replaceBundle(target, staged, backup))
	if read(t, filepath.Join(target, "version")) != "new" || read(t, filepath.Join(backup, "version")) != "old" {
		t.Fatal("not moved")
	}
	// the second move fails (nothing is staged): the current bundle is put back
	if err := replaceBundle(target, filepath.Join(dir, "missing"), filepath.Join(dir, "backup2")); err == nil {
		t.Fatal("moved nothing into place")
	}
	if read(t, filepath.Join(target, "version")) != "new" {
		t.Fatal("not restored")
	}
}

func TestTheBackupIsKeptOnlyWhenThePreviousAppWasNotRestored(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "App.app")
	backupDir := filepath.Join(dir, "tmp")
	backup := filepath.Join(backupDir, "current_app")
	must(t, os.MkdirAll(backup, 0o755))
	// the previous app is in place: nothing to keep
	must(t, os.Mkdir(target, 0o755))
	if _, ok, _ := keepBackupIfNotRestored(target, backup, ""); ok {
		t.Fatal("kept a backup the app did not need")
	}
	must(t, os.Remove(target))
	// next to the app
	kept, ok, keepDir := keepBackupIfNotRestored(target, backup, "")
	if !ok || keepDir || kept != filepath.Join(dir, "App (previous version).app") {
		t.Fatal(kept, ok, keepDir)
	}
	// next to the app is taken: the fallback folder
	must(t, os.MkdirAll(backup, 0o755))
	fallback := t.TempDir()
	kept, ok, _ = keepBackupIfNotRestored(target, backup, fallback)
	if !ok || kept != filepath.Join(fallback, "App (previous version).app") {
		t.Fatal(kept)
	}
	// nowhere to move it: it stays, and its folder is kept
	must(t, os.MkdirAll(backup, 0o755))
	kept, ok, keepDir = keepBackupIfNotRestored(target, backup, fallback)
	if !ok || !keepDir || kept != backup {
		t.Fatal(kept, ok, keepDir)
	}
}

func TestPackageInstallsAnAppWithAPermit(t *testing.T) {
	dir := t.TempDir()
	app := oldApp(t, dir, "2.3.0")
	p, ok := policy.NewInstallPermit(policy.Macos, policy.App)
	if !ok {
		t.Fatal("no permit")
	}
	must(t, Package(Request{Permit: p, Package: tauriApp(t, "9.9.9"), Target: app}))
	if !strings.Contains(read(t, filepath.Join(app, "Contents", "Info.plist")), "9.9.9") {
		t.Fatal("not installed")
	}
	if exe, err := bundleExecutable(filepath.Join(app, "Contents", "Info.plist")); err != nil || exe != "scriobh-desktop" {
		t.Fatal(exe, err)
	}
}

func TestTheAppCanRunTheAdministratorScriptItself(t *testing.T) {
	swapBundle = func(string, string) error { return syscall.EPERM }
	t.Cleanup(func() { swapBundle = func(target, staged string) error { return renameSwap(staged, target) } })
	dir := t.TempDir()
	app := oldApp(t, dir, "2.3.0")
	p, _ := policy.NewInstallPermit(policy.Macos, policy.App)
	var got string
	err := Package(Request{Permit: p, Package: tauriApp(t, "9.9.9"), Target: app, RunAppleScript: func(s string) error { got = s; return errors.New("cancelled") }})
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(got, "with administrator privileges") {
		t.Fatal(err, got)
	}
}
