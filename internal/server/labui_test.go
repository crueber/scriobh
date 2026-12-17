package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/ops"
)

// The Lab's screens (Instrument I3, part B) are pages, not ops, so TestAuthzSweep does not walk them: these tests do, for each route,
// with the people the sweep uses.

func labFixtures() []fixture {
	writer := Page{Title: "Checks", Path: "/p/p-a/d/doc_c/lab", User: fixtureUser("writer"), CSRF: "tok_writer"}
	with := func(title, path string, data any) Page {
		p := writer
		p.Title, p.Path, p.Data = title, path, data
		return p
	}
	pr := ownerFixture(fixtureProjects()[0])
	doc := &docs.Doc{Meta: docs.Meta{ID: "doc_c", ProjectID: pr.ID, Title: "A House With Two Doors"}}
	page := func(on bool) labPageData {
		d := labPageData{Project: pr, Slug: pr.Slug, CSRF: "tok_writer", Doc: doc, Title: doc.Title, Kinds: labKinds, AI: aiState{State: "off"}}
		if on {
			d.AI = aiState{State: "on", Mode: "ask"}
		}
		return d
	}
	words := func(on bool) labWordingsData {
		d := labWordingsData{Project: pr, Slug: pr.Slug, CSRF: "tok_writer", Doc: doc, Title: doc.Title, AltID: "alt_1", Scope: "sentence", Before: "and did not go down to look at it.", After: "Behind her the kettle began to sing.",
			Kinds: labKinds, MaxOwn: labOwnMax, AI: aiState{State: "off"}, Wordings: []labWording{
				{ID: "v1", Text: "There are things you can afford to know slowly.", Original: true, Current: true, Fig: labMeasure("There are things you can afford to know slowly.", "en")},
				{ID: "v2", Text: "A person can afford to know quite a few things slowly.", Fig: labMeasure("A person can afford to know quite a few things slowly.", "en")},
				{ID: "v3", Text: "Some  things you can afford to know slowly.", Fig: labMeasure("Some  things you can afford to know slowly.", "en")}}}
		if on {
			d.AI = aiState{State: "on", Mode: "ask"}
		}
		return d
	}
	return []fixture{
		{"lab", with("Checks", "/p/p-a/d/doc_c/lab", page(false))},
		{"lab", with("Checks", "/p/p-a/d/doc_c/lab", page(true))},
		{"lab-wordings", with("Try the wordings", "/p/p-a/d/doc_c/lab/wordings/alt_1", words(false))},
		{"lab-wordings", with("Try the wordings", "/p/p-a/d/doc_c/lab/wordings/alt_1", words(true))},
	}
}

func labFragmentFixtures() []fragmentFixture {
	return []fragmentFixture{
		{"lab-wordings", "lab-fig", labMeasure("A person can afford to know quite a few things slowly.", "en")},
		{"lab-wordings", "lab-fig", labMeasure("", "en")},
	}
}

func TestLabMeasureIsTheLabsOwnChecks(t *testing.T) {
	// A fada before the mark and curly quotes: the marks are read off the wording itself, in bytes, and quote what they mark.
	f := labMeasure("Níl sé “certain”, perhaps  so.", "en")
	if f.Words != 5 {
		t.Errorf("words: %d", f.Words)
	}
	var kinds []string
	for _, m := range f.Marks {
		kinds = append(kinds, m.Kind.Key+":"+m.Quote)
	}
	got := strings.Join(kinds, " | ")
	if !strings.Contains(got, "hedge_words:perhaps") || !strings.Contains(got, "punctuation_fix:") {
		t.Errorf("marks: %s", got)
	}
	if none := labMeasure("A plain short sentence.", "en"); len(none.Marks) != 0 || none.Words != 4 {
		t.Errorf("a clean wording: %+v", none)
	}
}

func TestAuthzLabPages(t *testing.T) {
	w := newAltWorld(t)
	s := w.s
	slug := ""
	if err := s.DB.Read().QueryRowContext(context.Background(), `SELECT slug FROM projects WHERE id = ?`, w.pid).Scan(&slug); err != nil {
		t.Fatal(err)
	}
	lab := "/p/" + slug + "/d/" + w.did + "/lab"
	wordings := lab + "/wordings/" + w.altID
	for _, path := range []string{lab, wordings} {
		for _, c := range []caller{w.owner, w.editor} {
			rec := s.do(c, "GET", path, "")
			if rec.Code != http.StatusOK {
				t.Errorf("%s as %s: %d", path, c.name, rec.Code)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%s as %s: the page may be cached", path, c.name)
			}
		}
		for _, c := range []caller{w.reviewer, w.reader} {
			if rec := s.do(c, "GET", path, ""); rec.Code != http.StatusForbidden {
				t.Errorf("%s as %s: %d, want 403 (the Lab is the editor's)", path, c.name, rec.Code)
			}
		}
		if rec := s.do(w.stranger, "GET", path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s as a stranger: %d, want 404 so existence does not leak", path, rec.Code)
		}
		if rec := s.do(caller{name: "anonymous"}, "GET", path, ""); rec.Code == http.StatusOK {
			t.Errorf("%s: anonymous opened the page", path)
		}
	}
	// The wordings: the three, the one in the text marked, and the measure of each. A wrong alternative is as missing as any.
	body := s.do(w.owner, "GET", wordings, "").Body.String()
	for _, want := range []string{"In the text now", "still", "hushed", `data-use="` + w.v1 + `"`, `hx-post="/ui/docs/` + w.did + `/lab/try"`, "Words"} {
		if !strings.Contains(body, want) {
			t.Errorf("wordings page lacks %q", want)
		}
	}
	if rec := s.do(w.owner, "GET", lab+"/wordings/alt_none", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an alternative that is not there: %d, want 404", rec.Code)
	}
	if rec := s.do(w.owner, "GET", "/p/"+slug+"/d/doc_00000000000000000000000000/lab", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a chapter that is not there: %d, want 404", rec.Code)
	}
	// Another project's chapter, named through this project's address, is as missing as one that never existed.
	op := ops.Principal{UserID: w.owner.userID, Role: ops.RoleWriter}
	po, err := s.Reg.Call(context.Background(), op, "project.create", projects.CreateIn{Title: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	do, err := s.Reg.Call(context.Background(), op, "doc.create", docs.CreateIn{ProjectID: po.(projects.Item).Item.ID, Title: "Elsewhere"})
	if err != nil {
		t.Fatal(err)
	}
	if rec := s.do(w.owner, "GET", "/p/"+slug+"/d/"+do.(docs.Item).Item.ID+"/lab", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a chapter of another project: %d, want 404", rec.Code)
	}
	// A chapter in the trash has no Lab; a book in the trash has none either.
	tr, err := s.Reg.Call(context.Background(), op, "doc.create", docs.CreateIn{ProjectID: w.pid, Title: "Gone"})
	if err != nil {
		t.Fatal(err)
	}
	gone := tr.(docs.Item).Item.ID
	if _, err := s.Reg.Call(context.Background(), op, "doc.trash", docs.DocIn{ID: gone}); err != nil {
		t.Fatal(err)
	}
	if rec := s.do(w.owner, "GET", "/p/"+slug+"/d/"+gone+"/lab", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a trashed chapter: %d, want 404", rec.Code)
	}
}

func TestAuthzLabTry(t *testing.T) {
	w := newAltWorld(t)
	s := w.s
	path := "/ui/docs/" + w.did + "/lab/try"
	before := w.rev(t)
	form := url.Values{"text": {"A person can afford to know quite a few things slowly."}}
	rec := s.post(t, w.owner, path, form, "", true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hedge word") || !strings.Contains(rec.Body.String(), "quite") {
		t.Errorf("owner: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the figure may be cached")
	}
	if rec := s.post(t, w.editor, path, form, "", true); rec.Code != http.StatusOK {
		t.Errorf("editor: %d", rec.Code)
	}
	for _, c := range []caller{w.reviewer, w.reader} {
		if rec := s.post(t, c, path, form, "", true); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", c.name, rec.Code)
		}
	}
	if rec := s.post(t, w.stranger, path, form, "", true); rec.Code != http.StatusNotFound {
		t.Errorf("stranger: %d, want 404", rec.Code)
	}
	if rec := s.post(t, w.owner, path, form, "-", true); rec.Code != http.StatusForbidden {
		t.Errorf("no CSRF token: %d, want 403", rec.Code)
	}
	if rec := s.post(t, caller{name: "anonymous"}, path, form, "", true); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d, want 401", rec.Code)
	}
	if rec := s.post(t, w.owner, path, url.Values{"text": {strings.Repeat("x", labOwnMax+1)}}, "", true); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("too long: %d, want 422", rec.Code)
	}
	// It reads and writes nothing: the chapter is as it was.
	if got := w.rev(t); got != before {
		t.Errorf("the chapter's revision went from %d to %d", before, got)
	}
}
