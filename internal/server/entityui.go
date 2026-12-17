package server

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/crueber/scriobh/internal/domain/canons"
	"github.com/crueber/scriobh/internal/domain/entities"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/domain/search"
	"github.com/crueber/scriobh/internal/domain/timeline"
	"github.com/crueber/scriobh/internal/ops"
	"github.com/crueber/scriobh/internal/text"
)

// The Canon: a Canon's entities as a list, a sheet each, the field definitions they can hold, merging
// two of them, and an export of the lot. Every page is built from the entity ops and every change goes through
// them; a person with no project open can do all of it at /c/{slug}/.... The project's own view of the same
// entities (what it overrides, what it links) is in entityproj.go.

type entityKind struct{ ID, Plural, Singular string }

var entityKinds = []entityKind{
	{"character", "Characters", "Character"},
	{"place", "Places", "Place"},
	{"item", "Items", "Item"},
	{"org", "Organisations", "Organisation"},
	{"concept", "Concepts", "Concept"},
}

func kindSingular(k string) string {
	for _, x := range entityKinds {
		if x.ID == k {
			return x.Singular
		}
	}
	return k
}

func kindPlural(k string) string {
	for _, x := range entityKinds {
		if x.ID == k {
			return x.Plural
		}
	}
	return k
}

func validKind(k string) bool {
	for _, x := range entityKinds {
		if x.ID == k {
			return true
		}
	}
	return false
}

var entityIDPattern = regexp.MustCompile(`^ent_[0-9A-Za-z]+$`)

const entityPageSize = 50

// canonEditable reports whether the caller may change what a Canon holds: an editor or owner of one that is not in
// the trash (the ops refuse writes to a trashed one). An archived Canon stays writable: an archive is a shelf, as
// it is for projects, and the pages only say so.
func canonEditable(c canons.Canon) bool {
	return (c.Role == "owner" || c.Role == "editor") && !c.Trashed
}

func roleWords(role string) string {
	switch role {
	case "owner":
		return "an owner"
	case "editor":
		return "an editor"
	}
	return "a reader"
}

// ---- the list -----------------------------------------------------------------------------------------------

type entityRow struct {
	ID, Kind, KindLabel, Name, Summary, Color string
	Aliases                                   []string
	MatchedIn                                 string
	Parts                                     []snipPart
	Trashed                                   bool
}

type entityListData struct {
	Canon     canons.Canon
	Slug      string
	CSRF      string
	CanEdit   bool
	Kinds     []entityKind
	Kind, Q   string
	State     string
	Rows      []entityRow
	Total     int
	Searching bool
	Next      string // the address of the next page, empty on the last
	Prev      string
	Error     string
	Field     string
	Values    map[string]string
	Degraded  bool
	Empty     bool // the Canon holds no entities at all
	Saved     string
	SavedText string
	RoleWords string
	QEsc      string // Q, escaped for use in an address
	Src       string // the address that answers with just the list, for a live refresh
	Live      bool
	View      string // "tiles" (the gallery) or "list"
	KindWord  string // the plural word of the kind filter, for the count line
}

func colorOK(c string) string {
	if len(c) == 7 && c[0] == '#' {
		return c
	}
	return ""
}

func (s *Server) entityListView(r *http.Request, c canons.Canon) (entityListData, error) {
	p := s.principal(r)
	q := r.URL.Query()
	d := entityListData{Canon: c, Slug: c.Slug, CSRF: authFrom(r.Context()).CSRF, CanEdit: canonEditable(c), Kinds: entityKinds,
		Kind: q.Get("kind"), Q: strings.TrimSpace(q.Get("q")), State: "live", Values: map[string]string{}, RoleWords: roleWords(c.Role)}
	d.QEsc = url.QueryEscape(d.Q)
	d.Src = fragSrc(r, "/c/"+c.Slug+"/entities")
	if !validKind(d.Kind) {
		d.Kind = ""
	}
	d.KindWord = strings.ToLower(kindPlural(d.Kind))
	d.View = "tiles"
	if q.Get("view") == "list" {
		d.View = "list"
	}
	if q.Get("state") == "trashed" && d.CanEdit {
		d.State = "trashed"
	}
	base := url.Values{}
	if d.Kind != "" {
		base.Set("kind", d.Kind)
	}
	if d.Q != "" {
		base.Set("q", d.Q)
	}
	if d.State == "trashed" {
		base.Set("state", "trashed")
	}
	if d.View == "list" {
		base.Set("view", "list")
	}
	if d.Q != "" {
		d.Searching = true
		off := 0
		if n, err := strconv.Atoi(q.Get("offset")); err == nil && n > 0 {
			off = n
		}
		out, err := s.Reg.Call(r.Context(), p, "search.canon", search.CanonQueryIn{ID: c.ID, Q: d.Q, Limit: 25, Offset: off})
		if err != nil {
			e := ops.AsError(err)
			if e.Code != ops.CodeInvalid {
				return d, err
			}
			d.Error, d.Field = e.Message, "q"
			return d, nil
		}
		res := out.(search.CanonQueryOut)
		d.Total, d.Degraded = res.Total, res.Degraded
		for _, h := range res.Items {
			if d.Kind != "" && h.Kind != d.Kind {
				continue
			}
			d.Rows = append(d.Rows, entityRow{ID: h.EntityID, Kind: h.Kind, KindLabel: kindSingular(h.Kind), Name: h.Name, MatchedIn: h.MatchedIn, Parts: snippetParts(h.SnippetHTML)})
		}
		if res.NextOffset > 0 {
			nv := cloneValues(base)
			nv.Set("offset", strconv.Itoa(res.NextOffset))
			d.Next = "/c/" + c.Slug + "/entities?" + nv.Encode()
		}
		if off > 0 {
			pv := cloneValues(base)
			if prev := off - 25; prev > 0 {
				pv.Set("offset", strconv.Itoa(prev))
			}
			d.Prev = "/c/" + c.Slug + "/entities?" + pv.Encode()
		}
		return d, nil
	}
	cursor := q.Get("cursor")
	out, err := s.Reg.Call(r.Context(), p, "entity.list", entities.ListIn{ID: c.ID, Kind: d.Kind, State: d.State, Limit: entityPageSize, Cursor: cursor})
	if err != nil {
		return d, err
	}
	res := out.(entities.ListOut)
	d.Total = res.Total
	for _, e := range res.Items {
		d.Rows = append(d.Rows, entityRow{ID: e.ID, Kind: e.Kind, KindLabel: kindSingular(e.Kind), Name: e.Name, Summary: e.Summary, Aliases: e.Aliases, Color: colorOK(e.Color), Trashed: e.Trashed})
	}
	if res.NextCursor != "" {
		nv := cloneValues(base)
		nv.Set("cursor", res.NextCursor)
		d.Next = "/c/" + c.Slug + "/entities?" + nv.Encode()
	}
	d.Empty = d.Kind == "" && d.State == "live" && cursor == "" && res.Total == 0
	return d, nil
}

// fragSrc is the address of this page's list-only answer: the same query, plus frag=1, without a one-off notice.
func fragSrc(r *http.Request, path string) string {
	v := cloneValues(r.URL.Query())
	v.Set("frag", "1")
	v.Del("saved")
	return path + "?" + v.Encode()
}

func cloneValues(v url.Values) url.Values {
	o := url.Values{}
	for k, x := range v {
		o[k] = append([]string(nil), x...)
	}
	return o
}

func (s *Server) entitiesPage(w http.ResponseWriter, r *http.Request) {
	c, ok := s.canonBySlug(w, r)
	if !ok {
		return
	}
	d, err := s.entityListView(r, c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d.Saved = r.URL.Query().Get("saved")
	d.SavedText = entitySaved[d.Saved]
	d.Live = true
	if r.URL.Query().Get("frag") == "1" {
		w.Header().Set("Cache-Control", "private, no-cache")
		s.fragment(w, r, http.StatusOK, "entity-list", "entity-list", d)
		return
	}
	s.render(w, r, http.StatusOK, "entities", s.page(r, "Entities of "+c.Name, d))
}

// uiEntityCreate adds an entity from the list page.
func (s *Server) uiEntityCreate(w http.ResponseWriter, r *http.Request) {
	c, ok := s.entCanonByID(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	name, kind := strings.TrimSpace(r.PostFormValue("name")), r.PostFormValue("kind")
	out, err := s.Reg.Call(r.Context(), s.principal(r), "entity.create", entities.CreateIn{ID: c.ID, Kind: kind, Name: name})
	if err != nil {
		e := ops.AsError(err)
		if e.Code != ops.CodeInvalid && e.Code != ops.CodeConflict {
			s.fail(w, r, err)
			return
		}
		d, verr := s.entityListView(r, c)
		if verr != nil {
			s.fail(w, r, verr)
			return
		}
		d.Error, d.Field = e.Message, e.Field
		if e.Code == ops.CodeConflict {
			d.Field = "name"
		}
		d.Values = map[string]string{"name": name, "kind": kind}
		s.render(w, r, http.StatusUnprocessableEntity, "entities", s.page(r, "Entities of "+c.Name, d))
		return
	}
	if r.PostFormValue("again") == "1" {
		// No fragment: the browser focuses the name box (autofocus) only on a load, not on a jump to an anchor.
		http.Redirect(w, r, "/c/"+c.Slug+"/entities?saved=again", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/c/"+c.Slug+"/e/"+out.(entities.Item).Item.ID+"?saved=created&edit=1", http.StatusSeeOther) // a new entry has nothing to read yet
}

// ---- the sheet ---------------------------------------------------------------------------------------------

type fieldRow struct {
	entities.FieldDef
	Value string
	Rows  int
	Multi bool // a text field that holds a paragraph: a text area; every other text field is one line
}

// longFormKeys are the starter fields that hold a paragraph rather than a word or a phrase.
var longFormKeys = map[string]bool{"appearance": true, "voice": true, "wants": true, "fears": true, "secrets": true, "arc": true, "history": true, "description": true}

// multiline reports whether a text field wants a text area: it is a long-form field, or its value already runs over
// a line.
func multiline(key, value string) bool {
	return longFormKeys[key] || strings.Contains(value, "\n") || utf8.RuneCountInString(value) > 100
}

// entryGrid is a sheet's fields as the grid draws them (F-1261): every field the kind defines, in its place, filled or as a quiet
// slot to type into. When more than emptyLimit are empty, the first emptyShown of them stay in their places and the rest sit behind
// one "Show N more fields" row, so the writer sees at once that they exist and how many.
type entryGrid struct {
	Fields, More  []fieldRow
	Filled, Total int
}

const (
	emptyShown = 6
	emptyLimit = 8
)

// fieldRows is how many lines a text field starts with: its own lines and its wrapping, at most eight. It grows with what is typed
// where the browser can size it by its content, and starts at this where it cannot.
func fieldRows(v string) int {
	n := 1
	for _, ln := range strings.Split(v, "\n") {
		if w := (utf8.RuneCountInString(ln) + 55) / 56; w > 1 {
			n += w - 1
		}
	}
	n += strings.Count(v, "\n")
	if n > 8 {
		n = 8
	}
	return n
}

// gridOf lays the fields out. A reader's grid (ro) holds the filled fields only.
func gridOf(rows []fieldRow, ro bool) entryGrid {
	g := entryGrid{Total: len(rows)}
	empty := 0
	for _, f := range rows {
		if f.Value == "" {
			empty++
		} else {
			g.Filled++
		}
	}
	seen := 0
	for _, f := range rows {
		f.Rows = fieldRows(f.Value)
		switch {
		case f.Value != "":
			g.Fields = append(g.Fields, f)
		case ro:
		case empty > emptyLimit && seen >= emptyShown:
			seen++
			g.More = append(g.More, f)
		default:
			seen++
			g.Fields = append(g.Fields, f)
		}
	}
	return g
}

type relRow struct {
	entities.Relation
	Phrase string // "mother of Máire", read from this entity's side
}

type linkTarget struct{ ID, Title string }

type entityPageData struct {
	Canon     canons.Canon
	Slug      string
	CSRF      string
	CanEdit   bool
	E         entities.Detail
	Kind      string
	Color     string
	RoleWords string
	SavedText string
	BodyHTML  template.HTML
	Fields    []fieldRow
	Orphans   []fieldRow // values under keys with no definition (kept, shown read-only)
	Relations []relRow
	Swatches  []projects.PaletteSwatch
	Projects  []linkTarget
	Kinds     []string
	Saved     string
	Followed  bool
	Merged    string
	Error     string
	Scope     string // which form the error belongs to: details, alias, relation, link
	Field     string
	Values    map[string]string
	Collision *entityCollision
	Conflict  *entityConflict
	Live      bool
	Where     *whereData
	Origs     map[string]string // the hashes of the words the page began with, kept by a page that came back with a refusal
	// Editing is the form: an entry opens read first (docs/FEATURES.md F-1410) and the form is behind its Edit button (?edit=1). A page that
	// comes back with a refusal, and the one a new entry lands on, are the form.
	Editing    bool
	Events     []entryEvent // what happens to it in the story, in story order, for the read page
	EventsMore int          // events beyond the ones listed
}

// entryEvent is one line of "On the timeline": an event this entry took part in or happened at.
type entryEvent struct{ ID, Title, When, Place, With, Href string }

// entryEventsMax is how many of an entry's events the read page lists before it points at the timeline.
const entryEventsMax = 8

// entryEvents lists the events an entry took part in, from the timeline's own listing with its entity filter. A failure is no more than a
// missing section: the page is the entry, and the timeline is another page.
func (s *Server) entryEvents(r *http.Request, c canons.Canon, e entities.Detail) (evs []entryEvent, more int) {
	out, err := s.Reg.Call(r.Context(), s.principal(r), "timeline.event.list", timeline.ListIn{ID: c.ID, Entity: e.ID, Limit: entryEventsMax})
	if err != nil {
		return nil, 0
	}
	res := out.(timeline.ListOut)
	for _, ev := range res.Items {
		row := entryEvent{ID: ev.ID, Title: ev.Title, When: tlWhen(ev.StoryDate, ev.StoryDateEnd), Href: tlEventURL(c.Slug, ev.ID)}
		if ev.StoryDate == "" && ev.StoryLabel != "" {
			row.When = ev.StoryLabel
		}
		if ev.Location != nil && ev.Location.ID != e.ID {
			row.Place = ev.Location.Name
		}
		var with []string
		for _, pp := range ev.Participants {
			if pp.Entity.ID != e.ID {
				with = append(with, pp.Entity.Name)
			}
		}
		if len(with) > 3 {
			with = with[:3]
		}
		row.With = strings.Join(with, ", ")
		evs = append(evs, row)
	}
	if res.Total > len(evs) {
		more = res.Total - len(evs)
	}
	return evs, more
}

// Grid is the fields of the sheet an editor sees, GridRO the filled ones for a person who may not edit, and Words the length of the
// description: what the shared entry component draws.
func (d entityPageData) Grid() entryGrid   { return gridOf(d.Fields, false) }
func (d entityPageData) GridRO() entryGrid { return gridOf(d.Fields, true) }
func (d entityPageData) Words() int        { return len(strings.Fields(d.E.Body)) }

// OrigKeys are the form keys whose starting words the page keeps, for a save that changes only what was changed.
func (d entityPageData) OrigKeys() []string {
	keys := []string{"name", "sort_name", "summary", "body", "color"}
	for _, f := range d.Fields {
		keys = append(keys, "f."+f.Key)
	}
	return keys
}

// Orig is the hash of a field's words as the page began with them: a page that came back with a refusal keeps the one it was sent with.
func (d entityPageData) Orig(key string) string {
	if h, ok := d.Origs[key]; ok {
		return h
	}
	return lkHash(entityValue(d.E.Entity, key))
}

type entityCollision struct{ ID, Name, Via string }

type entityConflict struct {
	Revision int
	Theirs   entities.Detail
}

var entitySaved = map[string]string{
	"created":   "The entity is added.",
	"again":     "The entity is added. The name box is ready for the next one.",
	"saved":     "Saved.",
	"alias":     "Another name added.",
	"unalias":   "Name removed.",
	"relation":  "Relationship added.",
	"unrelate":  "Relationship removed.",
	"trashed":   "Moved to the trash. Its name and aliases are free for other entities now.",
	"restored":  "Restored from the trash.",
	"linked":    "Linked into the project.",
	"fieldsset": "Field saved.",
}

func (s *Server) entityInCanon(w http.ResponseWriter, r *http.Request, c canons.Canon, id string) (entities.Detail, bool) {
	if !entityIDPattern.MatchString(id) {
		s.fail(w, r, ops.NotFound("entity"))
		return entities.Detail{}, false
	}
	out, err := s.Reg.Call(r.Context(), s.principal(r), "entity.get", entities.GetIn{ID: id})
	if err != nil {
		s.fail(w, r, err)
		return entities.Detail{}, false
	}
	e := out.(entities.DetailItem).Item
	// An entity of another Canon is as missing here as one that never existed.
	if e.CanonID != c.ID {
		s.fail(w, r, ops.NotFound("entity"))
		return entities.Detail{}, false
	}
	return e, true
}

func (s *Server) entitySheetView(r *http.Request, c canons.Canon, e entities.Detail) (entityPageData, error) {
	p := s.principal(r)
	d := entityPageData{Canon: c, Slug: c.Slug, CSRF: authFrom(r.Context()).CSRF, CanEdit: canonEditable(c), E: e, Kind: kindSingular(e.Kind), Color: colorOK(e.Color), RoleWords: roleWords(c.Role),
		Swatches: projects.Swatches(), Values: map[string]string{}, Live: true}
	d.BodyHTML = template.HTML(text.RenderHTML(e.Body, text.HTMLOptions{HeadingShift: 2}))
	if !e.Trashed {
		d.Where = s.whereAcross(r, e.ID)
		if d.Where != nil {
			d.Where.Compact = true
		}
	}
	fo, err := s.Reg.Call(r.Context(), p, "entity.field.list", entities.FieldListIn{ID: c.ID, Kind: e.Kind})
	if err != nil {
		return d, err
	}
	seen := map[string]bool{}
	for _, f := range fo.(entities.FieldListOut).Items {
		seen[f.Key] = true
		rows := 2
		d.Fields = append(d.Fields, fieldRow{FieldDef: f, Value: e.Fields[f.Key], Rows: rows, Multi: multiline(f.Key, e.Fields[f.Key])})
	}
	var orphan []string
	for k := range e.Fields {
		if !seen[k] && e.Fields[k] != "" {
			orphan = append(orphan, k)
		}
	}
	sort.Strings(orphan)
	for _, k := range orphan {
		d.Orphans = append(d.Orphans, fieldRow{FieldDef: entities.FieldDef{Key: k, Label: k, Type: "text"}, Value: e.Fields[k]})
	}
	for _, rel := range e.Relations {
		d.Relations = append(d.Relations, relRow{Relation: rel, Phrase: rel.Label + " " + rel.OtherName})
	}
	if d.CanEdit {
		d.Kinds = []string{"family", "ally", "rival", "mentor", "romantic", "member", "custom"}
		if po, perr := s.Reg.Call(r.Context(), p, "project.list", projects.ListIn{}); perr == nil {
			n := 0
			for _, pr := range addressedProjects(po.(projects.ListOut).Items) {
				if (pr.Role == ops.ProjectOwner || pr.Role == ops.ProjectEditor) && n < 100 {
					d.Projects = append(d.Projects, linkTarget{ID: pr.ID, Title: pr.Title})
					n++
				}
			}
		}
	}
	return d, nil
}

func (s *Server) entitySheetPage(w http.ResponseWriter, r *http.Request) {
	c, ok := s.canonBySlug(w, r)
	if !ok {
		return
	}
	e, ok := s.entityInCanon(w, r, c, r.PathValue("id"))
	if !ok {
		return
	}
	if e.RedirectedFrom != "" {
		// The old id of a merged entity: go to the survivor's own address and say so.
		http.Redirect(w, r, "/c/"+c.Slug+"/e/"+e.ID+"?followed=1", http.StatusSeeOther)
		return
	}
	d, err := s.entitySheetView(r, c, e)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	d.Editing = d.CanEdit && !e.Trashed && q.Get("edit") == "1"
	if !d.Editing {
		d.Events, d.EventsMore = s.entryEvents(r, c, e)
	}
	d.Saved = q.Get("saved")
	d.SavedText = entitySaved[d.Saved]
	d.Followed = q.Get("followed") == "1"
	if m := q.Get("merged"); entityIDPattern.MatchString(m) {
		d.Merged = m
	}
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, http.StatusOK, "entity", s.page(r, e.Name+" · "+c.Name, d))
}

// entityFail shows a refused change beside the form it came from, in plain words, with what the person typed kept.
// A stale revision keeps their text and offers the two ways out.
func (s *Server) entityFail(w http.ResponseWriter, r *http.Request, c canons.Canon, id, scope string, err error) {
	e := ops.AsError(err)
	if e.Code != ops.CodeInvalid && e.Code != ops.CodeConflict {
		s.fail(w, r, err)
		return
	}
	out, gerr := s.Reg.Call(r.Context(), s.principal(r), "entity.get", entities.GetIn{ID: id})
	if gerr != nil {
		s.fail(w, r, gerr)
		return
	}
	cur := out.(entities.DetailItem).Item
	d, verr := s.entitySheetView(r, c, cur)
	if verr != nil {
		s.fail(w, r, verr)
		return
	}
	d.Error, d.Field, d.Scope = e.Message, e.Field, scope
	d.Editing = d.CanEdit && !cur.Trashed
	d.Origs = map[string]string{}
	for k, v := range r.PostForm {
		if len(v) > 0 && k != "_csrf" {
			d.Values[k] = v[0]
			if strings.HasPrefix(k, "o.") {
				d.Origs[strings.TrimPrefix(k, "o.")] = v[0]
			}
		}
	}
	if scope == "details" && r.PostForm.Has("name") {
		// Keep what the person typed in the details form, not what is saved.
		d.E.Name, d.E.SortName, d.E.Summary = d.Values["name"], d.Values["sort_name"], d.Values["summary"]
		d.E.Body = strings.ReplaceAll(d.Values["body"], "\r\n", "\n")
		if _, ok := d.Values["color"]; ok {
			d.E.Color = colorOK(d.Values["color"])
		}
		for i := range d.Fields {
			if v, ok := d.Values["f."+d.Fields[i].Key]; ok {
				d.Fields[i].Value = v
			}
		}
	}
	if e.Code == ops.CodeConflict && e.Data != nil {
		if rev, ok := e.Data["revision"]; ok {
			n := 0
			switch v := rev.(type) {
			case int:
				n = v
			case float64:
				n = int(v)
			}
			d.Conflict = &entityConflict{Revision: n, Theirs: cur}
			d.Error = "This entity changed since you opened it. Your text is kept below. Keep yours to replace theirs, or use theirs to start again from what is saved."
		} else if oid, ok := e.Data["entity_id"].(string); ok {
			name, _ := e.Data["name"].(string)
			via, _ := e.Data["via"].(string)
			d.Collision = &entityCollision{ID: oid, Name: name, Via: via}
		}
	}
	s.render(w, r, http.StatusUnprocessableEntity, "entity", s.page(r, cur.Name+" · "+c.Name, d))
}

func (s *Server) sheetRedirect(w http.ResponseWriter, r *http.Request, c canons.Canon, id, saved, anchor string) {
	u := "/c/" + c.Slug + "/e/" + id + "?saved=" + url.QueryEscape(saved)
	switch saved {
	case "alias", "unalias", "relation", "unrelate": // these are made in the form, so the form is where the person is
		u += "&edit=1"
	}
	if anchor != "" {
		u += "#" + anchor
	}
	http.Redirect(w, r, u, http.StatusSeeOther)
}

// entityCanon finds the Canon an entity-addressed UI route belongs to, through entity.get (which
// authorizes: a stranger gets the 404 a missing entity gets).
func (s *Server) entityCanon(w http.ResponseWriter, r *http.Request, id string) (canons.Canon, bool) {
	if !entityIDPattern.MatchString(id) {
		s.fail(w, r, ops.NotFound("entity"))
		return canons.Canon{}, false
	}
	out, err := s.Reg.Call(r.Context(), s.principal(r), "entity.get", entities.GetIn{ID: id})
	if err != nil {
		s.fail(w, r, err)
		return canons.Canon{}, false
	}
	return s.entCanonByID(w, r, out.(entities.DetailItem).Item.CanonID)
}

func intPtr(n int) *int { return &n }

// entCanonByID reads one Canon through canon.get, which authorizes: a stranger gets the 404 a missing one gets.
func (s *Server) entCanonByID(w http.ResponseWriter, r *http.Request, id string) (canons.Canon, bool) {
	return s.canonByID(w, r, id)
}

// uiEntity applies one action of the sheet; the path names it.
func (s *Server) uiEntity(w http.ResponseWriter, r *http.Request) {
	id, action := r.PathValue("id"), r.PathValue("action")
	c, ok := s.entityCanon(w, r, id)
	if !ok {
		return
	}
	p := s.principal(r)
	ctx := r.Context()
	var err error
	scope := "details"
	switch action {
	case "save":
		in := entityUpdateFromForm(r, id)
		if _, err = s.Reg.Call(ctx, p, "entity.update", in); err == nil {
			s.sheetRedirect(w, r, c, id, "saved", "")
			return
		}
	case "alias":
		scope = "alias"
		if _, err = s.Reg.Call(ctx, p, "entity.alias.add", entities.AliasAddIn{ID: id, Alias: r.PostFormValue("alias"), Notes: r.PostFormValue("notes")}); err == nil {
			s.sheetRedirect(w, r, c, id, "alias", "aliases")
			return
		}
	case "unalias":
		if _, err = s.Reg.Call(ctx, p, "entity.alias.remove", entities.AliasRemoveIn{ID: id, AliasID: r.PostFormValue("alias_id")}); err == nil {
			s.sheetRedirect(w, r, c, id, "unalias", "aliases")
			return
		}
	case "relation":
		scope = "relation"
		other := strings.TrimSpace(r.PostFormValue("other"))
		toID := ""
		if entityIDPattern.MatchString(other) {
			toID = other
		} else if other != "" {
			var lo any
			if lo, err = s.Reg.Call(ctx, p, "entity.list", entities.ListIn{ID: c.ID, Name: other}); err == nil {
				if items := lo.(entities.ListOut).Items; len(items) > 0 {
					toID = items[0].ID
				} else {
					err = ops.Invalid("other", "No entity in this Canon has that name or alias. Type the name exactly as it is written on the other sheet.")
				}
			}
		} else {
			err = ops.Invalid("other", "Name the other entity.")
		}
		if err == nil {
			_, err = s.Reg.Call(ctx, p, "entity.relation.add", entities.RelationAddIn{ID: id, ToEntityID: toID, Kind: r.PostFormValue("kind"), Label: r.PostFormValue("label"),
				InverseLabel: r.PostFormValue("inverse_label"), Symmetric: formBool(r, "symmetric"), Notes: r.PostFormValue("notes")})
		}
		if err == nil {
			s.sheetRedirect(w, r, c, id, "relation", "relations")
			return
		}
	case "unrelate":
		if _, err = s.Reg.Call(ctx, p, "entity.relation.remove", entities.RelationRemoveIn{ID: id, RelationID: r.PostFormValue("relation_id")}); err == nil {
			s.sheetRedirect(w, r, c, id, "unrelate", "relations")
			return
		}
	case "trash":
		scope = "trash"
		if _, err = s.Reg.Call(ctx, p, "entity.trash", entities.StateIn{ID: id}); err == nil {
			s.sheetRedirect(w, r, c, id, "trashed", "")
			return
		}
	case "restore":
		scope = "trash"
		if _, err = s.Reg.Call(ctx, p, "entity.restore", entities.StateIn{ID: id}); err == nil {
			s.sheetRedirect(w, r, c, id, "restored", "")
			return
		}
	case "link":
		scope = "link"
		if _, err = s.Reg.Call(ctx, p, "project.entity.link.add", entities.LinkIn{ID: r.PostFormValue("project_id"), EntityID: id}); err == nil {
			s.sheetRedirect(w, r, c, id, "linked", "link")
			return
		}
	default:
		err = ops.Invalid("", "That form was not recognised.")
	}
	s.entityFail(w, r, c, id, scope, err)
}

// entityUpdateFromForm is the entity.update input of a form that edits a sheet, by the names the full page uses (name, sort_name,
// summary, body, color, f.<key>, base_revision). It sets only what the form sent: a sidebar form has no name, sort name or colour
// and must not blank them, and a field it does not carry is left as it is. The full page sends everything, so it sets everything.
func entityUpdateFromForm(r *http.Request, id string) entities.UpdateIn {
	in := entities.UpdateIn{ID: id, Fields: map[string]any{}}
	// A form that says the words it began with (o.<key>, their hashes) saves only the fields that are not as they began: a field the
	// writer did not touch is left as it is now, which may be what someone else has made it since.
	same := func(key string) bool {
		o := r.PostForm.Get("o." + key)
		if o == "" {
			return false
		}
		for _, h := range strings.Split(o, ",") {
			if h == lkHash(lkNorm(key, r.PostForm.Get(key))) {
				return true
			}
		}
		return false
	}
	str := func(key string, into **string, f func(string) string) {
		if r.PostForm.Has(key) && !same(key) {
			v := f(r.PostForm.Get(key))
			*into = &v
		}
	}
	id1 := func(v string) string { return v }
	str("name", &in.Name, id1)
	str("sort_name", &in.SortName, id1)
	str("summary", &in.Summary, id1)
	str("body", &in.Body, func(v string) string { return strings.ReplaceAll(v, "\r\n", "\n") })
	str("color", &in.Color, id1)
	if rev, err := strconv.Atoi(r.PostForm.Get("base_revision")); err == nil && rev > 0 {
		in.BaseRevision = &rev
	}
	for k, v := range r.PostForm {
		if strings.HasPrefix(k, "f.") && len(v) > 0 && !same(k) {
			in.Fields[strings.TrimPrefix(k, "f.")] = strings.TrimSpace(v[0])
		}
	}
	return in
}

// uiMarkdownPreview renders a Markdown draft with the same whitelist renderer the HTML export uses: raw HTML is
// shown as text, links keep only safe addresses, images are notes, and nothing is fetched. The answer is a fragment.
func (s *Server) uiMarkdownPreview(w http.ResponseWriter, r *http.Request) {
	md := r.PostFormValue("body")
	if len(md) > 256<<10 {
		s.fail(w, r, ops.Invalid("body", "That is too long to preview."))
		return
	}
	d := struct{ HTML template.HTML }{template.HTML(text.RenderHTML(md, text.HTMLOptions{HeadingShift: 2}))}
	w.Header().Set("Cache-Control", "no-store")
	s.fragment(w, r, http.StatusOK, "entity-preview", "entity-preview", d)
}

func fmtCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
