package server

import (
	"strconv"
	"strings"

	"github.com/crueber/scriobh/internal/i18n"
)

// projectTabs is what the project's tab strip needs: the project, the document a
// "Write" tab returns to, and which tab is the current page.
type projectTabs struct{ Slug, Write, Active, Role, Lang string }

// T is a message for the project menu, in the page's language (English when the page did not say).
func (t projectTabs) T(key string) string {
	if t.Lang == "" {
		return i18n.Default.T("en", key)
	}
	return i18n.Default.T(t.Lang, key)
}

// Section is the bar's word that the current page belongs to (docs/FEATURES.md F-1370): "write", "arrange" (Outline, Cards,
// Board and Timeline), "canon" (Characters & places: the Canon and its entries), "research" (notes, attachments, the
// scratchpad), "review" (comments across the book, sharing, people, Reading mode and Git) or "finish" (Compile and what it
// makes: Cover, Editions, Static site and Kindle). A page that lives in the book menu (Goals, Search, Search by meaning, the
// Writing partner, Webhooks) or has no section yet (the passphrase) belongs to none, so the bar marks no word.
func (t projectTabs) Section() string {
	switch t.Active {
	case "write":
		return "write"
	case "outline", "cards", "board", "timeline":
		return "arrange"
	case "canon":
		return "canon"
	case "research", "files", "scratch":
		return "research"
	case "review", "share", "people", "read", "git":
		return "review"
	case "compile", "cover", "editions", "site", "kindle":
		return "finish"
	}
	return ""
}

// InBookMenu reports whether the current page is one the book menu (the arrow beside the book's name) holds.
func (t projectTabs) InBookMenu() bool {
	switch t.Active {
	case "goals", "details", "search", "semantic", "ai", "import", "webhooks":
		return true
	}
	return false
}

// CanFinish is true for the roles that can open Compile: the owner and an editor (and a page that passed no role).
func (t projectTabs) CanFinish() bool { return t.Role == "" || t.Role == "owner" || t.Role == "editor" }

// CanReview is true for every role but a reader, who is told plainly that review is not theirs (reviewui.go): the bar offers Review
// to the owner, an editor and a reviewer (a reviewer's Review is the reading view), as the project menu always did.
func (t projectTabs) CanReview() bool { return t.Role != "reader" }

// CanOwn is true for the owner (and a page that passed no role).
func (t projectTabs) CanOwn() bool { return t.Role == "" || t.Role == "owner" }

// inLang gives the menu the page's language.
func inLang(lang string, t projectTabs) projectTabs { t.Lang = lang; return t }

// ptabs is the data of the project tabs and menu. A page that knows the caller's role passes it, and the menu then offers
// only what that role can use (Review to a reviewer and up, Compile to an editor and up, Share links to the owner); without
// one the menu offers everything, as before.
func ptabs(slug, docID, active string, role ...string) projectTabs {
	w := "/p/" + slug
	if docID != "" {
		w += "/d/" + docID
	}
	r := ""
	if len(role) > 0 {
		r = role[0]
	}
	return projectTabs{Slug: slug, Write: w, Active: active, Role: r}
}

// commas formats a count with thousands separators, as the editor shows it.
func commas(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// statuses are the document statuses in working order, with their words.
var statusOrder = []string{"idea", "outline", "draft", "revise", "done"}

func statusLabel(s string) string {
	switch s {
	case "idea":
		return "Idea"
	case "outline":
		return "Outline"
	case "draft":
		return "Draft"
	case "revise":
		return "Revise"
	case "done":
		return "Done"
	}
	return s
}

func docKindLabel(kind string) string {
	switch kind {
	case "part":
		return "Part"
	case "chapter":
		return "Chapter"
	case "scene":
		return "Scene"
	case "note":
		return "Note"
	case "front_matter":
		return "Front matter"
	case "back_matter":
		return "Back matter"
	}
	return "Document"
}
