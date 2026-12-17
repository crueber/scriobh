package server

import (
	"net/http"
	"strings"

	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/ops"
)

// Book details, /p/{slug}/details (F-023): the book's owner changes its title, subtitle, author, kind and colour after it is made. The
// save is project.update, which is the owner's, so a member who is not the owner is told the page does not exist, as for any page of a
// book they cannot open. The passphrase row and the delete row only link to where those live today (the lock page, the library's book
// menu); nothing here sets either.

func (s *Server) registerDetailsUI(m *http.ServeMux) {
	m.HandleFunc("GET /p/{slug}/details", s.detailsPage)
	s.uiRoute("POST /ui/projects/{id}/details", s.uiDetails)
}

type detailsData struct {
	Project   projects.Project
	Slug, ID  string
	CSRF      string
	Values    map[string]string
	Errors    map[string]string
	Saved     bool
	Protected bool
}

// detailsFields are the form's fields, in the order the page draws them.
var detailsFields = []string{"title", "subtitle", "author_name", "kind", "cover_color"}

func (s *Server) detailsView(r *http.Request, proj projects.Project) detailsData {
	d := detailsData{Project: proj, Slug: proj.Slug, ID: proj.ID, CSRF: authFrom(r.Context()).CSRF, Errors: map[string]string{}, Protected: proj.Protected,
		Values: map[string]string{"title": proj.Title, "subtitle": proj.Subtitle, "author_name": proj.AuthorName, "kind": proj.Kind, "cover_color": proj.CoverColor}}
	return d
}

// detailsProject finds the book and holds the page to its owner. Not the owner is not found.
func (s *Server) detailsProject(w http.ResponseWriter, r *http.Request, byID string) (projects.Project, bool) {
	var proj projects.Project
	var ok bool
	if byID != "" {
		proj, ok = s.goalsProjectByID(w, r, byID)
	} else {
		proj, ok = s.goalsProject(w, r)
	}
	if !ok {
		return proj, false
	}
	if proj.Role != ops.ProjectOwner {
		s.fail(w, r, ops.NotFound("project"))
		return proj, false
	}
	return proj, true
}

func (s *Server) detailsPage(w http.ResponseWriter, r *http.Request) {
	proj, ok := s.detailsProject(w, r, "")
	if !ok {
		return
	}
	d := s.detailsView(r, proj)
	d.Saved = r.URL.Query().Get("saved") == "1"
	pg := s.page(r, "", nil)
	s.render(w, r, http.StatusOK, "details", s.page(r, pg.T("i5.bd.page_title", "title", proj.Title), d))
}

func (s *Server) uiDetails(w http.ResponseWriter, r *http.Request) {
	proj, ok := s.detailsProject(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	in := projects.UpdateIn{ID: proj.ID}
	vals := map[string]string{}
	for _, f := range detailsFields {
		vals[f] = strings.TrimSpace(r.PostFormValue(f))
	}
	title, subtitle, author, kind, colour := vals["title"], vals["subtitle"], vals["author_name"], vals["kind"], vals["cover_color"]
	in.Title, in.Subtitle, in.AuthorName, in.Kind, in.CoverColor = &title, &subtitle, &author, &kind, &colour
	if _, err := s.Reg.Call(r.Context(), s.principal(r), "project.update", in); err != nil {
		e := ops.AsError(err)
		if e.Code != ops.CodeInvalid {
			s.fail(w, r, err)
			return
		}
		d := s.detailsView(r, proj)
		d.Values = vals
		field := e.Field
		if field == "" {
			field = "title"
		}
		d.Errors[field] = e.Message
		pg := s.page(r, "", nil)
		s.render(w, r, http.StatusUnprocessableEntity, "details", s.page(r, pg.T("i5.bd.page_title", "title", proj.Title), d))
		return
	}
	http.Redirect(w, r, "/p/"+proj.Slug+"/details?saved=1", http.StatusSeeOther)
}
