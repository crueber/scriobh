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

func appImageSetup(t *testing.T) (string, []func() (string, bool), string) {
	dir, tmp := t.TempDir(), t.TempDir()
	img := filepath.Join(dir, "Scriobh.AppImage")
	must(t, os.WriteFile(img, installedAppImage, 0o750))
	must(t, os.Chmod(img, 0o750))
	return img, []func() (string, bool){func() (string, bool) { return tmp, true }}, tmp
}

func TestTheAppImageInstallRejectsAPayloadThatIsNotAnAppImage(t *testing.T) {
	img, locs, _ := appImageSetup(t)
	if err := installAppImageAt(img, []byte("MZ windows program, not an AppImage, long enough to be an ELF header here..."), locs); !errors.Is(err, ErrInvalidFormat) {
		t.Fatal(err)
	}
	if read(t, img) != string(installedAppImage) {
		t.Fatal("the installed AppImage was touched")
	}
}

func TestTheAppImageInstallWritesTheNewFileWithTheOldPermissions(t *testing.T) {
	img, locs, tmp := appImageSetup(t)
	must(t, installAppImageAt(img, newAppImage(), locs))
	if read(t, img) != string(newAppImage()) {
		t.Fatal("not written")
	}
	fi, err := os.Stat(img)
	must(t, err)
	if fi.Mode().Perm() != 0o750 {
		t.Fatal(fi.Mode())
	}
	if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
		t.Fatalf("the backup is left: %v", entries)
	}
}

func TestTheAppImageInstallExtractsACompressedAppImage(t *testing.T) {
	img, locs, _ := appImageSetup(t)
	pkg := targz(t, []entry{{name: "Scriobh_9.9.9_amd64.AppImage", typ: tar.TypeReg, mode: 0o755, body: string(newAppImage())}})
	must(t, installAppImageAt(img, pkg, locs))
	if read(t, img) != string(newAppImage()) {
		t.Fatal("not extracted")
	}
}

func TestTheAppImageInstallRestoresTheAppWhenTheArchiveHasNoAppImage(t *testing.T) {
	img, locs, _ := appImageSetup(t)
	pkg := targz(t, []entry{{name: "README", typ: tar.TypeReg, mode: 0o644, body: "no AppImage here"}})
	if err := installAppImageAt(img, pkg, locs); !errors.Is(err, ErrBinaryNotFoundInArchive) {
		t.Fatal(err)
	}
	if read(t, img) != string(installedAppImage) {
		t.Fatal("not restored")
	}
}

func TestTheAppImageInstallNeedsATempFolderOnItsDisk(t *testing.T) {
	img, _, _ := appImageSetup(t)
	locs := []func() (string, bool){
		func() (string, bool) { return "", false },
		func() (string, bool) { return "/definitely/not/a/folder", true },
		func() (string, bool) { return "/dev", true }, // another file system
	}
	if err := installAppImageAt(img, newAppImage(), locs); !errors.Is(err, ErrTempDirNotOnSameMountPoint) {
		t.Fatal(err)
	}
	if read(t, img) != string(installedAppImage) {
		t.Fatal("the installed AppImage was touched")
	}
	// the AppImage's own folder is the last place tried, and it is on its disk
	locs = append(locs, func() (string, bool) { return filepath.Dir(img), true })
	must(t, installAppImageAt(img, newAppImage(), locs))
}
