# 9. Editor mode ("Edit")

Drawn now, built later. Edit is the same app, the same tokens and the same moss accent as Instrument, closer to Proof in what it shows: more on the left (the binder and an open cast), every mark in the margin at once, and edits read as edits. It is a second rendering of the chapter page and of Arrange › List. It is not a second product: every note, button and count below is something an op already does.

Open any file in a browser. Shots are in `shots/9-editor-mode/` (light, dark, phone). `family.css` and `margin.js` are the only extras; they load after the kit and families 1 and 2. `switch/write.html` and `switch/edit.html` are the two halves of `edit-switch.html`, kept as plain files.

## 1. The screens

| File | What it shows | INVENTORY IDs and routes | Today's shot | New / restyled / moved |
|---|---|---|---|---|
| `edit.html` | The Gauge in Edit. Binder, the chapter's cast, a margin with names, wordings, a comment (open), a suggestion, a change bar. "Show in the margin" closed, "8 marks". Phone: binder as a sheet. | F-040, F-043, F-051 (tree, chapter label, words); F-116, F-1253..1256 (names, entries); F-401/402/400/416/417/403 (wordings); F-1286/F-1284/F-704/F-1280/F-1287 (comments); F-702 (suggestions); F-133 (versions); F-119 (point of view, place, story day). `/p/{id}/d/{doc}` | `shots/1-write-page` (page), `shots/2-write-drawer` | New mode; binder moved from the rail; cast moved from the drawer and "In this scene"; margin new as one place. |
| `edit-entry.html` | Isak's chapter. The binder folds to its current row; Wenna's entry is open in place in the left panel with a field being edited ("Saving…"); her names glow in the text; phone: the Cast sheet. | F-1253..1256 (Canon entries: fields, relations, "named n times here"); `entity.get`, `entity.field.set`. `/p/{id}/c/{entity}` stays the full page | `shots/3-library-entry`, `shots/5-characters-research` | Moved: the entry fragment now also lives in the cast panel. |
| `edit-marks.html` | Isak fully marked up: every kind at once (L, W, H, C open, E, S, G, V, D). "Show in the margin" open with counts per kind, Names hidden ("2 · hidden"). | F-1253 (names), F-401..403 (wordings), F-420/421 (greyed out), F-656/F-440/F-448 (Lab marks), F-1280/F-1287 (comments), F-702 (suggestions), F-133 (versions), F-996 (edition difference) | none (new) | New: key letters, forms, counts, hide a kind. |
| `edit-suggestions.html` | Reader suggestions as tracked changes. Head card "Suggestions" (waiting, filter, Accept all…, one that no longer fits). One just accepted (Undo). One open with Accept focused. | F-702, F-137 (`suggestion.list/accept/accept_all/reject`), the review queue at `/p/{id}/review` | `shots/6-review-share` | Restyled: suggestions on the page, not only in Review. |
| `edit-compare.html` | Changes since a version, on the page, read only. Head card with Version / Edition, Read it / By word / By paragraph, the totals, Earlier / Later, Go back to this version. Change bars and V notes. | F-133 (`revision.list/get/diff/restore`) | `shots/7-finish` (versions) | New place, same ops. |
| `edit-edition.html` | One edition compared (Maeve's copy edit). Same card with An edition chosen; four differences with a double bar and D keys; Suggest this change; Suggest the 3 changes; Put this chapter back… | F-996 (`edition.diff/compare/suggest/take`) | `shots/7-finish/edition-changes-chapter.png` | Moved: the edition diff is read on the page. |
| `edit-switch.html` | Write and Edit stacked, full width, the same chapter. Where the two words sit, what changes and what stays, and the key in the palette. Measured: the title and first two paragraphs have identical x, y, width and height in both frames at 1440. | the top bar and the Find palette (`⌘K`) have no single ID; the control is new | none | New: the control. |

Counts agree across files: Gauge 238 words in the bar and on its binder row, Isak 305; "Show in the margin" counts equal the notes drawn.

## 2. Decisions

- **One accent.** Moss only. Proof's blue does not come. The accent marks three things: the open note (and its leader), the landing line, the change bar. Kit pieces that used the accent for other marks (`.ent`, `.sg-ins`) are overridden under `.mode-edit`. The compare screens use the kit's `ins.d` / `del.d` wash because they are a separate read-only state with its own notice line.
- **Kinds are told apart by form, never by colour.** E names: thin solid line under (wavy when two entries claim the word). W other wordings: dotted line under. C comment: flat wash behind (open: accent tint). S suggestion: struck for what goes, double underline for what comes in. G greyed out: quiet ink, dashed rule at the left of a block. V since a version: solid bar at the left. D edition difference: double bar at the left. L / H / P Lab checks: a line above the words (solid, dotted, dashed), so a Lab mark can sit on the same word as a name or a wording without the two lines meeting. Each has a letter and a number in a small box in the margin, and the same letter and number floats above the words.
- **The keys take no width.** They are drawn from `data-key` with `::after`, absolutely placed. Line breaks in Edit are the same as in Write; this is measured. A bar kind (V, D) puts its key in the left gutter.
- **Left side is one column of 396 px**, binder over cast. The page column stays at x=437 at 1440, so nothing the writer reads moves. In the app the column is sticky; in the files it is absolute for drawing.
- **Binder.** Same rows as the rail but with full title, status and words (marks by status: solid, dashed for Outline, dotted for Idea). It folds to its current row when the cast needs the room (`edit-entry`).
- **Cast panel.** Scene head (Told by, At, When, each with Change), then an entry per name in the chapter: summary, relations, a tick strip of where it is named, "Open". Open means the full entry in place with fields and edit. "Linked, not named in the text" entries are listed after.
- **The margin.** Every mark has a one-line note at the height of its line, a leader to it, and a chevron. One note is open at a time (accent). Notes hold the same buttons their Write versions hold. Accept / Refuse for suggestions follows the task wording; family 1 says "Decline". One of the two should win before the build (I would take Refuse).
- **"Show in the margin"** is one control at the top of the margin: a box, the kind's own sample, its name, its count. Unchecking hides the notes and the marks on the text of that kind, and the text does not move. A hidden kind shows "2 · hidden". On phone it is an in-flow card.
- **Edit marks.** Suggestions are tracked changes with Accept / Refuse. Changes since a version are change bars with Compare and Go back. The edition diff reads on the page with a double bar.
- **Frame stays.** The top bar is always in during Edit, with the sections and the one count. Write keeps Instrument's quiet page and the bar that comes in at the top edge.
- **The switch.** "Write · Edit", two words, at the start of the right-hand group, the current one underlined. Remembered per person per book. Key: `⌥⇧E` (free; `Mod+E` is Source). Also in Find as "Switch to Edit view". Same key goes back.
- **What never moves across the switch:** the page column (x, width), the type, every line break, the caret and the scroll position.
- **Drawer.** Keeps Notes, Comments, History, Details. Characters & places is the left side now. When it is open it takes the margin's column (`⌘\`).
- **Wide only.** At 1280 px and up the notes are laid beside the lines. Below that the notes fold under their paragraph in the same markup (no script). 761 to 1279 px: the left panel hides behind the phone's sheets (not drawn separately; it is the phone layout with the page wider).
- **Phone.** Binder and Cast are sheets from the bottom bar (the bar's Chapters and Cast). Notes sit under each paragraph. "Show in the margin" is a card above the text. No horizontal overflow in any file at 390.
- **Mode applies to** the chapter page and Arrange › List. Not to Library, Characters & places screens, Research, Review or Finish.

## 3. Not drawn

- Arrange › List in Edit. `mockups/4-arrange` already draws the list, the braid and the follow-a-thread panel; Edit only adds the left cast as the thread filter. Worth drawing if the build touches Arrange.
- 761 to 1279 px as its own shot (it is the phone's folded notes with the left panel behind sheets).
- A suggestion with a stale anchor beyond the one line in the head card; a comment that needs re-anchoring (F-1284 states); a thread with several replies (the Write thread view is reused unchanged).
- Lab marks: only L and H on Isak. P (passive) and the rest follow the same form; the Lab's own panel stays where family 2 puts it.
- The "Other wordings" chooser (Use this, edit, reorder) inside the note: the note shows the short form; the full chooser is family 2's panel.
- Inline entry preview card on a name (F-116 hover card) is unchanged and is not redrawn.
- Rows that INVENTORY marks as Edit-mode but that need no new drawing: filter box (shown, not detailed), counts per row, Add or move chapters, name cards, Canon lookup, In this scene (replaced by the cast), entities screens, the reading view's comment margin (stays in Read).
- Dark and phone are shot for every file; they were checked, not each redrawn.

## 4. Kit requests

Everything is in `family.css`; lift what the build wants.
1. `.mn` margin note: details/summary grid (key box, caps label, one-line summary, chevron), open card, leader drawn with two pseudo-elements and `--dy`. Rename the "now" state (not `.hot`: the kit's `.hot` is a fixed hot zone and the phone rule hides it).
2. `.kk` key box (letter and number), plus the zero-width key on the text (`[data-key]::after`).
3. `.showm` the Show in the margin control.
4. `.mhead` head card for compare and suggestions.
5. `.modesw` the two-word switch.
6. Left panel pieces: `.bd` binder rows, `.cst` cast entries with the tick strip, `.ce.open` entry in place.
7. Mark forms by `data-k` under `.mode-edit` (the accent overrides included).
8. Phone: `.num` count kept in the bar; sheets as `.left.up[data-sheet]`.
9. A `.btn` row that wraps (`.mact` inline actions in a note).

## 5. Landing on the code

- Chapter page template: add `class="mode-edit"` on `<body>` when the pref says so. The same partials render the page (see The seam).
- `internal/domain/account/prefs.go`: one new pref (below). `internal/shortcuts/registry.go`: claim `KeyE` for `Alt+Shift+E`, label "Switch between Write and Edit", and add it to Find.
- `web/static/js/`: `margin.js` (about 70 lines). `web/static/css/`: an `edit.css`. Both load only in Edit.
- Binder and cast partials in `internal/server/web/templates/` (tree partial, entry fragment, scene head).
- `make skill` after the pref lands (the op's description lists its keys).
- Tests: a page test that Write and Edit render the same `<p>` text; e2e that line breaks match (the measure in `edit-switch`), a keyboard test for the switch, a no-overflow test at 390.

## 6. The seam

What Instrument's build must do now so that Edit is later a rendering and not a rewrite.

1. **One margin anchor model.** Every mark is two things: an anchor in the text (`<span data-a="id" data-k="E|W|C|S|G|V|D|L|H|P" data-key="E1">`; block marks put the same attributes on the `<p>`) and a note from the same server fragment, `<details class="mn" data-kind data-for="id">`, rendered as a sibling right after its paragraph inside `<div class="para">`. Write shows one note on demand (click an anchor, or the drawer's row) by the same means and with the same fragment. Edit lays all of them out with one small script (`margin.js`, 69 lines, 1.5 KB gzip): read each anchor's rect, sort, push down so notes do not overlap, set `top` and `--dy` on the note. That is all it writes. Do not build Instrument's margin with its own positions, its own markup or a second fragment; if it does, `margin.js` has to replace it instead of drive it. Notes with no script (under 1280 px, or script failed) are static under their paragraph and work.
2. **One tree partial, two renderings.** The rail's marks and the binder's rows come from the same list of `{id, title, number, kind, status, words, level}`. Rail draws a mark and shows the title on hover; binder draws the whole row. Do not bake "marks only" into the markup. The count in the bar and on the current row is one value.
3. **One entry fragment.** The same fragment serves the drawer's entry view, the cast panel's open entry and the entry page; it posts to `entity.field.set` and friends. Give it a "compact" (summary, relations, tick strip) and an "open" (fields) state in the fragment, not three templates.
4. **Routes and ops that must stay even where Write hides their UI.** `comment.*` (create, list, get, update, delete, resolve, reopen, reanchor, people); `suggestion.*` (create, get, list, accept, accept_all, reject, withdraw); `revision.*` (days, list, get, diff, label, restore, snapshot, delete, prune); `alternative.*` (create, choose, add/edit/remove/reorder variant, delete, list, reanchor); `ghost.*` (create, list, revive, json); the Lab's ops (analyse, marks, accept, accept_all, dismiss, preview); `stash.*`; `mention.*` (list, by_entity, rebuild); `entity.*` (get, field.set, alias.*, relation.*, appears_in, first_appearance), `project.entity.*` overrides; `scene.set_pov`, `scene.set_location`, `scene.link_entities`, `scene.entities`; `edition.*` (diff, compare, suggest, take, list, get, preview, download); `doc.move/update/get`; `timeline.*` (order, event, scene.link, check, project.view); `review.queue`, `review.resolve_all`; `prefs.get/set`. Edit needs a fragment that returns one note or one row for each kind; build it once for Write's on-demand note and Edit reuses it. Check each op has an HTML rendering before relying on it. The Write drawer's tabs (Notes, Comments, History, Details) stay as they are, since Edit keeps them.
5. **The mode flag.** `<body class="write mode-edit">`. Stored per person per book through `prefs.set` (user_prefs row, key `view.mode.<projectID>`, value `write|edit`; one pref spec with a prefix rule, or one JSON map pref if the whitelist cannot take a prefix). It is mirrored in `localStorage` only so the class can be set before first paint. The server renders the class and nothing else differently: same HTML, same fragments. Anything that differs lives in CSS under `.mode-edit` (the left panel, marks, keys, notes visible) and in Write's `body:not(.mode-edit) .mn:not([open]) { display: none }`. Adding the pref key changes the op's description, so `make skill` must be run and the snapshot committed.
6. **Budgets.** Edit adds `margin.js` (1.5 KB gzip, 69 lines; the whole shell is about 35 KB of its 40 KB) and CSS of about 6.3 KB gzip as drawn (28.8 KB raw; some of it is shared with families 1 and 2, so the built number should be smaller). Both are lazy: loaded only when `mode-edit` is set, like `modes.js` is loaded when its setting is on. A page that never uses Edit pays nothing. The writing-page CSS test (`TestCSSBudgetPerPage`, 26,500 bytes for `write*`) counts what the page links; put Edit's CSS in its own file, not in `write.css`, and give it its own line in the budget test (suggest 8 KB gzip) so the 96 KB total cap is checked with it included. The few Write-side rules (hide a closed note, hide keys) are about 200 bytes and belong in the base CSS.
7. **Do not paint into a corner.** Notes must not be absolute in Write's CSS; leave room for a 396 px column at the left and a 330 px margin at the right of the 566 px page at 1440; keep `.page` width, type and indent identical in both modes; do not hang anything off `body` that assumes one mode (keys, hotkeys) without checking `mode-edit`; keep mark anchors out of text that is saved (they are decorations from the same offsets the Lab and comments already use, so the document body stays ordinary Markdown).

## New, as asked

The whole of Edit is new as a view. New things in it: the Write · Edit control and its pref; the left binder + cast panel; the margin of every mark at once; the key letters and numbers; "Show in the margin" with counts and hide; the tracked-change form for suggestions; the double bar for edition differences; the per-book mode pref; `⌥⇧E`. No new data, ops or routes.
