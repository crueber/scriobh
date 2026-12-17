package review_test

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/review"
	"github.com/crueber/scriobh/internal/ops"
)

func (x *h) guestSuggest(g review.GuestSuggestion) (string, error) {
	x.t.Helper()
	var id string
	err := x.d.WithTx(x.ctx, func(tx *sql.Tx) error {
		var evs []ops.Event
		var err error
		id, evs, err = review.InsertGuestSuggestion(&ops.Ctx{Context: x.ctx, Env: x.reg.Env()}, tx, g)
		_ = evs
		return err
	})
	return id, err
}

// S2: A guest suggestion that triggers a CodeConflict inside buildChanges/planEdits
// (overlapping an unresolved alternative or ghosted text) must be masked identically
// to CodeInvalid so neither chosen wording nor hidden markers leak.
func TestGuestSuggestionMasksAlternativeAndGhostConflicts(t *testing.T) {
	x := newH(t)
	body := "The SECRET_CHOSEN house stood alone.\n\nNear <scriobh-ghost>SECRET_GHOST</scriobh-ghost> trees.\n\nBefore %%SECRET_NOTE%% after.\n"
	doc := x.doc("One", body)
	rev := x.get(doc).Revision
	x.call(x.owner, "alternative.create", docs.AltCreateIn{
		ID: doc, BaseRevision: rev, Scope: "sentence", Quote: "The SECRET_CHOSEN house stood alone.", Variants: []string{"The SECRET_VARIANT house stood alone."},
	})

	cases := []struct {
		name string
		g    review.GuestSuggestion
	}{
		{
			name: "replace overlapping alternative",
			g: review.GuestSuggestion{
				ProjectID: x.project, DocumentID: doc, ShareID: "shl_test01", Name: "Guest",
				Selection: "SECRET_CHOSEN house", Where: "replace", Text: "silent house",
			},
		},
		{
			name: "insert inside alternative",
			g: review.GuestSuggestion{
				ProjectID: x.project, DocumentID: doc, ShareID: "shl_test01", Name: "Guest",
				Selection: "house", Where: "before", Text: "very ",
			},
		},
		{
			name: "replace ghost span",
			g: review.GuestSuggestion{
				ProjectID: x.project, DocumentID: doc, ShareID: "shl_test01", Name: "Guest",
				Selection: "Near trees", Where: "replace", Text: "By trees",
			},
		},
		{
			name: "replace private note span",
			g: review.GuestSuggestion{
				ProjectID: x.project, DocumentID: doc, ShareID: "shl_test01", Name: "Guest",
				Selection: "Before after", Where: "replace", Text: "Instead",
			},
		},
	}

	// Ensure insert touching ghost span directly exercises planEdits CodeConflict too:
	// insert after "Near " puts insertion right at ghost open tag, or inside alternative.
	for _, tc := range cases {
		_, err := x.guestSuggest(tc.g)
		if err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
		oe := ops.AsError(err)
		if oe.Code != ops.CodeInvalid {
			t.Errorf("%s: code = %s (%q), want %s", tc.name, oe.Code, oe.Message, ops.CodeInvalid)
		}
		for _, leak := range []string{"alternative", "ghost", "SECRET_CHOSEN", "SECRET_VARIANT", "SECRET_GHOST", "SECRET_NOTE"} {
			if strings.Contains(oe.Message, leak) {
				t.Errorf("%s: message leaked %q: %q", tc.name, leak, oe.Message)
			}
		}
	}
}

// S9: CleanNote strips bidi/invisible characters, normalizes CRLF/CR, trims whitespace,
// and rejects control characters and invalid UTF-8 on both member and guest suggestions.
func TestSuggestionNoteIsCleanedForMembersAndGuests(t *testing.T) {
	if got, err := review.CleanNote("   \t\r\n  ", 100); err != nil || got != "" {
		t.Fatalf("blank note: got %q, %v", got, err)
	}
	if got, err := review.CleanNote("  line1\r\n\u202eline2\rline3\u200b  ", 100); err != nil || got != "line1\nline2\nline3" {
		t.Fatalf("cleaned note: got %q, %v", got, err)
	}
	for _, bad := range []string{"a\x00b", "a\x07b", "a\x7fb", "a\xc2\x85b", "a\xffb", strings.Repeat("x", 11)} {
		if _, err := review.CleanNote(bad, 10); ops.AsError(err).Code != ops.CodeInvalid {
			t.Errorf("CleanNote(%q): got %v, want invalid", bad, err)
		}
	}

	x := newH(t)
	doc := x.doc("One", sugText)
	rev := x.get(doc).Revision

	// Member suggestion: bidi override & CRLF cleaned; control & invalid UTF-8 rejected.
	item := x.call(x.reviewer, "suggestion.create", review.SuggestionCreateIn{
		ProjectID: x.project, DocumentID: doc, BaseRevision: rev,
		Note:    "  why\r\n\u202ethere\t!  ",
		Changes: []review.ChangeIn{rep("quiet", "silent")},
	}).(review.SuggestionItem).Item
	if item.Note != "why\nthere\t!" {
		t.Errorf("member note = %q, want %q", item.Note, "why\nthere\t!")
	}
	for _, bad := range []string{"x\x07y", "x\x00y", "x\xffy"} {
		x.expect(x.reviewer, "suggestion.create", review.SuggestionCreateIn{
			ProjectID: x.project, DocumentID: doc, BaseRevision: rev,
			Note: bad, Changes: []review.ChangeIn{rep("quiet", "still")},
		}, ops.CodeInvalid)
	}

	// Guest suggestion: bidi override & CRLF cleaned; control & invalid UTF-8 rejected.
	gid, err := x.guestSuggest(review.GuestSuggestion{
		ProjectID: x.project, DocumentID: doc, ShareID: "shl_test02", Name: "Sam",
		Selection: "windows", Where: "replace", Text: "shutters",
		Note: "  guest\r\n\u202ewhy  ",
	})
	if err != nil {
		t.Fatalf("guest note clean: %v", err)
	}
	var storedNote string
	if err := x.d.Read().QueryRow(`SELECT note FROM suggestions WHERE id = ?`, gid).Scan(&storedNote); err != nil {
		t.Fatal(err)
	}
	if storedNote != "guest\nwhy" {
		t.Errorf("stored guest note = %q, want %q", storedNote, "guest\nwhy")
	}
	for _, bad := range []string{"x\x07y", "x\x00y", "x\xffy"} {
		if _, err := x.guestSuggest(review.GuestSuggestion{
			ProjectID: x.project, DocumentID: doc, ShareID: "shl_test02", Name: "Sam",
			Selection: "windows", Where: "replace", Text: "shutters", Note: bad,
		}); ops.AsError(err).Code != ops.CodeInvalid {
			t.Errorf("guest bad note %q: got %v, want invalid", bad, err)
		}
	}
}

// S5: Guest suggestion notifications coalesce within 1h per (user, project, share, doc),
// populate "Guest: <name>" in notification.list, and cap the guest pool at 100 without
// evicting member notifications.
func TestGuestSuggestionNotificationsCoalesceAndAreCapped(t *testing.T) {
	x := newH(t)
	doc := x.doc("One", sugText)
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	restore := db.SetClock(func() time.Time { return now })
	defer restore()

	// Member notification that must survive any guest suggestion flood.
	x.call(x.reviewer, "comment.create", review.CreateIn{ProjectID: x.project, DocumentID: doc, Body: "hello @Olive"})

	// Two guest suggestions from the same share link on the same doc within an hour coalesce.
	for i, repl := range []string{"silent", "still"} {
		now = now.Add(time.Minute)
		if _, err := x.guestSuggest(review.GuestSuggestion{
			ProjectID: x.project, DocumentID: doc, ShareID: "shl_one", Name: "Alice",
			Selection: "quiet", Where: "replace", Text: repl, ClientKey: fmt.Sprintf("k%d", i),
		}); err != nil {
			t.Fatalf("guestSuggest %d: %v", i, err)
		}
	}

	list := x.call(x.owner, "notification.list", review.NotificationListIn{}).(review.NotificationListOut)
	var sugCount int
	for _, n := range list.Items {
		if n.Kind == "suggestion" {
			sugCount++
			if n.Count != 2 {
				t.Errorf("coalesced suggestion count = %d, want 2", n.Count)
			}
			if n.Actor != "Guest: Alice" {
				t.Errorf("guest suggestion actor = %q, want %q", n.Actor, "Guest: Alice")
			}
		}
	}
	if sugCount != 1 {
		t.Fatalf("expected 1 coalesced guest suggestion notification, got %d (%+v)", sugCount, list.Items)
	}

	// Mark read, then flood 120 distinct share links so each inserts a fresh guest notification.
	x.call(x.owner, "notification.read_all", review.ReadAllIn{})
	for i := 0; i < 120; i++ {
		now = now.Add(time.Second)
		if _, err := x.guestSuggest(review.GuestSuggestion{
			ProjectID: x.project, DocumentID: doc, ShareID: fmt.Sprintf("shl_flood_%03d", i), Name: "Flooder",
			Selection: "quiet", Where: "replace", Text: "hushed", ClientKey: fmt.Sprintf("fk%d", i),
		}); err != nil {
			t.Fatalf("flood %d: %v", i, err)
		}
	}

	if n := x.count(`SELECT count(*) FROM notifications WHERE user_id = ? AND share_id IS NOT NULL`, x.owner.UserID); n != 100 {
		t.Errorf("guest notifications kept = %d, want 100", n)
	}
	if n := x.count(`SELECT count(*) FROM notifications WHERE user_id = ? AND share_id IS NULL`, x.owner.UserID); n != 1 {
		t.Errorf("member notifications kept = %d, want 1 (must not be evicted by guest flood)", n)
	}
}
