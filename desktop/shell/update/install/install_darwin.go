package install

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// swapBundle exchanges target and staged atomically, so there is no instant at which target does not exist. APFS
// supports the swap; other file systems return an error, and the caller falls back to replaceBundle. (A test replaces
// it to see the fallbacks.)
var swapBundle = func(target, staged string) error { return renameSwap(staged, target) }

func renameSwap(from, to string) error { return unix.RenamexNp(from, to, unix.RENAME_SWAP) }

// runPrivileged runs an AppleScript, which asks for an administrator's password (the plugin runs the same script in
// process through osakit; here it is /usr/bin/osascript). A test replaces it.
var runPrivileged = defaultRunPrivileged

func defaultRunPrivileged(script string) error {
	out, err := exec.Command("/usr/bin/osascript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func installApp(r Request) error {
	run := runPrivileged
	if r.RunAppleScript != nil {
		run = r.RunAppleScript
	}
	return installAppAt(r.Target, r.Package, []string{os.TempDir(), filepath.Dir(r.Target)}, run)
}

func devOf(fi fs.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(st.Dev), true
}

// installAppAt is the plugin's macOS install_inner. roots are the places for the temporary folders, in order: the
// first on the app's disk is used (the system's temporary folder when it is there, and the app's own folder otherwise);
// if none is, it refuses now rather than fail after the app has been moved away. The renames act on target itself, so a
// symbolic link there is not followed.
func installAppAt(target string, pkg []byte, roots []string, runScript func(string) error) error {
	tfi, err := os.Lstat(target)
	if err != nil {
		return err
	}
	appDev, _ := devOf(tfi)
	root := ""
	for _, dir := range roots {
		if fi, err := os.Stat(dir); err == nil {
			if d, ok := devOf(fi); ok && d == appDev {
				root = dir
				break
			}
		}
	}
	if root == "" {
		return ErrTempDirNotOnSameMountPoint
	}
	backupDir, err := os.MkdirTemp(root, "tauri_current_app")
	if err != nil {
		return err
	}
	keepBackupDir := false
	defer func() {
		if !keepBackupDir {
			_ = os.RemoveAll(backupDir)
		}
	}()
	// After the swap this folder holds the previous app, which goes with it.
	extractDir, err := os.MkdirTemp(root, "tauri_updated_app")
	if err != nil {
		return err
	}
	defer os.RemoveAll(extractDir)

	if err := extractApp(pkg, extractDir); err != nil {
		return err
	}
	// The temporary folder becomes the installed bundle's root, and MkdirTemp makes it 0700, which would stop every
	// other user of the machine from launching the updated app.
	if err := os.Chmod(extractDir, 0o755); err != nil {
		return err
	}

	// Exchange the current app and the new one in one step where the file system can, so the install path is never
	// empty. Where it cannot, fall back to two renames with a restore on failure. File systems say "cannot swap" with
	// different errors, so anything but a permission error, which needs the privileged install instead, gets the
	// fallback.
	backup := filepath.Join(backupDir, "current_app")
	moved := swapBundle(target, extractDir)
	if moved != nil && !errors.Is(moved, fs.ErrPermission) {
		moved = replaceBundle(target, extractDir, backup)
	}
	needAuthorization := false
	if moved != nil {
		if !errors.Is(moved, fs.ErrPermission) {
			if kept, ok, keepDir := keepBackupIfNotRestored(target, backup, homeDir()); ok {
				keepBackupDir = keepDir
				return &PreviousAppNotRestoredError{Path: kept}
			}
			return moved
		}
		needAuthorization = true
	}
	if needAuthorization {
		// Swap the bundles, or move them where the file system cannot swap, with administrator rights: the current app
		// is only deleted once the new one is in place.
		script := "do shell script " + applescriptString(privilegedInstallCommand(target, extractDir, backup)) + " with administrator privileges"
		if err := runScript(script); err != nil {
			if kept, ok, keepDir := keepBackupIfNotRestored(target, backup, homeDir()); ok {
				keepBackupDir = keepDir
				return &PreviousAppNotRestoredError{Path: kept}
			}
			return fmt.Errorf("install: failed to move the new app into place: %w", fs.ErrPermission)
		}
	}
	now := time.Now()
	_ = os.Chtimes(target, now, now)
	return nil
}

func homeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

// replaceBundle moves staged into target, keeping what was at target in backup until the move has succeeded. If the
// second rename fails, the first is undone so target is left exactly as it was.
func replaceBundle(target, staged, backup string) error {
	if err := os.Rename(target, backup); err != nil {
		return err
	}
	if err := os.Rename(staged, target); err != nil {
		_ = os.Rename(backup, target)
		return err
	}
	return nil
}

// swapBundleJXA exchanges the two paths it is given like swapBundle, for the privileged install: the shell has no
// command for the swap, but osascript running this JavaScript for Automation can call renamex_np (2 is RENAME_SWAP). It
// prints `swapped` or `failed`, so the caller can tell a swap that did not happen from an osascript failure that leaves
// unknown whether it did. (The plugin's SWAP_BUNDLE_JXA, word for word.)
const swapBundleJXA = `function run(argv) {
  ObjC.import("stdio");
  return $.renamex_np(argv[0], argv[1], 2) === 0 ? "swapped" : "failed";
}`

// privilegedInstallCommand is the shell command the privileged install runs: the same swap as swapBundle, and where
// the file system cannot swap, the same moves as replaceBundle, deleting the previous app only once the new one is in
// place. The moves only run once the swap is known not to have happened, since after a swap they would put the previous
// app back. (The plugin's privileged_install_command, word for word.)
func privilegedInstallCommand(target, staged, backup string) string {
	swap := shQuote(swapBundleJXA)
	t, s, b := shQuote(target), shQuote(staged), shQuote(backup)
	return `case "$(/usr/bin/osascript -l JavaScript -e ` + swap + ` ` + s + ` ` + t + ` 2>/dev/null)" in swapped) rm -rf ` + s +
		`;; failed) mv -f ` + t + ` ` + b + ` && { mv -f ` + s + ` ` + t + ` || { mv -f ` + b + ` ` + t + `; exit 1; }; } && rm -rf ` + b +
		`;; *) exit 1;; esac`
}

// shQuote quotes s as a single sh word, whatever characters it holds.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// applescriptString quotes s as an AppleScript string literal.
func applescriptString(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// keepBackupIfNotRestored: after a failed install, where the previous app is if it never made it back to target.
// backup is then the only copy left, and usually sits in the system's temporary folder, which macOS empties on its own,
// so it is moved next to target, or to fallbackDir (the home folder) when that is not writable, as
// `<name> (previous version).app`. If neither works, its folder is kept (keepDir) rather than deleted as it otherwise is.
func keepBackupIfNotRestored(target, backup, fallbackDir string) (kept string, ok, keepDir bool) {
	if _, err := os.Lstat(target); err == nil {
		return "", false, false
	}
	if _, err := os.Lstat(backup); err != nil {
		return "", false, false
	}
	ext := filepath.Ext(target)
	name := strings.TrimSuffix(filepath.Base(target), ext) + " (previous version)" + ext
	for _, dir := range []string{filepath.Dir(target), fallbackDir} {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, name)
		// rename replaces an empty folder, so never move onto anything already there
		if _, err := os.Lstat(candidate); err == nil {
			continue
		}
		if os.Rename(backup, candidate) == nil {
			return candidate, true, false
		}
	}
	return backup, true, true
}

// Relaunch starts the app again the way Tauri 2.12.6's process::restart does on macOS: through LaunchServices with
// `/usr/bin/open -n -g <bundle> --args …`, so that launchd owns the new process; if that fails, the bundle's
// CFBundleExecutable directly, in a process group of its own with no shared standard input or output. The caller exits.
func Relaunch(bundle string, args []string) error {
	cmd := exec.Command("/usr/bin/open", append([]string{"-n", "-g", bundle, "--args"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	exe, perr := bundleExecutable(filepath.Join(bundle, "Contents", "Info.plist"))
	if perr != nil {
		return fmt.Errorf("install: relaunch: %v: %s", err, strings.TrimSpace(string(out)))
	}
	direct := exec.Command(filepath.Join(bundle, "Contents", "MacOS", exe), args...)
	direct.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return direct.Start()
}

// bundleExecutable reads CFBundleExecutable from an XML Info.plist.
func bundleExecutable(plist string) (string, error) {
	f, err := os.Open(plist)
	if err != nil {
		return "", err
	}
	defer f.Close()
	dec := xml.NewDecoder(f)
	depth, key, wantValue := 0, "", false
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", errors.New("install: no CFBundleExecutable in Info.plist")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			key = t.Name.Local
		case xml.EndElement:
			depth--
			key = ""
		case xml.CharData:
			text := strings.TrimSpace(string(t))
			if key == "key" && text == "CFBundleExecutable" {
				wantValue = true
			} else if wantValue && key == "string" {
				if text == "" || strings.ContainsAny(text, "/\x00") {
					return "", errors.New("install: an unusable CFBundleExecutable")
				}
				return text, nil
			} else if key != "" && text != "" {
				wantValue = false
			}
		}
	}
}

func installNSIS(Request) error     { return ErrUnsupported }
func installAppImage(Request) error { return ErrUnsupported }
