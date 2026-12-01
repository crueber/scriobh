// Package cache keeps the downloaded update between runs, so that a quit does not lose a package that took a download
// to get. It is a port of desktop/src-tauri/src/update_cache.rs.
//
// The folder is the shell's own, in its cache folder, and not the downloads folder, which is emptied at start and at
// exit. What is kept is the package's bytes and the update server's answer that announced it (the updater rebuilds the
// update from that without a request). Neither is trusted when it is read back: the updater verifies the bytes against
// the key built into the app at the start and again when the person chooses Restart to Update, and the installer's
// caller verifies them once more. Files are private (mode 0600 in a 0700 folder) and the folder is replaced as a whole,
// so a newer version supersedes an older one.
package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	packageFile = "update.bin"
	answerFile  = "update.json"
)

// Cached is what was kept.
type Cached struct {
	Version string
	// Answer is the update server's answer, as it was read.
	Answer json.RawMessage
	Bytes  []byte
}

// Cache is the folder the update is kept in.
type Cache struct {
	dir string
}

// New keeps the update in dir (the updater uses <CacheDir>/update).
func New(dir string) Cache { return Cache{dir: dir} }

type record struct {
	Version *string         `json:"version"`
	Length  *int64          `json:"length"`
	Answer  json.RawMessage `json:"answer"`
}

func privateFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// makeDir makes the new package's folder; a test makes it fail.
var makeDir = os.MkdirAll

func (c Cache) sibling(suffix string) string { return c.dir + "." + suffix }

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Store keeps bytes as the package of version, replacing whatever was kept. The new package is written whole in a
// folder beside the old one and only then swapped in, so a download that cannot be kept (the disk is full, a write
// fails) leaves the package that was already waiting where it was. The answer file is written last, so a package is
// never read without the answer that goes with it, nor half of either.
func (c Cache) Store(version string, answer json.RawMessage, bytes []byte) error {
	newDir, oldDir := c.sibling("new"), c.sibling("old")
	// What an interrupted store left. If it stopped between its two renames the package that was waiting is in `old`
	// and the folder is missing: put it back first (it is the only copy), and only then clear what is left over.
	if !exists(c.dir) && exists(oldDir) {
		_ = os.Rename(oldDir, c.dir)
	}
	_ = os.RemoveAll(newDir)
	_ = os.RemoveAll(oldDir)
	if len(answer) == 0 {
		answer = json.RawMessage("null")
	}
	written := func() error {
		if err := makeDir(newDir, 0o700); err != nil {
			return err
		}
		// MkdirAll leaves a folder that was already there as it was, and the mask may take bits away: say it exactly.
		if err := os.Chmod(newDir, 0o700); err != nil {
			return err
		}
		if err := privateFile(filepath.Join(newDir, packageFile), bytes); err != nil {
			return err
		}
		n := int64(len(bytes))
		rec, err := json.Marshal(record{Version: &version, Length: &n, Answer: answer})
		if err != nil {
			return err
		}
		return privateFile(filepath.Join(newDir, answerFile), rec)
	}()
	if written != nil {
		_ = os.RemoveAll(newDir)
		return written
	}
	hadOld := exists(c.dir)
	if hadOld {
		if err := os.Rename(c.dir, oldDir); err != nil {
			_ = os.RemoveAll(newDir)
			return err
		}
	}
	if err := os.Rename(newDir, c.dir); err != nil {
		if hadOld {
			_ = os.Rename(oldDir, c.dir)
		}
		_ = os.RemoveAll(newDir)
		return err
	}
	_ = os.RemoveAll(oldDir)
	return nil
}

// maxPackage is net.MaxPackage (the largest package a download may be); kept here so the cache imports nothing.
const maxPackage = 300 * 1024 * 1024

// Load is what was kept, if it is whole: both files, and a package of the length the record says. If a store was
// interrupted between its two renames the folder is missing and the package that was waiting is beside it, in `old`:
// that one is read.
func (c Cache) Load() (Cached, bool) {
	dir := c.dir
	if !exists(dir) {
		dir = c.sibling("old")
	}
	raw, err := os.ReadFile(filepath.Join(dir, answerFile))
	if err != nil {
		return Cached{}, false
	}
	var rec record
	if err := json.Unmarshal(raw, &rec); err != nil || rec.Length == nil || rec.Version == nil || rec.Answer == nil {
		return Cached{}, false
	}
	// The record's length is checked against the file and against the most a package may be before the file is read
	// whole: a corrupt or planted cache is not read into memory without bound.
	if *rec.Length < 0 || *rec.Length > maxPackage {
		return Cached{}, false
	}
	if fi, err := os.Stat(filepath.Join(dir, packageFile)); err != nil || fi.Size() != *rec.Length {
		return Cached{}, false
	}
	bytes, err := os.ReadFile(filepath.Join(dir, packageFile))
	if err != nil || int64(len(bytes)) != *rec.Length {
		return Cached{}, false
	}
	return Cached{Version: *rec.Version, Answer: rec.Answer, Bytes: bytes}, true
}

// Clear forgets what was kept, and what an interrupted store left.
func (c Cache) Clear() {
	_ = os.RemoveAll(c.dir)
	_ = os.RemoveAll(c.sibling("new"))
	_ = os.RemoveAll(c.sibling("old"))
}
