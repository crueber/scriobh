package shortcuts

// The window's tabs (batch A, card 3): the keys grouped by where the writer is, so a person looks in the tab for what they are
// doing. Each group is on exactly one tab (TestEveryGroupIsOnExactlyOneTab). A page opens the tab its scope names, and a tab with
// no keys for this person (AI off, or a reader) is left out.

// Tab is one tab of the window: the groups it holds, and the scopes of the pages it is the tab for.
type Tab struct {
	ID     string
	Groups []string
	Scopes []string
}

// Tabs, in the order the window shows them. The keys that work on every page are Everywhere; the writing view's keys are
// Writing; the alternatives, the writing partner and the comments are Revising; the tree, the outline, the corkboard and the
// status board are Manuscript; the Canon, the timeline and the research board are Canon; the reading view is Reading.
var Tabs = []Tab{
	{ID: "everywhere", Groups: []string{"app"}, Scopes: []string{ScopeApp}},
	{ID: "writing", Groups: []string{"write", "edges", "undo", "chapters"}, Scopes: []string{ScopeWrite}},
	{ID: "revising", Groups: []string{"alts", "ai", "comments"}},
	{ID: "manuscript", Groups: []string{"tree", "outline", "cards", "status"}, Scopes: []string{ScopeOutline, ScopeCards, ScopeStatus}},
	{ID: "story", Groups: []string{"canon", "timeline", "research"}, Scopes: []string{ScopeTimeline, ScopeResearch}},
	{ID: "reading", Groups: []string{"read"}, Scopes: []string{ScopeRead}},
}

// TabView is a tab as the window draws it: its sections, and whether it is the one the window opens on.
type TabView struct {
	ID, Name string
	Open     bool
	Sections []Section
}

// TabFor is the tab a page opens on. A scope no tab names opens Everywhere.
func TabFor(scope string) string {
	for _, tb := range Tabs {
		for _, s := range tb.Scopes {
			if s == scope {
				return tb.ID
			}
		}
	}
	return "everywhere"
}

// BuildTabs is Build's sections grouped by tab, in the tabs' order, with the tabs that have no keys for this person left out.
// The window opens on the page's tab; if that tab is left out, on the first one that is.
func BuildTabs(t Translator, scope string, ai, edit, desktop bool) []TabView {
	tabOf := map[string]string{}
	for _, tb := range Tabs {
		for _, g := range tb.Groups {
			tabOf[g] = tb.ID
		}
	}
	// Build's order (the page's sections first) is kept within each tab, so the page's own keys are first in its tab.
	sections := map[string][]Section{}
	for _, s := range Build(t, scope, ai, edit, desktop) {
		sections[tabOf[s.ID]] = append(sections[tabOf[s.ID]], s)
	}
	var out []TabView
	for _, tb := range Tabs {
		if len(sections[tb.ID]) > 0 {
			out = append(out, TabView{ID: tb.ID, Name: t("kb.tab." + tb.ID), Sections: sections[tb.ID]})
		}
	}
	open := TabFor(scope)
	shown := false
	for _, v := range out {
		shown = shown || v.ID == open
	}
	if !shown && len(out) > 0 {
		open = out[0].ID
	}
	for i := range out {
		out[i].Open = out[i].ID == open
	}
	return out
}
