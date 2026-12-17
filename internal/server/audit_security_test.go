package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/events"
	"github.com/crueber/scriobh/internal/ops"
	"github.com/crueber/scriobh/internal/testutil"
)

// S1: canonAliases must never produce an open redirect via protocol-relative
// paths (//evil.com/compendium) or backslashes, while preserving normal 301
// redirects for /compendium, /compendiums/..., and /p/{slug}/compendium.
func TestAuditCanonAliasesOpenRedirect(t *testing.T) {
	s := newAuthzServer(t)
	owner := s.newCaller(t, "owner", ops.RoleWriter)
	proj := idOf(t, s.do(owner, "POST", "/api/v1/projects", `{"title":"Alias Book"}`).Body.Bytes())
	var projOut struct{ Item struct{ Slug string } }
	_ = json.Unmarshal(s.do(owner, "GET", "/api/v1/projects/"+proj, "").Body.Bytes(), &projOut)

	for _, tc := range []struct {
		method string
		target string
	}{
		{"GET", "http://example.com//evil.com/compendium"},
		{"HEAD", "http://example.com//evil.com/compendiums"},
		{"GET", "http://example.com//evil.com/compendium?view=trash"},
		{"GET", `http://example.com/\evil.com/compendium`},
		{"GET", `http://example.com/compendium\evil.com`},
	} {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		if owner.cookie != nil {
			req.AddCookie(owner.cookie)
		}
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		loc := rec.Header().Get("Location")
		if strings.HasPrefix(loc, "//") || strings.Contains(loc, `\`) || strings.Contains(loc, "evil.com/canon") {
			t.Errorf("%s %s redirected to unsafe Location %q (status %d)", tc.method, tc.target, loc, rec.Code)
		}
	}

	// Normal legacy paths still 301 redirect to their Canon destinations.
	for from, want := range map[string]string{
		"/compendium":             "/canon",
		"/compendiums":            "/canons",
		"/compendiums?view=trash": "/canons?view=trash",
		"/p/" + projOut.Item.Slug + "/compendium": "/p/" + projOut.Item.Slug + "/canon",
	} {
		rec := s.do(owner, "GET", from, "")
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != want {
			t.Errorf("GET %s: got %d Location=%q, want 301 %q", from, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}

// C14: bodyLimit must normalize legacy /api/v1/compendiums/{id}/attachments
// paths before matching against s.bigBody so uploads over 2 MiB are accepted.
func TestAuditLegacyCompendiumAttachmentUploadBodyLimit(t *testing.T) {
	f := newAttFixture(t, nil)
	bigText := bytes.Repeat([]byte("line of canon attachment text\n"), 80*1024) // ~2.4 MiB (> 2 MiB maxBody)
	rec := f.uploadTo(f.owner, "/api/v1/compendiums/"+f.cid+"/attachments", "filename=big.txt", bigText, "text/plain")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/compendiums/%s/attachments (%d bytes): got %d %s, want 201", f.cid, len(bigText), rec.Code, rec.Body)
	}
}

// S6: A project-pinned API key must lose access to the project's primary Canon
// (404) and stop exposing it in /api/v1/_whoami when the key's owner is
// removed from the project, when the project is trashed (for a non-owner), or
// when the project's passphrase gate refuses keys.
func TestAuditProjectPinnedKeyRemovedOrTrashedLosesCanonAccess(t *testing.T) {
	s := newAuthzServer(t)
	owner := s.newCaller(t, "owner", ops.RoleWriter)
	editor := s.newCaller(t, "editor", ops.RoleWriter)

	cid := idOf(t, s.do(owner, "POST", "/api/v1/canons", `{"name":"Shared Bible"}`).Body.Bytes())
	pid := idOf(t, s.do(owner, "POST", "/api/v1/projects", `{"title":"Book One"}`).Body.Bytes())
	if rec := s.do(owner, "PUT", "/api/v1/projects/"+pid+"/canon", `{"canon_id":"`+cid+`"}`); rec.Code != 200 {
		t.Fatalf("set primary: %d %s", rec.Code, rec.Body)
	}
	if rec := s.do(owner, "POST", "/api/v1/projects/"+pid+"/members", `{"email":"editor@test.local","role":"editor","add_to_canon":true}`); rec.Code != 201 {
		t.Fatalf("add member: %d %s", rec.Code, rec.Body)
	}

	key, _ := s.mintKey(t, editor, `{"name":"editor proj key","scope":"write","project_id":"`+pid+`"}`)

	whoamiHasCanon := func() (bool, string) {
		t.Helper()
		rec := s.doKey(key, "GET", "/api/v1/_whoami", "")
		if rec.Code != 200 {
			t.Fatalf("_whoami: %d %s", rec.Code, rec.Body)
		}
		var out struct {
			Canon *struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"canon"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Canon != nil, rec.Body.String()
	}

	// Baseline: member of both project and primary Canon.
	if rec := s.doKey(key, "GET", "/api/v1/canons/"+cid, ""); rec.Code != 200 {
		t.Fatalf("baseline canon.get: %d %s", rec.Code, rec.Body)
	}
	if has, body := whoamiHasCanon(); !has || !strings.Contains(body, cid) {
		t.Fatalf("baseline whoami missing canon: %s", body)
	}

	// 1. Removed from project (still a member of Canon C): must get 404 on C and no canon in _whoami.
	if rec := s.do(owner, "DELETE", "/api/v1/projects/"+pid+"/members?user_id="+editor.userID, ""); rec.Code != 200 {
		t.Fatalf("remove member: %d %s", rec.Code, rec.Body)
	}
	if rec := s.doKey(key, "GET", "/api/v1/canons/"+cid, ""); rec.Code != 404 {
		t.Errorf("removed member project-pinned key GET canon: got %d, want 404: %s", rec.Code, rec.Body)
	}
	if rec := s.doKey(key, "POST", "/api/v1/canons/"+cid+"/entities", `{"kind":"character","name":"Ghost"}`); rec.Code != 404 {
		t.Errorf("removed member project-pinned key POST entity: got %d, want 404: %s", rec.Code, rec.Body)
	}
	if has, body := whoamiHasCanon(); has || strings.Contains(body, cid) || strings.Contains(body, "Shared Bible") {
		t.Errorf("removed member whoami leaked primary canon: %s", body)
	}

	// 2. Re-added, then project trashed: non-owner editor's project-pinned key loses access.
	if rec := s.do(owner, "POST", "/api/v1/projects/"+pid+"/members", `{"email":"editor@test.local","role":"editor"}`); rec.Code != 201 {
		t.Fatalf("re-add member: %d %s", rec.Code, rec.Body)
	}
	if rec := s.doKey(key, "GET", "/api/v1/canons/"+cid, ""); rec.Code != 200 {
		t.Fatalf("restored member canon.get: %d %s", rec.Code, rec.Body)
	}
	if rec := s.do(owner, "POST", "/api/v1/projects/"+pid+"/trash", ""); rec.Code != 200 {
		t.Fatalf("trash project: %d %s", rec.Code, rec.Body)
	}
	if rec := s.doKey(key, "GET", "/api/v1/canons/"+cid, ""); rec.Code != 404 {
		t.Errorf("trashed project key GET canon: got %d, want 404: %s", rec.Code, rec.Body)
	}
	if has, body := whoamiHasCanon(); has || strings.Contains(body, cid) || strings.Contains(body, "Shared Bible") {
		t.Errorf("trashed project whoami leaked primary canon: %s", body)
	}

	// 3. Restored and passphrase-locked (allow_keys=false): key is gated (403) on primary Canon and _whoami hides canon & title.
	if rec := s.do(owner, "POST", "/api/v1/projects/"+pid+"/restore", ""); rec.Code != 200 {
		t.Fatalf("restore project: %d %s", rec.Code, rec.Body)
	}
	if rec := s.do(owner, "PUT", "/api/v1/projects/"+pid+"/passphrase", `{"passphrase":"correct horse battery"}`); rec.Code != 200 {
		t.Fatalf("set passphrase: %d %s", rec.Code, rec.Body)
	}
	if rec := s.doKey(key, "GET", "/api/v1/canons/"+cid, ""); rec.Code != 403 || !strings.Contains(rec.Body.String(), ops.ReasonProjectKeysRefused) {
		t.Errorf("locked project key GET primary canon: got %d %s, want 403 %s", rec.Code, rec.Body, ops.ReasonProjectKeysRefused)
	}
	if has, body := whoamiHasCanon(); has || strings.Contains(body, cid) || strings.Contains(body, "Shared Bible") || strings.Contains(body, "Book One") {
		t.Errorf("locked project whoami leaked canon or project title: %s", body)
	}
}

// S8: Canon SSE stream shape() must redact source_id, target_id, and change_id
// from canon.merged and canon.split without mutating the shared payload map.
func TestAuditCanonSSEShapeRedactsMergeSplit(t *testing.T) {
	for _, typ := range []string{"canon.merged", "canon.split"} {
		orig := map[string]any{
			"source_id": "cmp_src",
			"target_id": "cmp_dst",
			"change_id": "cch_secret",
			"moved":     4,
		}
		ev := events.Event{
			Seq:     10,
			Type:    typ,
			CanonID: "cmp_src",
			ActorID: "usr_owner",
			At:      "2026-01-01T00:00:00Z",
			Payload: orig,
		}
		shaped := shape(ev, events.Scope{Kind: events.ScopeCanon, ID: "cmp_src"}, "usr_other", false)
		for _, k := range []string{"source_id", "target_id", "change_id"} {
			if _, exists := shaped.Payload[k]; exists {
				t.Errorf("%s: Canon stream payload still contains %q: %v", typ, k, shaped.Payload)
			}
			if _, exists := orig[k]; !exists {
				t.Errorf("%s: shape mutated original payload map, lost %q", typ, k)
			}
		}
		if shaped.Payload["moved"] != 4 {
			t.Errorf("%s: moved=%v, want 4", typ, shaped.Payload["moved"])
		}
	}

	// entity.merged on a Canon stream keeps its intra-Canon entity source_id/target_id.
	entEv := events.Event{
		Seq:     11,
		Type:    "entity.merged",
		CanonID: "cmp_1",
		Payload: map[string]any{"source_id": "ent_1", "target_id": "ent_2"},
	}
	entShaped := shape(entEv, events.Scope{Kind: events.ScopeCanon, ID: "cmp_1"}, "usr_other", false)
	if entShaped.Payload["source_id"] != "ent_1" || entShaped.Payload["target_id"] != "ent_2" {
		t.Errorf("entity.merged payload altered unexpectedly: %v", entShaped.Payload)
	}
}

// S12: scriobh_book cookie set by GET /p/{slug}/canon/open must use
// s.Cfg.Secure() rather than r.TLS != nil (important behind TLS-terminating proxies).
func TestAuditBookCookieRespectsCfgSecure(t *testing.T) {
	for _, tc := range []struct {
		baseURL    string
		wantSecure bool
	}{
		{"https://scriobh.example.com", true},
		{"http://127.0.0.1:8080", false},
	} {
		d := testutil.DB(t)
		cfg := testutil.Config(t, map[string]string{
			"SCRIOBH_RATE_LIMIT": "0",
			"SCRIOBH_BASE_URL":   tc.baseURL,
		})
		s, err := New(Deps{Cfg: cfg, DB: d})
		if err != nil {
			t.Fatal(err)
		}
		owner := s.newCaller(t, "owner", ops.RoleWriter)
		pid := idOf(t, s.do(owner, "POST", "/api/v1/projects", `{"title":"Cookie Book"}`).Body.Bytes())
		var projOut struct{ Item struct{ Address string } }
		_ = json.Unmarshal(s.do(owner, "GET", "/api/v1/projects/"+pid, "").Body.Bytes(), &projOut)

		req := httptest.NewRequest("GET", "/p/"+projOut.Item.Address+"/canon/open", nil)
		req.AddCookie(owner.cookie) // r.TLS is nil, simulating behind reverse proxy
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("%s: GET /p/%s/canon/open: %d %s", tc.baseURL, projOut.Item.Address, rec.Code, rec.Body)
		}
		var found *http.Cookie
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == bookCookie {
				found = ck
				break
			}
		}
		if found == nil {
			t.Fatalf("%s: missing %s cookie", tc.baseURL, bookCookie)
		}
		if found.Secure != tc.wantSecure || !found.HttpOnly {
			t.Errorf("%s: cookie Secure=%v (want %v), HttpOnly=%v", tc.baseURL, found.Secure, tc.wantSecure, found.HttpOnly)
		}
	}
}
