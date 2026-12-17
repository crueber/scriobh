package db

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

// The Canon rename (1990) on data the v1.0 fixture does not hold: references owned by a Compendium and by a
// project, and an event whose type names the Compendium in the middle. The refs table is rebuilt with the owner kind
// "canon", the event type is rewritten, and the rebuilt trigger still drops a deleted Canon's own references.
func TestCanonRenameKeepsReferencesAndEventTypes(t *testing.T) {
	ctx := context.Background()
	d, dir := copyFixture(t, "v1.0.db")
	w := d.Writer()
	var cid, owner, pid string
	if err := w.QueryRow(`SELECT id, owner_id FROM compendiums LIMIT 1`).Scan(&cid, &owner); err != nil {
		t.Fatal(err)
	}
	if err := w.QueryRow(`SELECT id FROM projects LIMIT 1`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		fmt.Sprintf(`INSERT INTO compendiums(id, owner_id, name, slug, created_at, updated_at) VALUES ('cmp_second', '%s', 'Second', 'second', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, owner),
		fmt.Sprintf(`INSERT INTO compendium_refs(id, owner_kind, owner_id, target_compendium_id, created_at) VALUES ('ref_c', 'compendium', 'cmp_second', '%s', '2026-01-01T00:00:00Z')`, cid),
		fmt.Sprintf(`INSERT INTO compendium_refs(id, owner_kind, owner_id, target_compendium_id, created_at) VALUES ('ref_p', 'project', '%s', '%s', '2026-01-01T00:00:00Z')`, pid, cid),
		fmt.Sprintf(`INSERT INTO events(type, project_id, created_at) VALUES ('project.compendium.set', '%s', '2026-01-01T00:00:00Z')`, pid),
	} {
		if _, err := w.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := d.Migrate(ctx, filepath.Join(dir, "backups")); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(queryRows(t, d, `SELECT id, owner_kind, owner_id, target_canon_id FROM canon_refs ORDER BY id`)); got != fmt.Sprintf("[[ref_c canon cmp_second %s] [ref_p project %s %s]]", cid, pid, cid) {
		t.Errorf("canon_refs after the upgrade: %s", got)
	}
	if got := one(t, d, `SELECT count(*) FROM events WHERE type = 'project.canon.set'`); got != "1" {
		t.Errorf("the event type in the middle was not rewritten: %s", got)
	}
	if r := queryRows(t, d, `PRAGMA foreign_key_check`); len(r) != 0 {
		t.Errorf("foreign_key_check: %v", r)
	}
	// The refs table's CHECK takes the new owner kind and refuses the old one.
	if _, err := w.Exec(`INSERT INTO canon_refs(id, owner_kind, owner_id, target_canon_id, created_at) VALUES ('ref_old', 'compendium', 'x', ?, 'now')`, cid); err == nil {
		t.Error("the old owner kind is still accepted")
	}
	// The rebuilt trigger: deleting a Canon drops the references it owned.
	if _, err := w.Exec(`DELETE FROM canons WHERE id = 'cmp_second'`); err != nil {
		t.Fatal(err)
	}
	if got := one(t, d, `SELECT count(*) FROM canon_refs WHERE owner_kind = 'canon'`); got != "0" {
		t.Errorf("a deleted Canon's references remain: %s", got)
	}
}
