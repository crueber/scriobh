package server

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/domain/docs"
	"github.com/crueber/scriobh/internal/domain/review"
)

// A reader's suggestion (F-243): POST /s/{token}/api/suggestions, allowed where the link allows comments, counted with them, and kept
// as an ordinary suggestion that the writer sees marked as from a link and accepts or dismisses like any other.

func (w *shareWorld) suggest(tok, body string, hdr ...string) *httptest.ResponseRecorder {
	return w.pub("POST", "/s/"+tok+"/api/suggestions", body, hdr...)
}

func sugBody(docID, sel, where, text, name string) string {
	return `{"document_id":` + jsonString(docID) + `,"selection":` + jsonString(sel) + `,"where":` + jsonString(where) + `,"text":` + jsonString(text) + `,"name":` + jsonString(name) + `}`
}

func (w *shareWorld) openSuggestions(t *testing.T) []review.SuggestionOut {
	t.Helper()
	out := w.callAs(t, w.owner, "suggestion.list", review.SuggestionListIn{ProjectID: w.pid, Status: "open"}).(review.SuggestionListOut)
	return out.Items
}

func TestAReadersSuggestionIsKeptAsASuggestionFromALink(t *testing.T) {
	w := newShareWorld(t, nil)
	_, readTok := w.link(t, `{"scope":"read"}`)
	_, tok := w.link(t, `{"scope":"comment"}`)
	// a read-only link is refused, whatever it sends
	if r := w.suggest(readTok, sugBody(w.doc1, "stood alone on the hill", "replace", "waited on the hill", "Ruth")); r.Code != 403 {
		t.Errorf("a read link suggested: %d %s", r.Code, r.Body)
	}
	if n := len(w.openSuggestions(t)); n != 0 {
		t.Fatalf("the refused one was kept: %d", n)
	}
	// a comment link may: replace, delete, before and after
	rec := w.suggest(tok, sugBody(w.doc1, "stood alone on the hill", "replace", "waited on the hill", "  Ruth  Reader "))
	if rec.Code != 201 {
		t.Fatalf("replace: %d %s", rec.Code, rec.Body)
	}
	var made struct {
		Suggestion struct{ ID, DocumentID, Selection, Where, Text, Name string }
	}
	decode(t, rec, &made)
	if made.Suggestion.ID == "" || made.Suggestion.Name != "Ruth Reader" || made.Suggestion.Selection != "stood alone on the hill" || made.Suggestion.Where != "replace" {
		t.Fatalf("answer: %+v", made)
	}
	noLeak(t, "the answer", rec.Body.String())
	for _, c := range []string{sugBody(w.doc1, "goodbye", "delete", "", "Ruth"), sugBody(w.doc1, "goodbye", "before", "a long ", "Ruth"), sugBody(w.doc1, "The quiet house", "after", " (old)", "Ruth")} {
		if r := w.suggest(tok, c); r.Code != 201 {
			t.Fatalf("%s: %d %s", c, r.Code, r.Body)
		}
	}
	items := w.openSuggestions(t)
	if len(items) != 4 {
		t.Fatalf("open suggestions: %d", len(items))
	}
	var mine *review.SuggestionOut
	for i := range items {
		if items[i].ID == made.Suggestion.ID {
			mine = &items[i]
		}
	}
	if mine == nil || mine.Author.Kind != "link" || mine.Author.Name != "Ruth Reader" || mine.Author.UserID != "" || mine.CanWithdraw || !mine.CanDecide || len(mine.Changes) != 1 || mine.Changes[0].Text != "waited on the hill" {
		t.Fatalf("the suggestion: %+v", mine)
	}
	// the text is untouched until the writer accepts
	d := w.callAs(t, w.owner, "doc.get", docs.DocIn{ID: w.doc1}).(docs.Item).Item
	if !strings.Contains(d.Content, "stood alone on the hill") {
		t.Fatal("the text changed before it was accepted")
	}
	// it shows in Review marked "(from a link)", and a name that looks like another author does not pass for one
	page := w.s.do(w.owner, "GET", "/p/shared-book/review?view=suggestions", "").Body.String()
	if !strings.Contains(page, "Ruth Reader (from a link)") {
		t.Errorf("the review queue does not mark it: %.400s", page)
	}
	// the writer accepts one and dismisses another, as for any suggestion
	if rec := w.s.do(w.owner, "POST", "/api/v1/projects/"+w.pid+"/suggestions/"+made.Suggestion.ID+"/accept", "{}"); rec.Code != 200 {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	if d := w.callAs(t, w.owner, "doc.get", docs.DocIn{ID: w.doc1}).(docs.Item).Item; !strings.Contains(d.Content, "waited on the hill") {
		t.Errorf("accepted, but the text is: %s", d.Content)
	}
	for _, it := range items {
		if it.ID != made.Suggestion.ID {
			if rec := w.s.do(w.owner, "POST", "/api/v1/projects/"+w.pid+"/suggestions/"+it.ID+"/reject", ""); rec.Code != 200 {
				t.Fatalf("dismiss: %d %s", rec.Code, rec.Body)
			}
			break
		}
	}
}

func TestAReadersSuggestionIsRefusedInWords(t *testing.T) {
	w := newShareWorld(t, nil)
	at := time.Now()
	try := func(tok, body string) *httptest.ResponseRecorder { // the link's own bucket is not what this test is about
		at = at.Add(10 * time.Second)
		w.s.limiter.now = func() time.Time { return at }
		return w.suggest(tok, body)
	}
	_, tok := w.link(t, `{"scope":"comment"}`)
	_, one := w.link(t, `{"scope":"comment","document_ids":["`+w.doc2+`"]}`)
	for name, c := range map[string]struct {
		tok, body string
		code      int
	}{
		"no name":                     {tok, sugBody(w.doc1, "stood alone on the hill", "replace", "waited", " "), 422},
		"no new words":                {tok, sugBody(w.doc1, "stood alone on the hill", "replace", "", "Ruth"), 422},
		"no words to insert":          {tok, sugBody(w.doc1, "goodbye", "before", " ", "Ruth"), 422},
		"no selection":                {tok, sugBody(w.doc1, "", "replace", "x", "Ruth"), 422},
		"words that are not there":    {tok, sugBody(w.doc1, "a guess that is not there", "replace", "x", "Ruth"), 422},
		"the same words":              {tok, sugBody(w.doc1, "goodbye", "replace", "goodbye", "Ruth"), 422},
		"an unknown where":            {tok, sugBody(w.doc1, "goodbye", "swap", "x", "Ruth"), 422},
		"too long":                    {tok, sugBody(w.doc1, "goodbye", "replace", strings.Repeat("x", 2001), "Ruth"), 422},
		"no document":                 {tok, sugBody("", "goodbye", "replace", "x", "Ruth"), 422},
		"a note, not a chapter":       {tok, sugBody(w.noteDoc, "twist", "replace", "x", "Ruth"), 404},
		"another book's chapter":      {tok, sugBody(w.otherDoc, "words", "replace", "x", "Ruth"), 404},
		"outside the link's chapters": {one, sugBody(w.doc1, "goodbye", "replace", "x", "Ruth"), 404},
		"an unknown field":            {tok, `{"document_id":"` + w.doc1 + `","body":"hi","name":"Sam"}`, 422},
	} {
		rec := try(c.tok, c.body)
		if rec.Code != c.code {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, c.code)
		}
	}
	// A selection in a private note, one in ghosted text and one that is nowhere are the same refusal, in the same words:
	// the reasons would tell a stranger what a note says.
	same := ""
	for _, sel := range []string{"do not show", "a guess that is not there", "SECRETNOTE do not show%% continues"} {
		rec := try(tok, sugBody(w.doc1, sel, "replace", "x", "Ruth"))
		if rec.Code != 422 {
			t.Fatalf("%q: %d %s", sel, rec.Code, rec.Body)
		}
		if same == "" {
			same = rec.Body.String()
		} else if rec.Body.String() != same {
			t.Errorf("a selection %q is refused in other words:\n%s\n%s", sel, rec.Body, same)
		}
		noLeak(t, "the refusal", rec.Body.String())
	}
	if n := len(w.openSuggestions(t)); n != 0 {
		t.Errorf("%d refused suggestions were kept", n)
	}
}

func TestAReadersSuggestionNeedsAPassphraseLinksProof(t *testing.T) {
	w := newShareWorld(t, nil)
	_, tok := w.link(t, `{"scope":"comment","passphrase":"correct horse battery"}`)
	body := sugBody(w.doc1, "stood alone on the hill", "replace", "waited on the hill", "Ruth")
	if r := w.suggest(tok, body); r.Code != 401 {
		t.Errorf("without the proof: %d %s", r.Code, r.Body)
	}
	if r := w.suggest(tok, body, "X-Share-Unlock", "not a proof"); r.Code != 401 {
		t.Errorf("with a wrong proof: %d", r.Code)
	}
	if n := len(w.openSuggestions(t)); n != 0 {
		t.Fatalf("a suggestion was kept without the proof: %d", n)
	}
	var u struct{ Proof string }
	decode(t, w.pub("POST", "/s/"+tok+"/api/unlock", `{"passphrase":"correct horse battery"}`), &u)
	if r := w.suggest(tok, body, "X-Share-Unlock", u.Proof); r.Code != 201 {
		t.Errorf("with the proof: %d %s", r.Code, r.Body)
	}
}

// One bucket and one hour for a link's comments and suggestions together.
func TestAReadersSuggestionsAndCommentsShareTheLinksLimits(t *testing.T) {
	// the per-link bucket (20 a minute, a burst of ten), asked before anything is read
	w := newShareWorld(t, nil)
	_, tok := w.link(t, `{"scope":"comment"}`)
	now := time.Now()
	w.s.limiter.now = func() time.Time { return now }
	codes := map[int]int{}
	for i := 0; i < 12; i++ {
		var r *httptest.ResponseRecorder
		if i%2 == 0 {
			r = w.pub("POST", "/s/"+tok+"/api/comments", `{"document_id":"`+w.doc2+`","body":"a thought `+fmt.Sprint(i)+`","name":"Sam"}`)
		} else {
			r = w.suggest(tok, sugBody(w.doc1, "stood alone on the hill", "replace", fmt.Sprint("waited ", i), "Sam"))
		}
		codes[r.Code]++
	}
	if codes[429] != 2 || codes[201] != 10 {
		t.Errorf("one bucket for both: %v (a burst of ten, then refused)", codes)
	}
	// the hour: comments and suggestions are counted together
	w2 := newShareWorld(t, map[string]string{"SCRIOBH_SHARE_COMMENTS_PER_HOUR": "3"})
	_, tok2 := w2.link(t, `{"scope":"comment"}`)
	at := time.Now()
	restore := db.SetClock(func() time.Time { return at })
	defer restore()
	step := func() { at = at.Add(time.Second); w2.s.limiter.now = func() time.Time { return at } }
	step()
	if r := w2.pub("POST", "/s/"+tok2+"/api/comments", `{"document_id":"`+w2.doc2+`","body":"one","name":"Sam"}`); r.Code != 201 {
		t.Fatalf("comment: %d %s", r.Code, r.Body)
	}
	for i := 0; i < 2; i++ {
		step()
		if r := w2.suggest(tok2, sugBody(w2.doc1, "stood alone on the hill", "replace", fmt.Sprint("waited ", i), "Sam")); r.Code != 201 {
			t.Fatalf("suggestion %d: %d %s", i, r.Code, r.Body)
		}
	}
	step()
	r := w2.suggest(tok2, sugBody(w2.doc1, "goodbye", "delete", "", "Sam"))
	if r.Code != 429 || r.Header().Get("Retry-After") == "" {
		t.Errorf("a fourth thing in the hour: %d %v %s", r.Code, r.Header(), r.Body)
	}
	if r := w2.pub("POST", "/s/"+tok2+"/api/comments", `{"document_id":"`+w2.doc2+`","body":"two","name":"Sam"}`); r.Code != 429 {
		t.Errorf("a comment after three suggestions and comments: %d", r.Code)
	}
	// a refused attempt is an attempt: guesses at text spend the hour as they do for comments
	at = at.Add(61 * time.Minute)
	step()
	for i := 0; i < 3; i++ {
		step()
		if r := w2.suggest(tok2, sugBody(w2.doc1, fmt.Sprint("a guess that is not there ", i), "replace", "x", "Eve")); r.Code != 422 {
			t.Fatalf("guess %d: %d", i, r.Code)
		}
	}
	step()
	if r := w2.suggest(tok2, sugBody(w2.doc1, "stood alone on the hill", "replace", "waited again", "Sam")); r.Code != 429 {
		t.Errorf("after three refused guesses: %d", r.Code)
	}
}

// The same suggestion sent twice within a minute is one suggestion.
func TestAReadersDoubleSubmitIsOneSuggestion(t *testing.T) {
	w := newShareWorld(t, nil)
	_, tok := w.link(t, `{"scope":"comment"}`)
	now := time.Now()
	restore := db.SetClock(func() time.Time { return now })
	defer restore()
	body := sugBody(w.doc1, "stood alone on the hill", "replace", "waited on the hill", "Ruth")
	first := w.suggest(tok, body)
	now = now.Add(5 * time.Second)
	second := w.suggest(tok, body)
	if first.Code != 201 || second.Code != 200 || !strings.Contains(second.Body.String(), `"duplicate":true`) {
		t.Fatalf("first %d, second %d %s", first.Code, second.Code, second.Body)
	}
	if n := len(w.openSuggestions(t)); n != 1 {
		t.Errorf("%d suggestions", n)
	}
}
