package docs_test

import (
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/revisions"
)

// cadence reads the Versions panel's header from revision.list.
func (g *fx2) cadence(id string) revisions.Cadence {
	g.t.Helper()
	out, err := g.call(g.ownA, "revision.list", revisions.ListIn{ID: id, Limit: 1})
	if err != nil {
		g.t.Fatalf("revision.list: %v", err)
	}
	return out.(revisions.ListOut).Cadence
}

// TestRevisionListSaysWhenVersionsAreKept: the list op gives the panel the newest version (its kept time and
// reason), the earliest time the next automatic version can be kept, and the numbers the rules use, so the page
// states none of them itself.
func TestRevisionListSaysWhenVersionsAreKept(t *testing.T) {
	g := newFx2(t)
	d := g.doc(g.ownA, g.pidA, docs.CreateIn{Title: "Cadence"})

	c := g.cadence(d.ID)
	if c.Newest != nil || c.NextAt != "" {
		t.Fatalf("a document with no versions has no newest version or next time: %+v", c)
	}
	if c.IntervalSeconds != 300 || c.CutWords != 200 || c.CutOneIn != 5 {
		t.Errorf("the rules' numbers: interval %ds, cut %d words or one in %d", c.IntervalSeconds, c.CutWords, c.CutOneIn)
	}
	if c.Policy != revisions.DefaultPolicy() {
		t.Errorf("the policy %+v, want the default", c.Policy)
	}

	g.save(g.ownA, d.ID, "alpha one")
	g.advance(time.Minute)
	g.save(g.ownA, d.ID, "beta two words") // keeps alpha, at t0+1m
	kept := g.now
	c = g.cadence(d.ID)
	if c.Newest == nil || c.Newest.Reason != "autosave" || c.Newest.KeptAt != db.Format(kept) || c.Newest.Pinned {
		t.Fatalf("newest %+v, want an autosave kept at %s", c.Newest, db.Format(kept))
	}
	if want := db.Format(kept.Add(5 * time.Minute)); c.NextAt != want {
		t.Errorf("next automatic version at %q, want %q (the newest kept time plus five minutes)", c.NextAt, want)
	}

	// A named version is the newest now, pinned, and it moves the next time.
	g.advance(2 * time.Minute)
	if _, err := g.call(g.ownA, "revision.snapshot", revisions.SnapshotIn{ID: d.ID, Label: "Draft"}); err != nil {
		t.Fatal(err)
	}
	named := g.now
	c = g.cadence(d.ID)
	if c.Newest == nil || c.Newest.Reason != "manual" || c.Newest.Label != "Draft" || !c.Newest.Pinned || c.Newest.KeptAt != db.Format(named) {
		t.Fatalf("after a named version, newest %+v", c.Newest)
	}
	if want := db.Format(named.Add(5 * time.Minute)); c.NextAt != want {
		t.Errorf("after a named version, next at %q, want %q", c.NextAt, want)
	}

	// An unnamed snapshot is kept by hand too: an empty label, pinned.
	g.advance(time.Minute)
	if _, err := g.call(g.ownA, "revision.snapshot", revisions.SnapshotIn{ID: d.ID}); err != nil {
		t.Fatal(err)
	}
	c = g.cadence(d.ID)
	if c.Newest == nil || c.Newest.Reason != "manual" || c.Newest.Label != "" || !c.Newest.Pinned {
		t.Errorf("an unnamed snapshot: newest %+v", c.Newest)
	}

	// A big cut keeps the text before it as a cut version, whatever the window says.
	long := strings.Repeat("Words of the chapter that is about to be cut down. ", 30)
	g.advance(time.Minute)
	g.save(g.ownA, d.ID, long)
	g.advance(time.Minute)
	g.save(g.ownA, d.ID, "short")
	c = g.cadence(d.ID)
	if c.Newest == nil || c.Newest.Reason != "cut" || c.Newest.KeptAt != db.Format(g.now) {
		t.Errorf("after a big cut, newest %+v, want a cut kept now", c.Newest)
	}

	// The policy comes from the settings, and the list says so.
	for k, v := range map[string]string{revisions.SettingAutosaveDays: "7", revisions.SettingKeepDaily: "false"} {
		if _, err := g.d.Writer().Exec(`INSERT INTO settings(key, value, updated_at) VALUES (?,?,?)`, k, v, db.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if c = g.cadence(d.ID); c.Policy.AutosaveDays != 7 || c.Policy.KeepDaily {
		t.Errorf("the stored policy is not in the list: %+v", c.Policy)
	}
}
