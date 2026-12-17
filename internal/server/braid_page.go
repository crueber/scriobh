package server

import (
	"net/http"
	"net/url"

	"github.com/crueber/scriobh/internal/domain/canons"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/domain/timeline"
	"github.com/crueber/scriobh/internal/ops"
)

// The braid page and the sheet an event opens in. The page is /p/{slug}/timeline: drawn by default, and as a table with
// ?view=table (the old addresses with an order, a filter or a page still give the table). The sheet is the event's form
// over the drawing, read from /ui/projects/{id}/timeline/sheet, which names the book so that a person with no access to it
// is told nothing, and which only opens an event the book's own timeline holds.

// tlDrawn says which of the page's two views a request asks for.
func tlDrawn(q url.Values) bool {
	switch q.Get("view") {
	case "table":
		return false
	case "drawn":
		return true
	}
	for _, k := range []string{"order", "entity", "from", "to", "offset"} {
		if q.Has(k) {
			return false
		}
	}
	return true
}

// tlBraid reads what the drawing needs beyond the timeline view: the book's scenes, as the outline holds them, and the check
// when it is asked for. A drawing with more marks than can be read is not made; the table is shown with a line that says so.
func (s *Server) tlBraid(r *http.Request, proj projects.Project, d *tlProjData, out timeline.ViewOut, f tlFilter, lo, hi string, check bool) error {
	ctx, p := r.Context(), s.principal(r)
	ov, err := s.outlineFor(r, proj.ID, "")
	if err != nil {
		return err
	}
	in := brIn{Slug: proj.Slug, ProjectID: proj.ID, Rows: ov.Rows, View: out, Filter: f, Lo: lo, Hi: hi, CanEdit: d.CanEdit}
	var newHref string
	if d.CanEdit {
		if wo, err := s.Reg.Call(ctx, p, "project.canon.get", canons.ProjectIn{ID: proj.ID}); err == nil {
			wiring := wo.(canons.WiringItem).Item
			editable := map[string]bool{}
			eventCanons := map[string]string{}
			var canonIDs []string
			if wiring.Primary != nil {
				canonIDs = append(canonIDs, wiring.Primary.CanonID)
			}
			for _, ref := range wiring.References {
				canonIDs = append(canonIDs, ref.CanonID)
			}
			hasEvents := false
			for _, it := range out.Items {
				if it.Kind == "event" {
					hasEvents = true
					break
				}
			}
			for _, cid := range canonIDs {
				co, err := s.Reg.Call(ctx, p, "canon.get", canons.GetIn{ID: cid})
				if err != nil {
					continue
				}
				c := co.(canons.DetailItem).Item.Canon
				if !canonEditable(c) {
					continue
				}
				editable[c.ID] = true
				if wiring.Primary != nil && c.ID == wiring.Primary.CanonID {
					newHref = tlEventURL(s.addressed(r, c).Slug, "new")
				}
				if hasEvents {
					for off := 0; ; {
						eo, err := s.Reg.Call(ctx, p, "timeline.event.list", timeline.ListIn{ID: c.ID, Limit: timeline.ListMax, Offset: off})
						if err != nil {
							break
						}
						lout := eo.(timeline.ListOut)
						for _, ev := range lout.Items {
							eventCanons[ev.ID] = c.ID
						}
						if lout.NextOffset == 0 || len(lout.Items) == 0 {
							break
						}
						off = lout.NextOffset
					}
				}
			}
			in.EditableCanons = editable
			in.EventCanons = eventCanons
		}
	}
	if check {
		co, err := s.Reg.Call(ctx, p, "timeline.check", timeline.CheckIn{ID: proj.ID})
		if err != nil {
			return err
		}
		ck := buildCheck(co.(timeline.CheckOut), tlLinker{ProjectSlug: proj.Slug, EntityBase: "/p/" + url.PathEscape(proj.Slug) + "/timeline"}, true)
		ck.numberFindings()
		d.Check = &ck
		in.Check = &ck
	}
	br := buildBraid(in)
	if br.Over {
		d.Capped = br.Marks
		d.Check = nil // the table's own check panel asks for it again
		return nil
	}
	d.Drawn, d.Braid = true, br
	names := map[string]string{}
	for _, e := range d.Entities {
		names[e.ID] = e.Name
	}
	d.FilterText = brFilterText(d.Filter, lo, hi, names)
	q := f.values()
	q.Set("view", "drawn")
	d.CheckHref = "?" + q.Encode()
	if !check {
		q.Set("check", "1")
		d.CheckHref = "?" + q.Encode()
	}
	if newHref != "" {
		d.NewSheet, d.NewHref = brSheet(proj.ID, ""), newHref
	}
	return nil
}

// tlSheetProject is the book a form in the sheet names, when the person can open it. The form carries the id so that the answer
// is the sheet again and not a redirect to the Canon's page; nothing is ever redirected to what the request names.
func (s *Server) tlSheetProject(r *http.Request) string {
	id := r.PostFormValue("sheet")
	if id == "" {
		return ""
	}
	po, err := s.Reg.Call(r.Context(), s.principal(r), "project.get", projects.GetIn{ID: id})
	if err != nil || po.(projects.Item).Item.Addressed().Trashed {
		return ""
	}
	return id
}

// tlSheetPage opens the form of one event, or the form for a new one, as a fragment for the sheet.
func (s *Server) tlSheetPage(w http.ResponseWriter, r *http.Request) {
	proj, ok := s.tlProject(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	ctx, p, q := r.Context(), s.principal(r), r.URL.Query()
	var c canons.Canon
	var d tlEventData
	if q.Get("new") == "1" {
		wo, err := s.Reg.Call(ctx, p, "project.canon.get", canons.ProjectIn{ID: proj.ID})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		pr := wo.(canons.WiringItem).Item.Primary
		if pr == nil {
			s.fail(w, r, ops.NotFound("canon"))
			return
		}
		if c, ok = s.tlCanonDetail(w, r, pr.CanonID); !ok {
			return
		}
		d = s.tlEventBase(r, c)
		d.New = true
		if !d.CanEdit {
			s.fail(w, r, ops.Forbidden("Only editors of this Canon can add events. "+d.Why))
			return
		}
	} else {
		id := q.Get("event")
		if !reTLID.MatchString(id) {
			s.fail(w, r, ops.NotFound("event"))
			return
		}
		vo, err := s.Reg.Call(ctx, p, "timeline.project.view", timeline.ViewIn{ID: proj.ID})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		held := false
		for _, it := range vo.(timeline.ViewOut).Items {
			held = held || it.Key == "event:"+id
		}
		if !held {
			s.fail(w, r, ops.NotFound("event"))
			return
		}
		e, err := s.tlEventGet(r, id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if c, ok = s.tlCanonDetail(w, r, e.CanonID); !ok {
			return
		}
		d = s.tlEventBase(r, c)
		d.E, d.V = e, tlFormOf(e)
	}
	d.Sheet = proj.ID
	if err := s.tlEventFill(r, &d, q.Get("book")); err != nil {
		s.fail(w, r, err)
		return
	}
	s.tlSheetReply(w, r, http.StatusOK, d)
}

// tlSheetReply draws the sheet's fragment. Nothing in it is cached: it shows what was just saved.
func (s *Server) tlSheetReply(w http.ResponseWriter, r *http.Request, status int, d tlEventData) {
	w.Header().Set("Cache-Control", "no-store")
	s.fragment(w, r, status, "timeline-parts", "tl-sheet", d)
}

// tlSheetAfter answers a form of the sheet that worked: the event as it now is, with what was done said at the top, and a header
// that tells the page its drawing is out of date.
func (s *Server) tlSheetAfter(w http.ResponseWriter, r *http.Request, project string, id, saved, book string) {
	e, err := s.tlEventGet(r, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	c, ok := s.tlCanonDetail(w, r, e.CanonID)
	if !ok {
		return
	}
	d := s.tlEventBase(r, c)
	d.E, d.V, d.Sheet, d.Saved = e, tlFormOf(e), project, tlSaved(saved)
	if err := s.tlEventFill(r, &d, book); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("X-Braid", "changed")
	s.tlSheetReply(w, r, http.StatusOK, d)
}
