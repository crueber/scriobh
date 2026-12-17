package share

import (
	"context"
	"database/sql"
	"testing"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/ops"
	"github.com/crueber/scriobh/internal/testutil"
)

type testGuestSink struct{}

func (testGuestSink) FlushTx(*sql.Tx, string, []ops.Event, []ops.AuditEntry) error { return nil }
func (testGuestSink) Wake()                                                        {}

func suggestFixture(t *testing.T) (*ops.Env, Link) {
	t.Helper()
	d := testutil.DB(t)
	now := db.Now()
	for _, q := range []string{
		`INSERT INTO users(id, oidc_issuer, oidc_sub, email, display_name, role, created_at, updated_at) VALUES ('usr_1','t','s','a@t','A','writer','` + now + `','` + now + `')`,
		`INSERT INTO projects(id, owner_id, title, slug, created_at, updated_at) VALUES ('prj_1','usr_1','Book','b','` + now + `','` + now + `')`,
		`INSERT INTO project_members(project_id, user_id, role, created_at) VALUES ('prj_1','usr_1','owner','` + now + `')`,
		`INSERT INTO documents(id, project_id, kind, title, content, content_hash, revision, created_at, updated_at) VALUES ('doc_1','prj_1','chapter','One','The quiet house stood alone.','h1',1,'` + now + `','` + now + `')`,
		`INSERT INTO share_links(id, project_id, token_hash, scope, whole, created_by, created_at, updated_at) VALUES ('shl_1','prj_1','th1','comment',1,'usr_1','` + now + `','` + now + `')`,
	} {
		if _, err := d.Writer().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return &ops.Env{DB: d}, Link{ID: "shl_1", ProjectID: "prj_1", ProjectTitle: "Book", Scope: ScopeComment, Ghosts: "omit", Whole: true}
}

func TestAddSuggestionReturnsNormalizedTextAndCleanedNote(t *testing.T) {
	env, l := suggestFixture(t)
	ctx := context.Background()
	m := NewMeter(env.DB)

	// delete returns Text: "" even if caller passed non-empty Text, and Note has bidi/CRLF/whitespace cleaned.
	res, err := AddSuggestion(ctx, env, m, testGuestSink{}, l, SuggestionIn{
		DocumentID: "doc_1",
		Selection:  "quiet ",
		Where:      "delete",
		Text:       "should-be-cleared",
		Note:       "  why\r\n\u202ehere  ",
		Name:       "  Alice\u202e ",
	}, 20)
	if err != nil {
		t.Fatalf("delete AddSuggestion: %v", err)
	}
	if res.Suggestion.Text != "" {
		t.Errorf("delete suggestion Text = %q, want empty", res.Suggestion.Text)
	}
	if res.Suggestion.Note != "why\nhere" {
		t.Errorf("cleaned Note = %q, want %q", res.Suggestion.Note, "why\nhere")
	}
	if res.Suggestion.Name != "Alice" {
		t.Errorf("cleaned Name = %q, want %q", res.Suggestion.Name, "Alice")
	}

	// Control characters and invalid UTF-8 in Note are rejected.
	for _, bad := range []string{"bad\x07note", "bad\x00note", "bad\xffnote"} {
		if _, err := AddSuggestion(ctx, env, m, testGuestSink{}, l, SuggestionIn{
			DocumentID: "doc_1",
			Selection:  "house",
			Where:      "replace",
			Text:       "cottage",
			Note:       bad,
			Name:       "Alice",
		}, 20); ops.AsError(err).Code != ops.CodeInvalid {
			t.Errorf("bad note %q: got %v, want invalid", bad, err)
		}
	}
}
