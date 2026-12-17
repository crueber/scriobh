package server

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/domain/canons"
	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/entities"
	"github.com/crueber/scriobh/internal/domain/mentions"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/domain/storydate"
	"github.com/crueber/scriobh/internal/i18n"
	"github.com/crueber/scriobh/internal/ops"
)

func TestAuditT3EditmI18nKeys(t *testing.T) {
	if got := i18n.Default.T("en", "editm.word_name", "name", "Draft"); got != "Draft (from a Word file)" {
		t.Errorf("editm.word_name = %q", got)
	}
	if got := i18n.Default.T("en", "editm.link_name", "name", "Notes"); got != "Notes (from a link)" {
		t.Errorf("editm.link_name = %q", got)
	}
	w := newWCWorld(t)
	slug := projectSlug(t, w.s, w.ada, w.base())
	rec := w.s.do(w.ada, "GET", "/p/"+slug+"/d/"+w.doc1, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("write page: %d", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	if !strings.Contains(body, "word_name") || !strings.Contains(body, "link_name") {
		t.Error("write page editm-msg lacks word_name or link_name")
	}
}

func TestAuditS10CanonPurgeUsesSubmittedDetachProjectsAndRefreshesOnConflict(t *testing.T) {
	e := newCanonEnv(t)
	p1 := e.project(t, e.owner, "First Book")
	send(t, e.s, e.owner, "PUT", "/api/v1/projects/"+p1.ID+"/canon", `{"canon_id":"`+e.cid+`"}`, 200)
	send(t, e.s, e.owner, "POST", "/api/v1/canons/"+e.cid+"/trash", "", 200)

	// Fetch purge dialog: hidden fields carry the currently attached project.
	dlg := e.s.do(e.owner, "GET", "/ui/canons/"+e.cid+"/purge", "")
	if dlg.Code != http.StatusOK {
		t.Fatalf("get purge form: %d", dlg.Code)
	}
	dlgBody := dlg.Body.String()
	if !strings.Contains(dlgBody, `name="detach_projects" value="`+p1.ID+`"`) || !strings.Contains(dlgBody, `name="hidden_projects" value="0"`) {
		t.Fatalf("purge form lacks hidden detach/hidden fields: %s", dlgBody)
	}

	// Attach a second project after the dialog was loaded.
	p2 := e.project(t, e.owner, "Second Book")
	send(t, e.s, e.owner, "POST", "/api/v1/projects/"+p2.ID+"/canon/refs", `{"canon_id":"`+e.cid+`"}`, 200)

	// Submit stale hidden fields (only p1, hidden_projects=0).
	stale := e.s.postHX(t, e.owner, "/ui/canons/"+e.cid+"/purge", url.Values{
		"confirm_name":    {"The Salt Road Bible"},
		"detach_projects": {p1.ID},
		"hidden_projects": {"0"},
	})
	if stale.Code != http.StatusUnprocessableEntity {
		t.Fatalf("stale purge got %d, want 422: %s", stale.Code, stale.Body.String())
	}
	staleBody := stale.Body.String()
	if !strings.Contains(staleBody, "Second Book") || !strings.Contains(staleBody, `name="detach_projects" value="`+p2.ID+`"`) {
		t.Errorf("422 re-render did not refresh attached projects: %s", staleBody)
	}
	// Canon must NOT be purged.
	if rec := e.s.do(e.owner, "GET", "/c/"+e.slug, ""); rec.Code != http.StatusOK {
		t.Errorf("canon should still exist after stale purge, got %d", rec.Code)
	}
}

func TestAuditC4CanonExportPostAndTrashedStateControls(t *testing.T) {
	e := newCanonEnv(t)

	// Export on /c/{slug} is a CSRF-protected POST form, not a GET link.
	page := e.s.do(e.owner, "GET", "/c/"+e.slug, "")
	if page.Code != http.StatusOK {
		t.Fatalf("GET canon page: %d", page.Code)
	}
	body := page.Body.String()
	if strings.Contains(body, `href="/c/`+e.slug+`/export"`) || strings.Contains(body, `/ui/canons/`+e.cid+`/export`) {
		t.Error("canon page still renders GET export link")
	}
	if !strings.Contains(body, `<form method="post" action="/c/`+e.slug+`/export">`) || !strings.Contains(body, `name="_csrf"`) {
		t.Errorf("canon page lacks POST export form with _csrf: %s", body)
	}
	exp := e.s.post(t, e.owner, "/c/"+e.slug+"/export", nil, "", false)
	if exp.Code != http.StatusOK || !strings.Contains(exp.Header().Get("Content-Type"), "zip") {
		t.Errorf("POST export failed: %d %q", exp.Code, exp.Header().Get("Content-Type"))
	}

	// Non-owners (editor, reader) do not see #state or href="#state" on live Canon.
	for _, c := range []caller{e.editor, e.reader} {
		b := e.s.do(c, "GET", "/c/"+e.slug, "").Body.String()
		if strings.Contains(b, `id="state"`) || strings.Contains(b, `href="#state"`) {
			t.Errorf("%s saw #state on live canon", c.name)
		}
	}

	// Trash the Canon: owner sees trashed banner + #state with restore & purge controls; non-owners do not see #state.
	send(t, e.s, e.owner, "POST", "/api/v1/canons/"+e.cid+"/trash", "", 200)
	ownTrashed := e.s.do(e.owner, "GET", "/c/"+e.slug, "")
	if ownTrashed.Code != http.StatusOK {
		t.Fatalf("owner GET trashed canon: %d", ownTrashed.Code)
	}
	tb := ownTrashed.Body.String()
	for _, want := range []string{"This Canon is in the trash", `href="#state"`, `id="state"`, "/restore", "/purge"} {
		if !strings.Contains(tb, want) {
			t.Errorf("owner trashed canon page lacks %q", want)
		}
	}
	for _, c := range []caller{e.editor, e.reader} {
		b := e.s.do(c, "GET", "/c/"+e.slug, "").Body.String()
		if strings.Contains(b, `id="state"`) || strings.Contains(b, `href="#state"`) {
			t.Errorf("%s saw #state on trashed canon", c.name)
		}
	}
}

func TestAuditC5SortQueryOnlyAffectsOutlineNotBraidCardsOrBoard(t *testing.T) {
	e := newWriteEnv(t)
	c1 := e.create(t, "Later Story Earlier Told", "chapter", "", "word one")
	c2 := e.create(t, "Earlier Story Later Told", "chapter", "", "word two")
	setDate := func(id, date string) {
		do := e.call(t, "doc.get", docs.DocIn{ID: id}).(docs.Item).Item
		e.call(t, "doc.update", docs.UpdateIn{ID: id, BaseRevision: do.Revision, StoryDate: &date})
	}
	setDate(c1, "2000-01-01")
	setDate(c2, "1990-01-01")

	assertOrder := func(name, body, first, second string) {
		t.Helper()
		i1 := strings.Index(body, first)
		i2 := strings.Index(body, second)
		if i1 < 0 || i2 < 0 {
			t.Fatalf("%s missing %q or %q", name, first, second)
		}
		if i1 >= i2 {
			t.Errorf("%s: expected %q before %q, got %d >= %d", name, first, second, i1, i2)
		}
	}

	// Outline honours ?sort=timeline (Earlier Story Later Told comes before Later Story Earlier Told).
	outlineSorted := e.s.do(e.owner, "GET", "/p/"+e.slug+"/outline?sort=timeline", "")
	if outlineSorted.Code != http.StatusOK {
		t.Fatalf("outline?sort=timeline: %d", outlineSorted.Code)
	}
	assertOrder("outline?sort=timeline", outlineSorted.Body.String(), "Earlier Story Later Told", "Later Story Earlier Told")

	// Braid, Corkboard, and Status Board ignore ?sort=timeline and stay in canonical tree order.
	cards := e.s.do(e.owner, "GET", "/p/"+e.slug+"/cards?sort=timeline", "")
	if cards.Code != http.StatusOK {
		t.Fatalf("cards?sort=timeline: %d", cards.Code)
	}
	assertOrder("cards?sort=timeline", cards.Body.String(), "Later Story Earlier Told", "Earlier Story Later Told")

	board := e.s.do(e.owner, "GET", "/p/"+e.slug+"/board?sort=timeline", "")
	if board.Code != http.StatusOK {
		t.Fatalf("board?sort=timeline: %d", board.Code)
	}
	assertOrder("board?sort=timeline", board.Body.String(), "Later Story Earlier Told", "Earlier Story Later Told")

	braid := e.s.do(e.owner, "GET", "/p/"+e.slug+"/timeline?sort=timeline", "")
	if braid.Code != http.StatusOK {
		t.Fatalf("timeline?sort=timeline: %d", braid.Code)
	}
	// Look at the told-line list (<ol class="bl">): canonical tree order puts Later Story Earlier Told first.
	toldStart := strings.Index(braid.Body.String(), "As told")
	if toldStart < 0 {
		t.Fatalf("timeline page lacks As told list")
	}
	assertOrder("timeline?sort=timeline (as told)", braid.Body.String()[toldStart:], "Later Story Earlier Told", "Earlier Story Later Told")
}

func TestAuditC6BraidCanonPermissionsAndAddressedSlug(t *testing.T) {
	e := newTLEnv(t)
	// e.projOnly is a ProjectEditor with NO Canon edit rights; add them as a Canon reader.
	e.s.addCanonMember(t, e.cid, e.projOnly.userID, ops.ProjectReader)

	code, body := e.get(t, e.projOnly, "/p/"+e.pslug+"/timeline")
	if code != http.StatusOK {
		t.Fatalf("projOnly timeline: %d", code)
	}
	if strings.Contains(body, `data-sheet="/ui/projects/`+e.pid+`/timeline/sheet?new=1"`) || strings.Contains(body, ">New event</a>") {
		t.Error("project editor with read-only Canon access was offered NewSheet")
	}

	// Lived-line Canon events must have data-can="false", while lived-line project scenes have data-can="true".
	reMark := regexp.MustCompile(`<a class="bm[^"]*"[^>]*>`)
	marks := reMark.FindAllString(body, -1)
	var sawLivedEvent, sawLivedScene bool
	for _, mk := range marks {
		if !strings.Contains(mk, `data-line="lived"`) {
			continue
		}
		if strings.Contains(mk, `data-kind="event"`) {
			sawLivedEvent = true
			if !strings.Contains(mk, `data-can="false"`) {
				t.Errorf("lived-line event should have data-can=false for Canon reader: %s", mk)
			}
		}
		if strings.Contains(mk, `data-kind="scene"`) {
			sawLivedScene = true
			if !strings.Contains(mk, `data-can="true"`) {
				t.Errorf("lived-line scene should have data-can=true for project editor: %s", mk)
			}
		}
	}
	if !sawLivedEvent || !sawLivedScene {
		t.Fatalf("expected both lived event (%v) and lived scene (%v) marks", sawLivedEvent, sawLivedScene)
	}
	if strings.Contains(body, `data-sheet="/ui/projects/`+e.pid+`/timeline/sheet?event=`) {
		t.Error("read-only Canon events should not expose data-sheet edit link in glance")
	}

	// Duplicate Canon slug: another owner creates a Canon with the same name and makes e.owner an editor on it;
	// NewHref must use addressed slug (containing "~").
	ctx := context.Background()
	op := ops.Principal{UserID: e.owner.userID, Role: ops.RoleWriter}
	c1 := e.s.mustCall(t, e.owner, "canon.create", canons.CreateIn{Name: "Shared World"}).(canons.Item).Item
	c2 := e.s.mustCall(t, e.editor, "canon.create", canons.CreateIn{Name: "Shared World"}).(canons.Item).Item
	if c1.Slug != c2.Slug {
		t.Fatalf("expected duplicate raw slug across two owners, got %q and %q", c1.Slug, c2.Slug)
	}
	e.s.addCanonMember(t, c2.ID, e.owner.userID, ops.ProjectEditor)
	pr := e.s.mustCall(t, e.owner, "project.create", projects.CreateIn{Title: "Dup World Book", Kind: "novel"}).(projects.Item).Item
	_, err := e.s.Reg.Call(ctx, op, "project.canon.set", canons.SetIn{ID: pr.ID, CanonID: c2.ID})
	if err != nil {
		t.Fatal(err)
	}
	// Make sure project has at least one dated scene so braid draws.
	d := e.s.mustCall(t, e.owner, "doc.create", docs.CreateIn{ProjectID: pr.ID, Title: "Opening", Kind: "chapter"}).(docs.Item).Item
	dt := "2001-05-01"
	e.s.mustCall(t, e.owner, "doc.update", docs.UpdateIn{ID: d.ID, BaseRevision: d.Revision, StoryDate: &dt})

	dupCode, dupBody := e.get(t, e.owner, "/p/"+pr.Slug+"/timeline")
	if dupCode != http.StatusOK {
		t.Fatalf("dup world timeline: %d", dupCode)
	}
	wantSuffix := "~" + canonSuffix(c2.ID)
	wantHref := "/c/" + c2.Slug + wantSuffix + "/timeline/events/new"
	if !strings.Contains(dupBody, `href="`+wantHref+`"`) {
		t.Errorf("expected addressed NewHref %q, got body snippet without it", wantHref)
	}
}

func TestAuditC17BraidDateMultiMillenniumMinutes(t *testing.T) {
	cases := []struct {
		a, b string
	}{
		{"-5000-01-01", "5000-01-01"},
		{"4500-06-01", "9500-06-01"},
		{"-9000-01-01", "-4500-01-01"},
	}
	for _, tc := range cases {
		a := brDateOf(t, tc.a)
		b := brDateOf(t, tc.b)
		if brMinutes(*a) >= brMinutes(*b) {
			t.Fatalf("brMinutes(%s) >= brMinutes(%s)", tc.a, tc.b)
		}
		mid, tie, ok := brBetween(a, b)
		if !ok || tie {
			t.Fatalf("brBetween(%s, %s): tie=%v ok=%v", tc.a, tc.b, tie, ok)
		}
		if mid.StartKey() <= a.StartKey() || mid.StartKey() >= b.StartKey() {
			t.Errorf("mid %q not strictly between %q and %q", mid.String(), tc.a, tc.b)
		}
	}
	// Verify brMinutes and brFromMinutes round-trip cleanly beyond 32-bit int minute range (~year 4083).
	d := storydate.Date{Year: 8500, Month: 7, Day: 14, Min: 915, Prec: storydate.Minute}
	m := brMinutes(d)
	if m <= 2147483647 {
		t.Fatalf("expected int64 minutes > 32-bit max, got %d", m)
	}
	back := brFromMinutes(m, storydate.Minute)
	if back.String() != d.String() {
		t.Errorf("round-trip %q -> %d -> %q", d.String(), m, back.String())
	}
}

func TestAuditC16ReadPageSceneRedirectAndMissingDoc(t *testing.T) {
	e := newWriteEnv(t)
	ch := e.create(t, "Chapter One", "chapter", "", "")
	sc := e.create(t, "Scene One", "scene", ch, "Some prose inside the scene.")

	rec := e.s.do(e.owner, "GET", "/p/"+e.slug+"/read/"+sc, "")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("scene redirect: %d, want 303", rec.Code)
	}
	wantLoc := "/p/" + e.slug + "/read/" + ch + "#d-" + sc
	if got := rec.Header().Get("Location"); got != wantLoc {
		t.Errorf("Location = %q, want %q", got, wantLoc)
	}
	if missing := e.s.do(e.owner, "GET", "/p/"+e.slug+"/read/doc_nonexistent", ""); missing.Code != http.StatusNotFound {
		t.Errorf("missing doc readPage = %d, want 404", missing.Code)
	}
}

func TestAuditC18CastNamesJSONPreservesPipes(t *testing.T) {
	e := newLkEnv(t)
	ent := e.call(t, "entity.create", entities.CreateIn{ID: e.cid, Kind: "character", Name: "Harbour | Quay"}).(entities.Item).Item
	e.call(t, "entity.alias.add", entities.AliasAddIn{ID: ent.ID, Alias: "Salt | Marsh"})
	ch := e.call(t, "doc.create", docs.CreateIn{
		ProjectID: e.pid,
		Title:     "Cast Pipe Chapter",
		Kind:      "chapter",
		Content:   "Met Harbour | Quay by the water.",
	}).(docs.Item).Item
	send(t, e.s, e.owner, "PUT", "/api/v1/docs/"+ch.ID+"/pov", `{"entity":"`+ent.ID+`"}`, 200)
	if _, err := mentions.Settle(context.Background(), e.s.DB); err != nil {
		t.Fatal(err)
	}

	code, body := e.frag(e.owner, "?view=cast&doc="+ch.ID)
	if code != http.StatusOK {
		t.Fatalf("cast fragment: %d %s", code, body)
	}
	re := regexp.MustCompile(`data-entity="` + regexp.QuoteMeta(ent.ID) + `"\s+data-names="([^"]*)"`)
	m := re.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("cast fragment did not render data-names for %s: %s", ent.ID, body)
	}
	raw := html.UnescapeString(m[1])
	var names []string
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		t.Fatalf("data-names is not valid JSON (%q): %v", raw, err)
	}
	if len(names) != 2 || names[0] != "Harbour | Quay" || names[1] != "Salt | Marsh" {
		t.Errorf("names = %#v, want [\"Harbour | Quay\", \"Salt | Marsh\"]", names)
	}
}

func projectSlug(t *testing.T, s *Server, c caller, base string) string {
	t.Helper()
	rec := s.do(c, "GET", base, "")
	var pr struct {
		Item struct {
			Slug string `json:"slug"`
		} `json:"item"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &pr) != nil || pr.Item.Slug == "" {
		t.Fatalf("get project %s: %d %s", base, rec.Code, rec.Body.String())
	}
	return pr.Item.Slug
}

func TestAuditC7WriteDataCanReviewAttr(t *testing.T) {
	w := newWCWorld(t)
	slug := projectSlug(t, w.s, w.ada, w.base())
	cases := []struct {
		who  caller
		want string
	}{
		{w.ada, `data-can-review="true"`},
		{w.ben, `data-can-review="true"`},
		{w.cy, `data-can-review="true"`},
		{w.di, `data-can-review="false"`},
	}
	for _, tc := range cases {
		rec := w.s.do(tc.who, "GET", "/p/"+slug+"/d/"+w.doc1, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s write page: %d", tc.who.name, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, tc.want) {
			t.Errorf("%s write page missing %s", tc.who.name, tc.want)
		}
	}
	// Reviewer still must not receive cmarks.js or #itab-comments.
	revBody := w.s.do(w.cy, "GET", "/p/"+slug+"/d/"+w.doc1, "").Body.String()
	if strings.Contains(revBody, "cmarks") || strings.Contains(revBody, `id="itab-comments"`) {
		t.Error("reviewer received cmarks or #itab-comments")
	}
}

func TestAuditC13LabScreensExposeDocRevision(t *testing.T) {
	w := newAltWorld(t)
	slug := ""
	if err := w.s.DB.Read().QueryRowContext(context.Background(), `SELECT slug FROM projects WHERE id = ?`, w.pid).Scan(&slug); err != nil {
		t.Fatal(err)
	}
	rev := w.rev(t)
	wantAttr := `data-rev="` + strings.TrimSpace(func() string {
		b, _ := json.Marshal(rev)
		return string(b)
	}()) + `"`

	for _, path := range []string{
		"/p/" + slug + "/d/" + w.did + "/lab",
		"/p/" + slug + "/d/" + w.did + "/lab/wordings/" + w.altID,
	} {
		rec := w.s.do(w.owner, "GET", path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), wantAttr) {
			t.Errorf("%s missing %s", path, wantAttr)
		}
	}
}
