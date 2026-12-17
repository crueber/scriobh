package server

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/crueber/scriobh/internal/domain/canons"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/ops"
)

// The Canon screens that are about the Canon itself: the library's list of them, the dialog that makes
// one, the overview page with its people and references, and the state changes (archive, trash, restore, delete
// for good). Everything is read and written through the canon.* ops; the sentences are written here. Who may
// see a Canon at all is the op's answer: a person who is not on it gets the same 404 as for one that does not
// exist, and nothing on these pages says which.

// ---- words -------------------------------------------------------------------------------------

var compRoleWords = map[string]string{
	"owner":  "You own this Canon. You can change everything in it, decide who has access, archive it, and delete it.",
	"editor": "You can read everything in this Canon and add or change its entities and research. You cannot share it, archive it, or delete it.",
	"reader": "You can read everything in this Canon. You cannot change anything in it.",
}

var canonSaved = map[string]string{
	"created":     "The Canon is made. Add entities, research and people from its tabs.",
	"updated":     "Saved.",
	"archived":    "Archived. It stays readable, and the projects that use it still do.",
	"unarchived":  "Brought back to the list.",
	"trashed":     "Moved to the trash. Projects stop showing its entities until you restore it.",
	"restored":    "Taken out of the trash.",
	"purged":      "Deleted for good.",
	"member-add":  "The person now has access.",
	"member-role": "The role is changed.",
	"member-out":  "The person no longer has access to this Canon. What they wrote is kept, and their place on projects is not changed.",
	"ref-add":     "Referenced. Its entities are now readable here, and cannot be changed from here.",
	"ref-remove":  "No longer referenced.",
}

func flashText(m map[string]string, q url.Values) string { return m[q.Get("saved")] }

// canonNoSuchPerson is the one answer for every address that cannot be added, whatever the reason.
const canonNoSuchPerson = "No one with that address can be added. Check the address, and that the person has signed in to Scríobh before."

// ---- the library's Canons ----------------------------------------------------------------

type canonsData struct {
	Items     []canons.Canon
	State     string // active, archived or trashed
	CSRF      string
	IsWriter  bool
	SavedText string
	Error     string
}

func canonState(r *http.Request) string {
	switch v := r.URL.Query().Get("state"); v {
	case canons.StateArchived, canons.StateTrashed:
		return v
	}
	if v := r.FormValue("view"); v == canons.StateArchived || v == canons.StateTrashed {
		return v
	}
	return canons.StateActive
}

func (s *Server) canonsData(r *http.Request, state string) (canonsData, error) {
	p := s.principal(r)
	out, err := s.Reg.Call(r.Context(), p, "canon.list", canons.ListIn{State: state})
	if err != nil {
		return canonsData{}, err
	}
	return canonsData{Items: s.addressedAll(r, out.(canons.ListOut).Items), State: state, CSRF: authFrom(r.Context()).CSRF,
		IsWriter: p.Role == ops.RoleAdmin || p.Role == ops.RoleWriter}, nil
}

func (s *Server) canonsPage(w http.ResponseWriter, r *http.Request) {
	if !s.principal(r).Authenticated() {
		s.fail(w, r, ops.Unauthenticated())
		return
	}
	d, err := s.canonsData(r, canonState(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d.SavedText = flashText(canonSaved, r.URL.Query())
	s.render(w, r, http.StatusOK, "canons", s.page(r, "Canons", d))
}

// ---- making one -------------------------------------------------------------------------------

type canonNewData struct {
	CSRF     string
	Values   map[string]string
	Errors   map[string]string
	Projects []projects.Project // projects the caller owns that have no primary Canon yet
	Status   int
}

func (s *Server) canonNewData(r *http.Request) canonNewData {
	d := canonNewData{CSRF: authFrom(r.Context()).CSRF, Values: map[string]string{"kind": "fiction", "starter": "1"}, Errors: map[string]string{}}
	p := s.principal(r)
	out, err := s.Reg.Call(r.Context(), p, "project.list", projects.ListIn{})
	if err != nil {
		return d
	}
	n := 0
	for _, pr := range addressedProjects(out.(projects.ListOut).Items) {
		if n >= 50 || (pr.Role != ops.ProjectOwner && p.Role != ops.RoleAdmin) {
			continue
		}
		w, err := s.Reg.Call(r.Context(), p, "project.canon.get", canons.ProjectIn{ID: pr.ID})
		if err != nil || w.(canons.WiringItem).Item.HasPrimary {
			continue
		}
		d.Projects = append(d.Projects, pr)
		n++
	}
	return d
}

func (s *Server) canonNewForm(w http.ResponseWriter, r *http.Request) {
	if !s.principal(r).Authenticated() {
		s.fail(w, r, ops.Unauthenticated())
		return
	}
	d := s.canonNewData(r)
	if v := r.URL.Query().Get("project"); v != "" {
		d.Values["project_id"] = v
	}
	if isHTMX(r) {
		s.fragment(w, r, http.StatusOK, "canon-forms", "canon-new", d)
		return
	}
	s.render(w, r, http.StatusOK, "canon-new", s.page(r, "New Canon", d))
}

func (s *Server) uiCanonCreate(w http.ResponseWriter, r *http.Request) {
	in := canons.CreateIn{Name: r.PostFormValue("name"), Kind: r.PostFormValue("kind"), Description: r.PostFormValue("description"), ProjectID: r.PostFormValue("project_id")}
	starter := r.PostFormValue("starter") == "1"
	in.StarterFields = &starter
	out, err := s.Reg.Call(r.Context(), s.principal(r), "canon.create", in)
	if err != nil {
		e := ops.AsError(err)
		if e.Code != ops.CodeInvalid && e.Code != ops.CodeConflict {
			s.fail(w, r, err)
			return
		}
		d := s.canonNewData(r)
		d.Values = map[string]string{"name": r.PostFormValue("name"), "kind": r.PostFormValue("kind"), "description": r.PostFormValue("description"), "project_id": r.PostFormValue("project_id")}
		if starter {
			d.Values["starter"] = "1"
		}
		field := e.Field
		if field == "" {
			field = "form"
		}
		d.Errors[field] = e.Message
		if isHTMX(r) {
			s.fragment(w, r, http.StatusUnprocessableEntity, "canon-forms", "canon-new", d)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, "canon-new", s.page(r, "New Canon", d))
		return
	}
	s.cRedirect(w, r, "/c/"+out.(canons.Item).Item.Slug+"?saved=created")
}

// cRedirect sends the whole page on: a form in the dialog answers with HX-Redirect so the page is not drawn
// inside the dialog.
func (s *Server) cRedirect(w http.ResponseWriter, r *http.Request, to string) {
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", to)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// ---- the overview ------------------------------------------------------------------------------

type canonOverview struct {
	Canon      canons.Canon
	Detail     canons.Detail
	Slug       string
	CSRF       string
	IsOwner    bool
	CanEdit    bool
	RoleWords  string
	Members    []canons.Member
	ShowPeople bool // the member list is the owner's to see
	RefChoices []canons.Canon
	SavedText  string
	Error      string
	Field      string
	Values     map[string]string
	ProjAddr   map[string]string // the address of each book listed under "Projects that use it", for the link to its wiring page
}

func (s *Server) canonOverviewData(r *http.Request, c canons.Canon) (canonOverview, error) {
	p := s.principal(r)
	ctx := r.Context()
	out, err := s.Reg.Call(ctx, p, "canon.get", canons.GetIn{ID: c.ID})
	if err != nil {
		return canonOverview{}, err
	}
	det := out.(canons.DetailItem).Item
	det.Canon = s.addressed(r, det.Canon)
	d := canonOverview{Canon: det.Canon, Detail: det, Slug: det.Slug, CSRF: authFrom(ctx).CSRF, Values: map[string]string{},
		IsOwner: det.Role == "owner", CanEdit: canonEditable(det.Canon), RoleWords: compRoleWords[det.Role]}
	if len(det.Projects) > 0 {
		if po, err := s.Reg.Call(ctx, p, "project.list", projects.ListIn{State: projects.StateAll}); err == nil {
			d.ProjAddr = map[string]string{}
			for _, pr := range po.(projects.ListOut).Items {
				d.ProjAddr[pr.ID] = pr.Address
			}
		}
	}
	if d.IsOwner {
		mo, err := s.Reg.Call(ctx, p, "canon.member.list", canons.MemberListIn{ID: c.ID})
		if err == nil {
			d.Members, d.ShowPeople = mo.(canons.MemberListOut).Items, true
		}
		lo, err := s.Reg.Call(ctx, p, "canon.list", canons.ListIn{})
		if err == nil {
			have := map[string]bool{c.ID: true}
			for _, ref := range det.References {
				have[ref.CanonID] = true
			}
			for _, o := range lo.(canons.ListOut).Items {
				if !have[o.ID] {
					d.RefChoices = append(d.RefChoices, o)
				}
			}
		}
	}
	return d, nil
}

func (s *Server) canonPage(w http.ResponseWriter, r *http.Request) {
	c, ok := s.canonBySlug(w, r)
	if !ok {
		return
	}
	d, err := s.canonOverviewData(r, c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d.SavedText = flashText(canonSaved, r.URL.Query())
	s.render(w, r, http.StatusOK, "canon", s.page(r, c.Name, d))
}

func (s *Server) canonOverviewFail(w http.ResponseWriter, r *http.Request, c canons.Canon, msg, field string) {
	d, err := s.canonOverviewData(r, c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d.Error, d.Field = msg, field
	for k, v := range r.PostForm {
		if len(v) > 0 && k != "_csrf" {
			d.Values[k] = v[0]
		}
	}
	s.render(w, r, http.StatusUnprocessableEntity, "canon", s.page(r, c.Name, d))
}

// uiCanon applies one action of the overview page or of a card. The path names it.
func (s *Server) uiCanon(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c, ok := s.canonByID(w, r, id)
	if !ok {
		return
	}
	p, ctx := s.principal(r), r.Context()
	action := r.PathValue("action")
	back := "/c/" + c.Slug
	var err error
	saved := action
	switch action {
	case "archive", "unarchive", "trash", "restore":
		_, err = s.Reg.Call(ctx, p, "canon."+action, canons.StateIn{ID: id})
		saved = map[string]string{"archive": "archived", "unarchive": "unarchived", "trash": "trashed", "restore": "restored"}[action]
		if v := r.PostFormValue("view"); v != "" {
			back = "/canons"
			if v != canons.StateActive {
				back += "?state=" + url.QueryEscape(v)
			}
		}
	case "update":
		name, kind, desc := r.PostFormValue("name"), r.PostFormValue("kind"), r.PostFormValue("description")
		_, err = s.Reg.Call(ctx, p, "canon.update", canons.UpdateIn{ID: id, Name: &name, Kind: &kind, Description: &desc})
		saved = "updated"
		if err == nil {
			if o, gerr := s.Reg.Call(ctx, p, "canon.get", canons.GetIn{ID: id}); gerr == nil { // the address follows a name only if the slug did
				back = "/c/" + s.addressed(r, o.(canons.DetailItem).Item.Canon).Slug
			}
		}
	case "member-add":
		_, err = s.Reg.Call(ctx, p, "canon.member.add", canons.MemberAddIn{ID: id, Email: r.PostFormValue("email"), Role: r.PostFormValue("role")})
		if e := ops.AsError(err); err != nil && e.Code == ops.CodeNotFound {
			s.canonOverviewFail(w, r, c, canonNoSuchPerson, "email")
			return
		}
		saved = "member-add"
	case "member-role":
		_, err = s.Reg.Call(ctx, p, "canon.member.update", canons.MemberUpdateIn{ID: id, UserID: r.PostFormValue("user_id"), Role: r.PostFormValue("role")})
		saved = "member-role"
	case "member-remove":
		_, err = s.Reg.Call(ctx, p, "canon.member.remove", canons.MemberRemoveIn{ID: id, UserID: r.PostFormValue("user_id")})
		saved = "member-out"
	case "ref-add":
		_, err = s.Reg.Call(ctx, p, "canon.ref.add", canons.CanonRefAddIn{ID: id, TargetID: r.PostFormValue("target_id")})
		saved = "ref-add"
	case "ref-remove":
		_, err = s.Reg.Call(ctx, p, "canon.ref.remove", canons.CanonRefRemoveIn{ID: id, TargetID: r.PostFormValue("target_id")})
		saved = "ref-remove"
	default:
		err = ops.Invalid("", "That form was not recognised.")
	}
	if err != nil {
		e := ops.AsError(err)
		switch e.Code {
		case ops.CodeInvalid, ops.CodeConflict:
			s.canonOverviewFail(w, r, c, e.Message, e.Field)
		default:
			s.fail(w, r, err)
		}
		return
	}
	sep := "?"
	if strings.Contains(back, "?") {
		sep = "&"
	}
	s.cRedirect(w, r, back+sep+"saved="+saved)
}

// ---- delete for good -------------------------------------------------------------------------------

type canonPurgeData struct {
	C      canons.Canon
	Detail canons.Detail
	CSRF   string
	Error  string
	Typed  string
}

func (s *Server) canonPurgeData(r *http.Request, id string) (canonPurgeData, error) {
	out, err := s.Reg.Call(r.Context(), s.principal(r), "canon.get", canons.GetIn{ID: id})
	if err != nil {
		return canonPurgeData{}, err
	}
	det := out.(canons.DetailItem).Item
	det.Canon = s.addressed(r, det.Canon)
	return canonPurgeData{C: det.Canon, Detail: det, CSRF: authFrom(r.Context()).CSRF}, nil
}

func (s *Server) canonPurgeForm(w http.ResponseWriter, r *http.Request) {
	if !s.principal(r).Authenticated() {
		s.fail(w, r, ops.Unauthenticated())
		return
	}
	d, err := s.canonPurgeData(r, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if d.C.Role != "owner" {
		s.fail(w, r, ops.Forbidden("Only the owner can delete a Canon."))
		return
	}
	if isHTMX(r) {
		s.fragment(w, r, http.StatusOK, "canon-forms", "canon-purge", d)
		return
	}
	s.render(w, r, http.StatusOK, "canon-purge", s.page(r, "Delete "+d.C.Name, d))
}

func (s *Server) uiCanonPurge(w http.ResponseWriter, r *http.Request) {
	d, err := s.canonPurgeData(r, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Every project that uses it is named in the request exactly as the page listed it; the op refuses a list that
	// no longer matches, and nothing is deleted then.
	var ids []string
	for _, u := range d.Detail.Projects {
		ids = append(ids, u.ID)
	}
	_, err = s.Reg.Call(r.Context(), s.principal(r), "canon.purge", canons.PurgeIn{ID: d.C.ID, ConfirmName: r.PostFormValue("confirm_name"), DetachProjects: ids, HiddenProjects: d.Detail.HiddenProjects})
	if err != nil {
		e := ops.AsError(err)
		if e.Code != ops.CodeInvalid && e.Code != ops.CodeConflict {
			s.fail(w, r, err)
			return
		}
		d.Error, d.Typed = e.Message, r.PostFormValue("confirm_name")
		if isHTMX(r) {
			s.fragment(w, r, http.StatusUnprocessableEntity, "canon-forms", "canon-purge", d)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, "canon-purge", s.page(r, "Delete "+d.C.Name, d))
		return
	}
	s.cRedirect(w, r, "/canons?state=trashed&saved=purged")
}

// registerCanons adds the Canon pages and the routes behind their buttons.
func (s *Server) registerCanons(m *http.ServeMux) {
	m.HandleFunc("GET /canons", s.canonsPage)
	m.HandleFunc("GET /ui/canons/new", s.canonNewForm)
	s.uiRoute("POST /ui/canons", s.uiCanonCreate)
	m.HandleFunc("GET /c/{slug}", s.canonPage)
	m.HandleFunc("GET /ui/canons/{id}/purge", s.canonPurgeForm)
	s.uiRoute("POST /ui/canons/{id}/purge", s.uiCanonPurge)
	s.uiRoute("POST /ui/canons/{id}/{action}", s.uiCanon)
	s.registerProjectCanon(m)
	s.registerCanonManage(m)
}
