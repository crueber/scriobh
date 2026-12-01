//go:build unix

package install

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// installAppImageAt replaces the AppImage at path with the one in pkg (an ELF file, or a gzip tar holding a
// `.AppImage`), checked before anything is touched. The new file is written beside the old one, in the same folder (so
// on the same disk), synced, given the old file's permissions, and renamed over it; the folder is synced after. A crash
// or a power cut at any moment leaves either the old AppImage or the new one, never a truncated file, and a failure
// leaves the old one as it was. (The Tauri plugin moved the old file away first and wrote the new one in place, unsynced:
// a crash in between left no app.) The AppImage's folder must be writable; the updater checks that before it stops the
// server.
func installAppImageAt(path string, pkg []byte) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	perm := fi.Mode().Perm()
	gz := isGzip(pkg)
	if !gz && !isELF(pkg) {
		return ErrInvalidFormat
	}
	var payload io.Reader = bytes.NewReader(pkg)
	if gz {
		zr, err := gzip.NewReader(bytes.NewReader(pkg))
		if err != nil {
			return err
		}
		tr := tar.NewReader(zr)
		for payload = nil; payload == nil; {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				return ErrBinaryNotFoundInArchive
			}
			if err != nil {
				return err
			}
			if (h.Typeflag == tar.TypeReg || h.Typeflag == tar.TypeRegA) && filepath.Ext(h.Name) == ".AppImage" {
				payload = io.LimitReader(tr, maxExtracted)
			}
		}
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".scriobh-update-*.AppImage")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(cause error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return cause
	}
	if _, err := io.Copy(tmp, payload); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(perm); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return fail(err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
