package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func scratch(t *testing.T) string { return filepath.Join(t.TempDir(), "update") }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAPackageAndItsAnswerAreKeptAndReadBackWhole(t *testing.T) {
	dir := scratch(t)
	c := New(dir)
	if _, ok := c.Load(); ok {
		t.Fatal("something before anything was kept")
	}
	answer := json.RawMessage(`{"version":"2.3.0","platforms":{"darwin-aarch64-app":{"url":"https://github.com/o/r/releases/download/v2.3.0/x","signature":"c2ln"}}}`)
	must(t, c.Store("2.3.0", answer, []byte("package bytes")))
	got, ok := c.Load()
	if !ok || got.Version != "2.3.0" || string(got.Bytes) != "package bytes" || string(got.Answer) != string(answer) {
		t.Fatalf("%+v", got)
	}
	// A newer version replaces it; nothing of the old one is left.
	must(t, c.Store("2.3.1", json.RawMessage(`{}`), []byte("newer")))
	got, ok = c.Load()
	if !ok || got.Version != "2.3.1" || string(got.Bytes) != "newer" {
		t.Fatalf("%+v", got)
	}
	entries, err := os.ReadDir(dir)
	must(t, err)
	if len(entries) != 2 {
		t.Fatalf("only the package and its answer remain: %v", entries)
	}
	if exists(c.sibling("new")) || exists(c.sibling("old")) {
		t.Fatal("a folder of the swap is left")
	}
	c.Clear()
	if _, ok := c.Load(); ok || exists(dir) {
		t.Fatal("not cleared")
	}
}

func TestWhatIsCutShortOrMissingIsNotRead(t *testing.T) {
	dir := scratch(t)
	c := New(dir)
	must(t, c.Store("2.3.0", json.RawMessage(`{}`), []byte("0123456789")))
	must(t, os.WriteFile(filepath.Join(dir, packageFile), []byte("01234"), 0o600))
	if _, ok := c.Load(); ok {
		t.Fatal("a package shorter than its record")
	}
	must(t, c.Store("2.3.0", json.RawMessage(`{}`), []byte("0123456789")))
	must(t, os.Remove(filepath.Join(dir, packageFile)))
	if _, ok := c.Load(); ok {
		t.Fatal("no package")
	}
	must(t, c.Store("2.3.0", json.RawMessage(`{}`), []byte("0123456789")))
	must(t, os.WriteFile(filepath.Join(dir, answerFile), []byte("{not json"), 0o600))
	if _, ok := c.Load(); ok {
		t.Fatal("a record that is not JSON")
	}
	must(t, os.WriteFile(filepath.Join(dir, answerFile), []byte(`{"version":"1"}`), 0o600))
	if _, ok := c.Load(); ok {
		t.Fatal("a record with no length")
	}
	must(t, os.WriteFile(filepath.Join(dir, answerFile), []byte(`{"version":1,"length":10,"answer":{}}`), 0o600))
	if _, ok := c.Load(); ok {
		t.Fatal("a version that is not text")
	}
	must(t, os.WriteFile(filepath.Join(dir, answerFile), []byte(`{"version":"1","length":10}`), 0o600))
	if _, ok := c.Load(); ok {
		t.Fatal("a record with no answer")
	}
}

func TestAPackageThatCannotBeKeptLeavesTheOneThatWasWaiting(t *testing.T) {
	dir := scratch(t)
	c := New(dir)
	must(t, c.Store("2.3.0", json.RawMessage(`{"v":1}`), []byte("the package that was waiting")))
	// The new package's folder cannot be made (the Rust test put a file in its place; Go's RemoveAll would take a file
	// away, so the folder's making is what fails here).
	makeDir = func(string, os.FileMode) error { return os.ErrPermission }
	t.Cleanup(func() { makeDir = os.MkdirAll })
	if err := c.Store("2.3.1", json.RawMessage(`{}`), []byte("newer")); err == nil {
		t.Fatal("the store worked without its folder")
	}
	got, ok := c.Load()
	if !ok || got.Version != "2.3.0" || string(got.Bytes) != "the package that was waiting" {
		t.Fatalf("the waiting package is gone: %+v", got)
	}
}

func TestAStoreInterruptedBetweenItsRenamesLosesNothing(t *testing.T) {
	dir := scratch(t)
	c := New(dir)
	must(t, c.Store("2.3.0", json.RawMessage(`{"v":1}`), []byte("the package that was waiting")))
	// the crash: the waiting folder was moved aside and the new one never moved in
	must(t, os.Rename(dir, c.sibling("old")))
	must(t, os.MkdirAll(c.sibling("new"), 0o700))
	must(t, os.WriteFile(filepath.Join(c.sibling("new"), packageFile), []byte("half"), 0o600))
	got, ok := c.Load()
	if !ok || got.Version != "2.3.0" || string(got.Bytes) != "the package that was waiting" {
		t.Fatalf("the package that was waiting is not found beside the missing folder: %+v", got)
	}
	// the next store puts it back before it clears anything, then replaces it
	must(t, c.Store("2.3.1", json.RawMessage(`{}`), []byte("newer")))
	got, ok = c.Load()
	if !ok || got.Version != "2.3.1" || string(got.Bytes) != "newer" {
		t.Fatalf("%+v", got)
	}
	if exists(c.sibling("new")) || exists(c.sibling("old")) {
		t.Fatal("a folder of the swap is left")
	}
}

func TestAFailedStoreChangesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("folder modes are a Unix matter (the Rust test is cfg(unix))")
	}
	dir := scratch(t)
	c := New(dir)
	must(t, c.Store("2.3.0", json.RawMessage(`{}`), []byte("waiting")))
	parent := filepath.Dir(dir)
	must(t, os.Chmod(parent, 0o500))
	err := c.Store("2.3.1", json.RawMessage(`{}`), []byte("newer"))
	must(t, os.Chmod(parent, 0o700))
	// (running as root ignores the mode; then the store simply worked)
	if err != nil {
		got, ok := c.Load()
		if !ok || got.Version != "2.3.0" || string(got.Bytes) != "waiting" {
			t.Fatalf("the old package is gone: %+v", got)
		}
	} else if os.Geteuid() != 0 {
		t.Fatal("a store in a folder that cannot be changed worked")
	}
}

func TestTheFilesAndTheFolderArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes are a Unix matter (the Rust test is cfg(unix))")
	}
	dir := scratch(t)
	c := New(dir)
	must(t, c.Store("2.3.0", json.RawMessage(`{}`), []byte("x")))
	mode := func(p string) os.FileMode {
		fi, err := os.Stat(p)
		must(t, err)
		return fi.Mode().Perm()
	}
	if mode(dir) != 0o700 || mode(filepath.Join(dir, packageFile)) != 0o600 || mode(filepath.Join(dir, answerFile)) != 0o600 {
		t.Fatal(mode(dir), mode(filepath.Join(dir, packageFile)), mode(filepath.Join(dir, answerFile)))
	}
}

// A record that claims more than any package may be is not read, whatever is on disk.
func TestTheCacheRefusesARecordLargerThanAPackageMayBe(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "update"))
	if err := c.Store("2.4.0", json.RawMessage(`{}`), []byte("package")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(c.dir, answerFile)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	big := strings.Replace(string(raw), `"length":7`, `"length":`+strconv.Itoa(maxPackage+1), 1)
	if big == string(raw) {
		t.Fatalf("the record has no length field to change: %s", raw)
	}
	if err := os.WriteFile(p, []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Load(); ok {
		t.Fatal("a record claiming more than the package limit was loaded")
	}
}
