# 2-write-drawer: everything that opens over or beside the writing page

Family 2. The drawer (five words, plus Partner when it is on), the palette, the shortcuts sheet, the Revising sheet, the Lab, the Writing partner's parts, and the small sheets. The page behind each screen is the kit's page at rest (`mockups/1-write-page/` draws the page itself). `family.css` holds what the kit lacks. Shots are in `shots/2-write-drawer/`, light and dark, 1440 and 390. The shoot reports no page errors and no outbound requests. Because every screen is clipped to the viewport and the drawers, sheets and palettes are fixed, the shoot's own overflow test cannot fire here, so I checked separately: a script loaded every file at 1440 and 390 and tested every element's box against the viewport width. Nothing runs past either edge. On desktop only `shortcuts.html` scrolls inside its sheet (by design), and every drawer body fits. On the phone the sheets and drawer bodies scroll vertically, as they would.

Every file is one viewport tall (`body.write.fit`): the page runs on under the fold, as it would in a window. When a drawer is open the page slides left (`.page.shift`, 140 px at 1440) so the column never runs under it. On the phone the drawer is a bottom sheet that rises above the bottom strip (`.pbar`), with the word that opened it current. The sheets use the kit's own bottom-sheet rule.

## 1. The screens

"Today" is the file in `wireframes/instrument-plan/today/`. **moved** = same feature, new home. **restyled** = same place. **new** = not in the app today.

### The drawer

| File | Shows | INVENTORY / routes | Today shot | Change |
|---|---|---|---|---|
| `cast-scene.html` | Characters & places, opened on the scene: search box and kind filter, point of view and place (Change, Unlink), who is named on this page, one close by who is not, events this scene tells | W72, W73, W69; F-119, F-1253, F-1262; `/ui/projects/{id}/lookup` | 93, 94 | moved (In this scene and Canon become one word) |
| `cast-entry.html` | An entry open and edited in place: portrait, other names, this book's summary with "Clear this book's version", fields, close to her, where she is named, Description and Private notes (as two rows that open; not drawn open), make her the point of view | W68, W71; F-1254, F-1255, F-1256, F-1258 | 94 | moved |
| `cast-entry-conflict.html` | The same entry after a save clash: Keep mine / Use theirs, footer "Not saved"; and an other name refused because Isak Harrow already has it | W75; F-1254 | none | restyled |
| `cast-new.html` | A new entry from the selected words ("clinker dinghy"): name, kind, summary, or "another name for…" | W70; F-1257 | none | moved |
| `cast-search.html` | Search across the Canon, typed: matches in names and other names, ↵ opens | W69; F-1253 | 94 | restyled |
| `cast-nocanon.html` | No Canon for this book yet: Make one for this book | W74; F-1253 | none | restyled |
| `notes.html` | Synopsis, notes on this chapter, quick notes (find, New note), the scratchpad | W76; F-044, F-1263 | 91 | moved |
| `comments.html` | Chapter composer with Only me / People on this project, filters, threads with reply, a chapter-level comment, a thread whose words are gone, Edit and Delete on your own reply (the 15-minute window), a deleted reply's tombstone, the marks switch | W84; F-704, F-1280, F-1287 | 97 | moved |
| `history.html` | Versions: the line saying when one is kept, Keep a version now with a name, today's versions, a named one armed for delete (second press) and Rename, earlier days | W78, W80; F-130, F-131, F-1335 | 92 | moved |
| `history-compare.html` | Compare on the page itself: notice above the page (read only), changes underlined and struck in the text, a change bar, the drawer holds Read it / Changes by word / By paragraph and Go back to this version | W79; F-133 | 110 | moved: compare used to be a box inside the sidebar; it is now the page |
| `history-restored.html` | After Go back: the new rows, the page at the older text, the toast with Undo | W79, W42; F-134 | 109 | restyled |
| `details.html` | Status, target, point of view and place (Change), story date, include in the manuscript, links from and to, scenes like this one | W77; F-044, F-048, F-205 | 91 | moved (now the last word) |

### Palette, shortcuts, jump

| File | Shows | INVENTORY / routes | Today shot | Change |
|---|---|---|---|---|
| `palette-empty.html` | Find (⌘K): commands grouped as Chapters, Write, Revise, Look up, with their keys | W91; F-164 | 102 | restyled |
| `palette-typed.html` | Typed "tide": the Canon, chapters, commands | W91; F-164 | 103 | restyled; **new**: Canon entries and chapters in the results |
| `palette-go.html` | ⌘O: go to a chapter or book. This replaces the jump dialog | W92; F-165, F-049 | 115 | restyled |
| `palette-none.html` | "No command matches" | W91; F-164 | none | restyled |
| `palette-partner.html` | Typed "ask" with the partner on: its group in the palette | F-654, F-164 | none | moved |
| `shortcuts.html` | Keyboard shortcuts: lede, search, six tabs, the Writing tab in two columns | W93; F-1250; `/ui/shortcuts` | 104 | restyled; **new** group "Edges" |
| `shortcuts-search.html` | The same, searched for "wording" | W93 | none | restyled |

### Revising sheet and the Lab

The sheet has three words: Other wordings · Put aside · Checks. It opens from the pill, from the palette ("Open Revising") and from a wording's margin note.

| File | Shows | INVENTORY | Today shot | Change |
|---|---|---|---|---|
| `revising-wordings.html` | Every wording of the chapter; one row opened with Use, Edit, Move up, Move down and Remove for each wording; Show in the text; Try side by side (proposal link); Add a wording; Resolve with the armed confirmation (opens on Cancel, confirm waits half a second); a wording whose words are gone (Attach, Remove); the Undo toast | W81, W101, W103; F-403, F-416, F-417, F-718 | 95 | moved |
| `revising-putaside.html` | The stash, named Put aside: search, order (Newest, By kind), tag filter, Put the selection aside, items with their kind and tag, Put in the chapter, Edit, Take out, the trash link | W82; F-430, F-431 | 96 | moved |
| `revising-putaside-put.html` | The put-in form: where, how, keep it in what is put aside too | W82; F-432 | none | moved |
| `revising-checks.html` | Check this chapter, filter, the marks list with Show / Accept / Dismiss, the marks switch | W83; F-656 | 98, 111 | moved (the old Lab tab) |
| `revising-checks-all.html` | Accept all fixes: the whole change word by word, armed confirm, one step in History | W101; F-448 | none | restyled |
| `lab.html` | **Today's Lab**, full width, restyled: the marks for this chapter by kind (nine kinds, letter, line, count; the six that need a model shown off while the partner is off), each mark listed with its sentence and Go to it on the page / Accept / Dismiss, the marks switch, Run the checks again, Accept all fixes, and the rule that it never rewrites. Reached from Revising › Checks › Open the Lab | F-656, F-440, F-448 | 98, 111 | restyled; the tab becomes a screen |
| `lab-wordings-proposal.html` | **NEW proposal, needs the owner's yes.** The Lab as a place to try one wording against the others: the same sentence in each wording, each checked the same way, a field to try your own, the legend of the nine kinds. Reached from a wording (Try side by side) | F-656, F-400, F-402 | none | **new, not today** |

### The Writing partner

| File | Shows | INVENTORY | Today shot | Change |
|---|---|---|---|---|
| `partner-off.html` | Off: the book menu with one line, "Writing partner (AI): Off". Nothing else anywhere | W99; F-659 | 114 (chip) | moved; the chip is gone |
| `partner-on.html` | The Partner word: the five recipes, what is kept from before, a proposed synopsis waiting | W85; F-655, F-657, F-658 | none | moved |
| `partner-chat.html` | Chat about this chapter: scope, messages, Stop, Keep, Export, Delete | W85; F-655 | none | moved |
| `partner-preview.html` | Before anything is sent: what goes with it (boxes that come off), where it goes (local, and one provider that cannot be used), names replaced, size and cost, the payload, Send (stays local) | F-653, F-660 | none | restyled |
| `partner-blocked.html` | This cannot be sent: the monthly cap is used up | F-660 | none | restyled |
| `partner-answer.html` | The answer as a margin note beside the selected sentence: the change drawn as a diff, Use this, Discard; quietly, Keep as another wording and Try again | W63, W64; F-654 | none | moved |

### Small sheets

| File | Shows | INVENTORY | Today shot | Change |
|---|---|---|---|---|
| `scene-link.html` | Choose who tells the scene (point of view); the place picker is the same sheet | F-119, F-1258 | 93 | moved (today an inline picker in the drawer) |
| `sheets-page.html` | Add a link; add files (progress, refusal, Retry); alt text for a picture; an in-page question when signing out would lose words | W49, W65, W66, W102; F-1328, F-113, F-1148 | none | restyled |
| `sheets-state.html` | A rail row's menu; the sprint menu idle and running; the project passphrase cover; the clash of two copies | W09, W94, W40, W26 to W28; F-040, F-1109, F-958, F-069 | 118, 119, 122 | restyled. The conflict sheet shows the words only, not the full diff of a chapter |

## 2. Decisions

- **The drawer's word row.** Five words at 12 px sans, sentence case, 11 px gap. They fit a 440 px drawer, which is 68 px wider than the kit's. With Partner as a sixth word the row still fits; on the phone it scrolls sideways. I did not use the kit's caps for these because "Characters & places" alone is about 150 px in caps.
- **No counts on the drawer's words.** Today Comments shows "(2)". The margin already carries each open comment, so the word stays plain.
- **Compare is on the page.** The drawer cannot hold a chapter, and the writer must never leave the page. So History hands the page a read-only comparison, with a notice line above the page. "Back to my text" is the way out, and Esc does the same.
- **Jump to chapter: dropped.** The breadcrumb that opened it is now the book menu, and the rail and `⌘O` already reach any chapter. `palette-go.html` is the replacement: the same list (chapters in order, with their status), then other books. One list, one place.
- **The Lab is today's Lab.** `lab.html` draws what exists: the checks, by kind, on a screen of its own, reached from Revising › Checks › Open the Lab. Revising › Checks keeps the quick list (Check this chapter, filter, Show / Accept / Dismiss, Accept all). The Lab adds counts by kind and the off state of the six model kinds. Separately, `lab-wordings-proposal.html` is a NEW proposal that needs the owner's yes: try one wording against the others, each measured by the same local checks. If the owner says no, delete that file and the "Try side by side" link on a wording; nothing else depends on it.
- **Partner answer.** The brief names Use this and Discard. Today there are four: Accept, Keep as an alternative, Reject, Try again. I kept all four, with the two extras as quiet links, because "Keep as another wording" is the way an answer becomes a wording and "Try again" saves a round trip.
- **Keys.** `⌘\` is now the drawer (today it shows or hides the manuscript). `Esc` shows or hides every edge (bar, rail, drawer). `⌥⇧F` hides even the rail and the dot. `⌥⇧C` opens Characters & places at the name or selection. The shortcuts sheet shows exactly these once. Esc inside the drawer first closes the drawer.
- **Shortcuts tabs renamed to match.** Everywhere · Writing · Revising · Arrange · Characters & places · Reading (today: … Manuscript, Story Canon …).
- **The AI chip is gone.** Off: one line in the book menu and one in Settings. On: its word in the drawer, a group in the palette, an Ask item on the pill.
- **The partner's preview** keeps every rule: exact payload, boxes that come off, where it goes, cost, nothing sent until Send, "Send (stays local)" when it is local, and the provider that cannot be used is named.
- **Details.** The template has no "kind" or "labels" field, only the kind as read-only text ("Chapter 1 · in Part One"). So there is nothing to draw for them; a kind line is shown, and point of view and place are links into the Canon.
- **Seed words only.** The new entry is made from "clinker dinghy" (it is in the seed prose and is not in the Canon). Wordings, comments, versions and notes use the seed's wordings, with a few plausible titles for notes and versions.
- **The scene link sheet.** INVENTORY lists no such sheet. The nearest thing is the point-of-view and place picker in `scene.js` (F-119, F-1258), an inline picker in the drawer today. `scene-link.html` draws it as a sheet, and that is new.
- **Counts agree.** The page says 238 words. The 19:27 version is 224 words, 14 fewer. The comparison shows 19 words added and 5 taken out, which is 14 net.
- **Kit class kept.** I did not change the kit's `.sheet.wide` (860 px); the narrower one is `.sheet.w76` in `family.css`.

## 3. Not drawn

| What | Why, and where it goes |
|---|---|
| Partner review detail (continuity notes with Show in the text / Resolve / Dismiss), the proposed synopsis (short, long, both), extraction proposals (F-657, F-658) | Reached from the two rows in `partner-on.html`; they reuse the drawer's list and the margin note. The same row anatomy as Comments. |
| Delete for good (stash trash, F-430) | A row action in the trash list that "Show what was taken out" opens; same row as Take out. |
| The long description and private notes of an entry, opened (F-1254, F-1255) | Two rows in the entry that open the same in-place editor as the summary. |
| Chat export and the "Keep is on" line (F-655) | Two lines in `partner-chat.html`'s foot row; no screen of their own. |
| Entry offline and signed-out states (W75) | The same notice as `cast-entry-conflict.html` with other words: "Offline, kept here" and "Signed out, Sign in". |
| Checks states: none yet, no marks, marks gone stale (W83) | One line each in the sheet where the marks list sits. |
| The six checks that need a model (F-440) | They show in the Lab (as off while the partner is off) and in the Checks filter only when the partner is on; same rows as the three local ones. |
| Sheets for armed confirmations of "Resolve all" in a review (W101 for review) | Reading and review families draw their own. The armed pattern is in `revising-wordings.html` and `revising-checks-all.html`. |
| The rest of the palette's ~55 commands | The list scrolls; `palette-empty.html` shows the head of it. Commands that are one line each (names on/off, tone on/off, lock now, sign out, import, Git push, sprint…) follow the same row. |
| Tablet width 768 to 1149 px with the drawer open (W97) | The rule is in `family.css` (`.page.shift` gives way to a 24 px margin under 1100 px): the column ends at the drawer's edge. Not shot. |
| The pill's items (Add to the Canon, Look up, Comment, Revise, Ask) and the margin cycler | Family 1 (`1-write-page`). Here they are only named in the sheets they open. |
| The editor-mode drawer (Proof-like: expanded entry, every mark showing) | Drawn separately. These screens leave room: the drawer's body is a plain column and can widen. |

## 4. Kit requests

Everything below is in `family.css` now (about 4.4 KB gzip). The general parts should go into the kit.

1. **A drawer made of three parts**: `.dtabs` (the words), `.db` (a body that scrolls) and `.df` (a foot that stays), in place of the kit's absolute `.foot`, with width 440 px and the phone sheet rule (fixed above `.pbar`, 62 vh, a grab line). The kit's drawer clips long content.
2. **`.sfield`**: a search or quiet field with an icon and a key hint; `.lst` (rows with a portrait), `.kv` (label, value, quiet actions), `.vrow` (a version row), `.th` (a comment thread), `.recipe`, `.dnote` (a note inside the drawer).
3. **`.aside.ac`**: the card form of a margin note (a head, text, buttons, quiet links), and its phone twin `.notes.nc`.
4. **`.sheet.t2`** with **`.tabs2`**; **`.srow`**, **`.mkrow`**; **`.arm`** (the armed confirmation line: opens on Cancel, confirm waits).
5. **`.kind` and `.ln`**: a letter in a box plus a line shape (solid, double, dotted, dashed, wavy) for each of the nine kinds of mark; `.mk-h` for the same line under words.
6. **`.pt.grp`**: a portrait shape for groups (arch), next to the round, square and hex ones.
7. **`.demo`** (a small sheet or menu drawn in place), from kit.html's own style block, for any gallery of sheets.
8. **`.page.shift`** and **`body.fit`**: the page moving aside for the drawer, and a mockup that is one viewport tall.
9. **Name clashes in the kit:** `.card` (arrange's index card) collides with any component that wants the word, and `.dot` (the saved dot) with line styles named "dot". I renamed mine (`.ac`, `.dtd`). Consider `.icard` for the arrange card, and keep `.dot` for the saved dot only.
10. A **`.palette` max-height** (the list scrolls, the foot stays).

## 5. Landing on the code

Sizes are rough. The writing page's CSS budget is 26.5 KB gzip; the shell JS is 40 KB with about 35 KB used.

- **`web/templates/write.html` (inspector, lines ~49 to 93):** nine tabs become five words (Characters & places, Notes, Comments, History, Details) and Partner when `.AI.On`. Panels `ipanel-alts`, `ipanel-stash`, `ipanel-lab` leave the inspector and become one Revising dialog (`<dialog id="revising">` with three panels). Details loses the synopsis fields to Notes. About minus 30 and plus 70 lines. Remove the jump dialog (`#jump`, lines ~192 to 198) and `jump.js`.
- **`web/static/js/inspector.js`:** the tab table and the cookie remember the last word; `⌘\` and Esc change meaning here. No growth.
- **`scene.js`, `lookup.js`:** one panel now (a scene head over the search). The scene part is moved into `lookup.js`; `scene.js` goes. The picker becomes a small sheet. Net about minus 2 KB gzip.
- **`altpanel.js`, `stash.js`, `lab.js`:** keep their code; their root element moves from the inspector into the Revising sheet, plus a `revising.js` shell (about 1 KB gzip) that opens the sheet from the pill, the palette and the margin note. Their lazy sizes (lab 8 KB, others) are unchanged.
- **`versions.js`, `compare.js`:** compare writes onto the page through the existing diff marks (`ins.d`, `del.d`) and a read-only editor state; a notice line is raised through the existing notice container. About +1.5 KB gzip.
- **`palette.js`:** group the command list, and add the Canon and chapters to the results (a call to the lookup route); the partner group only when AI is on. About +1 KB gzip. The Mod+O switch mode stays and becomes the jump's only home.
- **`internal/shortcuts/registry.go`, `tabs.go`:** rename tabs; move `show_manuscript` off `⌘\`; add the Edges group (the keys above). The shortcuts partial stays as it is; only its words and tab list change.
- **The Lab (`lab.html`):** today's Lab tab (`ipanel-lab`, `lab.js`) becomes a section page with the same JS and ops; only the markup and CSS move. **Proposal only, if approved:** `web/templates/lab-wordings.html` and a handler reusing `internal/ai/analyse` and the wording op (about 120 lines of template, 60 of Go).
- **`aipanel.js` and the preview in `ai.js`:** move the preview into a `.sheet`; the answer into the margin note (`.aside.ac`). Restyle only.
- **CSS:** about 4.4 KB gzip of new rules in `family.css`; the old inspector, tab bar, status bar and lookup rules in `write.css`, `lookup.css`, `lab.css` and `aiwrite.css` go. Net should land under the writing page's 26.5 KB. Check with `scriobh bench`.
- **Ops and the skill:** none of these screens adds or changes an op. Today's Lab uses the ops it has. The wordings proposal, if approved, calls the existing wording op. Run `make skill` only if the Lab adds a route that needs one.

## New in this family (not in the app today)

The five-word drawer and its sixth word; compare drawn on the page; the Revising sheet as one place for wordings, put-aside text and checks; the Lab as a screen of its own (today's checks, restyled), and, as a proposal, wordings side by side (`lab-wordings-proposal.html`); Canon entries and chapters in the palette results; the "Edges" group and the new meanings of `⌘\`, Esc and `⌥⇧F`; "Try side by side" on a wording (proposal only); the point-of-view picker as a sheet.
