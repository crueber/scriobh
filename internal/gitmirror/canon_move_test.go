package gitmirror_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/gitmirror"
)

// moveCanonFolder does to the fake mirror what the first start of v3.0 does to a real one: the Canon's files move
// from compendium/ to canon/ (docs/OPEN-QUESTIONS.md, "The Canon rename"). No Canon file is pushed, so the files a
// push holds are the same, and only the mirror's tree hash changes.
func moveCanonFolder(t *testing.T, f *fakeSource) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(filepath.Join(f.dir, "canon", "entities"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "canon", "entities", "wenna.md"), []byte("# Wenna\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.hash += "-canon"
}

// After the folder moves, a synced remote says a change is waiting; one push makes no commit and it is in sync again.
func TestCanonFolderMoveIsInSyncAfterOnePushWithNoCommit(t *testing.T) {
	h := newHarness(t)
	h.start()
	url, _, dir := h.bareRemote()
	h.addRemote(url)
	if p := h.push(h.owner); p.Outcome != "pushed" {
		t.Fatalf("first push = %+v", p)
	}
	moveCanonFolder(t, h.src)
	if r := h.remote(); r.Status.InSync {
		t.Fatalf("after the move the remote still says in sync: %+v", r.Status)
	}
	p := h.push(h.owner)
	if p.Status != "ok" || p.Outcome != "up_to_date" || p.FilesChanged != 0 {
		t.Fatalf("the push after the move = %+v", p)
	}
	if n := len(commitsOf(t, dir, "main")); n != 1 {
		t.Fatalf("the remote has %d commits, want 1", n)
	}
	if r := h.remote(); r.Status.State != "synced" || !r.Status.InSync {
		t.Errorf("after the push = %+v", r.Status)
	}
}

// An on-save remote needs nothing from the writer: the mirror's write after the move queues a push, which makes no
// commit and leaves the remote in sync.
func TestCanonFolderMoveOnSaveRemoteIsInSyncByItself(t *testing.T) {
	h := newHarness(t)
	h.start()
	url, _, dir := h.bareRemote()
	h.addRemote(url, func(in *gitmirror.CreateIn) { in.PushMode = "on_save" })
	if p := h.push(h.owner); p.Outcome != "pushed" {
		t.Fatalf("first push = %+v", p)
	}
	moveCanonFolder(t, h.src)
	h.svc.Notify(h.pid)
	h.clk.Advance(2 * time.Minute)
	h.clk.Advance(2 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = h.svc.WaitIdle(ctx)
	if n := len(commitsOf(t, dir, "main")); n != 1 {
		t.Fatalf("the remote has %d commits, want 1", n)
	}
	if r := h.remote(); r.Status.State != "synced" || !r.Status.InSync {
		t.Errorf("an on-save remote after the move = %+v\n%s", r.Status, h.logs.String())
	}
}
