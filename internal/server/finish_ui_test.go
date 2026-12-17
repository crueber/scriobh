package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/ops"
)

// TestAuthzFinishPages: every word of Finish is a page of its own. Make a manuscript, Export & backup, Kindle & mail and
// Website are for the owner and an editor and are not there for anyone else (404, so the page leaks nothing); Cover and
// Editions keep the gate they have always had, which also lets a reviewer and a reader see them. The words that lead
// to each page are offered by the same gates.
func TestAuthzFinishPages(t *testing.T) {
	e := newWriteEnv(t)
	editor := e.s.newCaller(t, "editor", ops.RoleWriter)
	reviewer := e.s.newCaller(t, "reviewer", ops.RoleReader)
	reader := e.s.newCaller(t, "reader", ops.RoleReader)
	stranger := e.s.newCaller(t, "stranger", ops.RoleWriter)
	e.s.addMember(t, e.pid, editor.userID, ops.ProjectEditor)
	e.s.addMember(t, e.pid, reviewer.userID, ops.ProjectReviewer)
	e.s.addMember(t, e.pid, reader.userID, ops.ProjectReader)
	base := "/p/" + e.slug

	editors := []string{"/compile", "/export", "/kindle", "/site"}
	for _, p := range editors {
		for _, c := range []caller{e.owner, editor} {
			rec := e.s.do(c, "GET", base+p, "")
			if rec.Code != http.StatusOK {
				t.Errorf("%s as %s: %d", p, c.name, rec.Code)
				continue
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%s as %s: the page may be cached", p, c.name)
			}
			body := rec.Body.String()
			for _, w := range []string{base + "/compile", base + "/cover", base + "/editions", base + "/export", base + "/kindle", base + "/site"} {
				if !strings.Contains(body, `class="words"`) || !strings.Contains(body, `href="`+w+`"`) {
					t.Errorf("%s as %s: the word %s is not offered", p, c.name, w)
				}
			}
			if !strings.Contains(body, `aria-current="page"`) {
				t.Errorf("%s as %s: no word is current", p, c.name)
			}
		}
		for _, c := range []caller{reviewer, reader, stranger} {
			if rec := e.s.do(c, "GET", base+p, ""); rec.Code != http.StatusNotFound {
				t.Errorf("%s as %s: %d, want 404", p, c.name, rec.Code)
			}
		}
		if rec := e.s.do(caller{name: "anonymous"}, "GET", base+p, ""); rec.Code == http.StatusOK {
			t.Errorf("%s: anonymous opened the page", p)
		}
	}
	// Cover and Editions answer every member, and offer a person who cannot make anything only the two words that are theirs.
	for _, p := range []string{"/cover", "/editions"} {
		for _, c := range []caller{e.owner, editor, reviewer, reader} {
			if rec := e.s.do(c, "GET", base+p, ""); rec.Code != http.StatusOK {
				t.Errorf("%s as %s: %d", p, c.name, rec.Code)
			}
		}
		if rec := e.s.do(stranger, "GET", base+p, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s as a stranger: %d, want 404", p, rec.Code)
		}
		body := e.s.do(reader, "GET", base+p, "").Body.String()
		for _, w := range []string{"/compile", "/export", "/kindle", "/site"} {
			if strings.Contains(body, `href="`+base+w+`"`) && !strings.Contains(body, base+w+`" aria-current`) {
				// the strip of sections is not this page's words; only the words nav is checked
				if i := strings.Index(body, `class="words"`); i >= 0 {
					if j := strings.Index(body[i:], "</nav>"); strings.Contains(body[i:i+j], `href="`+base+w+`"`) {
						t.Errorf("%s as a reader: the word %s is offered", p, w)
					}
				}
			}
		}
	}
	// Export & backup, as the dialog's body, is unchanged: the form, without the words.
	frag := e.s.do(e.owner, "GET", "/ui/projects/"+e.pid+"/export", "")
	if frag.Code != http.StatusOK || !strings.Contains(frag.Body.String(), `name="include_excluded"`) {
		t.Errorf("the export form: %d", frag.Code)
	}
}
