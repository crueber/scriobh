package server

import "testing"

// The book's bar names six sections (docs/FEATURES.md F-1370). Every page a project tab strip has ever been handed an Active
// value for belongs to one of them, or to the book menu, and nothing falls between.
func TestPtabsSection(t *testing.T) {
	section := map[string][]string{
		"write":    {"write"},
		"arrange":  {"outline", "cards", "board", "timeline"},
		"canon":    {"canon"},
		"research": {"research", "files", "scratch"},
		"review":   {"review", "share", "people", "read", "git"},
		"finish":   {"compile", "cover", "editions", "site", "kindle"},
		"":         {"goals", "search", "semantic", "ai", "webhooks", "passphrase", "import", ""},
	}
	for want, actives := range section {
		for _, a := range actives {
			if got := ptabs("a-book", "", a).Section(); got != want {
				t.Errorf("Active %q: section %q, want %q", a, got, want)
			}
		}
	}
	for _, a := range []string{"goals", "search", "semantic", "ai", "import", "webhooks"} {
		if !ptabs("a-book", "", a).InBookMenu() {
			t.Errorf("%q is a page of the book menu", a)
		}
	}
	for _, a := range []string{"write", "outline", "canon", "review", "compile", "passphrase"} {
		if ptabs("a-book", "", a).InBookMenu() {
			t.Errorf("%q is not a page of the book menu", a)
		}
	}
	for role, want := range map[string][3]bool{"": {true, true, true}, "owner": {true, true, true}, "editor": {true, false, true}, "reviewer": {false, false, true}, "reader": {false, false, false}} {
		p := ptabs("a-book", "", "write", role)
		if p.CanFinish() != want[0] || p.CanOwn() != want[1] || p.CanReview() != want[2] {
			t.Errorf("role %q: CanFinish %v CanOwn %v CanReview %v, want %v", role, p.CanFinish(), p.CanOwn(), p.CanReview(), want)
		}
	}
}
