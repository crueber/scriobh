package server

import (
	"net/http"
	"strings"

	"github.com/crueber/scriobh/internal/domain/canons"
	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/ops"
)

// Shared parts of the Canon pages (/c/{slug}/...): finding the Canon a person means, and the tabs and
// crumb every one of those pages shows. A Canon page is built from ops only, like every page: what the person
// may see is whatever canon.get answers, and a Canon they are not a member of is a 404.

// compTabs is what the Canon tab strip needs: the slug and which tab is the current page.
type compTabs struct{ Slug, Active string }

func ctabs(slug, active string) compTabs { return compTabs{Slug: slug, Active: active} }

// A Canon's address. Slugs are unique per owner, so two Canons a person can read may share one (their own
// "Cosmos" and an administrator's "Cosmos" they edit). /c/{slug} stays the address of the person's own or of the only
// readable match; any other Canon whose slug is ambiguous among the ones they can read is addressed
// /c/{slug}~{last six characters of its id}. Everything that links to a Canon takes its address from here, and the
// resolver accepts both forms.

// canonSuffix is the part of an id that tells two Canons of one slug apart.
func canonSuffix(id string) string {
	if len(id) > 6 {
		return id[len(id)-6:]
	}
	return id
}

// canonAddressMap gives each Canon of the readable set its address, by id.
func canonAddressMap(items []canons.Canon) map[string]string {
	n := map[string]int{}
	for _, c := range items {
		n[c.Slug]++
	}
	m := make(map[string]string, len(items))
	for _, c := range items {
		m[c.ID] = c.Slug
		if n[c.Slug] > 1 && c.Role != "owner" {
			m[c.ID] = c.Slug + "~" + canonSuffix(c.ID)
		}
	}
	return m
}

// canonAddresses reads the set the caller can open and addresses it.
func (s *Server) canonAddresses(r *http.Request) map[string]string {
	a := authFrom(r.Context())
	cacheable := a.cache != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead)
	if cacheable {
		a.cache.mu.Lock()
		if a.cache.canonDone {
			m := a.cache.canonAddrs
			a.cache.mu.Unlock()
			return m
		}
		a.cache.mu.Unlock()
	}
	out, err := s.Reg.Call(r.Context(), s.principal(r), "canon.list", canons.ListIn{State: canons.StateAll})
	if err != nil {
		return nil
	}
	m := canonAddressMap(out.(canons.ListOut).Items)
	if cacheable {
		a.cache.mu.Lock()
		a.cache.canonAddrs, a.cache.canonDone = m, true
		a.cache.mu.Unlock()
	}
	return m
}

// addressed returns c with its Slug replaced by its address, so every page built from it links to the right one.
func (s *Server) addressed(r *http.Request, c canons.Canon) canons.Canon {
	if a, ok := s.canonAddresses(r)[c.ID]; ok {
		c.Slug = a
	}
	return c
}

// addressedAll does the same for a list, with one read of the set.
func (s *Server) addressedAll(r *http.Request, items []canons.Canon) []canons.Canon {
	m := s.canonAddresses(r)
	for i := range items {
		if a, ok := m[items[i].ID]; ok {
			items[i].Slug = a
		}
	}
	return items
}

// pickCanon finds the one an address names in the readable set (nil when there is none).
func pickCanon(items []canons.Canon, address string) *canons.Canon {
	slug, suffix := address, ""
	if i := strings.LastIndex(address, "~"); i > 0 {
		slug, suffix = address[:i], address[i+1:]
	}
	var found *canons.Canon
	for i := range items {
		if items[i].Slug != slug || (suffix != "" && canonSuffix(items[i].ID) != suffix) {
			continue
		}
		if found == nil || (items[i].Role == "owner" && found.Role != "owner") {
			found = &items[i]
		}
	}
	return found
}

// canonBanner is the quiet line every /c/{address}/... page of a Canon that is in the trash or on the shelf
// carries: what state it is in, and for an owner the one button that changes it.
type canonBanner struct {
	Kind  string // trashed or archived
	ID    string
	Owner bool
	CSRF  string
}

// canonBack is the line at the top of a Canon page that goes back to the writing: where the person was last writing among the
// books that use this Canon.
type canonBack struct {
	Href, Project, Doc string
	HasDoc             bool   // the last document is named; an untitled one has an empty Doc
	Slug, Role         string // the book's address and the caller's role in it: the Canon's pages draw that book's bar (Characters & places current)
}

// canonNav reads the Canon of a /c/ page, quietly, for the banner of one in the trash or on the shelf, and for the way back to the book
// the person was last writing in. One list of the Canons serves both.
func (s *Server) canonNav(r *http.Request) (*canonBanner, *canonBack) {
	rest := strings.TrimPrefix(r.URL.Path, "/c/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	if rest == "" {
		return nil, nil
	}
	out, err := s.Reg.Call(r.Context(), s.principal(r), "canon.list", canons.ListIn{State: canons.StateAll})
	if err != nil {
		return nil, nil
	}
	c := pickCanon(out.(canons.ListOut).Items, rest)
	if c == nil {
		return nil, nil
	}
	var back *canonBack
	if r.Method == http.MethodGet && !isHTMX(r) && !isFetch(r) {
		back = s.canonBackTo(r, c.ID)
	}
	if !c.Trashed && !c.Archived {
		return nil, back
	}
	kind := "archived"
	if c.Trashed {
		kind = "trashed"
	}
	return &canonBanner{Kind: kind, ID: c.ID, Owner: c.Role == "owner", CSRF: authFrom(r.Context()).CSRF}, back
}

// bookCookie names the book a person last went from into its Canon. It holds an address only, nothing is trusted from it: canonBackTo
// uses it when the address is one of the books that use the Canon and that the caller can open, and ignores it otherwise.
const bookCookie = "scriobh_book"

// canonBackTo is the way back to writing from a Canon's pages: the book the caller opened most recently among the ones that use it
// and that the caller can open, and its last document. The link is made from what the server knows alone, never from the request. A book the
// caller cannot open is never named: canon.get lists only the ones they can. A book with a passphrase this session has not unlocked
// is named by its title and goes to its unlock page; nothing of its chapters is read.
func (s *Server) canonBackTo(r *http.Request, canonID string) *canonBack {
	ctx, p := r.Context(), s.principal(r)
	co, err := s.Reg.Call(ctx, p, "canon.get", canons.GetIn{ID: canonID})
	if err != nil {
		return nil
	}
	use := co.(canons.DetailItem).Item.Projects
	if len(use) == 0 {
		return nil
	}
	lo, err := s.Reg.Call(ctx, p, "project.list", projects.ListIn{State: projects.StateAll})
	if err != nil {
		return nil
	}
	mine := map[string]projects.Project{}
	for _, pr := range lo.(projects.ListOut).Items {
		mine[pr.ID] = pr
	}
	// When each of them was last opened by this person. project.list leaves that out for a locked book, so it is read here, from the
	// caller's own state and for the books that use this Canon only.
	args := []any{p.UserID}
	marks := make([]string, 0, len(use))
	for _, u := range use {
		if pr, ok := mine[u.ID]; ok && !pr.Trashed {
			args = append(args, u.ID)
			marks = append(marks, "?")
		}
	}
	if len(marks) == 0 {
		return nil
	}
	rows, err := s.DB.Read().QueryContext(ctx, `SELECT project_id, last_opened_at FROM user_project_state WHERE user_id = ? AND last_opened_at IS NOT NULL AND last_opened_at <> '' AND project_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	// The book to go back to is the most recently opened one that is not locked, when there is one: a link to a book that asks for its
	// passphrase first is the poorer way back, and the writer was last in the unlocked one a moment before they were in it. When every
	// one of them is locked, the most recent of those, by its title alone.
	var bestOpen, bestLocked, atOpen, atLocked string
	for rows.Next() {
		var id, at string
		if rows.Scan(&id, &at) != nil {
			continue
		}
		if mine[id].Locked {
			if at > atLocked || (at == atLocked && id > bestLocked) {
				bestLocked, atLocked = id, at
			}
		} else if at > atOpen || (at == atOpen && id > bestOpen) {
			bestOpen, atOpen = id, at
		}
	}
	if rows.Err() != nil {
		return nil
	}
	best := bestOpen
	if best == "" {
		best = bestLocked
	}
	// The book whose bar the person came from wins over the last one opened: the bar's Characters & places word leaves this cookie behind.
	if ck, err := r.Cookie(bookCookie); err == nil && ck.Value != "" {
		for _, u := range use {
			if pr, ok := mine[u.ID]; ok && !pr.Trashed && pr.Address == ck.Value {
				best = u.ID
			}
		}
	}
	pr, ok := mine[best]
	if !ok {
		return nil
	}
	if pr.Locked || pr.LastDocumentID == "" {
		return &canonBack{Href: "/p/" + pr.Address, Project: pr.Title, Slug: pr.Address, Role: pr.Role}
	}
	do, err := s.Reg.Call(ctx, p, "doc.get", docs.DocIn{ID: pr.LastDocumentID})
	if err != nil {
		return &canonBack{Href: "/p/" + pr.Address, Project: pr.Title, Slug: pr.Address, Role: pr.Role}
	}
	return &canonBack{Href: "/p/" + pr.Address + "/d/" + pr.LastDocumentID + "#resume", Project: pr.Title, HasDoc: true, Doc: strings.TrimSpace(do.(docs.Item).Item.Title), Slug: pr.Address, Role: pr.Role}
}

// canonBySlug finds the Canon a /c/{address} names among the ones the caller can open, trashed and
// archived ones too (their members open them to restore them). A bare slug that two readable Canons share is
// the caller's own; a slug with ~suffix names the one whose id ends so. The Canon it returns carries its address
// as its Slug.
func (s *Server) canonBySlug(w http.ResponseWriter, r *http.Request) (canons.Canon, bool) {
	p := s.principal(r)
	if !p.Authenticated() {
		s.fail(w, r, ops.Unauthenticated())
		return canons.Canon{}, false
	}
	out, err := s.Reg.Call(r.Context(), p, "canon.list", canons.ListIn{State: canons.StateAll})
	if err != nil {
		s.fail(w, r, err)
		return canons.Canon{}, false
	}
	items := out.(canons.ListOut).Items
	found := pickCanon(items, r.PathValue("slug"))
	if found == nil {
		s.fail(w, r, ops.NotFound("canon"))
		return canons.Canon{}, false
	}
	c := *found
	if a, ok := canonAddressMap(items)[c.ID]; ok {
		c.Slug = a
	}
	return c, true
}

// canonByID reads one Canon through canon.get, which authorizes (404 for a stranger), and addresses
// it. It is the one by-id reader: the pages that act on a Canon named by an id all come through here.
func (s *Server) canonByID(w http.ResponseWriter, r *http.Request, id string) (canons.Canon, bool) {
	out, err := s.Reg.Call(r.Context(), s.principal(r), "canon.get", canons.GetIn{ID: id})
	if err != nil {
		s.fail(w, r, err)
		return canons.Canon{}, false
	}
	return s.addressed(r, out.(canons.DetailItem).Item.Canon), true
}
