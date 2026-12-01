//go:build unix

package install

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// installAppImageAt is the plugin's install_appimage: the payload is checked before the current AppImage is touched (an
// ELF file, or a gzip tar holding a `.AppImage`); the current file is moved into a temporary folder on the same device
// (the first of locations that is), the new one is written in its place with the old one's permissions, and the old
// one is put back if that fails. The temporary folder, with the old file, is removed afterwards.
func installAppImageAt(path string, pkg []byte, locations []func() (string, bool)) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	appDev, _ := devOf(fi)
	gz := isGzip(pkg)
	if !gz && !isELF(pkg) {
		return ErrInvalidFormat
	}
	for _, location := range locations {
		dir, ok := location()
		if !ok {
			continue
		}
		// a location that cannot be used moves on to the next one
		tmp, err := os.MkdirTemp(dir, "tauri_current_app")
		if err != nil {
			continue
		}
		tfi, err := os.Stat(tmp)
		if d, ok := devOf(tfi); err != nil || !ok || d != appDev {
			_ = os.RemoveAll(tmp)
			continue
		}
		done, err := replaceAppImage(path, pkg, gz, tmp)
		_ = os.RemoveAll(tmp)
		if !done {
			continue
		}
		return err
	}
	return ErrTempDirNotOnSameMountPoint
}

// replaceAppImage does the replacement through tmp. done is false only when the first move crossed devices, so the next
// location is tried.
func replaceAppImage(path string, pkg []byte, gz bool, tmp string) (done bool, err error) {
	if err := os.Chmod(tmp, 0o700); err != nil {
		return true, err
	}
	backup := filepath.Join(tmp, "current_app.AppImage")
	fi, err := os.Stat(path)
	if err != nil {
		return true, err
	}
	perm := fi.Mode().Perm()
	if err := os.Rename(path, backup); err != nil {
		if errors.Is(err, syscall.EXDEV) {
			return false, nil
		}
		return true, err
	}
	restore := func(cause error) (bool, error) {
		if rerr := os.Rename(backup, path); rerr != nil {
			return true, rerr
		}
		return true, cause
	}
	if gz {
		zr, err := gzip.NewReader(bytes.NewReader(pkg))
		if err != nil {
			return restore(err)
		}
		tr := tar.NewReader(zr)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				return restore(ErrBinaryNotFoundInArchive)
			}
			if err != nil {
				return restore(err)
			}
			if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA || filepath.Ext(h.Name) != ".AppImage" {
				continue
			}
			if err := writeFile(path, tr, fs.FileMode(h.Mode).Perm()); err != nil {
				_ = os.Remove(path)
				return restore(err)
			}
			return true, nil
		}
	}
	if err := os.WriteFile(path, pkg, 0o600); err != nil {
		_ = os.Remove(path)
		return restore(err)
	}
	if err := os.Chmod(path, perm); err != nil {
		_ = os.Remove(path)
		return restore(err)
	}
	return true, nil
}
