package server

import (
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/ops"
	"github.com/crueber/scriobh/internal/shortcuts"
	"github.com/crueber/scriobh/internal/testutil"
)

// The shortcuts window (F-1250) is a fragment made from the registry. It names no project and reads none, so what the server
// decides is who may have it (anyone signed in, of any role), which sections it shows first, and that it holds nothing a page
// may not: no script, no style attribute.

var reRow = regexp.MustCompile(`data-row="([a-z0-9_]+)"`)

func shownRows(body string) []string {
	var ids []string
	for _, m := range reRow.FindAllStringSubmatch(body, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

func TestAuthzShortcutsFragment(t *testing.T) {
	s := newAuthzServer(t)
	if rec := s.do(caller{name: "anonymous"}, "GET", "/ui/shortcuts?scope=write", ""); rec.Code != http.StatusSeeOther && rec.Code != http.StatusFound && rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d, want a sign-in", rec.Code)
	} else if rec.Code != http.StatusUnauthorized && !strings.HasPrefix(rec.Header().Get("Location"), "/auth/login") {
		t.Errorf("anonymous is sent to %q", rec.Header().Get("Location"))
	}
	// a script that asks (X-Scriobh-Fetch) is told 401, not sent through a sign-in page it would put in the dialog
	req := httptest.NewRequest("GET", "/ui/shortcuts?scope=write", nil)
	req.Header.Set("X-Scriobh-Fetch", "1")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous script: %d, want 401", rec.Code)
	}
	for _, role := range []string{ops.RoleAdmin, ops.RoleWriter, ops.RoleReader} {
		c := s.newCaller(t, "kb-"+role, role)
		rec := s.do(c, "GET", "/ui/shortcuts?scope=app", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", role, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "private, no-cache" {
			t.Errorf("%s: Cache-Control %q", role, cc)
		}
		if rec.Header().Get("ETag") == "" {
			t.Errorf("%s: no validator", role)
		}
	}
}

// openTab is the tab the window opens on, and the body of its panel.
func openTab(body string) (string, string) {
	m := regexp.MustCompile(`aria-selected="true"[^>]*data-tab="([a-z]+)"`).FindStringSubmatch(body)
	if m == nil {
		return "", ""
	}
	i := strings.Index(body, `data-tab-panel="`+m[1]+`"`)
	if i < 0 {
		return m[1], ""
	}
	rest := body[i:]
	if j := strings.Index(rest[1:], `class="kb-panel"`); j >= 0 {
		rest = rest[:j+1]
	}
	return m[1], rest
}

func TestShortcutsFragmentIsMadeFromTheRegistry(t *testing.T) {
	s := newAuthzServer(t)
	c := s.newCaller(t, "kb-writer", ops.RoleWriter)
	get := func(q string) string {
		rec := s.do(c, "GET", "/ui/shortcuts?"+q, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", q, rec.Code)
		}
		return rec.Body.String()
	}
	sections := regexp.MustCompile(`class="kb-group( is-here)?" aria-labelledby="kb-g-([a-z]+)"`)
	// the writing view opens on its tab; that tab's panel is the only one shown, and the sections of the page come first in it
	body := get("scope=write&ai=1&edit=1")
	tab, panel := openTab(body)
	if tab != "writing" {
		t.Errorf("the writing view opens on %q", tab)
	}
	var ids []string
	for _, m := range sections.FindAllStringSubmatch(panel, -1) {
		ids = append(ids, m[2])
		if (m[1] != "") != (m[2] == "write" || m[2] == "edges" || m[2] == "undo" || m[2] == "alts" || m[2] == "ai" || m[2] == "chapters" || m[2] == "canon" || m[2] == "comments" || m[2] == "tree") {
			t.Errorf("%s: marked as this page or not wrongly: %q", m[2], m[1])
		}
	}
	if len(ids) < 3 || ids[0] != "write" {
		t.Errorf("sections of the writing tab: %v", ids)
	}
	if strings.Contains(panel, `kb-panel" id="kb-p-`) && strings.Count(body, `role="tabpanel"`) < 2 {
		t.Error("the window has one panel, not one for each tab")
	}
	if !strings.Contains(body, `role="tablist"`) || strings.Count(body, `role="tab"`) < 3 {
		t.Error("the window's tabs are not a tablist")
	}
	if tab, panel := openTab(get("scope=read")); tab != "reading" || !regexp.MustCompile(`class="kb-group is-here" aria-labelledby="kb-g-read"`).MatchString(panel) {
		t.Errorf("the reading view opens on %q, and does not put its keys first", tab)
	}
	for sc, want := range map[string]string{"outline": "manuscript", "cards": "manuscript", "status": "manuscript", "research": "story", "timeline": "story"} {
		tab, panel := openTab(get("scope=" + sc + "&edit=1"))
		if tab != want {
			t.Errorf("%s opens on %q, want %q", sc, tab, want)
		}
		if first := sections.FindStringSubmatch(panel); first == nil || first[2] != map[string]string{"outline": "outline", "cards": "cards", "status": "status", "research": "research", "timeline": "timeline"}[sc] {
			t.Errorf("%s: the first section of its tab is %v", sc, first)
		}
		// a person who cannot edit there is shown none of its keys: the script that has them is not loaded for them
		if strings.Contains(get("scope="+sc+"&edit=0"), `aria-labelledby="kb-g-`+map[string]string{"outline": "outline", "cards": "cards", "status": "status", "research": "research", "timeline": "timeline"}[sc]+`"`) {
			t.Errorf("%s: a reader is shown its editing section", sc)
		}
	}
	if tab, _ := openTab(get("scope=nonsense")); tab != "everywhere" {
		t.Errorf("an unknown scope opens on %q", tab)
	}
	if tab, _ := openTab(get("scope=app")); tab != "everywhere" {
		t.Errorf("every other page opens on %q", tab)
	}
}

func TestShortcutsFragmentIsQuick(t *testing.T) {
	testutil.Timing(t)
	s := newAuthzServer(t)
	c := s.newCaller(t, "kb-quick", ops.RoleWriter)
	first := s.do(c, "GET", "/ui/shortcuts?scope=write&ai=1&edit=1", "")
	t.Logf("fragment: %d bytes, %d gzip", first.Body.Len(), gzipSize(first.Body.Bytes()))
	const n = 60
	var d []time.Duration
	for i := 0; i < n; i++ {
		t0 := time.Now()
		rec := s.do(c, "GET", "/ui/shortcuts?scope=write&ai=1&edit=1", "")
		d = append(d, time.Since(t0))
		if rec.Code != http.StatusOK {
			t.Fatal(rec.Code)
		}
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	p95 := d[n*95/100]
	t.Logf("fragment: median %v, p95 %v", d[n/2], p95)
	if p95 > 20*time.Millisecond {
		t.Errorf("p95 is %v, the budget is 20 ms", p95)
	}
}

// Every signed-in page carries the header icon, the account-menu line and the hints the palette reads; the page says its scope.
func TestShortcutsEntryPointsAreOnEverySignedInPage(t *testing.T) {
	s := newWebServer(t)
	n := 0
	for _, f := range pageFixtures() {
		body := renderPage(t, s, f)
		if !strings.Contains(body, `class="topbar"`) || !strings.Contains(body, `id="palette"`) {
			continue // a page with no frame, or no person signed in
		}
		n++
		for _, want := range []string{`class="icon-btn kb-open" data-kb-open data-scope="`, `aria-keyshortcuts="Shift+/"`, `data-none="`, `<dialog id="palette"`, `data-keys="{&#34;k&#34;:{`, `#keyboard`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", f.name, want)
			}
		}
		if got := strings.Count(body, "data-kb-open"); got != 2 {
			t.Errorf("%s has %d openers, want the header icon and the account-menu line", f.name, got)
		}
		if regexp.MustCompile(`aria-keyshortcuts="[^"]*Mod`).MatchString(html.UnescapeString(body)) {
			t.Errorf("%s has an aria-keyshortcuts that says Mod", f.name)
		}
		if strings.Contains(body, `data-pc=`) {
			t.Errorf("%s has a hand-typed key", f.name)
		}
	}
	if n < 10 {
		t.Errorf("only %d signed-in pages checked", n)
	}
	// the writing view's buttons carry the registry's tokens (the fixtures' paths are not the real ones, so the scope is checked by ScopeOf)
	checked := 0
	for _, f := range pageFixtures() {
		body := html.UnescapeString(renderPage(t, s, f)) // a + in an attribute is written &#43;
		if f.name != "write" || !strings.Contains(body, `id="fmtbar"`) {
			continue
		}
		checked++
		for _, want := range []string{`data-cmd="redo"`, `data-keys="Mod+Shift+Z Mod+Y"`, `data-keys="Mod+Z"`, `data-keys="Mod+Alt+2"`, `data-keys="Alt+Shift+A"`, `data-keys="Mod+E"`, `aria-keyshortcuts="Control+Alt+ArrowDown Meta+Alt+ArrowDown Alt+PageDown"`} {
			if !strings.Contains(body, want) && !strings.Contains(body, strings.NewReplacer("ArrowDown", "ArrowUp", "PageDown", "PageUp").Replace(want)) {
				t.Errorf("the writing view lacks %s", want)
			}
		}
	}
	if checked == 0 {
		t.Error("no writing view was rendered")
	}
}

// shortcutsFixture is the window as the lint test renders it, for a page of the given scope.
func shortcutsFixture(scope string, ai, edit bool) shortcutsView {
	pg := Page{Lang: "en", UIDir: "ltr"}
	return shortcutsView{Page: pg, Tabs: shortcuts.BuildTabs(func(k string) string { return pg.T(k) }, scope, ai, edit, false)}
}
