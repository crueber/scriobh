# 3-library-entry: Library, Import, Search, Entry and Desktop

36 pages. Shots: `wireframes/instrument-plan/shots/3-library-entry/` (light, dark, phone; no horizontal overflow on any). Today's shots are in `today/` by the file names given below. Only `family.css` is added to the kit; the one file that cannot link it is `signin-plain.html` (see Decisions).

Change: **restyle** = same place, new look. **moved** = new home. **new** = does not exist today.

## 1. The screens

### Library

| File | Shows | INVENTORY / routes | Today | Change |
|---|---|---|---|---|
| `library.html` | The shelf: the last-opened book face out with “Continue where you left off”, Hedgerow pinned, The Winter Ledger locked, one lying, the empty place. Views Your work / Archived / Trash. Phone: the books lie flat | F-020, F-035, F-025, F-030, F-959, F-1100, F-160 · `/` | 01, 125, 127 | restyle, moved (progress bar dropped) |
| `library-menu.html` | A spine's menu: Open, Unpin, Search this book, Cover…, Make a manuscript…, Export & backup…, Add files…, Git…, Editions…, Lock now, Archive, Move to the trash, mirror line with Rebuild. Phone: a bottom sheet | F-026, F-221 · `/ui/projects/{id}/menu` | 01 | restyle |
| `library-empty.html` | First visit: one empty place, one line, two ways on | empty states · `/` | 01 | restyle |
| `library-new.html` | New book sheet: title, kind, language, author, word goal, cover colour | F-021 · `/ui/projects/new` | 144 | restyle |
| `library-trash.html` | Trash view with its note, Restore, Delete forever… | F-026 · `/?state=trashed` | 01 | restyle |
| `library-delete.html` | Delete for good: type the exact title | F-026 · `/ui/projects/{id}/purge` | 01 | restyle |
| `library-archived.html` | Archived view, empty | F-026 · `/?state=archived` | 01 | restyle |

### Import

| File | Shows | INVENTORY / routes | Today | Change |
|---|---|---|---|---|
| `import.html` | Step 1 (nine kinds), step 2 (Markdown drop zone and options), imports in progress with Resume and Discard | F-340, F-804, F-953 · `/import` | 04 | restyle, moved |
| `import-word.html` | A Word file chosen; suggest / accept / reject tracked changes | F-986 · `/import` | 04 | restyle |
| `import-others.html` | Panels for EPUB, PDF, plain text, Scrivener, WordPress, Ghost, Pandoc (a catalogue) | F-804, F-986, F-953 · `/import` | 04 | restyle |
| `import-into.html` | Add files to a book, with Earlier imports and Undo this import | F-340, F-1243 · `/p/{slug}/import` | 53 | restyle |
| `import-review.html` | The staged review for a Word file: indented list with Edit open on one row, Left out, book fields, how it was cut, tracked changes, one button | F-1232 · `/import/d/{id}` | none (not in the shots) | restyle |
| `import-review-tools.html` | Repeated file, earlier fixes, possible chapter starts, pattern test, title-case offer, split a chapter, long-chapter acknowledgement | F-1239, F-1243 | none | restyle |
| `import-review-report.html` | EPUB book facts and files, PDF fidelity, Word changes and authors, research notes and sheets, files not imported | F-806, F-986 | none | restyle |
| `import-progress.html` | The fetch, upload line, reading, and “cannot go on” | F-358, F-1232 · `/import/d/{id}` | 05 | restyle |
| `import-result.html` | “Imported 10 documents”, the lines about the edition, suggestions and comments, undo, ways on | F-1232 | none | restyle |
| `import-git.html` | Address, token, branch, folder, what is kept, your imports with four states | F-358 · `/import/git` | 05 | restyle |

### Search

| File | Shows | INVENTORY / routes | Today | Change |
|---|---|---|---|---|
| `search.html` | Every-book search: results grouped by book, snippets, pager | F-160 · `/search` | 03 | restyle |
| `search-none.html` | No match | F-160 | 03 | restyle |
| `search-meaning.html` | Search by meaning inside a book, with what was sent | F-170, F-965 · `/p/{slug}/search?mode=meaning` | 39 | restyle, moved (book menu) |

### Entry

| File | Shows | INVENTORY / routes | Today | Change |
|---|---|---|---|---|
| `signin.html` | Signed-out page: one sentence, one button | F-011 · `/` | 84 | restyle |
| `claim.html` | Claim administration | F-003 · `/auth/claim-admin` | none | restyle |
| `error.html` | Error 404 | error.html | 07 | restyle |
| `error-server.html` | Error with Try again | error.html | none | restyle |
| `offline.html` | Offline | F-595 · `/offline` | 06 | restyle |
| `unlock.html` | Passphrase gate | F-956 · `/p/{slug}/unlock` | none | restyle |
| `unlock-wrong.html` | After a wrong try, with the wait | F-956 | none | restyle |
| `share-gone.html` | Share link not available | F-707 · `/s/{token}` | 88 | restyle |

### Desktop

| File | Shows | INVENTORY / routes | Today | Change |
|---|---|---|---|---|
| `desktop-profile.html` | First run: name and optional email | F-382 · `/desktop/profile` | none | restyle |
| `desktop-identity.html` | Identity while local: external provider form, redirect hint, “saved” notice | F-390 · `/desktop/identity` | none | restyle, moved (Settings › Desktop) |
| `desktop-identity-switch.html` | Prove, type the issuer, switch; pending with Cancel; back to the local profile | F-390 | none | restyle |
| `desktop-local-model.html` | Look for Ollama, what was found, Use | F-1136 · `/desktop/local-model` | none | restyle, moved |
| `desktop-signin.html` | Waiting for the outside provider; open the browser | F-1147 · `/desktop/signin` | none | restyle |
| `desktop-signin-states.html` | Continue as, did not finish, port taken | F-1147 | none | restyle |
| `desktop-window.html` | What a browser sees at the desktop copy's port | `desktop.window_h` | none | restyle |
| `signin-plain.html` | The loopback sign-in listener's plain page | F-1340 | none | restyle |

## 2. Decisions

- **Library header.** Wordmark, Library · Studio · Canons · Search · Settings, Admin for an administrator, Find ⌘K, the account. It is the book bar's twin: same `.bar`, different words. The book bar is used on pages that belong to a book (import into a book, search by meaning).
- **Shelf.** Kept as Instrument drew it, with the demo's books only: The Long Slack (face out), Hedgerow (pinned), The Winter Ledger (locked), Notes from the Tidal Flats (lying), and a place for a new book. Field Notes is the book in the trash. No count, goal bar or status on any spine. The old tile's word count and goal progress are gone, as DESIGN.md says; the owner may want one back.
- **Spine menu.** Every action the tile menu had is kept and grouped: find and open, make something from it, keep it safe. It opens from a ··· mark on hover or focus, a right click, or the key `.`. The mirror line and Rebuild stay. “Compile” is “Make a manuscript”, “Export” is “Export & backup”.
- **Delete is two steps, as today.** Move to the trash is in the menu; Delete forever (typed title) is only in the Trash view. The sheet uses today's words; the old “backup kept for 30 days” line from the kit demo is not in the app and is not drawn.
- **Locked book.** A lock mark on the spine, no menu, one line below the shelf with Unlock. Today's tile says “Needs a passphrase”; the line keeps those words.
- **Import is two steps, not nine forms.** Step 1 is the kind (radio cards, Pandoc shown only while the bridge is on). Step 2 is that kind's own panel. The review's tracked-changes choice is repeated in the review's right column so it can be changed after seeing the counts.
- **The review (the heaviest screen)** is a working table, so counts are allowed in it. Left: the documents as an indented list (row = title, kind, words, first line, a warning if any; Edit opens the row in place; Leave out moves it under “Left out” where Put back restores it). Right: the book's title, kind and author, how it was cut (the ways to cut it as radios), tracked changes, and the one button. The cutting tools (pattern, possible chapter starts, split, lines and capitals, repeated file) are on a second page, because they only show on files with no chapters. Report panels (EPUB, PDF, Word changes, research, skipped) are on a third.
- **Imports in progress** sit under the drop zone, not above it, so the first thing on the page is the task.
- **Global search is a library page; search by meaning is a book page.** Search by meaning exists only inside a book, in the book menu. Both keep today's wording (“Every word has to match…”). The search hint's `<em>` is quotes, because chrome is roman.
- **Entry pages have no frame.** A wordmark line and one column. Sign-in is one sentence and one button; OIDC only, so nothing else is drawn. A row of six small spines is quiet decoration.
- **Unlock keeps its honest paragraph** (“It is not encryption…”). The wait after wrong tries is a plain line, and the button stays off.
- **Desktop pages.** Identity and the local model go under Settings › Desktop (Settings has a side list; Desktop appears only in the desktop build). The first-run profile and the sign-in pages have no settings frame, like the web entry pages. The dashed-ring dot on the offline page is the writing page's “offline” saved state, reused.
- **The loopback sign-in page cannot link the kit.** The listener serves no stylesheet, font or picture, and says so in its source. `signin-plain.html` is drawn as it can really be: Georgia and system sans, one inline `<style>` block of about 10 lines, light and dark through `prefers-color-scheme`. Its colours are the kit's values copied in, the only colour literals in this folder; they have to be, because no token exists there. It also needs the response's Content-Security-Policy to allow that one inline block (a hash), or the page stays unstyled.
- **Native shell dialogs** are drawn by the desktop shell, outside the web language. Their words, today: “Open this link in your browser?” (Open / Cancel); “Scríobh could not start”, “Scríobh is taking too long to start”, “Scríobh could not tell its own server apart”, “Scríobh is incomplete”, “Scríobh could not read its key”, “Scríobh cannot look in its data folder”, “Scríobh has stopped” (each with a Restart question and a line that the writing is safe in the data folder); “Scríobh is already running”; the update question (Check Automatically / Only When I Ask); update available or downloaded with Restart to Update (and Keep Writing / Update Anyway); the menu bar; a save dialog.

New things (not in the app today): the kind chooser as radio cards; the ··· mark and the key `.` on a spine; the spine row on the sign-in page; the closing line on claim; the “Your words are safe” sentence on a server error (the real message comes from the server); the staged review's two-column layout and the cut tools moved to a second page; `desktop-window.html` is today's text in the new language (restyle, not new).

## 3. Not drawn

- **Canons** (`/canons`, F-026 “Canons” view). It is a header word here, but its page belongs to the Characters & places family.
- **The owner's search-by-meaning setup** (`/p/{slug}/semantic`, F-963). A Settings screen.
- **Reader's empty library, empty trash, a library search with no match.** Same page as `library-empty` / `library-archived` with their one sentence swapped (“Ask an administrator to add you to a book.”, “The trash is empty.”, “No books match … Show all books.”).
- **Archived with books in it.** Same rows as `library-trash` with “Bring back” in place of both actions.
- **Cover thumbnail on a spine** (F-030, where a cover layout exists). The spine stays a flat colour; a picture would be an exception to draw once the Finish family settles the cover.
- **Book colours beyond six.** The new-book sheet offers six; the app offers eight (see kit requests).
- **Pandoc and the other kinds' file-chosen states.** Only the Word file is drawn as chosen; the others show their drop zones.
- **Project search by words** (`/p/{slug}/search`, F-160). Research family. `search.html` shows the shape.
- **Share, reading and progress-card pages** (`/s/`, `/card/`). Review & share family. `share-gone.html` is the only one here.
- **Shortcuts** `N` (new book), `.` (a spine's menu), `/` (Find) are shown as hints; the sheet lists them elsewhere.

## 4. Kit requests

1. **Library bar**: a `.bar` variant with a wordmark (`.word`) in place of the back link. `family.css` has it.
2. **Frameless entry page** (`.entrybar`, `.entrymain`): sign-in, claim, error, offline, unlock, desktop first run.
3. **Kind chooser** (`.kc` radio cards in `.kindgrid`) for any “pick one of several” with a sentence each.
4. **Cover colour chips** (`.chip`). The kit has `--b1`..`--b6`; the app's palette has eight (Moss, Walnut, Harbour, Plum, Fern, Heather, Ochre, Peat). Add `--b7`, `--b8`.
5. **`.fold`** (a plain disclosure with a hairline), **`.facts`** (dot list, hollow dot for “not kept”), **`.kv`** (a term and its value), **`.panel`/`.pane`**: general enough to be kit.
6. **Edge cases in the kit**: `.stepsol` (numbered steps with prose) duplicates `.steps` but holds paragraphs and forms.

## 5. Landing on the code

- `web/templates/library.html`, `partials/shelf.html`, `partials/project-tile.html`: replaced by the shelf partial (spines need title, kind, colour, pinned, locked). About -120 lines of template, +90. `partials/project-menu.html` stays in place and is restyled; it needs the `Words` already passed in. New CSS: about 130 lines (shelf, spine, menu); the kit already has the shelf rules.
- `import.html`: the nine fieldsets collapse to the chooser plus one panel per kind. The chooser is a radio group with the same names, so `import.js` (shows one form at a time) keeps working. About -60 lines of template, +80 of CSS. No new op.
- `partials/import-review.html` (about 40 KB): the markup stays, the layout changes. The rows become the indented list, the options move to the right column, and the cut tools move to a section only rendered when `Cut.None` is set. CSS for the review is about 140 lines and replaces most of `import.css`. `import.js` (about 6 KB) is untouched.
- `import-repo.html`: restyle only. No new JS.
- `search.html`: restyle plus the two-word switch already there. About 60 lines of CSS shared with the project search.
- `signin.html`, `claim.html`, `error.html`, `offline.html`, `project-unlock.html`, `share-gone.html`, `desktop-profile.html`, `desktop-external.html`: one shared “entry” layout (`layout-bare`-like) with the wordmark line; each page's `content` block barely changes. About 60 lines of CSS. `offline.html` is built without a session: its CSS must be in the service worker's cached shell, so the entry styles go in `app.css`, not a separate file.
- `desktop-identity.html`, `desktop-local-model.html`: move under Settings (a side list entry rendered only in the desktop build). Template changes are the heading and the frame.
- `internal/server/desktop_signin.go`: `signinPlainPage` gets a `<style>` of about 10 lines and a hash in the CSP for that response. No script, no font, no picture.
- Budgets: no new JS in the shell. The ··· mark and the `.` key on a spine are about 25 lines in `shell.js` (shell budget: 40 KB gzip, about 35 KB used; this is under 0.5 KB gzip). The writing page's CSS (26.5 KB gzip) is untouched, because none of this loads on it.
- No ops change, so `make skill` is not needed.
