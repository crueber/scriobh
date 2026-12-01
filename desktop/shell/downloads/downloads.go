// Package downloads keeps the books for downloads that are on their way to a save dialog: how many may be in
// flight, which temporary file belongs to which download, and the private folder they are written to. No window, no
// dialog and no webview here, so it is tested on its own.
//
// A download is in flight from the moment the webview is told it may start until its temporary file has been placed
// where the person chose, or thrown away. Without a bound a page could queue any number of save dialogs (a blob that
// finishes at once, in a loop), each holding a copy of its file.
//
// A port of desktop/src-tauri/src/downloads.rs, with the folder handling of app.rs (clear_downloads, private_dir and
// the per-download folder of on_download).
package downloads

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

// MaxInFlight is how many downloads may be in flight at once. A person saves a book or two; a page that wants more
// is refused.
const MaxInFlight = 4

// Gate counts the downloads in flight.
type Gate struct {
	count atomic.Int64
	max   int64
}

// NewGate makes a gate with room for max.
func NewGate(max int) *Gate { return &Gate{max: int64(max)} }

// Slot is one place in the gate. Giving it back is Release, on whatever path the download ends; a second Release
// gives nothing back (Rust gives the place back when the slot is dropped, which happens once).
type Slot struct {
	gate *Gate
	once sync.Once
}

// Release gives the place back. Safe to call more than once.
func (s *Slot) Release() {
	if s == nil {
		return
	}
	s.once.Do(func() { s.gate.count.Add(-1) })
}

// Enter takes a place, or returns nil when max downloads are already in flight.
func (g *Gate) Enter() *Slot {
	for {
		n := g.count.Load()
		if n >= g.max {
			return nil
		}
		if g.count.CompareAndSwap(n, n+1) {
			return &Slot{gate: g}
		}
	}
}

// InFlight is the number of places taken.
func (g *Gate) InFlight() int { return int(g.count.Load()) }

// Entry is a download the webview is writing.
type Entry struct {
	URL  string
	Temp string
	Name string
	Slot *Slot
}

// Release gives the entry's place back.
func (e *Entry) Release() { e.Slot.Release() }

// Table is the downloads the webview is still writing, until each reports that it finished. It is not safe for
// concurrent use; the shell holds it under its own lock.
type Table struct {
	entries []*Entry
}

// HasURL is true when this address is being written already. A second download of the same address is refused,
// because when it finishes the webview names the address and, on some platforms, nothing else: two of them could not
// be told apart.
func (t *Table) HasURL(url string) bool {
	for _, e := range t.entries {
		if e.URL == url {
			return true
		}
	}
	return false
}

// Add records a download.
func (t *Table) Add(e *Entry) { t.entries = append(t.entries, e) }

// Take removes and returns the entry a finished download belongs to: by the file's path when the webview says it
// (Windows, Linux; path is then not empty), otherwise by its address (macOS), which is unique because of HasURL.
// Nil when none matches.
func (t *Table) Take(url, path string) *Entry {
	at := -1
	if path != "" {
		for i, e := range t.entries {
			if e.Temp == path {
				at = i
				break
			}
		}
	}
	if at < 0 {
		for i, e := range t.entries {
			if e.URL == url {
				at = i
				break
			}
		}
	}
	if at < 0 {
		return nil
	}
	e := t.entries[at]
	t.entries = append(t.entries[:at], t.entries[at+1:]...)
	return e
}

// Dir is the private folder downloads are written to: <own cache folder>/downloads.
func Dir(cache string) string { return filepath.Join(cache, "downloads") }

// Clear removes the folder and everything in it: at start, and at exit.
func Clear(dir string) error { return os.RemoveAll(dir) }

// NewFolder makes a fresh folder for one download inside dir, readable by this user only, named by 8 random bytes in
// hex, and returns its path.
func NewFolder(dir string) (string, error) {
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	p := filepath.Join(dir, hex.EncodeToString(id))
	if err := os.Mkdir(p, 0o700); err != nil {
		return "", err
	}
	return p, nil
}

// Discard removes the folder a download's temporary file is in.
func Discard(temp string) { _ = os.RemoveAll(filepath.Dir(temp)) }

// Move puts the finished file where the person chose: a rename, or on another volume a copy and then the original
// removed (the caller discards the temporary folder whatever happens).
func Move(from, to string) error {
	if os.Rename(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := out.ReadFrom(in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Remove(from)
	return nil
}
