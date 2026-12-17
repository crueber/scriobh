package server

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/crueber/scriobh/internal/ai/analyse"
	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/ops"
)

// The Lab as a screen of its own (Instrument I3, part B), and the screen that tries one alternative's wordings side by side.
//
// Both are pages under a chapter: /p/{slug}/d/{docid}/lab and /p/{slug}/d/{docid}/lab/wordings/{alt}. They draw a shell and
// read and change everything through the existing ops (the Lab marks, the alternative ops), as the writing page does, so no
// op is added. The page is the editor's: the Lab's marks are private to the person who made them and its ops are the
// editor's, so a reader or a reviewer of the project gets 403, a stranger 404, as on every project page.
//
// The one thing computed here is the figure under each wording: how many words, and which of the Lab's local checks (long
// sentence, hedge words, punctuation) mark it. It is analyse.Run, the function ai.lab.analyse runs over a chapter, called
// over the words alone. It reads, replaces no marks and costs nothing.

// labKind is one of the nine kinds of mark: its key (the word the marks carry), the letter drawn in its box, its name, and
// whether it runs here with no model.
type labKind struct {
	Key, Letter, Name string
	Local             bool
}

// labKinds are the nine kinds in the order the legend shows them: the three that run here first.
var labKinds = []labKind{
	{analyse.KindLong, "L", "Long sentence", true},
	{analyse.KindHedge, "H", "Hedge word", true},
	{analyse.KindPunct, "P", "Punctuation", true},
	{"convoluted_sentence", "T", "Tangled sentence", false},
	{"tone_mismatch", "N", "Tone", false},
	{"trim_filler", "−", "Filler", false},
	{"trim_adverbs", "−", "Adverb", false},
	{"trim_repetition", "−", "Repetition", false},
	{"trim_dialogue_tags", "−", "Dialogue tag", false},
}

func labKindOf(key string) labKind {
	for _, k := range labKinds {
		if k.Key == key {
			return k
		}
	}
	return labKind{Key: key, Letter: "?", Name: key}
}

// labPageData is the Lab screen: a shell that lab.js fills from the marks op.
type labPageData struct {
	Project projects.Project
	Slug    string
	CSRF    string
	Doc     *docs.Doc
	Title   string
	AI      aiState
	Kinds   []labKind
}

// labMark is one mark of a wording: its kind, the words it marks and why.
type labMark struct {
	Kind   labKind
	Said   string // the kind's name as it reads in a line
	Quote  string
	Reason string
}

// labFig is the figure under a wording: its words, and the marks the local checks make on it.
type labFig struct {
	Words int
	Marks []labMark
}

// labWording is one wording of an alternative, measured.
type labWording struct {
	ID       string
	Text     string
	Original bool
	Current  bool // the wording the chapter holds now
	Fig      labFig
}

// labWordingsData is the screen that puts the wordings of one alternative side by side.
type labWordingsData struct {
	Project  projects.Project
	Slug     string
	CSRF     string
	Doc      *docs.Doc
	Title    string
	AltID    string
	Scope    string
	Before   string
	After    string
	Wordings []labWording
	Kinds    []labKind
	AI       aiState
	MaxOwn   int
}

// labOwnMax is the longest wording a person may try: a paragraph is the widest thing an alternative covers.
const labOwnMax = 4000

// labMeasure runs the Lab's local checks over a wording, as ai.lab.analyse does over a chapter (the same kinds, the
// project's language, the default sentence length), and counts its words.
func labMeasure(text, lang string) labFig {
	f := labFig{Words: analyse.WordsIn(text)}
	marks, ok := analyse.Run(text, analyse.Options{Kinds: []string{analyse.KindLong, analyse.KindHedge, analyse.KindPunct}, Language: lang})
	if !ok {
		return f
	}
	for _, m := range marks {
		q := strings.TrimSpace(text[m.Start:m.End])
		if q == "" {
			q = "the spacing"
		}
		if utf8.RuneCountInString(q) > 48 {
			q = string([]rune(q)[:48]) + "…"
		}
		f.Marks = append(f.Marks, labMark{Kind: labKindOf(m.Kind), Said: strings.ToLower(labKindOf(m.Kind).Name), Quote: q, Reason: m.Reason})
	}
	return f
}

// labChapter is what both screens need before they draw: the signed-in person, the project, and the chapter, found through
// the ops' own authorization. A project of someone else, a chapter of another project or one in the trash is as missing as
// one that never existed; a member who may only read is refused, because the Lab is the editor's.
func (s *Server) labChapter(w http.ResponseWriter, r *http.Request) (proj projects.Project, doc docs.Doc, ok bool) {
	p := s.principal(r)
	if !p.Authenticated() {
		s.fail(w, r, ops.Unauthenticated())
		return
	}
	pid, found := projects.IDBySlug(r.Context(), s.DB, p.UserID, r.PathValue("slug"))
	if !found {
		s.fail(w, r, ops.NotFound("project"))
		return
	}
	if proj, ok = s.goalsProjectByID(w, r, pid); !ok {
		return
	}
	do, err := s.Reg.Call(r.Context(), p, "doc.get", docs.DocIn{ID: r.PathValue("docid")})
	if err != nil {
		s.fail(w, r, err)
		return proj, doc, false
	}
	doc = do.(docs.Item).Item
	if doc.ProjectID != pid || doc.Trashed {
		s.fail(w, r, ops.NotFound("document"))
		return proj, doc, false
	}
	if proj.Role != ops.ProjectOwner && proj.Role != ops.ProjectEditor {
		s.fail(w, r, ops.Forbidden("The Lab is for the people who edit this project."))
		return proj, doc, false
	}
	return proj, doc, true
}

// labPage is GET /p/{slug}/d/{docid}/lab.
func (s *Server) labPage(w http.ResponseWriter, r *http.Request) {
	proj, doc, ok := s.labChapter(w, r)
	if !ok {
		return
	}
	d := labPageData{Project: proj, Slug: proj.Slug, CSRF: authFrom(r.Context()).CSRF, Doc: &doc, Title: displayTitle(doc.Title), Kinds: labKinds}
	d.AI = s.aiStateOf(r.Context(), s.principal(r), proj.ID)
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, http.StatusOK, "lab", s.page(r, "Checks · "+d.Title, d))
}

// labWordingsPage is GET /p/{slug}/d/{docid}/lab/wordings/{alt}: the wordings of one alternative, each measured.
func (s *Server) labWordingsPage(w http.ResponseWriter, r *http.Request) {
	proj, doc, ok := s.labChapter(w, r)
	if !ok {
		return
	}
	lo, err := s.Reg.Call(r.Context(), s.principal(r), "alternative.list", docs.AltListIn{ID: doc.ID})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var alt *docs.AltOut
	list := lo.(docs.AltListOut)
	for i := range list.Items {
		if list.Items[i].ID == r.PathValue("alt") && list.Items[i].Status == "active" {
			alt = &list.Items[i]
		}
	}
	if alt == nil {
		s.fail(w, r, ops.NotFound("alternative"))
		return
	}
	d := labWordingsData{Project: proj, Slug: proj.Slug, CSRF: authFrom(r.Context()).CSRF, Doc: &doc, Title: displayTitle(doc.Title),
		AltID: alt.ID, Scope: alt.Scope, Before: alt.Before, After: alt.After, Kinds: labKinds, MaxOwn: labOwnMax}
	for _, v := range alt.Variants {
		d.Wordings = append(d.Wordings, labWording{ID: v.ID, Text: v.Text, Original: v.Original, Current: v.ID == alt.ChosenVariantID, Fig: labMeasure(v.Text, proj.Language)})
	}
	d.AI = s.aiStateOf(r.Context(), s.principal(r), proj.ID)
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, http.StatusOK, "lab-wordings", s.page(r, "Try the wordings · "+d.Title, d))
}

// uiLabTry is POST /ui/docs/{id}/lab/try: the figure for words a person is trying, as a fragment. It changes nothing.
func (s *Server) uiLabTry(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	do, err := s.Reg.Call(r.Context(), p, "doc.get", docs.DocIn{ID: r.PathValue("id")})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	doc := do.(docs.Item).Item
	if doc.Trashed {
		s.fail(w, r, ops.NotFound("document"))
		return
	}
	po, err := s.Reg.Call(r.Context(), p, "project.get", projects.GetIn{ID: doc.ProjectID})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	proj := po.(projects.Item).Item.Addressed()
	if proj.Trashed {
		s.fail(w, r, ops.NotFound("project"))
		return
	}
	if proj.Role != ops.ProjectOwner && proj.Role != ops.ProjectEditor {
		s.fail(w, r, ops.Forbidden("The Lab is for the people who edit this project."))
		return
	}
	text := strings.ReplaceAll(r.PostFormValue("text"), "\r\n", "\n")
	if utf8.RuneCountInString(text) > labOwnMax {
		s.fail(w, r, ops.Invalid("text", "That is longer than a wording can be."))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.fragment(w, r, http.StatusOK, "lab-wordings", "lab-fig", labMeasure(text, proj.Language))
}

func (s *Server) registerLabUI(m *http.ServeMux) {
	m.HandleFunc("GET /p/{slug}/d/{docid}/lab", s.labPage)
	m.HandleFunc("GET /p/{slug}/d/{docid}/lab/wordings/{alt}", s.labWordingsPage)
	s.uiRoute("POST /ui/docs/{id}/lab/try", s.uiLabTry)
}
