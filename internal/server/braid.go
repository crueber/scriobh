package server

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/crueber/scriobh/internal/domain/storydate"
	"github.com/crueber/scriobh/internal/domain/timeline"
)

// The braid: a book's two orders, as lived (story dates) and as told (the manuscript), drawn as two lines with threads
// between them. This file only lays it out. Everything it shows is read through timeline.project.view and outline.get, and
// the page changes it through doc.update (a scene's story date), timeline.event.update (an event's date), doc.move (where a
// scene is told) and timeline.order.set (where an event is told). No new entity kind and no new op.

const (
	brX0   = 200.0 // where the two lines start
	brStep = 140.0 // between two marks of a line
	brLY   = 150.0 // the lived line
	brTY   = 430.0 // the told line
	brMax  = 90    // marks on a line: more than this is not drawn, because a drawing that long cannot be read
)

type brBadge struct {
	N    int
	Warn bool
	X, Y float64
}

// brGlance is what a mark shows when it is chosen: the same sentences in the drawing and in the phone's two lists.
type brGlance struct {
	When, Place, Where, Status  string
	Who                         []string
	Told                        []tlTold
	Open, OpenText, Edit, Sheet string
}

// brMark is one thing on a line: an event (a hollow circle) or a scene (a bar whose edge says how far along it is).
type brLine struct {
	Y float64
	T string
}

type brMark struct {
	Key, ID, Kind, Title, Sub, Href, Aria, Style string
	Lines                                        []brLine // the title, above (lived) or below (told) the mark, and for a scene told its number
	SubY                                         float64
	NumY                                         float64
	Num, Rev, Idx                                int // Num: the place among the scenes as told, from 1
	X, Y                                         float64
	Can                                          bool // it can be picked up on this line
	Ring                                         bool // a scene told with no day yet: a ring above it, to drag onto the lived line
	Badges                                       []brBadge
	Parent, Ch, Top                              string // where a scene sits, for doc.move
	G                                            brGlance
	Covered                                      bool
	DK                                           string // a scene told: the kind of document it is, a scene or a chapter
	Und                                          bool   // on the lived line with no date: after the dated marks
}

// Line says which line a mark is on, by where it is drawn.
func (m *brMark) Line() string {
	if m.Y == brTY {
		return "told"
	}
	return "lived"
}

type brThread struct {
	D   string
	Ev  bool
	Key bool
}

// brGap is a place a held mark can be put down. On the lived line it carries the date that place gives; on the told line the
// doc.move for a scene (S) and for a chapter that is a whole unit (C), as "parent|after".
type brGap struct {
	Line, Text, Date, S, C string
	Prev, Next             string // the marks on either side, so that a gap beside the held one is known as where it already is
	X                      float64
	Tie                    bool
}

type brPart struct {
	X1, X2, Y float64
	Label     string
	D         string
	MX, TY    float64
}

type brBreak struct {
	X float64
	D string
}

type braid struct {
	W, H           float64
	Fit            bool // narrow enough to shrink a little (to about three quarters) to fit a wide screen; a longer one scrolls
	LY, TY         float64
	LAxis, TAxis   string
	LCap, TCap     float64
	LX1, TX1       float64
	Lived, Told    []*brMark
	Threads        []brThread
	Gaps           []brGap
	Parts          []brPart
	Breaks         []brBreak
	Over           bool // too many marks to draw
	Marks          int
	Moves          bool // marks can be picked up: an editor, nothing filtered, nothing left out
	Why            string
	NoDay          int // scenes told with no day yet
	HasEvents      bool
	LivedN, ToldN  int
	Summary        string
	Labels         []string
	CanonNew       string // the sheet for a new event; empty when the book has no Canon to put one in
	Check          *tlCheck
	Findings       int
	Unmarked       int // findings that name nothing drawn
	ShownByFilters bool
}

type brIn struct {
	Slug, ProjectID string
	Rows            []outlineRow
	View            timeline.ViewOut
	Filter          tlFilter
	Lo, Hi          string
	CanEdit         bool
	EditableCanons  map[string]bool
	EventCanons     map[string]string
	Check           *tlCheck
}

func (in brIn) canEditEvent(id string) bool {
	if !in.CanEdit {
		return false
	}
	return in.EditableCanons[in.EventCanons[id]]
}

// brFilterOn is true when any filter hides part of the drawing.
func brFilterOn(f tlFilter, lo, hi string) bool { return f.Entity != "" || lo != "" || hi != "" }

func brStatusStyle(s string) string {
	switch s {
	case "idea":
		return "dot"
	case "outline":
		return "dsh"
	}
	return ""
}

func brPad(n int) string { return strconv.Itoa(n) }

// brAbove stacks a title above a mark, ending just over the date; brBelow stacks it under a mark, under the number.
func brAbove(lines []string) []brLine {
	out := make([]brLine, len(lines))
	for i, l := range lines {
		out[i] = brLine{Y: -36 - float64(len(lines)-1-i)*17, T: l}
	}
	return out
}

func brBelow(lines []string, from float64) []brLine {
	out := make([]brLine, len(lines))
	for i, l := range lines {
		out[i] = brLine{Y: from + float64(i)*17, T: l}
	}
	return out
}

func buildBraid(in brIn) braid {
	b := braid{}
	filtered := brFilterOn(in.Filter, in.Lo, in.Hi)
	rowByID := map[string]*outlineRow{}
	rowAt := map[string]int{}
	for i := range in.Rows {
		rowByID[in.Rows[i].ID] = &in.Rows[i]
		rowAt[in.Rows[i].ID] = i
	}
	// The scenes of the book as it is told: the leaves, in reading order.
	var units []*outlineRow
	unitAt := map[string]int{}
	for i := range in.Rows {
		r := &in.Rows[i]
		if r.ChildCount == 0 && (r.Kind == "scene" || r.Kind == "chapter") {
			unitAt[r.ID] = len(units)
			units = append(units, r)
		}
	}
	// the first unit at or after a row: an event told by a chapter that holds scenes is told where its first scene is
	firstUnit := func(id string) (int, bool) {
		if u, ok := unitAt[id]; ok {
			return u, true
		}
		at, ok := rowAt[id]
		if !ok {
			return 0, false
		}
		for i := at + 1; i < len(in.Rows); i++ {
			if u, ok := unitAt[in.Rows[i].ID]; ok {
				return u, true
			}
		}
		return 0, false
	}
	byKey := map[string]timeline.ViewItem{}
	covered := map[string]bool{}
	var evOrder []timeline.ViewItem // events as the book tells them
	for _, it := range in.View.Items {
		byKey[it.Key] = it
		if it.Kind == "event" {
			for _, t := range it.Told {
				covered[t.ID] = true
			}
		}
	}
	for _, k := range in.View.Narrative {
		if it, ok := byKey[k]; ok && it.Kind == "event" {
			evOrder = append(evOrder, it)
		}
	}
	keep := func(it timeline.ViewItem) bool { return tlKeep(it, in.Filter, in.Lo, in.Hi) }

	// ---- the lived line: events and dated scenes no event covers, in story order, then what has no date ----
	var dated, undated []timeline.ViewItem
	for _, it := range in.View.Items {
		if !keep(it) {
			continue
		}
		if it.Dated {
			dated = append(dated, it)
		} else if it.Kind == "event" {
			undated = append(undated, it)
		}
	}
	// ---- the told line: every scene in reading order, and each event where the book tells it ----
	// An event sits at the place its first scene gives it; the book's own order of events then moves events among the places events
	// hold, exactly as the order is made (timeline.order.set): the k-th event of the book's order takes the k-th place.
	type node struct {
		key  float64
		unit int
		ev   *timeline.ViewItem
	}
	var slots []float64
	for _, it := range evOrder {
		pos := float64(len(units)) + 1 + float64(it.StoryIndex)/1e6 // told by no scene: after everything, in story order
		if len(it.Told) > 0 {
			if u, ok := firstUnit(it.Told[0].ID); ok {
				pos = float64(u) - 0.5
			}
		}
		slots = append(slots, pos)
	}
	sort.SliceStable(slots, func(i, j int) bool { return slots[i] < slots[j] })
	var nodes []node
	shown := map[string]bool{} // the scenes tied to what a filter keeps
	if filtered {
		for _, it := range in.View.Items {
			if !keep(it) {
				continue
			}
			if it.Kind == "scene" {
				shown[it.ID] = true
			}
			for _, t := range it.Told {
				shown[t.ID] = true
			}
		}
	}
	for i := range units {
		if filtered && !shown[units[i].ID] {
			continue
		}
		nodes = append(nodes, node{key: float64(i), unit: i})
	}
	for k := range evOrder {
		it := evOrder[k]
		if keep(it) {
			nodes = append(nodes, node{key: slots[k], unit: -1, ev: &it})
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].key < nodes[j].key })

	nLived := len(dated) + len(undated)
	b.LivedN, b.ToldN = nLived, len(nodes)
	b.Marks = max(nLived, len(nodes))
	if b.Marks > brMax {
		b.Over = true
		return b
	}
	b.Moves = in.CanEdit && !filtered
	switch {
	case !in.CanEdit:
		b.Why = "You can read this book but not change it."
	case filtered:
		b.Why = "Moving is off while the drawing is filtered. Clear the filters to move marks."
	}

	// ---- lived positions: even steps, an axis break where the dates jump far ahead of the rest ----
	var days []int
	for _, it := range dated {
		if d, ok := storydate.Parse(it.StoryDate); ok {
			days = append(days, civilDays(d.Year, max(d.Month, 1), max(d.Day, 1)))
		} else {
			days = append(days, 0)
		}
	}
	jump := brJump(days)
	x := brX0
	var lived []*brMark
	livedX := map[string]*brMark{}
	for i, it := range dated {
		if jump[i] {
			b.Breaks = append(b.Breaks, brBreak{X: x - brStep/2 + 18})
			x += 36
		}
		can := in.CanEdit && !filtered && !covered[it.ID]
		if it.Kind == "event" {
			can = can && in.canEditEvent(it.ID)
		}
		m := brLive(it, rowByID, x, in.Slug, can)
		m.Idx = i
		lived = append(lived, m)
		livedX[it.Key] = m
		x += brStep
	}
	if len(undated) > 0 {
		if len(dated) > 0 {
			b.Breaks = append(b.Breaks, brBreak{X: x - brStep/2 + 18})
			x += 36
		}
		for _, it := range undated {
			m := brLive(it, rowByID, x, in.Slug, !filtered && in.canEditEvent(it.ID))
			m.Idx = len(lived)
			m.Sub, m.Und = "no date", true
			m.Style = "hol dsh"
			lived = append(lived, m)
			livedX[it.Key] = m
			x += brStep
		}
	}
	b.Lived = lived
	if len(lived) > 0 {
		b.LX1 = lived[len(lived)-1].X + brStep/2
	}
	// where each lived gap puts a thing down
	var dd []*storydate.Date
	for _, it := range dated {
		d, ok := storydate.Parse(it.StoryDate)
		if ok {
			dd = append(dd, &d)
		} else {
			dd = append(dd, nil)
		}
	}
	for g := 0; g <= len(dated) && len(dated) > 0; g++ {
		var a, c *storydate.Date
		if g > 0 {
			a = dd[g-1]
		}
		if g < len(dated) {
			c = dd[g]
		}
		d, tie, ok := brBetween(a, c)
		if !ok {
			continue
		}
		gx := 0.0
		switch {
		case g == 0:
			gx = lived[0].X - brStep/2
		case g == len(dated):
			gx = lived[g-1].X + brStep/2
		default:
			gx = (lived[g-1].X + lived[g].X) / 2
			if lived[g].X-lived[g-1].X > brStep+1 {
				gx = lived[g-1].X + brStep/2
			}
		}
		text := brDate(d.String())
		if tie {
			text += ", with " + lived[g-1].Title
		}
		gp := brGap{Line: "lived", X: gx, Date: d.String(), Text: text, Tie: tie}
		if g > 0 {
			gp.Prev = lived[g-1].Key
		}
		if g < len(dated) {
			gp.Next = lived[g].Key
		}
		b.Gaps = append(b.Gaps, gp)
	}

	// ---- told positions ----
	x = brX0
	unitMark := map[int]*brMark{}
	evMark := map[string]*brMark{}
	var told []*brMark
	scenes := 0
	for _, n := range nodes {
		if n.ev != nil {
			m := brLive(*n.ev, rowByID, x, in.Slug, in.CanEdit && !filtered)
			m.Y, m.Sub, m.Style = brTY, "", "hol"
			m.Lines = brBelow(brWrap(m.Title, 17), 36)
			m.Idx = len(told)
			m.Aria = m.Title + ", event, as told, place " + brPad(len(told)+1) + " of " + brPad(len(nodes)) + " on the line"
			evMark[n.ev.ID] = m
			told = append(told, m)
		} else {
			u := units[n.unit]
			scenes++
			m := &brMark{Key: "scene:" + u.ID, ID: u.ID, Kind: "scene", Title: u.Title, Lines: brBelow(brWrap(u.Title, 17), 62), NumY: 40, Num: scenes, Rev: u.Revision, X: x, Y: brTY,
				Style: brStatusStyle(u.Status), Href: "/p/" + url.PathEscape(in.Slug) + "/d/" + url.PathEscape(u.ID), Can: in.CanEdit && !filtered, Idx: len(told), Covered: covered[u.ID]}
			m.Parent, m.DK = u.ParentID, u.Kind
			if u.Kind == "scene" {
				m.Ch = u.ParentID
				if p := rowByID[m.Ch]; p != nil {
					m.Top = p.ParentID
				}
			} else {
				m.Ch, m.Top = u.ID, u.ParentID
			}
			m.G = brGlance{Where: u.InTitle, Status: u.StatusTxt, When: brDateRange(u.StoryDate, u.StoryDateEnd), Open: m.Href, OpenText: "Open the chapter"}
			m.Aria = fmt.Sprintf("%s, %s %d of %d as told", u.Title, u.KindLabel, scenes, brUnits(units, filtered, shown))
			if u.StoryDate != "" {
				m.Aria += ", " + brDate(u.StoryDate)
			}
			if !storyDated(u.StoryDate) && !covered[u.ID] {
				m.Ring = true
				b.NoDay++
				m.Aria += ", no day yet"
			}
			unitMark[n.unit] = m
			told = append(told, m)
		}
		x += brStep
	}
	b.Told = told
	if len(told) > 0 {
		b.TX1 = told[len(told)-1].X + brStep/2
	}
	// where each told gap puts a scene or a chapter down (doc.move)
	var us []*brMark // the scenes, in order
	var uu []*outlineRow
	for _, n := range nodes {
		if n.ev == nil {
			us = append(us, unitMark[n.unit])
			uu = append(uu, units[n.unit])
		}
	}
	for g := 0; g <= len(us); g++ {
		var p, nx *brMark
		if g > 0 {
			p = us[g-1]
		}
		if g < len(us) {
			nx = us[g]
		}
		gx := 0.0
		switch {
		case p != nil:
			gx = p.X + brStep/2
		case nx != nil:
			gx = nx.X - brStep/2
		default:
			continue
		}
		// after the scene before
		s, c, text := "", "", "first"
		if p != nil {
			text = "after " + p.Title
			if uu[g-1].Kind == "scene" {
				s = p.Parent + "|" + p.ID
			} else {
				s = p.ID + "|" // a chapter that holds nothing yet: the scene becomes its first
			}
			c = p.Top + "|" + p.Ch
		} else if nx != nil && uu[g].Kind == "scene" {
			s = nx.Parent + "|"
			c = nx.Top + "|"
		} else if nx != nil {
			c = nx.Top + "|"
		}
		gp := brGap{Line: "told", X: gx, Text: text, S: s, C: c}
		if p != nil {
			gp.Prev = p.ID
		}
		if nx != nil {
			gp.Next = nx.ID
		}
		b.Gaps = append(b.Gaps, gp)
		// at the start of the next chapter, when the one before ends here
		if p != nil && nx != nil && p.Ch != nx.Ch {
			s2, c2, t2 := "", "", "at the start of "+brWhere(in.Rows, rowByID, nx)
			if uu[g].Kind == "scene" {
				s2 = nx.Parent + "|"
			}
			if p.Top != nx.Top {
				c2 = nx.Top + "|"
			} else {
				c2 = ""
			}
			if s2 != "" || c2 != "" {
				b.Gaps = append(b.Gaps, brGap{Line: "told", X: gx + 8, Text: t2, S: s2, C: c2, Prev: p.ID, Next: nx.ID})
			}
		}
	}
	// part brackets under the told line
	var cur *brPart
	last := ""
	for _, m := range told {
		if m.Kind != "scene" {
			continue
		}
		pt := brPartOf(rowByID, m.ID)
		if pt == "" || pt != last {
			if cur != nil {
				b.Parts = append(b.Parts, *cur)
				cur = nil
			}
		}
		last = pt
		if pt == "" {
			continue
		}
		if cur == nil {
			cur = &brPart{X1: m.X, X2: m.X, Y: brTY + 112, Label: displayTitle(rowByID[pt].Title)}
		}
		cur.X2 = m.X
	}
	if cur != nil {
		b.Parts = append(b.Parts, *cur)
	}

	// ---- threads: from a mark of the lived line down to its place on the told line ----
	thread := func(x1, y1, x2, y2 float64) string {
		return fmt.Sprintf("M%.0f,%.0f C%.0f,%.0f %.0f,%.0f %.0f,%.0f", x1, y1, x1, y1+130, x2, y2-130, x2, y2)
	}
	for _, m := range lived {
		var to *brMark
		if m.Kind == "event" {
			to = evMark[m.ID]
		} else if u, ok := unitAt[m.ID]; ok {
			to = unitMark[u]
		}
		if to != nil {
			b.Threads = append(b.Threads, brThread{D: thread(m.X, brLY+16, to.X, brTY-16), Ev: m.Kind == "event"})
		}
	}
	for _, m := range told {
		if m.Ring {
			b.Threads = append(b.Threads, brThread{D: fmt.Sprintf("M%.0f,%.0f V%.0f", m.X, brTY-88, brTY-16), Ev: true})
		}
	}
	for _, m := range lived {
		b.HasEvents = b.HasEvents || m.Kind == "event"
	}
	for _, m := range told {
		b.HasEvents = b.HasEvents || m.Kind == "event"
	}

	// ---- the check's numbers, on the marks they name ----
	if in.Check != nil {
		b.Check = in.Check
		all := append(append([]*brMark(nil), lived...), told...)
		for _, f := range in.Check.Findings {
			hit := false
			for _, k := range f.Keys {
				for _, m := range all {
					if m.Key == k {
						m.Badges = append(m.Badges, brBadge{N: f.Num, Warn: f.Severity != "error"})
						hit = true
					}
				}
			}
			if !hit {
				b.Unmarked++
			}
			b.Findings++
		}
		for _, m := range all {
			for i := range m.Badges {
				m.Badges[i].X, m.Badges[i].Y = 19, -6+float64(i)*20
			}
		}
	}

	for _, m := range append(append([]*brMark(nil), lived...), told...) {
		if m.Kind == "event" {
			m.G.Edit = m.Href
			if in.canEditEvent(m.ID) {
				m.G.Sheet = brSheet(in.ProjectID, m.ID)
			}
		}
	}
	for i := range b.Breaks {
		bx := b.Breaks[i].X
		b.Breaks[i].D = fmt.Sprintf("M%.0f,%.0f l10,-22 M%.0f,%.0f l10,-22", bx-8, brLY+11, bx, brLY+11)
	}
	for i := range b.Parts {
		pt := &b.Parts[i]
		pt.X1, pt.X2 = pt.X1-12, pt.X2+12
		pt.D = fmt.Sprintf("M%.0f,%.0f V%.0f H%.0f V%.0f", pt.X1, pt.Y-8, pt.Y, pt.X2, pt.Y-8)
		pt.MX, pt.TY = (pt.X1+pt.X2)/2, pt.Y+22
	}
	axis := func(y, from, to float64, brs []brBreak) string {
		d := ""
		for _, br := range brs {
			d += fmt.Sprintf("M%.0f,%.0f H%.0f ", from, y, br.X-18)
			from = br.X + 18
		}
		return d + fmt.Sprintf("M%.0f,%.0f H%.0f", from, y, to)
	}
	b.LAxis, b.TAxis = axis(brLY, brX0-40, max(b.LX1, brX0), b.Breaks), axis(brTY, brX0-40, max(b.TX1, brX0), nil)
	b.LCap, b.TCap = brLY-4, brTY-4
	b.W = max(1100, max(b.LX1, b.TX1)+70)
	b.Fit = b.W <= 1800
	b.LY, b.TY = brLY, brTY
	b.H = brTY + 150
	b.Summary = fmt.Sprintf("Above, the order things happened, %d marks; below, the order the book tells them, %d. Threads join each scene or event to its place on the page.", len(lived), len(told))
	return b
}

func storyDated(s string) bool {
	_, ok := storydate.Parse(s)
	return ok
}

func brUnits(units []*outlineRow, filtered bool, shown map[string]bool) int {
	if !filtered {
		return len(units)
	}
	n := 0
	for _, u := range units {
		if shown[u.ID] {
			n++
		}
	}
	return n
}

// brDateRange writes a start and an end the way the glance does.
func brDateRange(date, end string) string {
	switch {
	case date == "":
		return ""
	case end != "":
		return brDate(date) + " to " + brDate(end)
	}
	return brDate(date)
}

// brJump marks the dates that come after a far longer wait than the rest of the line has: the lived line is drawn in even steps,
// so a jump of years between two days of one week is shown as a break in the axis, not as space.
func brJump(days []int) []bool {
	out := make([]bool, len(days))
	if len(days) < 4 {
		return out
	}
	var gaps []int
	for i := 1; i < len(days); i++ {
		gaps = append(gaps, days[i]-days[i-1])
	}
	s := append([]int(nil), gaps...)
	sort.Ints(s)
	median := s[len(s)/2]
	for i, g := range gaps {
		if g > 365 && g > 8*max(median, 1) {
			out[i+1] = true
		}
	}
	return out
}

// brPartOf is the part a scene sits in, walking up from it, or empty.
func brPartOf(rows map[string]*outlineRow, id string) string {
	for hops, r := 0, rows[id]; r != nil && hops < 16; hops++ {
		if r.Kind == "part" {
			return r.ID
		}
		r = rows[r.ParentID]
	}
	return ""
}

// brWhere names the chapter or part a scene sits in, for "at the start of ...".
func brWhere(rows []outlineRow, byID map[string]*outlineRow, m *brMark) string {
	if p := byID[m.Parent]; p != nil && p.ID != m.ID {
		return displayTitle(p.Title)
	}
	return m.Title
}

// brLive makes the mark of a lived-line item. The told line makes its event marks from the same item.
func brLive(it timeline.ViewItem, rows map[string]*outlineRow, x float64, slug string, can bool) *brMark {
	m := &brMark{Key: it.Key, ID: it.ID, Kind: it.Kind, Title: displayTitle(it.Title), X: x, Y: brLY, Rev: it.Revision, Can: can}
	m.Lines = brAbove(brWrap(m.Title, 17))
	m.Sub, m.SubY = brDate(it.StoryDate), -19

	m.Style = "hol"
	m.G.When = brDateRange(it.StoryDate, it.StoryDateEnd)
	if it.StoryLabel != "" {
		m.G.When += " (" + it.StoryLabel + ")"
	}
	if it.Kind == "event" {
		m.Href = "/timeline/events/" + url.PathEscape(it.ID)
		m.G.Open, m.G.OpenText = m.Href, "Open in the Canon"
		if it.Location != nil {
			m.G.Place = it.Location.Name
		}
		for _, p := range it.Participants {
			w := p.Entity.Name
			if p.Role != "" {
				w += " (" + p.Role + ")"
			}
			m.G.Who = append(m.G.Who, w)
		}
		for _, t := range it.Told {
			w := ""
			if n := len(t.Breadcrumb); n > 1 {
				w = displayTitle(t.Breadcrumb[n-2].Title)
			}
			m.G.Told = append(m.G.Told, tlTold{Title: displayTitle(t.Title), Href: "/p/" + url.PathEscape(slug) + "/d/" + url.PathEscape(t.ID), Where: w})
		}
		m.Aria = m.Title + ", event"
	} else {
		m.Href = "/p/" + url.PathEscape(slug) + "/d/" + url.PathEscape(it.ID)
		m.G.Open, m.G.OpenText = m.Href, "Open the chapter"
		if r := rows[it.ID]; r != nil {
			m.Style, m.DK = brStatusStyle(r.Status), r.Kind
			m.Rev = r.Revision
			m.G.Status, m.G.Where = r.StatusTxt, r.InTitle
		} else {
			m.Style = ""
		}
		m.Aria = m.Title + ", scene"
	}
	if it.Dated {
		m.Aria += ", as lived, " + brDate(it.StoryDate)
	} else {
		m.Aria += ", with no date"
	}
	return m
}

// brSheet is the address of an event's form as a sheet, and of the form for a new one.
func brSheet(projectID, event string) string {
	if event == "" {
		return "/ui/projects/" + url.PathEscape(projectID) + "/timeline/sheet?new=1"
	}
	return "/ui/projects/" + url.PathEscape(projectID) + "/timeline/sheet?event=" + url.QueryEscape(event)
}

func brFilterText(f tlFilter, lo, hi string, names map[string]string) string {
	var parts []string
	if f.Entity != "" {
		n := names[f.Entity]
		if n == "" {
			n = "one person or place"
		}
		parts = append(parts, n)
	}
	if f.From != "" || f.To != "" {
		switch {
		case f.From != "" && f.To != "":
			parts = append(parts, f.From+" to "+f.To)
		case f.From != "":
			parts = append(parts, "from "+f.From)
		default:
			parts = append(parts, "to "+f.To)
		}
	}
	if len(parts) == 0 {
		return "anyone or anywhere, any dates"
	}
	return strings.Join(parts, ", ")
}
