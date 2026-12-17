package canons_test

import (
	"testing"

	"github.com/crueber/scriobh/internal/domain/canons"
	"github.com/crueber/scriobh/internal/ops"
)

// S7: project.canon.ref.remove and canon.ref.remove must reject pinned keys
// with Forbidden, matching project.canon.ref.add and canon.ref.add.
func TestPinnedKeysCannotRemoveRefs(t *testing.T) {
	x := newH(t)
	pid := x.project(x.owner, "Pinned Book")
	c1 := x.call(x.owner, "canon.create", canons.CreateIn{Name: "Primary", ProjectID: pid}).(canons.Item).Item
	c2 := x.canon(x.owner, "Referenced")

	x.call(x.owner, "project.canon.ref.add", canons.RefAddIn{ID: pid, CanonID: c2.ID})
	x.call(x.owner, "canon.ref.add", canons.CanonRefAddIn{ID: c1.ID, TargetID: c2.ID})

	projPinned := ops.Principal{
		UserID:    x.owner.UserID,
		Role:      x.owner.Role,
		Via:       "apikey",
		Scope:     ops.ScopeWrite,
		ProjectID: pid,
	}
	canonPinned := ops.Principal{
		UserID:  x.owner.UserID,
		Role:    x.owner.Role,
		Via:     "apikey",
		Scope:   ops.ScopeWrite,
		CanonID: c1.ID,
	}

	// Project-pinned key cannot remove a project ref or a primary Canon's ref.
	x.expect(projPinned, "project.canon.ref.remove", canons.RefRemoveIn{ID: pid, CanonID: c2.ID}, ops.CodeForbidden)
	x.expect(projPinned, "canon.ref.remove", canons.CanonRefRemoveIn{ID: c1.ID, TargetID: c2.ID}, ops.CodeForbidden)

	// Canon-pinned key cannot remove a Canon ref (and cannot reach the project at all).
	x.expect(canonPinned, "canon.ref.remove", canons.CanonRefRemoveIn{ID: c1.ID, TargetID: c2.ID}, ops.CodeForbidden)
	x.expect(canonPinned, "project.canon.ref.remove", canons.RefRemoveIn{ID: pid, CanonID: c2.ID}, ops.CodeNotFound)

	if n := x.count(`SELECT count(*) FROM canon_refs`); n != 2 {
		t.Fatalf("pinned keys modified canon_refs: %d rows left, want 2", n)
	}

	// Unpinned owner principal still succeeds.
	if rm := x.call(x.owner, "project.canon.ref.remove", canons.RefRemoveIn{ID: pid, CanonID: c2.ID}).(canons.RefRemoveOut); !rm.Removed {
		t.Errorf("unpinned owner project.canon.ref.remove: %+v", rm)
	}
	if rm := x.call(x.owner, "canon.ref.remove", canons.CanonRefRemoveIn{ID: c1.ID, TargetID: c2.ID}).(canons.RefRemoveOut); !rm.Removed {
		t.Errorf("unpinned owner canon.ref.remove: %+v", rm)
	}
}
