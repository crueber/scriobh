package review

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/crueber/scriobh/internal/db"
	"github.com/crueber/scriobh/internal/ops"
)

// A suggestion from the reader of a share link (F-243). It is the same row as a member's, with no author account: the reader's name
// is the label (as for a Word author) and share_id names the link, so the writer sees it in Review marked "from a link" and
// accepts or dismisses it like any other. It is written against the text as it is now, in plain mode (the reader selected words
// as the page shows them), through the checks an accepted suggestion passes, so a change that could never be applied is refused
// here. The share package decides whether the link may write it and counts it against the link's allowance.

// GuestSuggestion is what a link's reader sends: one change to the words they selected.
type GuestSuggestion struct {
	ProjectID, DocumentID, ShareID string
	Name                           string
	Selection, Before, After       string
	Where                          string // replace, delete, before or after
	Text                           string // the new words (Markdown); empty for delete
	Note                           string // why, optional
	ClientKey                      string
}

// change turns what a reader sent into the one change it is.
func (g GuestSuggestion) change() (ChangeIn, *ops.Error) {
	if strings.TrimSpace(g.Selection) == "" {
		return ChangeIn{}, ops.Invalid("selection", "Select the words you want to change first.")
	}
	ch := ChangeIn{Quote: g.Selection, Before: g.Before, After: g.After, Text: g.Text}
	switch g.Where {
	case "replace", "":
		ch.Where = "replace"
		if strings.TrimSpace(g.Text) == "" {
			return ch, ops.Invalid("text", "Write the new words, or choose Delete.")
		}
	case "delete":
		ch.Where, ch.Text = "replace", ""
	case "before", "after":
		ch.Where = g.Where
		if strings.TrimSpace(g.Text) == "" {
			return ch, ops.Invalid("text", "Write the words to put there.")
		}
	default:
		return ch, ops.Invalid("where", "Choose replace, delete, before or after.")
	}
	if utf8.RuneCountInString(g.Text) > MaxGuestBody {
		return ch, ops.Invalid("text", "The new words are limited to "+itoa(MaxGuestBody)+" characters.")
	}
	return ch, nil
}

// InsertGuestSuggestion writes the suggestion in the caller's transaction and returns its id and the events to flush with it
// (ids only). The owner and the editors are told, with no actor: a guest is nobody's account. The caller has authorized the link.
func InsertGuestSuggestion(c *ops.Ctx, tx *sql.Tx, g GuestSuggestion) (string, []ops.Event, error) {
	name, ge := CleanGuestName(g.Name)
	if ge != nil {
		return "", nil, ge
	}
	note := strings.TrimSpace(g.Note)
	if utf8.RuneCountInString(note) > MaxGuestBody {
		return "", nil, ops.Invalid("note", "A note is limited to "+itoa(MaxGuestBody)+" characters.")
	}
	ch, e := g.change()
	if e != nil {
		return "", nil, e
	}
	h, err := loadDocHead(c, tx, g.ProjectID, g.DocumentID)
	if err != nil {
		return "", nil, err
	}
	if h.Deleted {
		return "", nil, ops.NotFound("document")
	}
	open, err := OpenSuggestions(tx, g.ProjectID)
	if err != nil {
		return "", nil, err
	}
	if open >= MaxOpenSuggestionsPerProj {
		return "", nil, ops.Conflict("This book has taken the most suggestions it can for now.")
	}
	chs, err := buildChanges(c, tx, g.ProjectID, g.DocumentID, h, []ChangeIn{ch}, true)
	if err != nil {
		// Why a selection cannot be placed is told to a member, who can read the notes and the ghosted text; to a reader of a link
		// every reason is the same words, or the reasons would tell them whether text they guess at is in a private note.
		var oe *ops.Error
		if errors.As(err, &oe) && oe.Code == ops.CodeInvalid {
			return "", nil, ops.Invalid("selection", "That change could not be placed. Select a stretch of ordinary text inside one paragraph, and suggest different words.")
		}
		return "", nil, err
	}
	raw, _ := json.Marshal(chs)
	now := db.Now()
	id := db.NewID("sug")
	if _, err := tx.ExecContext(c, `INSERT INTO suggestions(id, project_id, document_id, author_id, author_label, share_id, client_key, status, base_revision, ops_json, note, created_at, updated_at)
		VALUES (?,?,?,NULL,?,?,?, 'open', ?,?,?,?,?)`, id, g.ProjectID, g.DocumentID, name, g.ShareID, nullStr(g.ClientKey), h.Revision, string(raw), note, now, now); err != nil {
		return "", nil, err
	}
	rows, err := tx.QueryContext(c, `SELECT user_id FROM project_members WHERE project_id = ? AND role IN ('owner','editor')`, g.ProjectID)
	if err != nil {
		return "", nil, err
	}
	var who []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return "", nil, err
		}
		who = append(who, u)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", nil, err
	}
	rows.Close()
	for _, u := range who {
		if err := notify(tx, u, g.ProjectID, "suggestion", "", id, g.DocumentID, "", now); err != nil {
			return "", nil, err
		}
	}
	return id, []ops.Event{{Type: "suggestion.created", ProjectID: g.ProjectID, DocumentID: g.DocumentID, Payload: map[string]any{"suggestion_id": id}}}, nil
}

// GuestSuggestionByKey finds the suggestion a link already took with this key at or after cut: the same suggestion sent twice.
func GuestSuggestionByKey(tx *sql.Tx, shareID, key, cut string) (string, bool) {
	var id string
	if err := tx.QueryRow(`SELECT id FROM suggestions WHERE share_id = ? AND client_key = ? AND created_at > ? ORDER BY created_at DESC LIMIT 1`, shareID, key, cut).Scan(&id); err != nil {
		return "", false
	}
	return id, true
}
