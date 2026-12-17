package share

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/domain/review"
	"github.com/crueber/scriobh/internal/ops"
)

// SuggestionIn is a reader's suggested change to the words they selected (F-243).
type SuggestionIn struct {
	DocumentID string `json:"document_id" desc:"The document the words are in."`
	Selection  string `json:"selection" desc:"The words selected, as the page shows them."`
	Before     string `json:"before,omitempty" desc:"Some of the text just before the selection, as shown, to tell repeats apart."`
	After      string `json:"after,omitempty" desc:"Some of the text just after it."`
	Where      string `json:"where" enum:"replace,delete,before,after" desc:"replace the words, delete them, or put new words just before or after them."`
	Text       string `json:"text,omitempty" desc:"The new words (Markdown), up to 2,000 characters. Not for delete."`
	Note       string `json:"note,omitempty" desc:"Why, up to 2,000 characters."`
	Name       string `json:"name" desc:"The name to write under, up to 60 characters. The writer sees it with (from a link)."`
}

// SuggestionOut is the suggestion written, as the reader sent it.
type SuggestionOut struct {
	ID         string `json:"id"`
	DocumentID string `json:"document_id"`
	Selection  string `json:"selection"`
	Where      string `json:"where"`
	Text       string `json:"text,omitempty"`
	Note       string `json:"note,omitempty"`
	Name       string `json:"name"`
	CreatedAt  string `json:"created_at"`
}

// SuggestionResult is the answer: the suggestion, and Duplicate when the same one was sent in the last minute and nothing new was written.
type SuggestionResult struct {
	Suggestion SuggestionOut `json:"suggestion"`
	Duplicate  bool          `json:"duplicate,omitempty"`
}

func suggestionKey(in SuggestionIn) string {
	h := sha256.New()
	for _, f := range []string{in.DocumentID, in.Name, in.Where, in.Text, in.Note, in.Selection, in.Before, in.After} {
		h.Write([]byte(f))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// AddSuggestion writes a reader's suggestion through the same checks as a member's (review.InsertGuestSuggestion), counted against the
// same allowance as the link's comments: a refused attempt is an attempt, and an hour's comments and suggestions are one number.
// The caller has authenticated the link and opened it; this checks the scope, that the link shows the document, and the limits.
func AddSuggestion(ctx context.Context, env *ops.Env, m *Meter, sink GuestSink, l Link, in SuggestionIn, perHour int) (SuggestionResult, error) {
	var res SuggestionResult
	if !l.CanComment() {
		return res, ops.Forbidden("This link is for reading only.")
	}
	d := env.DB
	now := db.NowTime()
	if n, oldest := m.Fails(l.ID, now.Add(-time.Hour)); n > 0 {
		recent, _, err := guestRecent(ctx, d.Read(), l.ID, db.Format(now.Add(-time.Hour)))
		if err != nil {
			return res, err
		}
		if recent+n >= perHour {
			return res, &RateError{RetryAfter: retryAfter(oldest, now)}
		}
	}
	res, err := addSuggestion(ctx, env, sink, l, in, perHour)
	if err != nil {
		var rate *RateError
		var oe *ops.Error
		if !errors.As(err, &rate) && errors.As(err, &oe) && oe.Code != ops.CodeInternal {
			m.Fail(l.ID, now)
		}
	}
	return res, err
}

func addSuggestion(ctx context.Context, env *ops.Env, sink GuestSink, l Link, in SuggestionIn, perHour int) (SuggestionResult, error) {
	var res SuggestionResult
	if in.DocumentID == "" {
		return res, ops.Invalid("document_id", "Say which document you are suggesting a change to.")
	}
	d := env.DB
	ok, err := Covers(ctx, d, l, in.DocumentID)
	if err != nil {
		return res, err
	}
	if !ok {
		return res, ops.NotFound("document")
	}
	if in.Where == "" {
		in.Where = "replace"
	}
	key := suggestionKey(in)
	c := &ops.Ctx{Context: ctx, Env: env}
	var id string
	err = d.WithTx(ctx, func(tx *sql.Tx) error {
		res.Duplicate = false
		if dup, found := review.GuestSuggestionByKey(tx, l.ID, key, db.Format(db.NowTime().Add(-duplicateWindow))); found {
			id, res.Duplicate = dup, true
			return nil
		}
		if err := guestAllowance(ctx, tx, l.ID, perHour); err != nil {
			return err
		}
		sid, evs, err := review.InsertGuestSuggestion(c, tx, review.GuestSuggestion{ProjectID: l.ProjectID, DocumentID: in.DocumentID, ShareID: l.ID, Name: in.Name,
			Selection: in.Selection, Before: in.Before, After: in.After, Where: in.Where, Text: in.Text, Note: in.Note, ClientKey: key})
		if err != nil {
			return err
		}
		id = sid
		return sink.FlushTx(tx, "", evs, nil)
	})
	if err != nil {
		return res, err
	}
	if !res.Duplicate {
		sink.Wake()
	}
	var created, note string
	_ = d.Read().QueryRowContext(ctx, `SELECT created_at, note FROM suggestions WHERE id = ?`, id).Scan(&created, &note)
	name, _ := review.CleanGuestName(in.Name)
	text := in.Text
	if in.Where == "delete" {
		text = ""
	}
	res.Suggestion = SuggestionOut{ID: id, DocumentID: in.DocumentID, Selection: in.Selection, Where: in.Where, Text: text, Note: note, Name: name, CreatedAt: created}
	return res, nil
}
