package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/entities"
	"github.com/crueber/scriobh/internal/domain/scenes"
	"github.com/crueber/scriobh/internal/ops"
)

// The cast of Edit mode's left side (Instrument I6 part A, F-1369): the scene's head (who tells it, where, when) and one compact entry for each
// name of the Canon in the chapter, then the entries the chapter links but does not name. It is a view of the same panel as the drawer's
// Characters & places word, under /ui/projects/{id}/lookup (?view=cast&doc=...), made from the ops the drawer's scene head already calls
// (scene.entities, entity.get), and an entry opens in place through the panel's own entry view (?entity=), so it saves as the drawer's does.
// Nothing here names an entry the caller may not read: scene.entities leaves those out and says so.

const lkCastMax = 40 // the entries drawn; a chapter that names more says how many are left

// lkCastRef is the point of view or the place of the scene: the entry it is linked to, or the words kept in the document.
type lkCastRef struct {
	Brief *lkCastItem
	Text  string
}

// lkCastItem is one entry of the cast, compact.
type lkCastItem struct {
	ID, Name, Kind, KindLabel, Color, Summary string
	Overridden, Ambiguous                     bool
	Names                                     string   // the words that name it, for the strip (js/edit.js looks for them in the text)
	Alias                                     string   // its first other name, drawn after the kind
	Count, Explicit                           int      // named in the text, and [[linked]]
	Roles                                     []string // pov, location, mentioned
	Rels                                      []string // "sibling of Wenna Harrow", at most three
	More                                      int      // the relations not drawn
	CountText                                 string
}

// lkCast is the cast view.
type lkCast struct {
	DocID, DocTitle string
	Pov, Place      lkCastRef
	When            string
	CanEdit         bool
	Named, Linked   []lkCastItem
	Left            int // entries not drawn, past lkCastMax
	Hidden          bool
	Indexing        bool
}

func (s *Server) lkFillCast(w http.ResponseWriter, r *http.Request, c lkCtx, v *lookupView, doc docs.Doc, q url.Values) bool {
	v.View, v.Mode = "cast", "cast"
	if g := lkGate(c); g != "" {
		v.Mode = g
		return true
	}
	p := s.principal(r)
	so, err := s.Reg.Call(r.Context(), p, "scene.entities", scenes.EntitiesIn{ID: doc.ID})
	if err != nil {
		s.fail(w, r, err)
		return false
	}
	sc := so.(scenes.EntitiesOut)
	ca := &lkCast{DocID: doc.ID, DocTitle: doc.Title, When: strings.TrimSpace(doc.StoryDate), CanEdit: c.projEditor(), Hidden: sc.Hidden, Indexing: sc.Indexing}
	if ca.DocTitle == "" {
		ca.DocTitle = v.T("nav.untitled")
	}
	if sc.Pov != nil {
		ca.Pov.Brief = &lkCastItem{ID: sc.Pov.ID, Name: sc.Pov.Name}
	} else {
		ca.Pov.Text = sc.PovText
	}
	if sc.Location != nil {
		ca.Place.Brief = &lkCastItem{ID: sc.Location.ID, Name: sc.Location.Name}
	} else {
		ca.Place.Text = sc.LocationText
	}
	if ca.When != "" && strings.TrimSpace(doc.StoryDateEnd) != "" {
		ca.When += " – " + strings.TrimSpace(doc.StoryDateEnd)
	}
	for i, it := range sc.Items {
		if i >= lkCastMax {
			ca.Left = len(sc.Items) - lkCastMax
			break
		}
		b := it.Entity
		li := lkCastItem{ID: b.ID, Name: b.Name, Kind: b.Kind, KindLabel: kindSingular(b.Kind), Color: colorOK(b.Color), Summary: b.Summary, Overridden: b.Overridden,
			Ambiguous: it.Ambiguous, Count: it.Count, Explicit: it.Explicit, Roles: it.Roles}
		names := []string{b.Name}
		if eo, err := s.Reg.Call(r.Context(), p, "entity.get", entities.GetIn{ID: b.ID}); err == nil {
			det := eo.(entities.DetailItem).Item
			for _, a := range det.Aliases {
				names = append(names, a.Alias)
				if li.Alias == "" {
					li.Alias = a.Alias
				}
			}
			for _, rel := range det.Relations {
				if len(li.Rels) == 3 {
					li.More++
					continue
				}
				li.Rels = append(li.Rels, rel.Label+" "+rel.OtherName)
			}
		}
		if b, err := json.Marshal(names); err == nil {
			li.Names = string(b)
		}
		switch {
		case it.Count == 1:
			li.CountText = v.T("edit.named_once")
		case it.Count > 1:
			li.CountText = v.T("edit.named_n", "n", it.Count)
		}
		if it.Count > 0 || it.Explicit > 0 {
			ca.Named = append(ca.Named, li)
		} else {
			ca.Linked = append(ca.Linked, li)
		}
	}
	v.Cast = ca
	return true
}

// uiLookupCast answers ?view=cast&doc=: the scene's head and its cast, as one fragment.
func (s *Server) lkCastPage(w http.ResponseWriter, r *http.Request, c lkCtx, v lookupView, q url.Values) {
	doc, ok := s.lkDoc(w, r, c, q.Get("doc"))
	if !ok {
		return
	}
	if doc.Kind == "research" {
		s.fail(w, r, ops.NotFound("document"))
		return
	}
	if !s.lkFillCast(w, r, c, &v, doc, q) {
		return
	}
	s.lkWrite(w, r, http.StatusOK, v, "lk-cast")
}
