// Package install replaces the running app with a verified update package, the way tauri-plugin-updater 2.14.1 does
// (plugins/updater/src/updater.rs, read at that version), so that a package the Tauri updater would install is the same
// package here, and the reverse:
//   - macOS: the .app.tar.gz is extracted beside the app with the first path component dropped, and the two bundles are
//     swapped with renamex_np(RENAME_SWAP), falling back to two renames, and to an administrator prompt through
//     AppleScript when the folder cannot be changed (decision 9: parity with the plugin). Then `open -n -g` relaunches.
//   - Windows: the NSIS installer is run with `/P /UPDATE /R /ARGS …` through ShellExecute, and the program exits; the
//     installer restarts the app.
//   - Linux AppImage: $APPIMAGE is replaced from a temporary folder on the same device, keeping its permissions.
//   - .deb, .rpm and unknown bundles: never; Package refuses anything without a valid policy.InstallPermit.
//
// Nothing here verifies a signature: the caller (package update) does that, immediately before Package, and is the only
// caller (a test in package update holds that).
package install

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

// AppName is the product name the plugin names its temporary files after (tauri.conf.json, productName).
const AppName = "Scriobh"

// Request is one install.
type Request struct {
	// Permit is the proof, from policy.NewInstallPermit, that this install replaces itself.
	Permit policy.InstallPermit
	// Package is the verified package.
	Package []byte
	// Version is the version being installed (it names the Windows installer's temporary file).
	Version string
	// Target is what is replaced: the running .app on macOS, the AppImage file on Linux. Unused on Windows.
	Target string
	// Args are the running program's arguments (os.Args[1:]), handed to the Windows installer's /ARGS to restart with.
	Args []string
	// RunAppleScript, if set, runs the macOS administrator fallback's script in the app (as the plugin does, through
	// osakit on the main thread); otherwise /usr/bin/osascript runs it.
	RunAppleScript func(script string) error
}

var (
	ErrNoPermit                   = errors.New("install: no permit to install on this system")
	ErrInvalidFormat              = errors.New("install: the package is not of the kind this system installs")
	ErrBinaryNotFoundInArchive    = errors.New("install: the archive holds no program to install")
	ErrTempDirNotOnSameMountPoint = errors.New("install: no temporary folder on the same disk as the app")
	ErrUnsupported                = errors.New("install: this system does not install this package")
)

// PreviousAppNotRestoredError: an install failed after the app was moved away and the app could not be put back; Path is
// where the previous version was left.
type PreviousAppNotRestoredError struct{ Path string }

func (e *PreviousAppNotRestoredError) Error() string {
	return "install: the previous app could not be put back; it is at " + e.Path
}

// Package installs r.Package. It refuses an invalid permit, a permit for another system, and a bundle that only
// notifies. On Windows a successful install ends the program, as the plugin does.
func Package(r Request) error {
	if !r.Permit.Valid() || r.Permit.OS() != policy.CurrentOS() {
		return ErrNoPermit
	}
	switch r.Permit.Bundle() {
	case policy.App:
		return installApp(r)
	case policy.Nsis:
		return installNSIS(r)
	case policy.AppImage:
		return installAppImage(r)
	}
	return ErrNoPermit
}

// ---- what a payload is (the plugin uses the `infer` crate's checks)

func isGzip(b []byte) bool { return len(b) > 2 && b[0] == 0x1F && b[1] == 0x8B && b[2] == 0x08 }

func isELF(b []byte) bool {
	return len(b) > 52 && b[0] == 0x7F && b[1] == 'E' && b[2] == 'L' && b[3] == 'F'
}

func isExe(b []byte) bool { return len(b) > 1 && b[0] == 'M' && b[1] == 'Z' }

func isZip(b []byte) bool {
	return len(b) > 3 && b[0] == 'P' && b[1] == 'K' && (b[2] == 3 && b[3] == 4 || b[2] == 5 && b[3] == 6 || b[2] == 7 && b[3] == 8)
}

// ---- the macOS archive

// components splits a tar entry's name as Rust's Path::iter does: empty parts and interior "." are dropped, a leading
// "." is kept (so "./Scriobh.app/x" would drop the "." and keep "Scriobh.app", as the plugin would: the archive must not
// have a "./" prefix). An absolute name or a ".." is refused, which the plugin does not do (the package is signed, but a
// path outside the folder is never written here).
func components(name string) ([]string, error) {
	if strings.HasPrefix(name, "/") {
		return nil, fmt.Errorf("install: an absolute path in the archive: %q", name)
	}
	var out []string
	for i, part := range strings.Split(name, "/") {
		switch {
		case part == "":
			continue
		case part == "." && i > 0:
			continue
		case part == "..":
			return nil, fmt.Errorf("install: a path that leaves the folder in the archive: %q", name)
		}
		out = append(out, part)
	}
	return out, nil
}

// noSymlinkBetween refuses a path inside dest that goes through a symbolic link made by an earlier entry, so that no
// entry is written outside dest.
func noSymlinkBetween(dest string, rel []string) error {
	p := dest
	for _, part := range rel {
		p = filepath.Join(p, part)
		fi, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("install: an entry goes through a symbolic link: %s", p)
		}
	}
	return nil
}

// maxExtracted bounds what an app archive may unpack to (the bundle is about 50 MB; a package is at most 300 MB
// compressed).
const maxExtracted = 2 << 30

// extractApp extracts a Tauri `.app.tar.gz` into dest, dropping the first component of every path
// (`entry.path()?.iter().skip(1)` in the plugin): the archive's one top-level folder is the bundle, and dest becomes it.
func extractApp(pkg []byte, dest string) error {
	if !isGzip(pkg) {
		return ErrInvalidFormat
	}
	zr, err := gzip.NewReader(bytes.NewReader(pkg))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	type dirMode struct {
		path string
		mode fs.FileMode
	}
	var dirs []dirMode
	var total int64
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		parts, err := components(h.Name)
		if err != nil {
			return err
		}
		if len(parts) == 0 {
			continue
		}
		rel := parts[1:]
		path := filepath.Join(append([]string{dest}, rel...)...)
		if len(rel) > 0 {
			if err := noSymlinkBetween(dest, rel[:len(rel)-1]); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
		}
		if total += h.Size; h.Size < 0 || total > maxExtracted {
			return fmt.Errorf("install: the archive unpacks to more than %d bytes", int64(maxExtracted))
		}
		mode := fs.FileMode(h.Mode).Perm()
		switch h.Typeflag {
		case tar.TypeDir:
			// MkdirAll follows a link an earlier entry made, and the folder modes set at the end would then change a
			// folder outside dest: a folder entry may not be a link.
			if fi, err := os.Lstat(path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
				return fmt.Errorf("install: a folder entry where a link is: %q", h.Name)
			}
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
			if len(rel) > 0 {
				dirs = append(dirs, dirMode{path, mode})
			}
		case tar.TypeReg, tar.TypeRegA:
			if len(rel) == 0 {
				return fmt.Errorf("install: a file where the bundle should be: %q", h.Name)
			}
			if err := writeFile(path, tr, mode); err != nil {
				return err
			}
			_ = os.Chtimes(path, h.ModTime, h.ModTime)
		case tar.TypeSymlink:
			if len(rel) == 0 {
				return fmt.Errorf("install: a link where the bundle should be: %q", h.Name)
			}
			// A link never replaces a folder an earlier entry made (whose mode is still to be set, through the link).
			if fi, err := os.Lstat(path); err == nil && fi.IsDir() {
				return fmt.Errorf("install: a link where a folder is: %q", h.Name)
			}
			_ = os.Remove(path)
			if err := os.Symlink(h.Linkname, path); err != nil {
				return err
			}
		case tar.TypeLink:
			lparts, err := components(h.Linkname)
			if err != nil || len(lparts) < 2 || len(rel) == 0 {
				return fmt.Errorf("install: a hard link this installer does not follow: %q -> %q", h.Name, h.Linkname)
			}
			if err := noSymlinkBetween(dest, lparts[1:]); err != nil {
				return err
			}
			_ = os.Remove(path)
			if err := os.Link(filepath.Join(append([]string{dest}, lparts[1:]...)...), path); err != nil {
				return err
			}
		case tar.TypeXGlobalHeader:
			continue
		default:
			return fmt.Errorf("install: an entry of a kind an app bundle does not hold: %q", h.Name)
		}
	}
	// Folder modes last, so that a folder without write permission does not stop its own entries.
	for i := len(dirs) - 1; i >= 0; i-- {
		fi, err := os.Lstat(dirs[i].path)
		if err != nil || !fi.IsDir() {
			return fmt.Errorf("install: %q is no longer a folder", dirs[i].path)
		}
		if err := os.Chmod(dirs[i].path, dirs[i].mode); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(path string, r io.Reader, mode fs.FileMode) error {
	_ = os.Remove(path)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

// ---- the Windows installer

// stageInstaller writes the NSIS installer to a temporary folder of its own, kept (the installer runs from it after
// this program has exited), as the plugin's write_to_temp does: the payload is the installer itself (a PE file) or a
// zip holding one. An .msi is not installed: this shell's Windows bundle is NSIS.
func stageInstaller(pkg []byte, version string) (string, error) {
	data := pkg
	if isZip(pkg) {
		zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
		if err != nil {
			return "", err
		}
		data = nil
		for _, f := range zr.File {
			if strings.Contains(f.Name, "/") || strings.Contains(f.Name, `\`) || !strings.EqualFold(filepath.Ext(f.Name), ".exe") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			data, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return "", err
			}
			break
		}
		if data == nil {
			return "", ErrBinaryNotFoundInArchive
		}
	}
	if !isExe(data) {
		return "", ErrInvalidFormat
	}
	dir, err := os.MkdirTemp("", AppName+"-"+version+"-updater-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, AppName+"-"+version+"-installer.exe")
	if err := os.WriteFile(path, data, 0o700); err != nil {
		return "", err
	}
	return path, nil
}

// nsisParameters are the installer's arguments: passive (`/P`, the plugin's default install mode), `/UPDATE`, and,
// since the app restarts after an install, `/R` and `/ARGS` with the running program's arguments.
func nsisParameters(args []string) string {
	parts := []string{"/P", "/UPDATE", "/R", "/ARGS"}
	for _, a := range args {
		parts = append(parts, escapeNSISArg(a))
	}
	return strings.Join(parts, " ")
}

// escapeNSISArg quotes an argument as the plugin's escape_nsis_current_exe_arg does: the standard Windows rules, and a
// '/' also makes it quoted so that NSIS does not take it for one of its own switches.
func escapeNSISArg(arg string) string {
	quote := arg == "" || strings.ContainsAny(arg, " \t/")
	var b strings.Builder
	if quote {
		b.WriteByte('"')
	}
	backslashes := 0
	for _, c := range arg {
		if c == '\\' {
			backslashes++
		} else {
			if c == '"' {
				b.WriteString(strings.Repeat(`\`, backslashes+1))
			}
			backslashes = 0
		}
		b.WriteRune(c)
	}
	if quote {
		b.WriteString(strings.Repeat(`\`, backslashes))
		b.WriteByte('"')
	}
	return b.String()
}
