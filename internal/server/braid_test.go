package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/projects"
	"github.com/crueber/scriobh/internal/domain/storydate"
	"github.com/crueber/scriobh/internal/domain/timeline"
	"github.com/crueber/scriobh/internal/domain/vocab"
)

func brDateOf(t *testing.T, s string) *storydate.Date {
	t.Helper()
	d, ok := storydate.Parse(s)
	if !ok {
		t.Fatalf("%q is not a story date", s)
	}
	return &d
}

func TestBraidBetween(t *testing.T) {
	cases := []struct {
		a, b, want string
		tie        bool
	}{
		{"1998-01-14", "1998-01-20", "1998-01-17", false},                   // days apart: a day between
		{"1998-01-14", "1998-01-15", "1998-01-14T12:00", false},             // adjacent days: a time of the first
		{"1987-03-09", "1989-06", "1988-04-19", false},                      // the finer of the two precisions
		{"1987", "1989", "1988", false},                                     // years stay years
		{"1998", "1998-01-14", "1998-01-07", false},                         // a year and a day: a month between
		{"1998-01-14T10:00", "1998-01-14T10:02", "1998-01-14T10:01", false}, // minutes
		{"1998-01-14T10:00", "1998-01-14T10:01", "1998-01-14T10:00", true},  // no room: the same time, title order
		{"1998-01-14", "1998-01-14", "1998-01-14", true},                    // the same day twice
		{"", "1998-01-14", "1998-01-13", false},                             // before the first: a day before
		{"", "1998-06", "1998-05", false},                                   // a month before
		{"", "1998-01-01", "1997-12-31", false},                             // across a year
		{"1998-12-31", "", "1999-01-01", false},                             // after the last
		{"1998-01-14T23:00", "", "1998-01-15", false},                       // a time steps by a day
		{"-0044-03-15", "-0043-01-01", "-0044-08-08", false},                // before year 0
	}
	for _, c := range cases {
		var a, b *storydate.Date
		if c.a != "" {
			a = brDateOf(t, c.a)
		}
		if c.b != "" {
			b = brDateOf(t, c.b)
		}
		d, tie, ok := brBetween(a, b)
		if !ok || d.String() != c.want || tie != c.tie {
			t.Errorf("between %q and %q: got %q (tie %v, ok %v), want %q (tie %v)", c.a, c.b, d.String(), tie, ok, c.want, c.tie)
			continue
		}
		// a date that is not a tie sorts strictly between its neighbours, which is what the page promises
		if !tie {
			if a != nil && d.StartKey() <= a.StartKey() || b != nil && d.StartKey() >= b.StartKey() {
				t.Errorf("between %q and %q: %q does not sort between them", c.a, c.b, d.String())
			}
		}
	}
	if _, _, ok := brBetween(nil, nil); ok {
		t.Errorf("an empty line has no date to give")
	}
	if _, _, ok := brBetween(nil, brDateOf(t, "-9999")); ok {
		t.Errorf("a date before the first year is not one")
	}
}

func TestBraidDateAndWrap(t *testing.T) {
	for in, want := range map[string]string{"1987-03-09": "9 March 1987", "1989-06": "June 1989", "1998": "1998", "1998-01-14T19:30": "14 January 1998, 19:30", "-0044-03-15": "15 March year -44", "nope": ""} {
		if got := brDate(in); got != want {
			t.Errorf("brDate(%q) = %q, want %q", in, got, want)
		}
	}
	if got := brWrap("Isak leaves Skerrow in the green dinghy", 17); len(got) != 2 || got[0] != "Isak leaves" || !strings.HasPrefix(got[1], "Skerrow in the") {
		t.Errorf("wrap: %q", got)
	}
	if got := brWrap("The highest spring tide in nineteen years and then some more words", 17); len(got) != 2 || !strings.HasSuffix(got[1], "…") {
		t.Errorf("a long title ends in an ellipsis: %q", got)
	}
	if got := brWrap("Short", 17); len(got) != 1 || got[0] != "Short" {
		t.Errorf("short: %q", got)
	}
	if got := brWrap("", 17); got != nil {
		t.Errorf("empty: %q", got)
	}
}

// brFixture is the book of the mockup: two parts of three chapters, four events of the Canon, one chapter with no day yet.
func brFixture() brIn {
	row := func(id, parent, kind, title, date, status string, kids int) outlineRow {
		it := docs.OutlineItem{ID: id, ParentID: parent, Kind: kind, Title: title, Status: status, StoryDate: date, ChildCount: kids, Revision: 3}
		return outlineRow{OutlineItem: it, Title: title, KindLabel: kind, StatusTxt: statusLabels[status], InTitle: map[string]string{"p1": "Part One", "p2": "Part Two"}[parent]}
	}
	rows := []outlineRow{
		row("p1", "", "part", "Slack Water", "", "draft", 3),
		row("c1", "p1", "chapter", "The Gauge", "1998-01-14", "draft", 0),
		row("c2", "p1", "chapter", "What the Tables Say", "1998-01-14T22:00", "draft", 0),
		row("c3", "p1", "chapter", "Isak", "1998-01-14T12:00", "outline", 0),
		row("p2", "", "part", "Ebb", "", "draft", 3),
		row("c4", "p2", "chapter", "The Causeway", "1998-01-15", "draft", 0),
		row("c5", "p2", "chapter", "The Lamplighters", "", "outline", 0),
		row("c6", "p2", "chapter", "Spring Tide", "", "idea", 0),
	}
	told := func(ids ...string) []timeline.Told {
		var out []timeline.Told
		for _, id := range ids {
			out = append(out, timeline.Told{ID: id, Title: id})
		}
		return out
	}
	ev := func(id, title, date string, kind string, told ...string) timeline.ViewItem {
		return timeline.ViewItem{Key: "event:" + id, Kind: "event", ID: id, Title: title, StoryDate: date, Dated: date != "", Told: told2(told), Revision: 2,
			Location: &vocab.Brief{ID: "pl", Name: "Skerrow Quay"}, Participants: []timeline.PersonOut{{Entity: vocab.Brief{ID: "en", Name: "Wenna Harrow"}, Role: "witness"}}}
	}
	_ = told
	e1 := ev("e1", "Isak leaves Skerrow in the green dinghy", "1987-03-09", "", "c2")
	e2 := ev("e2", "Wenna takes over the tide book", "1989-06", "", "c1")
	e3 := ev("e3", "The causeway walk", "1998-01-15", "", "c4")
	e4 := ev("e4", "The highest spring tide in nineteen years", "1998-03-21", "", "c6")
	sc := func(id, title, date string) timeline.ViewItem {
		return timeline.ViewItem{Key: "scene:" + id, Kind: "scene", ID: id, Title: title, StoryDate: date, Dated: true, Revision: 3}
	}
	view := timeline.ViewOut{
		Items:     []timeline.ViewItem{e1, e2, sc("c1", "The Gauge", "1998-01-14"), sc("c3", "Isak", "1998-01-14T12:00"), e3, e4},
		Narrative: []string{"event:e2", "scene:c1", "event:e1", "scene:c3", "event:e3", "event:e4"},
	}
	return brIn{Slug: "slack", ProjectID: "prj_1", Rows: rows, View: view, CanEdit: true}
}

func told2(ids []string) []timeline.Told {
	var out []timeline.Told
	for _, id := range ids {
		out = append(out, timeline.Told{ID: id, Title: id, Breadcrumb: []timeline.Crumb{{ID: "p", Title: "Part"}, {ID: id, Title: id}}})
	}
	return out
}

func keysOf(ms []*brMark) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Key)
	}
	return out
}

func TestBraidLayout(t *testing.T) {
	b := buildBraid(brFixture())
	if b.Over || !b.Moves {
		t.Fatalf("over %v moves %v", b.Over, b.Moves)
	}
	// as lived: events and the dated scenes no event covers, in story order
	if got, want := strings.Join(keysOf(b.Lived), " "), "event:e1 event:e2 scene:c1 scene:c3 event:e3 event:e4"; got != want {
		t.Errorf("lived: %s", got)
	}
	// as told: every chapter in reading order, each event where its first scene is
	if got, want := strings.Join(keysOf(b.Told), " "), "event:e2 scene:c1 event:e1 scene:c2 scene:c3 event:e3 scene:c4 scene:c5 event:e4 scene:c6"; got != want {
		t.Errorf("told: %s", got)
	}
	for _, m := range b.Told {
		if m.Key == "scene:c5" && (!m.Ring || m.Num != 5) {
			t.Errorf("the chapter with no day yet has a ring and its number: %+v", m)
		}
		if m.Key == "scene:c2" && (m.Ring || !m.Covered) {
			t.Errorf("a chapter an event tells has its day from the event: %+v", m)
		}
	}
	if b.NoDay != 1 || !b.HasEvents {
		t.Errorf("no day %d, events %v", b.NoDay, b.HasEvents)
	}
	// the lived axis breaks where years jump
	if len(b.Breaks) != 2 { // 1987 to 1989, and 1989 to 1998
		t.Errorf("breaks: %d", len(b.Breaks))
	}
	// every event is joined to its place on the told line, and each dated scene to its own
	if len(b.Threads) != 6+1 { // six lived marks, and the ring's short one
		t.Errorf("threads: %d", len(b.Threads))
	}
	// the dates a put-down gives
	var lived []brGap
	for _, g := range b.Gaps {
		if g.Line == "lived" {
			lived = append(lived, g)
		}
	}
	if len(lived) != 7 || lived[0].Date != "1987-03-08" || lived[6].Date != "1998-03-22" {
		t.Errorf("lived gaps: %+v", lived)
	}
	if lived[3].Date != "1998-01-14T06:00" || lived[4].Date != "1998-01-14T18:00" {
		t.Errorf("between the two days: %+v %+v", lived[3], lived[4])
	}
	// where a chapter or a scene lands on the told line (doc.move: parent|after)
	var tg []brGap
	for _, g := range b.Gaps {
		if g.Line == "told" {
			tg = append(tg, g)
		}
	}
	if len(tg) != 7+1 { // one gap before each of six chapters and one after, and the start of Part Two
		t.Errorf("told gaps: %d %+v", len(tg), tg)
	}
	if tg[0].C != "p1|" || tg[0].S != "" || tg[0].Text != "first" {
		t.Errorf("first place: %+v", tg[0])
	}
	if tg[2].C != "p1|c2" || tg[2].S != "c2|" || tg[2].Prev != "c2" || tg[2].Next != "c3" {
		t.Errorf("after the second chapter: %+v", tg[2])
	}
	var seam []brGap
	for _, g := range tg {
		if g.Prev == "c3" && g.Next == "c4" {
			seam = append(seam, g)
		}
	}
	if len(seam) != 2 || seam[0].C != "p1|c3" || seam[1].C != "p2|" || !strings.Contains(seam[1].Text, "start of Ebb") {
		t.Errorf("the end of one part and the start of the next are two places: %+v", seam)
	}
	if len(b.Parts) != 2 || b.Parts[0].Label != "Slack Water" {
		t.Errorf("parts: %+v", b.Parts)
	}
}

func TestBraidBookOrderOfEvents(t *testing.T) {
	in := brFixture()
	in.View.Narrative = []string{"event:e1", "scene:c1", "event:e2", "scene:c3", "event:e3", "event:e4"} // the book tells Isak's leaving first
	b := buildBraid(in)
	if got, want := strings.Join(keysOf(b.Told), " "), "event:e1 scene:c1 event:e2 scene:c2 scene:c3 event:e3 scene:c4 scene:c5 event:e4 scene:c6"; got != want {
		t.Errorf("events take one another's places, scenes stay: %s", got)
	}
}

func TestBraidFilteredCappedAndReadOnly(t *testing.T) {
	in := brFixture()
	in.CanEdit = false
	if b := buildBraid(in); b.Moves || b.Why == "" || b.Lived[0].Can {
		t.Errorf("a reader cannot move marks: %+v", b.Why)
	}
	in = brFixture()
	in.Filter = tlFilter{Entity: "en"}
	b := buildBraid(in)
	if b.Moves || !strings.Contains(b.Why, "filtered") {
		t.Errorf("filtered: moves %v why %q", b.Moves, b.Why)
	}
	if got := strings.Join(keysOf(b.Told), " "); !strings.Contains(got, "event:e1") || strings.Contains(got, "scene:c5") {
		t.Errorf("a filter keeps what it names and the scenes they tell: %s", got)
	}
	in = brFixture()
	for i := 0; i < brMax+5; i++ {
		id := "x" + strings.Repeat("a", i%7) + string(rune('A'+i%26)) + strings.Repeat("b", i/26)
		in.View.Items = append(in.View.Items, timeline.ViewItem{Key: "event:" + id, Kind: "event", ID: id, Title: id, StoryDate: "2001", Dated: true})
	}
	if b := buildBraid(in); !b.Over || b.Marks <= brMax {
		t.Errorf("too many marks are not drawn: over %v marks %d", b.Over, b.Marks)
	}
}

func TestBraidCheckNumbersTheMarks(t *testing.T) {
	in := brFixture()
	ck := tlCheck{Errs: []tlFinding{{Severity: "error", Keys: []string{"event:e2", "scene:c1"}}, {Severity: "error", Keys: []string{"event:e3"}}},
		Warns: []tlFinding{{Severity: "warning", Keys: []string{"scene:c3", "scene:c1"}}, {Severity: "warning", Keys: []string{"entity-only"}}}}
	ck.numberFindings()
	if ck.Errs[1].Num != 2 || ck.Warns[0].Num != 3 || ck.WarnFrom != 3 || ck.Warns[1].Num != 4 {
		t.Fatalf("numbers run on across errors and warnings: %+v", ck)
	}
	in.Check = &ck
	b := buildBraid(in)
	n := map[string][]int{}
	for _, m := range append(append([]*brMark(nil), b.Lived...), b.Told...) {
		for _, bd := range m.Badges {
			n[m.Line()+m.Key] = append(n[m.Line()+m.Key], bd.N)
		}
	}
	if len(n["livedscene:c1"]) != 2 || len(n["toldscene:c1"]) != 2 || n["livedevent:e2"][0] != 1 || n["toldevent:e3"][0] != 2 {
		t.Errorf("badges: %v", n)
	}
	if b.Unmarked != 1 || b.Findings != 4 {
		t.Errorf("a finding that names nothing drawn keeps its number and is counted: unmarked %d of %d", b.Unmarked, b.Findings)
	}
}

func TestBraidPageForEveryCaller(t *testing.T) {
	e := newTLEnv(t)
	base := "/p/" + e.pslug + "/timeline"
	want := map[string]int{"anon": 303, "stranger": 404, "admin": 404, "reader": 200, "editor": 200, "owner": 200, "projonly": 200}
	for _, c := range []caller{e.anon, e.stranger, e.admin, e.reader, e.editor, e.owner, e.projOnly} {
		if code, _ := e.get(t, c, base); code != want[c.name] {
			t.Errorf("GET %s as %s: %d, want %d", base, c.name, code, want[c.name])
		}
	}
	page := e.page(t, e.owner, base)
	txt := visibleText(page)
	for _, w := range []string{"The book in two orders", "As lived", "As told", "Wedding", "Voyage", "Departure", "Arrival", "As a table", "Check the timeline", "New event"} {
		if !strings.Contains(txt, w) {
			t.Errorf("the drawn page does not show %q", w)
		}
	}
	if !strings.Contains(page, `data-moves="true"`) || !strings.Contains(page, `<script src="/static/js/braid`) {
		t.Error("an editor's page can move marks and loads the braid script")
	}
	if strings.Contains(page, `style="`) {
		t.Error("the drawing carries no style attribute (the page's policy refuses them)")
	}
	// Every mark is a link, and the two lists a phone reads are there too.
	if n := strings.Count(page, `<a class="bm`); n < 6 {
		t.Errorf("marks: %d", n)
	}
	if strings.Count(page, `<ol class="bl"`) != 2 {
		t.Error("the two orders as lists, for a phone and for a reader without script")
	}
	// A reader sees it all and moves nothing; so does anyone while a filter is on.
	rd := e.page(t, e.reader, base)
	if !strings.Contains(rd, `data-moves="false"`) || strings.Contains(rd, "data-sheet=") {
		t.Error("a reader cannot move marks and is offered no sheet")
	}
	if f := e.page(t, e.owner, base+"?entity="+e.ben+"&view=drawn"); !strings.Contains(f, `data-moves="false"`) || !strings.Contains(visibleText(f), "filter") {
		t.Error("moving is off while filtered, and says why")
	}
	// The table keeps its own addresses: a bare view=table, and every address that carried an order, a filter or an offset.
	for _, q := range []string{"?view=table", "?order=narrative", "?order=story", "?entity=" + e.ben, "?from=1998", "?to=1999", "?offset=50"} {
		if b := e.page(t, e.owner, base+q); !strings.Contains(b, `class="tl-tbl tl-pt"`) || strings.Contains(b, `id="braid"`) {
			t.Errorf("%s is the table", q)
		}
	}
	// The check's numbers are on the marks, and the Canon's own page stays without them.
	ck := e.page(t, e.owner, base+"?view=drawn&check=1")
	if !strings.Contains(ck, `id="tl-check"`) || !strings.Contains(ck, `class="tl-num`) || !strings.Contains(ck, "Hide the check") {
		t.Error("the check, with numbers")
	}
	if cn := e.page(t, e.owner, "/c/"+e.cslug+"/timeline?check=1"); strings.Contains(cn, `class="tl-num`) {
		t.Error("the Canon's page shows no numbers")
	}
	// Someone on the book and not on the Canon sees the dated scenes drawn and none of the events.
	po := e.page(t, e.projOnly, base)
	if strings.Contains(po, "Wedding") || !strings.Contains(po, "Departure") {
		t.Error("the Canon's events stay hidden from someone not on it")
	}
	// A new book has a scene and no day for it: the page draws the told line and says what to do about the lived one.
	pr := e.s.mustCall(t, e.owner, "project.create", projects.CreateIn{Title: "Blank", Kind: "novel"}).(projects.Item).Item
	if b := e.page(t, e.owner, "/p/"+pr.Slug+"/timeline"); !strings.Contains(visibleText(b), "no story date yet") || strings.Contains(b, `id="tl-check-body"`) {
		t.Error("a book with no dates says so")
	}
}

func TestBraidSheetRoute(t *testing.T) {
	e := newTLEnv(t)
	path := func(pid, q string) string { return "/ui/projects/" + pid + "/timeline/sheet" + q }
	// The sheet of an event: an editor gets its form, a reader its facts, a stranger a 404, and an event the book does not hold a 404.
	code, body := e.get(t, e.editor, path(e.pid, "?event="+e.e1))
	if code != 200 || !strings.Contains(body, `id="ev-title"`) || !strings.Contains(body, `name="sheet" value="`+e.pid+`"`) || strings.Contains(body, "<html") {
		t.Errorf("editor: %d, a fragment with the form and the book it came from: %s", code, visibleText(body))
	}
	if code, body = e.get(t, e.reader, path(e.pid, "?event="+e.e1)); code != 200 || strings.Contains(body, `id="ev-title"`) {
		t.Errorf("reader: %d, and no form", code)
	}
	for _, c := range []caller{e.stranger, e.admin} {
		if code, _ := e.get(t, c, path(e.pid, "?event="+e.e1)); code != 404 {
			t.Errorf("%s: %d, want 404", c.name, code)
		}
	}
	if code, _ := e.get(t, e.anon, path(e.pid, "?event="+e.e1)); code != 303 && code != 401 {
		t.Errorf("anonymous: %d", code)
	}
	// Another book of the same owner, with no event of this Canon in it: the event is not in that book's view.
	pr := e.s.mustCall(t, e.owner, "project.create", projects.CreateIn{Title: "Elsewhere", Kind: "novel"}).(projects.Item).Item
	if code, _ := e.get(t, e.owner, path(pr.ID, "?event="+e.e1)); code != 404 {
		t.Errorf("an event the book does not hold: %d, want 404", code)
	}
	if code, _ := e.get(t, e.owner, path(e.pid, "?event=not-an-id")); code != 404 {
		t.Errorf("a made-up id: %d", code)
	}
	if code, _ := e.get(t, e.owner, path(e.pid, "")); code != 404 {
		t.Errorf("no event named: %d", code)
	}
	// A new event: an editor of the Canon gets the blank form; a reader is refused in words; a book without a Canon has nothing to add to.
	if code, body = e.get(t, e.owner, path(e.pid, "?new=1")); code != 200 || !strings.Contains(body, "Add event") {
		t.Errorf("new, owner: %d", code)
	}
	if code, _ = e.get(t, e.reader, path(e.pid, "?new=1")); code != 403 {
		t.Errorf("new, reader: %d, want 403", code)
	}
	if code, _ = e.get(t, e.owner, path(pr.ID, "?new=1")); code != 404 {
		t.Errorf("new, a book with no Canon: %d, want 404", code)
	}
}

func TestBraidFormsAnswerTheSheet(t *testing.T) {
	e := newTLEnv(t)
	s := e.s
	// A form that names the book it came from is answered with the sheet again, and tells the page its drawing is old.
	rec := s.post(t, e.editor, "/ui/timeline/events/"+e.e3, url.Values{"sheet": {e.pid}, "title": {"The long voyage"}, "base_revision": {"1"}, "story_date": {"1999"}, "story_date_end": {"2000-02"}}, "", true)
	if rec.Code != 200 || rec.Header().Get("X-Braid") != "changed" || !strings.Contains(rec.Body.String(), "The long voyage") || strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("update from the sheet: %d %q", rec.Code, rec.Header().Get("X-Braid"))
	}
	// The same form without the field is the old redirect, and a field that names a book the person cannot open is the same.
	rec = s.post(t, e.editor, "/ui/timeline/events/"+e.e3, url.Values{"title": {"The voyage"}, "base_revision": {"2"}, "story_date": {"1999"}, "story_date_end": {"2000-02"}}, "", false)
	if rec.Code != 303 {
		t.Errorf("update without the field: %d", rec.Code)
	}
	pr := e.s.mustCall(t, e.stranger, "project.create", projects.CreateIn{Title: "Theirs", Kind: "novel"}).(projects.Item).Item
	rec = s.post(t, e.editor, "/ui/timeline/events/"+e.e3, url.Values{"sheet": {pr.ID}, "title": {"The voyage"}, "base_revision": {"3"}, "story_date": {"1999"}, "story_date_end": {"2000-02"}}, "", false)
	if rec.Code != 303 || strings.Contains(rec.Header().Get("Location"), pr.ID) {
		t.Errorf("a book the person cannot open is ignored: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	// A refusal is the sheet again with the words, status 422, and nothing saved.
	rec = s.post(t, e.editor, "/ui/timeline/events/"+e.e3, url.Values{"sheet": {e.pid}, "title": {"x"}, "base_revision": {"4"}, "story_date": {"1999"}, "story_date_end": {"1998"}}, "", true)
	if rec.Code != 422 || !strings.Contains(visibleText(rec.Body.String()), "before") {
		t.Errorf("a refusal: %d %s", rec.Code, visibleText(rec.Body.String()))
	}
	// Trashing from the sheet is answered with nothing, and says it is gone.
	rec = s.post(t, e.editor, "/ui/timeline/events/"+e.e2+"/trash", url.Values{"sheet": {e.pid}}, "", true)
	if rec.Code != http.StatusNoContent || rec.Header().Get("X-Braid") != "gone" {
		t.Errorf("trash from the sheet: %d %q", rec.Code, rec.Header().Get("X-Braid"))
	}
}

func TestBraidOrderTakesAnotherEventsPlace(t *testing.T) {
	e := newTLEnv(t)
	s := e.s
	path := "/ui/projects/" + e.pid + "/timeline/order"
	order := func() []string {
		return s.mustCall(t, e.owner, "timeline.order.get", timeline.OrderIn{ID: e.pid}).(timeline.OrderOut).Events
	}
	start := order()
	if len(start) != 3 {
		t.Fatalf("order %v", start)
	}
	// The first takes the third's place: the others close up, and it lands where the third was.
	if rec := s.post(t, e.editor, path, url.Values{"event": {start[0]}, "to": {start[2]}}, "", true); rec.Code != http.StatusNoContent {
		t.Fatalf("to: %d", rec.Code)
	}
	if got := order(); got[0] != start[1] || got[1] != start[2] || got[2] != start[0] {
		t.Errorf("first to last: %v from %v", got, start)
	}
	// And back: the last takes the first's place.
	cur := order()
	s.post(t, e.editor, path, url.Values{"event": {cur[2]}, "to": {cur[0]}}, "", true)
	if got := order(); got[0] != cur[2] || got[1] != cur[0] || got[2] != cur[1] {
		t.Errorf("last to first: %v from %v", got, cur)
	}
	// Itself: nothing to write. A stranger's event, or one not in the book: refused. A reader: refused.
	before := order()
	if rec := s.post(t, e.editor, path, url.Values{"event": {before[0]}, "to": {before[0]}}, "", true); rec.Code != http.StatusNoContent {
		t.Errorf("onto itself: %d", rec.Code)
	}
	if got := order(); strings.Join(got, ",") != strings.Join(before, ",") {
		t.Errorf("onto itself changed the order: %v", got)
	}
	if rec := s.post(t, e.editor, path, url.Values{"event": {before[0]}, "to": {"tle_nope"}}, "", true); rec.Code < 400 {
		t.Errorf("to an event not in the book: %d", rec.Code)
	}
	if rec := s.post(t, e.reader, path, url.Values{"event": {before[0]}, "to": {before[1]}}, "", true); rec.Code != 403 {
		t.Errorf("a reader: %d, want 403", rec.Code)
	}
}

func TestTlDrawn(t *testing.T) {
	for q, want := range map[string]bool{"": true, "view=drawn": true, "view=table": false, "order=narrative": false, "order=story": false, "entity=x": false, "from=1998": false, "to=1999": false, "offset=50": false, "check=1": true, "view=drawn&order=narrative": true, "saved=moved": true} {
		v, _ := url.ParseQuery(q)
		if got := tlDrawn(v); got != want {
			t.Errorf("tlDrawn(%q) = %v, want %v", q, got, want)
		}
	}
}
