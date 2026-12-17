package shortcuts

import (
	"strings"
	"testing"
)

// Batch A, card 3: the window is split into tabs by where the writer is. Every group is on exactly one tab, every page opens a tab
// that is there for it, a tab with no keys for this person is left out, and the tabs' words are in the catalogue.
func TestEveryGroupIsOnExactlyOneTab(t *testing.T) {
	on := map[string]string{}
	for _, tb := range Tabs {
		for _, g := range tb.Groups {
			if prev, dup := on[g]; dup {
				t.Errorf("group %s is on two tabs, %s and %s", g, prev, tb.ID)
			}
			on[g] = tb.ID
		}
	}
	for _, g := range Groups {
		if on[g.ID] == "" {
			t.Errorf("group %s is on no tab", g.ID)
		}
	}
	for g := range on {
		found := false
		for _, x := range Groups {
			found = found || x.ID == g
		}
		if !found {
			t.Errorf("tab names group %s, which the registry does not have", g)
		}
	}
}

func TestEveryPageOpensATabThatIsThere(t *testing.T) {
	for _, sc := range AllScopes {
		tabs := BuildTabs(en, sc, true, true, false)
		open := ""
		for _, tb := range tabs {
			if tb.Open {
				if open != "" {
					t.Errorf("%s: two tabs open, %s and %s", sc, open, tb.ID)
				}
				open = tb.ID
			}
		}
		if open == "" {
			t.Errorf("%s: no tab is open", sc)
		}
		if want := TabFor(sc); open != want {
			t.Errorf("%s: the window opens on %s, want %s", sc, open, want)
		}
	}
	for sc, want := range map[string]string{ScopeWrite: "writing", ScopeRead: "reading", ScopeOutline: "manuscript", ScopeCards: "manuscript", ScopeStatus: "manuscript", ScopeResearch: "story", ScopeTimeline: "story", ScopeApp: "everywhere"} {
		if got := TabFor(sc); got != want {
			t.Errorf("the %s page opens %s, want %s", sc, got, want)
		}
	}
}

func TestATabWithNoKeysForThisPersonIsLeftOut(t *testing.T) {
	// A reader with AI off has no alternatives, comments or writing partner keys: the revising tab has no rows and is not shown, and
	// the reading view opens on its own tab.
	var ids []string
	open := ""
	for _, tb := range BuildTabs(en, ScopeRead, false, false, false) {
		ids = append(ids, tb.ID)
		if tb.Open {
			open = tb.ID
		}
	}
	if strings.Contains(strings.Join(ids, " "), "revising") {
		t.Errorf("a reader with AI off is shown the revising tab: %v", ids)
	}
	if open != "reading" {
		t.Errorf("the reading view opens %q, want reading", open)
	}
	// the page's tab is left out when it has no keys: a reader of a page with no tab of its own opens the first tab that is shown
	for _, tb := range BuildTabs(en, ScopeApp, false, false, false) {
		if tb.ID != "everywhere" && tb.Open {
			t.Errorf("the library opens %s", tb.ID)
		}
	}
}

func TestTheTabsHaveTheirWords(t *testing.T) {
	for _, tb := range Tabs {
		if w := en("kb.tab." + tb.ID); w == "" || strings.HasPrefix(w, "kb.") {
			t.Errorf("tab %s has no words in the catalogue (kb.tab.%s): %q", tb.ID, tb.ID, w)
		}
	}
	for _, k := range []string{"kb.search", "kb.tabs", "kb.nomatch"} {
		if w := en(k); w == "" || strings.HasPrefix(w, "kb.") {
			t.Errorf("%s is not in the catalogue", k)
		}
	}
}

// Instrument I3 C: the window's six tabs are named for where the writer is, and the Writing tab holds the edges: Esc, the rail, focus
// (which hides even the rail and the dot) and the dot, which is a tap and has no key.
func TestTheTabsAreNamedForWhereTheWriterIsAndTheWritingTabHoldsTheEdges(t *testing.T) {
	var names []string
	for _, tb := range BuildTabs(en, ScopeWrite, true, true, false) {
		names = append(names, tb.Name)
	}
	if got, want := strings.Join(names, " | "), "Everywhere | Writing | Revising | Arrange | Characters & places | Reading"; got != want {
		t.Errorf("the tabs are %q, want %q", got, want)
	}
	var edges *Section
	for _, tb := range BuildTabs(en, ScopeWrite, true, true, false) {
		if tb.ID != "writing" {
			continue
		}
		for i := range tb.Sections {
			if tb.Sections[i].ID == "edges" {
				edges = &tb.Sections[i]
			}
		}
	}
	if edges == nil {
		t.Fatal("the Writing tab has no Edges group")
	}
	var ids []string
	for _, r := range edges.Rows {
		ids = append(ids, r.ID)
		if r.ID == "dot" && (!r.Tap || len(r.Alts) != 0) {
			t.Errorf("the dot is a tap with no key: %+v", r)
		}
		if r.ID != "dot" && (r.Tap || len(r.Alts) == 0) {
			t.Errorf("%s is a key: %+v", r.ID, r)
		}
	}
	if got := strings.Join(ids, ","); got != "edges,manuscript,focus_mode,mode_edit,dot" {
		t.Errorf("the Edges group holds %s", got)
	}
}
