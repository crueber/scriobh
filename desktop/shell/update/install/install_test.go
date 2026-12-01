package install

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type entry struct {
	name, body, link string
	typ              byte
	mode             int64
}

func targz(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Linkname: e.link, ModTime: time.Unix(1_700_000_000, 0)}
		if e.typ == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		must(t, tw.WriteHeader(h))
		if e.typ == tar.TypeReg {
			_, err := tw.Write([]byte(e.body))
			must(t, err)
		}
	}
	must(t, tw.Close())
	must(t, zw.Close())
	return buf.Bytes()
}

// tauriApp is a .app.tar.gz laid out as the Tauri bundler and `tar -C dir -czf … Scriobh.app` make it: one top-level
// folder, the bundle, with no "./".
func tauriApp(t *testing.T, version string) []byte {
	return targz(t, []entry{
		{name: "Scriobh.app/", typ: tar.TypeDir, mode: 0o755},
		{name: "Scriobh.app/Contents/", typ: tar.TypeDir, mode: 0o755},
		{name: "Scriobh.app/Contents/Info.plist", typ: tar.TypeReg, mode: 0o644, body: "<plist><dict><key>CFBundleExecutable</key><string>scriobh-desktop</string><key>CFBundleShortVersionString</key><string>" + version + "</string></dict></plist>"},
		{name: "Scriobh.app/Contents/MacOS/", typ: tar.TypeDir, mode: 0o755},
		{name: "Scriobh.app/Contents/MacOS/scriobh-desktop", typ: tar.TypeReg, mode: 0o755, body: "#!/bin/sh\necho " + version + "\n"},
		{name: "Scriobh.app/Contents/MacOS/scriobh-desktop-server", typ: tar.TypeReg, mode: 0o755, body: "server " + version},
		{name: "Scriobh.app/Contents/Resources/current", typ: tar.TypeSymlink, link: "../MacOS"},
	})
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	return string(b)
}

func TestTheAppArchiveIsExtractedWithItsFirstComponentDropped(t *testing.T) {
	dest := t.TempDir()
	must(t, extractApp(tauriApp(t, "9.9.9"), dest))
	if got := read(t, filepath.Join(dest, "Contents", "MacOS", "scriobh-desktop")); !strings.Contains(got, "9.9.9") {
		t.Fatal(got)
	}
	fi, err := os.Stat(filepath.Join(dest, "Contents", "MacOS", "scriobh-desktop"))
	must(t, err)
	if fi.Mode().Perm() != 0o755 {
		t.Fatal(fi.Mode())
	}
	if l, err := os.Readlink(filepath.Join(dest, "Contents", "Resources", "current")); err != nil || l != "../MacOS" {
		t.Fatal(l, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "Scriobh.app")); err == nil {
		t.Fatal("the top-level folder was kept")
	}
}

func TestAnArchiveThatWouldWriteOutsideItsFolderIsRefused(t *testing.T) {
	cases := map[string][]entry{
		"dot-dot":  {{name: "Scriobh.app/../../escaped", typ: tar.TypeReg, mode: 0o644, body: "x"}},
		"absolute": {{name: "/Scriobh.app/x", typ: tar.TypeReg, mode: 0o644, body: "x"}},
		"through a link": {
			{name: "Scriobh.app/out", typ: tar.TypeSymlink, link: "/tmp"},
			{name: "Scriobh.app/out/escaped", typ: tar.TypeReg, mode: 0o644, body: "x"},
		},
		"a device":              {{name: "Scriobh.app/dev", typ: tar.TypeChar, mode: 0o644}},
		"a file for the bundle": {{name: "Scriobh.app", typ: tar.TypeReg, mode: 0o644, body: "x"}},
	}
	for name, entries := range cases {
		if err := extractApp(targz(t, entries), t.TempDir()); err == nil {
			t.Fatalf("%s: extracted", name)
		}
	}
	if err := extractApp([]byte("not a gzip file at all"), t.TempDir()); !errors.Is(err, ErrInvalidFormat) {
		t.Fatal(err)
	}
	// "./" counts as the first component, as Rust's Path::iter has it: the bundle's own folder then lands inside.
	dest := t.TempDir()
	must(t, extractApp(targz(t, []entry{{name: "./Scriobh.app/Contents/x", typ: tar.TypeReg, mode: 0o644, body: "x"}}), dest))
	if _, err := os.Stat(filepath.Join(dest, "Scriobh.app", "Contents", "x")); err != nil {
		t.Fatal("a ./ prefix was not counted as a component (the archive layout W3 forbids)")
	}
}

func TestPackageRefusesAnythingWithoutAValidPermitForThisSystem(t *testing.T) {
	if err := Package(Request{Package: []byte("x")}); !errors.Is(err, ErrNoPermit) {
		t.Fatal(err)
	}
	if err := Package(Request{Permit: policy.InstallPermit{}, Package: []byte("x")}); !errors.Is(err, ErrNoPermit) {
		t.Fatal(err)
	}
	for _, o := range []policy.OS{policy.Macos, policy.Windows, policy.Linux} {
		if o == policy.CurrentOS() {
			continue
		}
		for _, b := range []policy.Bundle{policy.App, policy.Nsis, policy.AppImage} {
			if p, ok := policy.NewInstallPermit(o, b); ok {
				if err := Package(Request{Permit: p, Package: []byte("x"), Target: t.TempDir()}); !errors.Is(err, ErrNoPermit) {
					t.Fatalf("a permit for %v was used here: %v", o, err)
				}
			}
		}
	}
}

// ---- Windows (pure parts, run on every system)

func TestNsisArgumentsAreEscapedAsThePluginDoes(t *testing.T) {
	cases := []string{"something", "--flag", "--empty=", "--arg=value", "some space", "--arg value", "--arg=unwrapped space", `--arg="wrapped"`, `--arg="wrapped space"`, `--arg=midword"wrapped space"`, "", "/x", `a\b\`, `a\ b\`}
	want := []string{"something", "--flag", "--empty=", "--arg=value", `"some space"`, `"--arg value"`, `"--arg=unwrapped space"`, `--arg=\"wrapped\"`, `"--arg=\"wrapped space\""`, `"--arg=midword\"wrapped space\""`, `""`, `"/x"`, `a\b\`, `"a\ b\\"`}
	for i, c := range cases {
		if got := escapeNSISArg(c); got != want[i] {
			t.Fatalf("%q: %q, want %q", c, got, want[i])
		}
	}
	if got := nsisParameters(nil); got != "/P /UPDATE /R /ARGS" {
		t.Fatal(got)
	}
	if got := nsisParameters([]string{"--x", "a b"}); got != `/P /UPDATE /R /ARGS --x "a b"` {
		t.Fatal(got)
	}
}

func TestTheInstallerIsStagedOnlyIfItIsAProgram(t *testing.T) {
	exe := append([]byte("MZ"), bytes.Repeat([]byte{0}, 64)...)
	path, err := stageInstaller(exe, "9.9.9")
	must(t, err)
	t.Cleanup(func() { os.RemoveAll(filepath.Dir(path)) })
	if filepath.Base(path) != "Scriobh-9.9.9-installer.exe" || !strings.HasPrefix(filepath.Base(filepath.Dir(path)), "Scriobh-9.9.9-updater-") || read(t, path) != string(exe) {
		t.Fatal(path)
	}
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("Scriobh_9.9.9_x64-setup.exe")
	w.Write(exe)
	must(t, zw.Close())
	path, err = stageInstaller(zb.Bytes(), "9.9.9")
	must(t, err)
	t.Cleanup(func() { os.RemoveAll(filepath.Dir(path)) })
	if read(t, path) != string(exe) {
		t.Fatal("the zipped installer")
	}
	if _, err := stageInstaller([]byte("\x7fELF not windows"), "9.9.9"); !errors.Is(err, ErrInvalidFormat) {
		t.Fatal(err)
	}
	zb.Reset()
	zw = zip.NewWriter(&zb)
	w, _ = zw.Create("nested/setup.exe")
	w.Write(exe)
	must(t, zw.Close())
	if _, err := stageInstaller(zb.Bytes(), "9.9.9"); !errors.Is(err, ErrBinaryNotFoundInArchive) {
		t.Fatal(err)
	}
}

// A signed archive still may not reach outside the folder it is unpacked into through a link: a folder entry over a
// link an earlier entry made would have its mode set through the link at the end, and so would a folder a later link
// replaced.
func TestTheAppArchiveCannotChangeAFolderOutsideThroughALink(t *testing.T) {
	outside := t.TempDir()
	must(t, os.Chmod(outside, 0o700))
	for name, entries := range map[string][]entry{
		"a folder entry over a link": {
			{name: "Scriobh.app/", typ: tar.TypeDir, mode: 0o755},
			{name: "Scriobh.app/Contents", typ: tar.TypeSymlink, link: outside},
			{name: "Scriobh.app/Contents/", typ: tar.TypeDir, mode: 0o777},
		},
		"a link over a folder entry": {
			{name: "Scriobh.app/", typ: tar.TypeDir, mode: 0o755},
			{name: "Scriobh.app/Contents/", typ: tar.TypeDir, mode: 0o777},
			{name: "Scriobh.app/Contents", typ: tar.TypeSymlink, link: outside},
		},
	} {
		if err := extractApp(targz(t, entries), filepath.Join(t.TempDir(), "Scriobh.app")); err == nil {
			t.Errorf("%s: unpacked", name)
		}
		fi, err := os.Stat(outside)
		must(t, err)
		if fi.Mode().Perm() != 0o700 {
			t.Fatalf("%s: the folder outside was changed to %v", name, fi.Mode().Perm())
		}
	}
}

func TestTheAppArchiveHasASizeLimit(t *testing.T) {
	entries := []entry{{name: "Scriobh.app/", typ: tar.TypeDir, mode: 0o755}}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		must(t, tw.WriteHeader(&tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode}))
	}
	// A header that claims more than the limit; the body is never written, the claim alone is refused.
	must(t, tw.WriteHeader(&tar.Header{Name: "Scriobh.app/big", Typeflag: tar.TypeReg, Mode: 0o644, Size: maxExtracted + 1}))
	_ = zw.Close()
	if err := extractApp(buf.Bytes(), filepath.Join(t.TempDir(), "Scriobh.app")); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("an archive claiming more than the limit: %v", err)
	}
}
