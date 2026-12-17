package server

import (
	"net/url"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/domain/projects"
)

// Book details (F-023) is the owner's page. A member without the owner's role (the role project.update declares) is told the page
// does not exist, and so is a stranger; the save goes through project.update and nowhere else.
func TestBookDetailsIsTheOwnersAndSavesThroughProjectUpdate(t *testing.T) {
	w := newShareWorld(t, nil)
	page := "/p/shared-book/details"
	for _, c := range []struct {
		who  caller
		want int
	}{{w.owner, 200}, {w.editor, 404}, {w.reviewer, 404}, {w.stranger, 404}, {caller{name: "anonymous"}, 303}} {
		if code, _ := w.s.getPage(t, c.who, page); code != c.want {
			t.Errorf("GET as %s: %d, want %d", c.who.name, code, c.want)
		}
	}
	act := "/ui/projects/" + w.pid + "/details"
	vals := url.Values{"title": {"Shared Book"}, "subtitle": {"A novel"}, "author_name": {"Ione"}, "kind": {"novella"}, "cover_color": {projects.CoverPalette[5]}}
	for _, c := range []struct {
		who  caller
		want int
	}{{w.editor, 404}, {w.reviewer, 404}, {w.stranger, 404}} {
		if rec := w.s.postForm(t, c.who, act, vals); rec.Code != c.want {
			t.Errorf("POST as %s: %d, want %d", c.who.name, rec.Code, c.want)
		}
	}
	if loc := follow(t, w.s.postForm(t, w.owner, act, vals)); loc != "/p/shared-book/details?saved=1" {
		t.Fatalf("redirect to %s", loc)
	}
	p := w.callAs(t, w.owner, "project.get", projects.GetIn{ID: w.pid}).(projects.Item).Item
	if p.Subtitle != "A novel" || p.AuthorName != "Ione" || p.Kind != "novella" || p.CoverColor != projects.CoverPalette[5] || p.Slug != "shared-book" {
		t.Errorf("saved: %+v", p)
	}
	_, body := w.s.getPage(t, w.owner, "/p/shared-book/details?saved=1")
	for _, want := range []string{`value="A novel"`, `value="Ione"`, `<option value="novella" selected>`, `value="` + projects.CoverPalette[5] + `" checked`, "Saved.", `href="/p/shared-book/passphrase"`, `href="/ui/projects/` + w.pid + `/menu"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	// every one of the book colours is offered, Heather and Peat among them
	for _, c := range projects.CoverPalette {
		if !strings.Contains(body, `value="`+c+`"`) {
			t.Errorf("the colour %s is not offered", c)
		}
	}
	for _, name := range []string{"Heather", "Peat"} {
		if !strings.Contains(body, ">"+name+"<") {
			t.Errorf("%s is not named", name)
		}
	}
	// a refusal is shown beside its field, with what was typed kept, and nothing was changed
	bad := url.Values{"title": {"   "}, "subtitle": {"Kept subtitle"}, "author_name": {"Ione"}, "kind": {"novel"}, "cover_color": {projects.CoverPalette[0]}}
	rec := w.s.postForm(t, w.owner, act, bad)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), `role="alert"`) || !strings.Contains(rec.Body.String(), `value="Kept subtitle"`) {
		t.Errorf("an empty title: %d", rec.Code)
	}
	bad = url.Values{"title": {"Shared Book"}, "kind": {"epic"}, "cover_color": {"#123456"}}
	if rec := w.s.postForm(t, w.owner, act, bad); rec.Code != 422 {
		t.Errorf("an unknown kind: %d", rec.Code)
	}
	p = w.callAs(t, w.owner, "project.get", projects.GetIn{ID: w.pid}).(projects.Item).Item
	if p.Kind != "novella" || p.Title != "Shared Book" {
		t.Errorf("a refused save changed the book: %+v", p)
	}
}

// The book menu (and the phone's More list) names Book details for the owner only.
func TestBookDetailsIsInTheBookMenuForTheOwner(t *testing.T) {
	w := newShareWorld(t, nil)
	if _, body := w.s.getPage(t, w.owner, "/p/shared-book/goals"); !strings.Contains(body, `href="/p/shared-book/details"`) || !strings.Contains(body, "Book details") {
		t.Error("the owner's book menu does not offer Book details")
	}
	if _, body := w.s.getPage(t, w.editor, "/p/shared-book/goals"); strings.Contains(body, `/p/shared-book/details`) {
		t.Error("an editor's book menu offers Book details")
	}
}

// detailsFixture is the page for the template lint: a plain one, and one with a locked book that shows a refusal and a saved line.
func detailsFixture(protected, refused bool) detailsData {
	pr := ownerFixture(fixtureProjects()[0])
	d := detailsData{Project: pr, Slug: pr.Slug, ID: pr.ID, CSRF: "tok", Protected: protected, Errors: map[string]string{},
		Values: map[string]string{"title": pr.Title, "subtitle": "A novel", "author_name": "Ione", "kind": "novel", "cover_color": projects.CoverPalette[7]}}
	if refused {
		d.Errors["title"], d.Errors["kind"], d.Errors["cover_color"], d.Saved = "This cannot be empty.", "Unknown project kind.", "Pick a colour from the cover palette.", true
	}
	return d
}
