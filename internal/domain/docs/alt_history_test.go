package docs_test

import (
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/revisions"
)

// cycleRows counts the history rows the cycler wrote (a choice, not an edit or a resolve).
func (f *fx) cycleRows(id string) int {
	f.t.Helper()
	var n int
	if err := f.d.Read().QueryRow(`SELECT count(*) FROM document_revisions WHERE document_id = ? AND reason = 'alternative' AND note LIKE 'Alternative (%'`, id).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// Cycling through the wordings is play: a run of clicks leaves one version, not one per click, and that version holds the
// wording the writer settled on.
func TestCyclingKeepsOneVersionPerRun(t *testing.T) {
	f := newFx(t)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	defer db.SetClock(func() time.Time { return now })()
	d := f.doc(f.ownA, f.pidA, docs.CreateIn{Title: "Alt", Content: altBody})
	m := f.createAlt(d, "word", "quiet", "still", "hushed")
	a := m.Alternative.ID

	for i := 0; i < 7; i++ {
		now = now.Add(2 * time.Second)
		f.choose(d, a, "", "next")
	}
	if n := f.cycleRows(d.ID); n != 1 {
		t.Fatalf("seven clicks wrote %d versions, want 1", n)
	}
	// The one version is the text as it stands now (7 steps round 3 wordings: "still"), with the place in the cycle.
	var id, note string
	if err := f.d.Read().QueryRow(`SELECT id, note FROM document_revisions WHERE document_id = ? AND reason = 'alternative' ORDER BY recorded_at DESC, id DESC LIMIT 1`, d.ID).Scan(&id, &note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "2 of 3") {
		t.Errorf("the version should name where the cycle stopped: %q", note)
	}
	rev, content, err := revisions.Content(f.d.Read(), d.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(content, "The still house") || rev.WordCount != f.get(d.ID).WordCount {
		t.Errorf("the version holds %q (%d words), not the settled wording", content[:20], rev.WordCount)
	}
	if rev.Revision != f.get(d.ID).Revision {
		t.Errorf("the version is of revision %d, the document is at %d", rev.Revision, f.get(d.ID).Revision)
	}

	// A pause, then another run: a new version.
	now = now.Add(10 * time.Minute)
	f.choose(d, a, "", "next")
	f.choose(d, a, "", "next")
	if n := f.cycleRows(d.ID); n != 2 {
		t.Fatalf("after a pause there should be a second version, got %d", n)
	}

	// Typing in between ends the run too.
	cur := f.get(d.ID)
	f.mustSave(cur, strings.Replace(cur.Content, "She waited", "She waited, and waited,", 1))
	now = now.Add(5 * time.Second)
	f.choose(d, a, "", "next")
	if n := f.cycleRows(d.ID); n != 3 {
		t.Fatalf("a choice after typing is a new version, got %d", n)
	}
}

// A named version is never taken over by a later click.
func TestCyclingNeverReplacesALabelledVersion(t *testing.T) {
	f := newFx(t)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	defer db.SetClock(func() time.Time { return now })()
	d := f.doc(f.ownA, f.pidA, docs.CreateIn{Title: "Alt", Content: altBody})
	m := f.createAlt(d, "word", "quiet", "still", "hushed")
	a := m.Alternative.ID
	now = now.Add(time.Second)
	f.choose(d, a, "", "next")
	if _, err := f.d.Writer().Exec(`UPDATE document_revisions SET label = 'Keep this' WHERE document_id = ? AND reason = 'alternative'`, d.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	f.choose(d, a, "", "next")
	if n := f.cycleRows(d.ID); n != 2 {
		t.Fatalf("a labelled version stays and the click gets its own, got %d", n)
	}
}
