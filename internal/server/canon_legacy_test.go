package server

import (
	"context"
	"net/http"
	"testing"

	"github.com/crueber/scriobh/internal/domain/canons"
	"github.com/crueber/scriobh/internal/ops"
)

// The Compendium's old names still work in v3.0 (docs/OPEN-QUESTIONS.md, "The Canon rename"): an old API path, an
// old input field, an old query parameter, an old op name and an old MCP tool name reach the new op, and an old page
// address is sent to the new one for good. A project's slug that holds the word is not touched.
func TestCompendiumNamesStillAnswer(t *testing.T) {
	e := newCanonEnv(t)
	s, owner := e.s, e.owner

	// REST: the old path, and the old field name in the body.
	made := send(t, s, owner, "POST", "/api/v1/compendiums", `{"name":"Old Client"}`, 201)["item"].(map[string]any)
	cid := made["id"].(string)
	if got := send(t, s, owner, "GET", "/api/v1/compendiums/"+cid, "", 200)["item"].(map[string]any)["id"]; got != cid {
		t.Errorf("GET by the old path: %v", got)
	}
	p := e.project(t, owner, "My Compendium")
	send(t, s, owner, "PUT", "/api/v1/projects/"+p.ID+"/compendium", `{"compendium_id":"`+cid+`"}`, 200)
	if got := send(t, s, owner, "GET", "/api/v1/projects/"+p.ID+"/canon", "", 200); got["item"].(map[string]any)["primary"].(map[string]any)["canon_id"] != cid {
		t.Errorf("the old field did not set the primary Canon: %v", got)
	}
	// A body that only mentions the word in a value is left alone.
	if got := send(t, s, owner, "POST", "/api/v1/canons", `{"name":"\"compendium\": a word"}`, 201)["item"].(map[string]any)["name"]; got != `"compendium": a word` {
		t.Errorf("a value was rewritten: %q", got)
	}
	// An old query parameter name filters as the new one does: none of the book's entities is in a Canon that is not there.
	send(t, s, owner, "POST", "/api/v1/canons/"+cid+"/entities", `{"kind":"character","name":"Ada"}`, 201)
	all := send(t, s, owner, "GET", "/api/v1/projects/"+p.ID+"/entities", "", 200)["total"]
	old := send(t, s, owner, "GET", "/api/v1/projects/"+p.ID+"/entities?compendium_id=cmp_none", "", 200)["total"]
	cur := send(t, s, owner, "GET", "/api/v1/projects/"+p.ID+"/entities?canon_id=cmp_none", "", 200)["total"]
	if all != float64(1) || old != cur || old != float64(0) {
		t.Errorf("entities: %v in all, %v with the old filter, %v with the new one", all, old, cur)
	}

	// The registry: the old op name is the new op, with the same authorization.
	pr := ops.Principal{UserID: owner.userID, Role: ops.RoleWriter}
	if out, err := s.Reg.Call(context.Background(), pr, "compendium.get", canons.GetIn{ID: cid}); err != nil || out.(canons.DetailItem).Item.ID != cid {
		t.Errorf("compendium.get: %v %v", out, err)
	}
	if _, err := s.Reg.Call(context.Background(), ops.Principal{UserID: e.stranger.userID, Role: ops.RoleWriter}, "compendium.get", canons.GetIn{ID: cid}); ops.AsError(err).Code != ops.CodeNotFound {
		t.Errorf("a stranger through the old name: %v", err)
	}

	// Pages: a permanent redirect, with the query kept; a static file too; a slug is never rewritten.
	for from, to := range map[string]string{
		"/compendiums":                      "/canons",
		"/compendiums?view=trash":           "/canons?view=trash",
		"/p/" + p.Slug + "/compendium":      "/p/" + p.Slug + "/canon",
		"/static/css/compendium.css":        "/static/css/canon.css",
		"/ui/compendiums/" + cid + "/purge": "/ui/canons/" + cid + "/purge",
	} {
		rec := s.do(owner, "GET", from, "")
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != to {
			t.Errorf("GET %s: %d to %q, want 301 to %q", from, rec.Code, rec.Header().Get("Location"), to)
		}
	}
	if rec := s.do(owner, "GET", "/p/"+p.Slug, ""); rec.Code == http.StatusMovedPermanently || p.Slug != "my-compendium" {
		t.Errorf("the project %q was redirected: %d %s", p.Slug, rec.Code, rec.Header().Get("Location"))
	}
	// A page's write at the old address is served at the new one.
	if a, b := s.do(owner, "POST", "/ui/compendiums/"+cid+"/unarchive", ""), s.do(owner, "POST", "/ui/canons/"+cid+"/unarchive", ""); a.Code != b.Code || a.Code == http.StatusNotFound {
		t.Errorf("an old page write: %d, the new address: %d", a.Code, b.Code)
	}

	// MCP: the old tool name and the old argument name.
	key, _ := s.mintKey(t, owner, `{"name":"agent","scope":"write"}`)
	r := s.modernCall(t, key, "tools/call", map[string]any{"name": "project_compendium_get", "arguments": map[string]any{"id": p.ID}})
	if r.msg.Error != nil || r.msg.Result["isError"] == true {
		t.Errorf("the old tool name: %s", r.raw)
	}
}
