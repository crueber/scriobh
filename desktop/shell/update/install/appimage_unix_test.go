//go:build unix

package install

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

var installedAppImage = append([]byte("\x7fELF installed AppImage"), bytes.Repeat([]byte{0}, 64)...)

func newAppImage() []byte {
	return append([]byte("\x7fELF new AppImage"), bytes.Repeat([]byte{1}, 64)...)
}

func appImageSetup(t *testing.T) string {
	img := filepath.Join(t.TempDir(), "Scriobh.AppImage")
	must(t, os.WriteFile(img, installedAppImage, 0o750))
	must(t, os.Chmod(img, 0o750))
	return img
}

// onlyTheAppImage: nothing but the AppImage is left in its folder (no temporary file from the update).
func onlyTheAppImage(t *testing.T, img string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(img))
	must(t, err)
	if len(entries) != 1 || entries[0].Name() != filepath.Base(img) {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("the AppImage's folder holds %v", names)
	}
}

func TestTheAppImageInstallRejectsAPayloadThatIsNotAnAppImage(t *testing.T) {
	img := appImageSetup(t)
	if err := installAppImageAt(img, []byte("MZ windows program, not an AppImage, long enough to be an ELF header here...")); !errors.Is(err, ErrInvalidFormat) {
		t.Fatal(err)
	}
	if read(t, img) != string(installedAppImage) {
		t.Fatal("the installed AppImage was touched")
	}
}

func TestTheAppImageInstallWritesTheNewFileWithTheOldPermissions(t *testing.T) {
	img := appImageSetup(t)
	must(t, installAppImageAt(img, newAppImage()))
	if read(t, img) != string(newAppImage()) {
		t.Fatal("not written")
	}
	fi, err := os.Stat(img)
	must(t, err)
	if fi.Mode().Perm() != 0o750 {
		t.Fatal(fi.Mode())
	}
	onlyTheAppImage(t, img)
}

func TestTheAppImageInstallExtractsACompressedAppImage(t *testing.T) {
	img := appImageSetup(t)
	pkg := targz(t, []entry{{name: "Scriobh_9.9.9_amd64.AppImage", typ: tar.TypeReg, mode: 0o755, body: string(newAppImage())}})
	must(t, installAppImageAt(img, pkg))
	if read(t, img) != string(newAppImage()) {
		t.Fatal("not extracted")
	}
}

func TestTheAppImageInstallRestoresTheAppWhenTheArchiveHasNoAppImage(t *testing.T) {
	img := appImageSetup(t)
	pkg := targz(t, []entry{{name: "README", typ: tar.TypeReg, mode: 0o644, body: "no AppImage here"}})
	if err := installAppImageAt(img, pkg); !errors.Is(err, ErrBinaryNotFoundInArchive) {
		t.Fatal(err)
	}
	if read(t, img) != string(installedAppImage) {
		t.Fatal("not restored")
	}
}

func TestTheAppImageInstallLeavesTheOldFileWhenItCannotWriteBesideIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only folder, so the folder cannot refuse the write here")
	}
	img := appImageSetup(t)
	dir := filepath.Dir(img)
	must(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := installAppImageAt(img, newAppImage()); err == nil {
		t.Fatal("an install into a folder that cannot be written succeeded")
	}
	if read(t, img) != string(installedAppImage) {
		t.Fatal("the installed AppImage was touched")
	}
	_ = os.Chmod(dir, 0o700)
	onlyTheAppImage(t, img)
}

func TestTheAppImageInstallLeavesNoTemporaryFile(t *testing.T) {
	img := appImageSetup(t)
	must(t, installAppImageAt(img, newAppImage()))
	if read(t, img) != string(newAppImage()) {
		t.Fatal("not replaced")
	}
	onlyTheAppImage(t, img)
}
