package downloads

import (
	"os"
	"path/filepath"
	"testing"
)

func entry(g *Gate, url, temp string) *Entry {
	s := g.Enter()
	if s == nil {
		return nil
	}
	return &Entry{URL: url, Temp: temp, Name: "n", Slot: s}
}

func TestOnlyAFewDownloadsAreInFlightAndAFinishedOneMakesRoom(t *testing.T) {
	g := NewGate(MaxInFlight)
	var held []*Slot
	for range MaxInFlight {
		s := g.Enter()
		if s == nil {
			t.Fatal("no room")
		}
		held = append(held, s)
	}
	if g.InFlight() != MaxInFlight {
		t.Fatal(g.InFlight())
	}
	for range 50 {
		if g.Enter() != nil {
			t.Fatal("a page cannot queue more")
		}
	}
	if g.InFlight() != MaxInFlight {
		t.Fatal("refusals take nothing")
	}
	held[len(held)-1].Release()
	held = held[:len(held)-1]
	if g.InFlight() != MaxInFlight-1 {
		t.Fatal(g.InFlight())
	}
	again := g.Enter()
	if again == nil {
		t.Fatal("room after a release")
	}
	again.Release()
	again.Release() // a second release gives back nothing more
	for _, s := range held {
		s.Release()
	}
	if g.InFlight() != 0 {
		t.Fatal(g.InFlight())
	}
}

func TestAPlaceIsGivenBackOnEveryPathThatDropsTheEntry(t *testing.T) {
	g := NewGate(2)
	var table Table
	table.Add(entry(g, "http://127.0.0.1:1/a", "/t/a"))
	table.Add(entry(g, "http://127.0.0.1:1/b", "/t/b"))
	if entry(g, "http://127.0.0.1:1/c", "/t/c") != nil {
		t.Fatal("a third place")
	}
	// Finished, then the dialog is cancelled or the file cannot be placed: the entry is dropped.
	table.Take("http://127.0.0.1:1/a", "").Release()
	if g.InFlight() != 1 {
		t.Fatal(g.InFlight())
	}
	// Finished and handed to the dialog: the place stays until the callback has released it.
	kept := table.Take("http://127.0.0.1:1/b", "")
	if g.InFlight() != 1 {
		t.Fatal(g.InFlight())
	}
	kept.Release()
	if g.InFlight() != 0 {
		t.Fatal(g.InFlight())
	}
}

func TestAFinishedDownloadIsMatchedByItsPathOrElseByItsAddress(t *testing.T) {
	g := NewGate(4)
	var table Table
	table.Add(entry(g, "blob:http://127.0.0.1:1/x", "/t/1/x.md"))
	table.Add(entry(g, "http://127.0.0.1:1/y", "/t/2/y.epub"))
	if !table.HasURL("http://127.0.0.1:1/y") || table.HasURL("http://127.0.0.1:1/z") {
		t.Fatal("HasURL")
	}
	// The path wins over a wrong address.
	if e := table.Take("http://127.0.0.1:1/y", "/t/1/x.md"); e == nil || e.Temp != "/t/1/x.md" {
		t.Fatalf("%+v", e)
	}
	// No path (macOS): the address finds it.
	if e := table.Take("http://127.0.0.1:1/y", ""); e == nil || e.Temp != "/t/2/y.epub" {
		t.Fatalf("%+v", e)
	}
	// Nothing left, and an address that was never started finds nothing.
	if table.Take("http://127.0.0.1:1/y", "") != nil || table.Take("http://127.0.0.1:1/q", "/t/9/q") != nil {
		t.Fatal("found something that is not there")
	}
}

// The folder handling of app.rs (no Rust test of its own): a private folder per download, all of it emptied by Clear.
func TestThePrivateFolderIsPrivateAndEmptiedWhole(t *testing.T) {
	dir := Dir(t.TempDir())
	a, err := NewFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewFolder(dir)
	if a == b || filepath.Dir(a) != dir {
		t.Fatalf("%s %s", a, b)
	}
	fi, err := os.Stat(a)
	if err != nil || fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("%v %v", fi.Mode(), err)
	}
	temp := filepath.Join(a, "book.epub")
	os.WriteFile(temp, []byte("x"), 0o600)
	dest := filepath.Join(t.TempDir(), "book.epub")
	if err := Move(temp, dest); err != nil {
		t.Fatal(err)
	}
	Discard(temp)
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Fatal("the download's folder is still there")
	}
	if err := Clear(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("the downloads folder is still there")
	}
}
