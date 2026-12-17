# Instrument redesign: feature inventory

Spine of the plan. Every user-visible feature or state that exists in the code today, with the Instrument home it moves to. Source of truth: `docs/FEATURES.md` sections W to BL (cross-checked against `web/templates`, `web/static/js` and the route table), then the catalogue A to V only where a template or script proves the item exists. Target language: `wireframes/review-2026-12/mockups/2-instrument/DESIGN.md`.

**One word changed after this was written:** the app calls it the Canon today; this inventory, the mockups and the plan use the owner's new word, **Canon** (plural Canons).

## How to read it

- **Writing view is an eleventh family.** The ten families in the brief are screens. Everything that lives on the writing page (page, rail, edge bar, drawer, margin, pill, palette, sheet) is listed under the family name **Writing view**. Its mockups are `write.html` and `write-chrome.html` plus the states in section 3.
- **Homes.** page, rail, edge bar, drawer, margin, pill, palette, sheet, screen: family. Two interpretations to confirm:
  - *edge bar* holds the **sections** (taken here to be the project tabs: Write, Outline, Cards, Research, Canon, Goals, Search, Compile, AI, plus the "More" destinations), the one count, the saved time, and the **notice line** DESIGN.md describes under "Not drawn" (a plain line at the top edge, above the page, for failed save, lock, conflict, offline and read-only).
  - The drawer has three words today (Characters & places, Notes, Details). The writing view's inspector has **nine** tabs (Details, Versions, In this scene, Canon, Alternatives, Stash, Comments, Lab, AI). Rows say where each goes. **Four extra drawer words are proposed, marked "(proposed word)"**: History, Revising, Comments, Writing partner. Section 5 gives the fallback if the owner holds at three.
- **Change.** restyle (same place, new look), move (new home), new (DESIGN.md proposes it and it does not exist today), drop? (with reason). Notes after a dash are part of the cell.
- **Editor mode: Y** where a Proof-like editor mode would show it differently: margin marks always visible, full-title binder left, expanded entity information, clear edit marks. Blank means it looks the same in both modes.
- Dialogs that exist as both a fragment and a full no-script page (project menu, purge, export, new project, shortcuts) are listed once, as a sheet.
- IDs are the F-numbers of FEATURES.md. "—" means the feature has no F-number.

---

## 1. Coverage table

### Family: Writing view

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-060 | Writing column: rich text over Markdown, one chapter at a time | write.html `#editor`, ProseMirror | page | Writing view | restyle | Y |
| F-057 | Markdown the editor does not know stays as visible source blocks | editor.js | page | Writing view | restyle | |
| F-062 | Quote, bulleted, numbered and task lists, code block drawn in the page | editor.js, editor.css | page | Writing view | restyle | |
| F-062 | Scene break drawn as an ornament | editor.js | page | Writing view | restyle | |
| — | Chapter title edited in place (Enter or blur saves; error line under it) | write.html `.doc-head`, `#doc-title` | page | Writing view | restyle | |
| F-043 | Chapter label and number ("Chapter 3 · in Part Two") | write.html `#doc-meta` | page | Writing view | restyle | |
| F-051 | Chapter word count repeated in the header line | `#meta-words` | edge bar | Writing view | move — DESIGN: one count, one home | |
| — | "N min read" under the title | doc.js (`cr`) | edge bar | Writing view | move | |
| F-049 | Previous and next chapter links under the page | `.doc-nav` | page | Writing view | restyle | |
| F-049 | Breadcrumb: Library / Project / Part / Chapter | `crumb-write` | edge bar | Writing view | move | |
| F-049 | Chapter jump dialog opened from the breadcrumb | `#jump`, jump list | palette | Writing view | drop? — duplicates the Mod+O switcher | |
| F-165 | Quick switcher (Mod+O): chapters of this book, then projects | palette.js switch mode | palette | Writing view | restyle | |
| F-164 | Command palette (Mod+K, Mod+Shift+P, Mod+/), shortcut hint per command | layout.html `#palette`, palette.js | palette | Writing view | restyle | |
| F-164 | The palette's command set (about 55: go to, add, comment, Lab, alternatives, stash, source, sprint, sign out and so on) | palette.js | palette | Writing view | restyle | |
| F-164 | Palette empty state "No command matches" | `#palette-empty` | palette | Writing view | restyle | |
| F-1250 | Keyboard shortcuts window: tabs by place, search, keys from one registry | `GET /ui/shortcuts`, shortcuts.html | sheet | Writing view | restyle | |
| F-040 | Manuscript tree as chapter marks, with the current chapter named | partials/tree.html in `#rail` | rail | Writing view | move — tree becomes marks | Y |
| F-040 | Parts, chapters, scenes, front and back matter; nesting, fold twist, guides | tree rows | rail | Writing view | move | Y |
| F-043 | Chapter numbers in rows | `.tree-num` | rail | Writing view | move | Y |
| F-051 | Word count on every tree row | `.tree-count` | rail | Writing view | drop? — second count. Editor mode binder shows it | Y |
| F-154 | Per-document target "/2,000" on a row | `.tree-goal` (F-1115 partial) | rail | Writing view | drop? — a goal at rest, which DESIGN leaves out. Keep in binder | Y |
| F-051 | Project total at the foot of the tree | `.tree-foot` | rail | Writing view | drop? — third count. Library or Goals carries it | |
| — | Filter the manuscript by title | `#tree-filter` | rail | Writing view | move — palette covers it; binder keeps the box | Y |
| F-042 | Add menu: chapter, scene, part, front matter, back matter | `#add-btn`, `#add-menu` | rail | Writing view | restyle | |
| F-040 | Row actions: Rename, Add inside or after, Move up or down, Indent, Outdent, Move to, Trash | `#row-menu` (sheet), rowmenu.js | sheet | Writing view | restyle | |
| F-040 | Drag a row with a landing rule | tree.js | rail | Writing view | restyle | |
| F-280 | Tree by keyboard: arrows, Home, End, F2 rename, Delete, Alt+arrows move and nest, letter jump, Menu key | tree.js | rail | Writing view | restyle | |
| F-040 | Inline rename of a row | tree.js | rail | Writing view | restyle | Y |
| F-1200 | Cover row at the top of the tree (thumbnail, "generated" or "picture") | `.tree-cover` | edge bar | Writing view | move — reached from Finish, not the binder | |
| F-245 | Tree counts and order follow live changes from elsewhere without moving the page | livewrite.js | rail | Writing view | restyle | |
| F-260 | "Open the manuscript" button on narrow screens | `#tree-toggle`, scrim | rail | Writing view | move — row of marks across the top | |
| F-075 | Word count of the chapter | status bar `#st-words` | edge bar | Writing view | move — the one count | |
| F-075 | Characters, reading time and selection word count | `#st-chars`, `#st-read`, `#st-sel` | edge bar | Writing view | move — selection words show while selecting | |
| F-075 | Switch to hide counts | `#st-counts` | edge bar | Writing view | drop? — the Settings checkbox (Settings family) already does it | |
| — | "Document 3 of 12" position | `#st-pos` | edge bar | Writing view | drop? — the rail already shows position | |
| F-151 | "Today N of M" figure | `#st-today`, today.js | edge bar | Writing view | move — DESIGN shows no goal at rest; keep as the one optional figure | |
| F-152 | Sprint time remaining | `#st-sprint` | edge bar | Writing view | move | |
| F-1109 | Sprint menu: start 15, 25, 45, open timer, custom minutes; stop, abandon; stats link | `#sprint-menu` | sheet | Writing view | restyle | |
| F-069 | Save dot: saved, saving, trouble (ring) | header status, doc.js `setState` | rail | Writing view | move — the one dot | |
| F-069 | Saved time text ("Saved 19:42") and the state words | doc.js `LABEL` | edge bar | Writing view | move | |
| F-281 | Polite live region for save state and counts | `#live` | page | Writing view | restyle — invisible, keep | |
| F-659 | AI chip in the header (AI off, ask first, local only, unavailable) | `.ai-chip` | edge bar | Writing view | move | |
| — | Palette hint chip (Ctrl K) and keyboard-shortcuts icon | layout.html topbar | edge bar | Writing view | move | |
| — | Account menu: Settings, Writing Studio, shortcuts, AI providers, Admin, Desktop identity, Lock now, Sign out | `#account` | edge bar | Writing view | move | |
| — | "This project" menu: Corkboard, Status board, Reading mode, Timeline, Goals, Search, Cover, Attachments, Scratchpad, Review, Share links, Compile, Static site, Passphrase, Search by meaning, Webhooks, Canon settings, People, Editions, Git sync, AI | `project-more` partial | edge bar | Writing view | move — the sections | |
| — | Project tabs: Write, Outline, Cards, Research, Canon, Goals, Search, Compile, AI | `ptab-desktop` | edge bar | Writing view | move — the sections | |
| F-260 | Phone bottom tab bar: Library, Write, Outline, Research, Canon, More | `.tabbar`, `ptab-phone` | edge bar | Writing view | move — a pull at the bottom (not yet drawn) | |
| F-957 | Lock now (menu and palette) | account menu | edge bar | Writing view | move | |
| F-069 | Autosave failure and connection notices (offline with Retry now, signed out with Sign in, paused for rate, could not save) | doc.js bars `net`, `signedout` | edge bar | Writing view | move — notice line above the page | |
| F-069 | Too large to save; local copy cannot be kept; server keeps rewriting the text | doc.js bars `toolarge`, `quota`, `echo` | edge bar | Writing view | move | |
| F-069 | Conflict bar: Keep mine, Keep theirs, Compare (changed elsewhere, or open in another tab) | doc.js bar `conflict` | edge bar | Writing view | move | Y |
| F-069 | Conflict compare: your text against the saved text, insertions and deletions marked | compare.js, bar `compare` | sheet | Writing view | restyle | Y |
| F-069 | Chapter or project is in the trash: text kept, Restore it or Open the library | doc.js bar `conflict` (danger) | edge bar | Writing view | move | |
| F-069 | Local draft recovery: "Unsaved text from … is still in this browser" with Restore and Discard | doc.js bar `draft` | edge bar | Writing view | move | |
| F-275 | Long chapter guard: warning at 15,000 words, read-only at 25,000, Split chapter here, Dismiss | doc.js bar `guard` | edge bar | Writing view | move | |
| F-240 | Read-only role bar "You can read this project but not change it" | doc.js bar `role` | edge bar | Writing view | move | |
| F-069 | Locked page: another tab holds the chapter, Take over | lock.js, bar `lock` | edge bar | Writing view | move — DESIGN: never a banner over the text | |
| F-245 | "This chapter was changed somewhere else" bar with Reload and Dismiss | livewrite.js `#nb-live` | edge bar | Writing view | move | |
| — | "Part of this chapter could not be shown as rich text" warning | doc.js bar `parse` | edge bar | Writing view | move | |
| — | Held editor: while a wording, ghost, stash or put-back request is in flight the editor refuses edits and says so once | alts.js, held states | edge bar | Writing view | move | |
| — | Server notices after a save (`notices` container) | write.html `#notices` | edge bar | Writing view | move | |
| — | Toasts with Undo (trash, delete, wording removed, restore) | shell.js `#toasts` | edge bar | Writing view | move — notice line with an action | |
| F-594 | "A new version of Scríobh is ready" with Reload and Later | pwa.js | edge bar | Writing view | move | |
| F-958 | Locked project cover: passphrase dialog over the page after idle or lock | `#gate-cover`, gate.js | sheet | Writing view | restyle | |
| F-1303 | Drawer toggle (and the Canon button, F-1302) remembers the last-used tab; drawer starts open | `#insp-close`, inspector.js, cookie `scriobh_insp` | drawer | Writing view | move — closed at rest, hinted by an edge mark | |
| F-062 | Formatting bar (the whole toolbar at rest) | `#fmtbar` | pill | Writing view | move — only on a selection | |
| F-062 | Bold, italic, strikethrough | `data-cmd` bold, italic, strike | pill | Writing view | move | |
| F-062 | Headings 1 to 3 | `data-cmd` h1 to h3 | pill | Writing view | move | |
| F-062 | Quote, bulleted, numbered, task list | `data-cmd` quote, bullet, ordered, task | pill | Writing view | move | |
| F-062 | Inline code and link | `data-cmd` code, link | pill | Writing view | move | |
| F-1328 | Link dialog (address, text, remove) | link.js | sheet | Writing view | restyle | |
| F-1226 | Undo and redo buttons | `data-cmd` undo, redo | pill | Writing view | drop? — keys Mod+Z, Mod+Shift+Z stay and the palette has both; a docked phone strip still needs them | |
| F-113 | Add an image or file button | `data-cmd` image | palette | Writing view | move — "Add files to this project" | |
| F-062 | Scene break button | `data-cmd` scene_break | palette | Writing view | move — key Mod+Enter stays | |
| F-1320 | Revise menu: Add an alternative, Ghost or revive, Send to stash, Split chapter here | `#revise-menu` | pill | Writing view | move — "Another wording", "Grey out" in DESIGN | |
| F-1224 | Split chapter at the cursor (Alt+Shift+B) and the toast that says where the cut fell | split.js | palette | Writing view | move | |
| F-1284 | Comment on the selected words (Alt+Shift+M) button | `data-cmd` comment | pill | Writing view | move | |
| F-654 | Ask the writing partner about the selection (Alt+Shift+I), only when AI is on | `data-cmd` ai | pill | Writing view | move | |
| F-061 | Source toggle button | `data-cmd` source, `#st-source` | edge bar | Writing view | move — Mod+E stays | |
| F-1316 | Format bar overflow button and the Aa toggle | `#fmt-aa`, scroll arrows | pill | Writing view | drop? — only needed because the bar is wide | |
| F-1306 | Selection bar over a finished selection: Add to Canon, Look up, Comment (absent on touch) | selbar.js | pill | Writing view | move — merges into the pill | |
| F-411 | Right-click menu: selection actions, Add an alternative, Ghost, Stash; Next, Previous, Original on a wording; Revive on a ghost | alts.js `#alt-menu` | pill | Writing view | restyle | |
| F-061 | Source view: exact stored Markdown, editable, monospace | editor.js source mode | page | Writing view | restyle | |
| F-1332 | Focus mode (Alt+Shift+F), Focus button and menu item | `#focus-open`, `#focus-leave`, focus.js | page | Writing view | drop? — the page at rest already is focus mode | |
| F-067 | Typewriter scrolling (Settings checkbox) | modes.js | page | Writing view | restyle — behaviour only | |
| F-079 | Private notes written as `%%like this%%` inside the text; hidden from reading view and export (editor parses and serialises them; how the page draws them was not verified) | editor.js | page | Writing view | restyle | Y |
| F-076 | Pictures drawn in the page (own attachments; remote pictures stay as alt text) | editor.js, attach.js | page | Writing view | restyle | |
| F-1148 | In-page question dialogs instead of browser dialogs: sign out with unsaved or locked text, delete a compile preset, delete a stash item | shell.js, `data-signs-out`, compile.js, stash.js | sheet | Writing view | restyle | |
| F-718 | Armed confirmation: opens on Cancel, confirm button off for half a second, Esc cancels (resolve all, accept all, remove a wording) | arm.js | sheet | Writing view | restyle | |
| F-417 | Resolve an alternative: the chosen wording stays, the others go to history | altpanel.js (Resolve button) | drawer | Writing view | move — Revising (proposed word) | Y |
| F-066 | Dim the other paragraphs (Settings checkbox) | modes.js | page | Writing view | restyle — behaviour only | |
| F-401 | Alternative marks in the text: underline, ring at each end, heavier when changed | alts.js | page | Writing view | restyle — dotted rule, accent when open | Y |
| F-402 | Wording cycler: previous, next, original, "2 of 3" | `#alt-cyc` | margin | Writing view | move — slips in the right margin, same line | Y |
| F-400 | Add an alternative: scope (word, sentence, paragraph) and the other wording | `.alt-pop` dialog, Alt+Shift+A | margin | Writing view | move | Y |
| F-408 | "a" or "an" fixed when a cycled word follows it | alts.js | page | Writing view | restyle — invisible | |
| F-409 | Optional tone when a wording changes | alts.js, palette toggle | palette | Writing view | restyle | |
| F-416 | Orphaned alternative (anchor lost) listed, re-anchored | altpanel.js | drawer | Writing view | move — Revising (proposed word) | Y |
| F-420 | Ghosted text: dimmed, struck through dotted, not counted | alts.js | page | Writing view | restyle — "Grey out" | Y |
| F-421 | Ghost mini popover: Revive, "Ghosted: still in the chapter, not counted" | alts.js `.alt-mini` | margin | Writing view | move | Y |
| F-403 | Alternatives tab: every wording of the chapter, Use, Edit, Move up or down, Remove with Undo | altpanel.js, `#ipanel-alts` | drawer | Writing view | move — Revising (proposed word) | Y |
| F-430 | Stash tab: items, search, kinds (paragraph, note, outline), tags, order, trash, delete for good | stash.js, `#ipanel-stash` | drawer | Writing view | move — Revising (proposed word) | |
| F-432 | Put a stash item in the chapter: at the cursor or the end, own paragraph or inline, keep or take out | stash.js | drawer | Writing view | move — Revising | |
| F-431 | Send the selection to the stash | context menu, Alt+Shift+S, Revise menu | pill | Writing view | move | |
| F-656 | Lab tab: Check this chapter (local checks), marks list, filter by kind, Show marks, Accept, Dismiss, Accept all | lab.js, `#ipanel-lab` | drawer | Writing view | move — Revising (proposed word) | Y |
| F-656 | Lab marks in the text, a letter and a line for each of the nine kinds | lab.js decorations | margin | Writing view | restyle | Y |
| F-440 | Lab checks that use a model: tangled sentences, tone, words to trim (filler, adverbs, repetition, dialogue tags) | lab.js, only with AI on | drawer | Writing view | move — Revising | Y |
| F-448 | Accept all Lab fixes: combined preview, one revision | lab.js | sheet | Writing view | restyle | Y |
| F-116 | Names from the Canon underlined in the text (solid; ambiguous names wavy) | mentions.js | page | Writing view | restyle — dotted rule | Y |
| F-116 | Lookup card on hover, caret rest or tap: book's summary and link to the entry; Esc closes | mentions.js | margin | Writing view | move — card hangs in the margin | Y |
| F-116 | Ctrl or Command click on a name opens the entry | mentions.js | drawer | Writing view | restyle — opens Characters & places | Y |
| F-116 | Names toggle (turn the underlines off and on) | palette | palette | Writing view | restyle | |
| F-047 | Wiki links: dotted when found, dashed with a question mark when missing | wiki.js | page | Writing view | restyle | Y |
| F-047 | `[[` opens a keyboard list of titles; nothing inserted until accepted | wiki.js | margin | Writing view | move | |
| F-1286 | Comment marks in the text (faint fill and hairline), with a switch | cmarks.js, `#cm-on` | page | Writing view | restyle — pale accent wash | Y |
| F-1284 | Comment composer on the selected words | cwrite.js | margin | Writing view | move | Y |
| F-704 | Comment notes beside their line: author, text, Reply, Resolve, Show in the text | review.js | margin | Writing view | move | Y |
| F-1280 | Private comment ("Only me") versus shared, chosen with a radio | cwrite.js | margin | Writing view | restyle | Y |
| F-704 | Comments tab: chapter-level composer, thread list, filters (Open, Resolved, Mine, Mentions), edit (15 minutes), delete with tombstone | review.js, `#ipanel-comments` | drawer | Writing view | move — Comments (proposed word) | Y |
| F-1287 | Lost comments: Attach to the selected words, Keep on the chapter | cwrite.js | drawer | Writing view | move — Comments | Y |
| F-130 | Versions tab: days that have versions, then the day's versions with time, kind, words, word change | versions.js, `#ipanel-versions` | drawer | Writing view | move — History (proposed word) | |
| F-1335 | Line saying when versions are kept (newest, reason) | versions.js | drawer | Writing view | move — History | |
| F-131 | Keep a named version; name, rename, delete (second press confirms) | versions.js | drawer | Writing view | move — History | |
| F-133 | View a version read only; compare with now by word or by paragraph | versions.js | sheet | Writing view | restyle — diff view | Y |
| F-134 | Restore a version (unsaved text saved first, Undo toast) | versions.js | sheet | Writing view | restyle | |
| F-044 | Details tab: synopsis, notes on this chapter, status, target words, point of view, location, story date, ends, include in compile, "Saved" line | write.html `#ipanel-details` | drawer | Writing view | move — Details | |
| F-048 | Links from here and Linked from (backlinks) | `#il-out`, `#il-in` | drawer | Writing view | move — Details | |
| F-205 | Scenes like this one (when the semantic index is on) | `#sem-like` | drawer | Writing view | move — Details | |
| F-119 | In this scene tab: point of view and place linked to the Canon, entities the text names, plain list | scene.js, `#ipanel-scene` | drawer | Writing view | move — Characters & places | Y |
| F-1253 | Canon tab: search entries by name or other name, kind filter, "not shared with you" and "Make one for this book" empty states | lookup.js, partials/lookup.html | drawer | Writing view | move — Characters & places | Y |
| F-1254 | Entry in the drawer: summary, fields, description edited in place with autosave | lookup.js | drawer | Writing view | move — Characters & places | Y |
| F-1255 | This book's version of an entry (name, summary, fields, private notes), Clear this book's version | lookup.js | drawer | Writing view | move — Characters & places | Y |
| F-1256 | Also known as chips, quick add, collision names the holder | lookup.js | drawer | Writing view | move — Characters & places | Y |
| F-1257 | Selected text to the Canon: New entry with the words, Add as another name for … | lookup.js | drawer | Writing view | move — Characters & places | |
| F-1258 | Use as point of view or location from the entry | lookup.js | drawer | Writing view | move — Characters & places | |
| F-1262 | Events this scene tells | lookup.js (This scene) | drawer | Writing view | move — Characters & places | Y |
| F-1263 | Quick notes: ten recent, search titles, New note, open a note and edit | lookup.js (Notes) | drawer | Writing view | move — Notes | |
| F-1254 | Entry save states: "Saved at 19:42", offline, signed out, conflict with Keep mine or Use theirs | lookup.js | drawer | Writing view | restyle | |
| F-654 | AI selection actions menu: Rewrite with an instruction, Tighten, Expand, Simplify, Tone, Grammar, Alternatives | ai.js | margin | Writing view | move — AI only, DESIGN draws none | |
| F-653 | AI preview before every send: exact messages, chips that can be taken off, token and cost estimate, provider list, Send | ai.js | sheet | Writing view | restyle — AI only | |
| F-654 | AI proposal: new text with diff, Accept (A), Keep as an alternative (L), Reject (R), Try again (T), Stop | ai.js | margin | Writing view | move — AI only | Y |
| F-655 | AI chat about this chapter or the whole project, streaming, Stop, export, delete chat | aichat.js, `#ipanel-ai` | drawer | Writing view | move — Writing partner (proposed word), AI only | |
| F-657 | AI reviews: critique, continuity, extraction; notes with Show in the text, Resolve, Dismiss | aireviews.js | drawer | Writing view | move — Writing partner, AI only | |
| F-658 | AI chapter summary proposal for the synopsis (both, short or long), Accept; extraction proposals accepted into the Canon | aireviews.js | drawer | Writing view | move — Writing partner, AI only | |
| F-660 | AI budget exhausted or provider blocked shown at the preview | ai.js | sheet | Writing view | restyle — AI only | |
| F-113 | Upload: pick, drop on the page, paste; progress; plain refusals; Retry; Cancel | attach.js | sheet | Writing view | restyle | |
| F-113 | Alt text step then Insert image or Insert link | attach.js | sheet | Writing view | restyle | |
| F-260 | Phone: rail as a row of marks, margin notes under the paragraph, format strip above the keyboard, drawer as a half-height bottom sheet | phone.js, write.css | page | Writing view | move | |
| F-1333 | Tablet: text column ends at the drawer's left edge | write.css (768 to 1149 px) | page | Writing view | restyle | |
| F-1266 | Caret and scroll restored after Back, reload or Back to writing | resume.js | page | Writing view | restyle — invisible | |
| F-1319 | Library "Continue" lands at the caret | `#resume` | page | Writing view | restyle — invisible | |
| — | Empty book: "No chapters yet. Add chapter" | write.html empty-doc | page | Writing view | restyle | |
| F-026 | Chapter moved to trash: "Moved … to the trash" with Undo | write.html `.undo-line` | edge bar | Writing view | move | |
| F-240 | Reader role view: no Stash, Comments, Lab or AI tabs, no revise or comment controls | `.CanEdit` branches | page | Writing view | restyle | |

### Family: Library

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-020 | Library: one tile per project with flat typographic cover, title, author, kind | `/`, library.html, partials/shelf, project-tile | screen: Library | Library | move — shelf of spines, one book face out | |
| F-035 | "Continue where you left off" card | shelf.html `.Continue` | screen: Library | Library | move — the face-out book | |
| F-020 | Progress against the word goal on a tile | project-tile `WordGoal` | screen: Library | Library | drop? — DESIGN: no progress on any book. Owner may want it back | |
| F-025 | Pin and unpin; pinned first, then most recently opened | tile pin form | screen: Library | Library | restyle — pin mark on a spine | |
| F-030 | Flat colour covers; cover thumbnail where a cover layout exists | project-tile | screen: Library | Library | restyle | |
| F-959 | Locked project tile: title, lock mark, "Needs a passphrase", no count or menu | project-tile | screen: Library | Library | restyle | |
| F-026 | Tile Actions menu: Open, Search this project, Cover, Compile, Export, Add files, Git sync, Editions, Lock now, Archive, Trash | `/ui/projects/{id}/menu` | sheet | Library | restyle | |
| F-221 | Mirror state line in the project menu with Rebuild | partials/project-menu | sheet | Library | restyle | |
| F-026 | Library views: Your work, Archived, Trash, Canons | shelf nav | screen: Library | Library | restyle | |
| F-026 | Archived and Trash views with Restore, "stay here until you delete them" note | shelf.html | screen: Library | Library | restyle | |
| F-026 | Delete forever: type the exact title | `/ui/projects/{id}/purge`, project-purge | sheet | Library | restyle | |
| F-021 | New project dialog: title, kind, language, author, word goal, cover colour | `/ui/projects/new`, new-project | sheet | Library | restyle | |
| F-160 | Search every project box | library.html `#lib-q` | screen: Library | Library | restyle | |
| — | Library empty states: no projects (writer, reader), nothing archived, trash empty, no search match | shelf.html | screen: Library | Library | restyle | |
| F-1100 | Writing Studio link from the library | library.html | screen: Library | Library | restyle | |
| F-160 | All-projects search results with snippets and paging | `/search`, search.html | screen: Library | Library | restyle | |
| F-340 | Import page: chooser of source kinds, folder or zip, drop zone, open drafts with Resume and Discard | `/import`, import.html | screen: Library | Library | restyle | |
| F-804 | Import sources: Markdown or Obsidian, Word, Scrivener, WordPress, Ghost, EPUB, PDF, Pandoc formats, plain text | import.html fieldsets | screen: Library | Library | restyle | |
| F-1232 | Staged import review: how it was cut, chapter list with rename, kind, split, join, move, nest, leave out and put back | `/import/d/{id}`, partials/import-review | screen: Library | Library | restyle | |
| F-806 | Import preview extras: research notes tree, report, skipped files, pictures, Scrivener sheets as entities, EPUB cover, PDF fidelity | import-review | screen: Library | Library | restyle | |
| F-1239 | Possible chapter starts (40 at a time), pattern test and go, title case offer | import-review | screen: Library | Library | restyle | |
| F-1243 | Import repeated-file warning and Undo of an import into a project | import-review | screen: Library | Library | restyle | |
| F-986 | EPUB, PDF and Word-with-tracked-changes panels in the import chooser: how to cut, fidelity report, keep as suggestions, accept or reject | import.html, partials/import-review | screen: Library | Library | restyle | |
| F-953 | Pandoc formats offered on import and Compile only while the bridge is on | import.html, compile.html | screen: Library | Library | restyle | |
| F-358 | Import from a Git repository: address, token, fetch with progress, what is kept, your imports | `/import/git`, import-repo.html | screen: Library | Library | restyle | |
| F-340 | Add files to an existing project (append mode) | `/p/{slug}/import` | screen: Library | Library | restyle | |

### Family: Arrange

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-090 | Outline page: kind, number, status, synopsis, words, target, progress, roll-ups per part and project | `/p/{slug}/outline`, outline.html | screen: Arrange | Arrange | restyle | |
| F-044 | Inline edit of synopsis and status in the outline | outline.js | screen: Arrange | Arrange | restyle | |
| F-040 | Reorder, nest and add from the outline (Alt+arrows, Add form) | outline.js | screen: Arrange | Arrange | restyle | |
| F-102 | Outline order: manuscript, story timeline, point of view grouping | outsort.js | screen: Arrange | Arrange | restyle | |
| F-103 | Choose columns (story date, point of view, status, words) | `#o-colsel` | screen: Arrange | Arrange | restyle | |
| F-091 | Corkboard: lanes per part, cards with synopsis edited in place, status filter | `/p/{slug}/cards`, cards.html | screen: Arrange | Arrange | restyle — the table | |
| F-091 | Move a card by Earlier, Later, Move to another part, Alt+arrows | boards.js | screen: Arrange | Arrange | restyle — keyboard fallback under the table | |
| F-091 | Pick a card up and drop it with a landing line (no drag today) | — | screen: Arrange | Arrange | new — DESIGN `arrange.html` | |
| — | Pile for a part: cards squared up | — | screen: Arrange | Arrange | new — DESIGN | |
| — | Flip a card to its first line | — | screen: Arrange | Arrange | new — DESIGN | |
| F-054 | Status board: one column per status, Move to | `/p/{slug}/board`, board.html | screen: Arrange | Arrange | restyle | |
| F-093 | Project timeline: events and dated scenes, two orders (when it happens, as the book tells it), table | `/p/{slug}/timeline`, project-timeline.html | screen: Arrange | Arrange | restyle | |
| F-121 | Timeline filters: who or where, from, to; clear | project-timeline | screen: Arrange | Arrange | restyle | |
| F-120 | Check timeline: contradictions as sentences, errors first, links | `/ui/projects/{id}/timeline/check` | screen: Arrange | Arrange | restyle | |
| F-093 | Strip "Over story time": blocks counting events, outlined for dated scenes | tl-strip | screen: Arrange | Arrange | restyle — folds into the braid | |
| F-093 | Move events within the as-told order; reset to the order the scenes give | `/ui/projects/{id}/timeline/order` | screen: Arrange | Arrange | restyle — drag on the braid | |
| — | Braid: two lines (as lived, as told), threads between, drag a scene onto the line; phone: two vertical lines | — | screen: Arrange | Arrange | new — DESIGN `braid.html` (needs "off the page" events) | |
| F-043 | Chapter numbering and unnumbered front and back matter shown in the outline | outline | screen: Arrange | Arrange | restyle | |

### Family: Characters & places

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-470 | Canons library (cards, Active, Archived, Trash, New Canon) | `/canons` | screen: Characters & places | Characters & places | restyle | |
| F-471 | Canon overview: description, projects that use it, people, other Canons it reads | `/c/{slug}`, canon.html | screen: Characters & places | Characters & places | restyle | |
| F-476 | Canon people: add by email with role, change role, remove | canon.html `#people` | screen: Characters & places | Characters & places | restyle | |
| F-475 | Canon references (read-only link to another Canon) | canon.html `#refs` | screen: Characters & places | Characters & places | restyle | |
| F-470 | Name, kind, description; archive, trash, restore | canon.html | screen: Characters & places | Characters & places | restyle | |
| F-470 | Make a Canon (with or without a project) | `/ui/canons/new`, canon-new.html | sheet | Characters & places | restyle | |
| F-470 | Delete a Canon for good (typed name) | `/ui/canons/{id}/purge` | sheet | Characters & places | restyle | |
| F-114 | Entities list: kind filter, alias-aware search, kind chips | `/c/{slug}/entities`, entities.html | screen: Characters & places | Characters & places | restyle — cast gallery was not drawn | Y |
| F-114 | Add an entity (name, kind, Add another) | entities.html `#add` | screen: Characters & places | Characters & places | restyle | |
| F-479 | Export a Canon as Markdown zip | entities.html | screen: Characters & places | Characters & places | restyle | |
| F-115 | Entity sheet: name, kind swatch, summary, description, fields, nav of sections | `/c/{slug}/e/{id}`, entity.html | screen: Characters & places | Characters & places | restyle | Y |
| F-116 | Also known as (aliases) with source note; 409 clash names the holder | entity.html | screen: Characters & places | Characters & places | restyle | Y |
| — | Entity portrait | — | drawer | Characters & places | new — DESIGN draws a portrait; there is no image on an entity today | Y |
| F-117 | Relationships list with add form (kind, reads as, reads from the other side) | entity.html `#relations` | screen: Characters & places | Characters & places | restyle — "who she is close to" | Y |
| F-118 | Where this appears: documents with snippets and first appearance | partials/where.html | screen: Characters & places | Characters & places | restyle | Y |
| F-483 | Use in a project: link a single entity | entity.html `#link` | screen: Characters & places | Characters & places | restyle | |
| F-115 | Display options: name, sort name, colour | entity.html `#display` | screen: Characters & places | Characters & places | restyle | |
| F-484 | Entity conflict: Keep mine, Use theirs | entity.html | screen: Characters & places | Characters & places | restyle | |
| F-115 | Trash and restore an entity | entity.html `#state` | screen: Characters & places | Characters & places | restyle | |
| F-479 | Merge entities: pick, plan, field choices, project conflicts, preview, Merge | `/c/{slug}/e/{id}/merge` | screen: Characters & places | Characters & places | restyle | |
| F-479 | Merged entity's old address redirects with a note | entity.html | screen: Characters & places | Characters & places | restyle | |
| F-479 | Custom fields per kind: name, key, type, choices, remove (with values needs ticking) | `/c/{slug}/fields` | screen: Characters & places | Characters & places | restyle | |
| F-472 | Project Canon settings: primary (preview what changes), take away, make new, referenced, single entities | `/p/{slug}/canon` | screen: Characters & places | Characters & places | restyle | |
| F-961 | Primary change preview (mentions, links, scenes, keys) | project-canon.html | screen: Characters & places | Characters & places | restyle | |
| F-1265 | "Canon" project tab opens entries (or settings when none) | `/p/{slug}/canon/open` | edge bar | Characters & places | restyle — redirect | |
| F-484 | Project's entity list with this book's own overrides | `/p/{slug}/entities`, project-entities.html | screen: Characters & places | Characters & places | restyle | Y |
| F-484 | Project entity sheet (book's version over the shared one) | `/p/{slug}/e/{id}`, project-entity.html | screen: Characters & places | Characters & places | restyle | Y |
| F-960 | Merge and split Canons: previews, clashes per entity, cross-links, keys, projects losing entities, typed confirmation | `/c/{slug}/manage` | screen: Characters & places | Characters & places | restyle | |
| F-962 | Record of merges and splits, one page per change | `/c/{slug}/changes`, `/c/{slug}/changes/{cid}` | screen: Characters & places | Characters & places | restyle | |
| F-121 | Canon timeline: filters, list in story order, trash, undo, add event | `/c/{slug}/timeline`, timeline.html | screen: Characters & places | Characters & places | restyle | |
| F-121 | Event page: title, partial dates with hints, place, participants and roles, description | timeline-event.html | screen: Characters & places | Characters & places | restyle | |
| F-481 | Scenes that tell an event: unlink, choose a book, link a scene | timeline-event.html `#tl-scenes` | screen: Characters & places | Characters & places | restyle | |
| F-120 | Check timeline on the Canon | `/ui/canons/{id}/timeline/check` | screen: Characters & places | Characters & places | restyle | |
| F-1264 | "Back to writing" on every Canon page | `.comp-back` | edge bar | Characters & places | restyle | |

### Family: Research

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-110 | Research list: notes, clippings, folders; tree; add (kind, title, folder); tag filter | `/p/{slug}/research`, `/c/{slug}/research`, research.html | screen: Research | Research | restyle | |
| F-160 | Search the research with paging and "slower search answered" notice | research.html | screen: Research | Research | restyle | |
| F-111 | Research note page: title, status, tags, source, kept passage, Preview, Save | research-note.html | screen: Research | Research | restyle | |
| F-111 | Clipping: saved address, Copy, Open the source (asks first), Open in new tab | research-note.html | screen: Research | Research | restyle | |
| F-111 | Note conflict ("the version saved elsewhere"), read-only notice, trash, restore | research-note.html | screen: Research | Research | restyle | |
| F-113 | Attachments a note links to | research-note.html `#r-atts` | screen: Research | Research | restyle | |
| F-169 | Tags: new, colour, rename, merge, delete | `…/research/tags` | screen: Research | Research | restyle | |
| F-110 | Research board by status or by tag, Move to, Left and Right keys | `…/research/board` | screen: Research | Research | restyle | |
| F-480 | Research trash view | `?view=trash` | screen: Research | Research | restyle | |
| F-098 | Scratchpad: one private pad per project and per Canon, revision-checked | `/p/{slug}/scratch`, `/c/{slug}/scratch` | screen: Research | Research | restyle | |
| F-113 | Attachments page: space used, drop zone, filters (All, Images, PDFs, Text), list | `/p/{slug}/files`, `/c/{slug}/files`, files.html | screen: Research | Research | restyle | |
| F-113 | Attachment page: preview, download, Copy Markdown, where used, rename, delete (typed name when used) | `…/files/{att}`, file.html | screen: Research | Research | restyle | |
| F-160 | Project search: words, snippets, paging, "all in this project", match hint | `/p/{slug}/search`, search.html | screen: Research | Research | restyle | |
| F-170 | Search by meaning (owners and editors, when the index is on) | search.html `?mode=meaning` | screen: Research | Research | restyle | |
| F-965 | A search-by-meaning result opens the chapter at its passage (`?find=`); word search does not yet scroll to the match (F-162) | jump.js | page | Research | restyle | |

### Family: Review & share

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-054 | Reading mode: one chapter a page, typeset, contents, page turn by key, remembered place | `/p/{slug}/read`, `/p/{slug}/read/{docid}`, read.html | screen: Review & share | Review & share | restyle | Y |
| F-054 | Continuous scroll option; "No chapters" empty state | read.html `#read-mode` | screen: Review & share | Review & share | restyle | |
| F-700 | Comments margin beside the page (a dialog on a phone) | read.html, review.js | margin | Review & share | restyle | Y |
| F-701 | Review by keyboard: `]` `[` caret, Shift+arrows select, C, S, M, R, X, N | review.js | page | Review & share | restyle | |
| F-702 | Suggesting mode: replace, delete or insert after selecting words | read.html, suggest.js | margin | Review & share | restyle | Y |
| F-703 | Review page: open comments in reading order, counts, filters (by, kind, state), jump to context | `/p/{slug}/review`, review.html | screen: Review & share | Review & share | restyle | Y |
| F-140 | Resolve all with a preview plan that opens on Cancel | review.html `#rq-plan` | sheet | Review & share | restyle | |
| F-137 | Suggestions queue: Accept, Reject, Accept all (preview), stale and Word-origin labels | review.html `#rq-sug` | screen: Review & share | Review & share | restyle | Y |
| F-1287 | Lost comments listed as "state: lost" | review.html | screen: Review & share | Review & share | restyle | Y |
| F-706 | Share links: made link shown once, new link form (read or comment, whole book or chosen chapters, passphrase, expiry, download, ghosts) | `/p/{slug}/share`, share-links.html | screen: Review & share | Review & share | restyle | |
| F-706 | Share link list: state, usage counts, edit, revoke | share-links.html | screen: Review & share | Review & share | restyle | |
| F-707 | Public share page: unlock, contents, load all, download, print, name prompt, comments, "link has gone" | `/s/{token}`, share.html, share-gone.html | screen: Review & share | Review & share | restyle | Y |
| F-240 | People: roles explained, on this project, change role, remove, add by email with Canon prompt | `/p/{slug}/people`, people.html | screen: Review & share | Review & share | restyle | |
| F-992 | Editions list: imported books with checksum and download | `/p/{slug}/editions`, editions.html | screen: Review & share | Review & share | restyle | |
| F-992 | One edition: label, size, chapters, identifier | `/p/{slug}/editions/{edn}`, edition.html | screen: Review & share | Review & share | restyle | |
| F-996 | Changes since an imported edition: chapter steps, hunks, Suggest, Take whole chapter | `/p/{slug}/editions/{edn}/diff`, editiondiff.html | screen: Review & share | Review & share | restyle | Y |
| F-996 | Compare two editions | `/p/{slug}/editions/compare` | screen: Review & share | Review & share | restyle | Y |

### Family: Finish

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-709 | Compile page: preset chooser, save as, update, delete, options by group | `/p/{slug}/compile`, compile.html | screen: Finish | Finish | restyle | |
| F-398 | Preview: outline, pages, warnings, "Show first 3, 6, 12" | compile.html | screen: Finish | Finish | restyle | |
| F-398 | Proof: pages drawn as SVG at trim proportions | compile.html viewer, compile-print.js | screen: Finish | Finish | restyle | |
| F-790 | Printer's checklist from the preview's warnings | compile.html `#cmp-check-d` | screen: Finish | Finish | restyle | |
| F-231 | Manifest, do-not-compile documents list | compile.html `#cmp-manifest`, `#cmp-excl-d` | screen: Finish | Finish | restyle | |
| F-399 | Download and Submission package | compile.html | screen: Finish | Finish | restyle | |
| F-711 | Manuscript contact block form | compile.html `#contact` | screen: Finish | Finish | restyle | |
| F-694 | Paperback cover: paper thickness, page count, bleed, guides, barcode, measure, download wrap, front, proof | compile.html `#cmp-cover` | screen: Finish | Finish | restyle | |
| F-793 | Cover drawn flat from the measurements | compile.html | screen: Finish | Finish | restyle | |
| F-951 | Send to Kindle section on Compile | partials/compile-kindle | screen: Finish | Finish | restyle | |
| F-238 | Kindle page: preview of what is sent, send, log of deliveries, refresh | `/p/{slug}/kindle`, kindle.html | screen: Finish | Finish | restyle | |
| F-712 | Export dialog: Markdown, HTML, zip, ghosts and do-not-compile choices | `/ui/projects/{id}/export`, project-export | sheet | Finish | restyle | |
| F-1204 | Cover page: generated, picture sides or full wrap; trim; alt text; drop zone; measured size, spine, dpi; guides; preview | `/p/{slug}/cover`, cover.html | screen: Finish | Finish | restyle | |
| F-1204 | Cover versions "yours" and "saved" side by side on conflict, warnings, clear | cover.html | screen: Finish | Finish | restyle | |
| F-940 | Git sync page: remotes (up to five) with audience (everything, done-only, reader's view), setup, settings, what is carried, signing, push trigger, mirror, Add another, danger | `/p/{slug}/git`, git.html | screen: Finish | Finish | restyle | |
| F-355 | Push state banners (synced, behind, rejected, blocked, running) refreshed in place | partials/git-live | screen: Finish | Finish | restyle | |
| F-361 | Push detail: manifest with hashes, documents changed, foreign commits | `/p/{slug}/git/pushes/{pid}`, git-push.html | screen: Finish | Finish | restyle | |
| F-356 | Force push: typed remote name, bundle explanation | `/p/{slug}/git/force`, git-force.html | sheet | Finish | restyle | |
| F-357 | Secret-scan refusal naming the file, Mark as fine | git.html | screen: Finish | Finish | restyle | |
| F-944 | Publish to a repository: connect account, repo create or existing, visibility, plan with withheld list, secret blockers | `/p/{slug}/git/publish`, publish.html | screen: Finish | Finish | restyle | |
| F-945 | Release panel: pick edition format, preview, publish asset | `/p/{slug}/git/release`, release.html | screen: Finish | Finish | restyle | |
| F-780 | Static site page: status, build zip, publish folder, warnings | `/p/{slug}/site`, site.html | screen: Finish | Finish | restyle | |
| F-781 | Site posts and pages with address and origin; what is left out and why | site.html | screen: Finish | Finish | restyle | |
| F-782 | Per-document site settings: role, date, address, pinned address | site.html | screen: Finish | Finish | restyle | |
| F-783 | Site options: title, tagline, base address, language, what is a post, drafts, accent, navigation | site.html | screen: Finish | Finish | restyle | |
| F-221 | Mirror state and rebuild | project menu, git.html | sheet | Finish | restyle | |

### Family: Goals

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-150 | Project Goals page: today, daily target, own and shared project target, deadline, pace | `/p/{slug}/goals`, goals.html | screen: Goals | Goals | restyle | |
| F-153 | Calendar of words added, 30 or 90 days, table alternative | goals.html `#history` | screen: Goals | Goals | restyle | |
| F-1116 | "In the Writing Studio": weekly words on this project | goals.html `#studio` | screen: Goals | Goals | restyle | |
| F-1100 | Studio dashboard: nudges, period cards, streak, goals, patterns, sprint, calendar, chart, trend, projects | `/studio`, studio.html | screen: Goals | Goals | restyle | |
| F-512 | 24-week activity calendar as a table | studio.html | screen: Goals | Goals | restyle | |
| F-1105 | Words-written chart with ranges and table | studio.html | screen: Goals | Goals | restyle | |
| F-1104 | Goals list, new goal (period, measure, target, deadline), completed, archived | `/studio/goals` | screen: Goals | Goals | restyle | |
| F-515 | One goal: now, change (new version), periods table, versions table, archive | `/studio/goals/{id}` | screen: Goals | Goals | restyle | |
| F-1108 | Sprints: stats, parts, recent, start form | `/studio/sprints` | screen: Goals | Goals | restyle | |
| F-1107 | Data: compare ranges or projects, export CSV or Markdown | `/studio/data` | screen: Goals | Goals | restyle | |
| F-1112 | Progress card maker: shown-once link, PNG, SVG, list, revoke | `/studio/card` | screen: Goals | Goals | restyle | |
| F-1113 | Public progress card page | `/card/{token}` | screen: Goals | Goals | restyle | |

### Family: Settings

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-004 | Profile: name, time zone, locale | `/settings`, settings.html | screen: Settings | Settings | restyle | |
| F-286 | Appearance: colour mode, density, reduced motion, interface language, light theme and dark theme pickers | settings.html | screen: Settings | Settings | restyle — five themes today, two in Instrument | |
| F-005 | Writing preferences: font, size, line length, line height, save after; counts, typewriter, dim others; live sample | settings.html | screen: Settings | Settings | restyle | |
| F-008 | API keys: list, create (scope, expiry, project), revoke | settings.html `#keys` | screen: Settings | Settings | restyle | |
| F-006 | Signed-in devices: sign out one or all others | settings.html `#sessions` | screen: Settings | Settings | restyle | |
| F-950 | Send-to-Kindle address | partials/settings-mail | screen: Settings | Settings | restyle | |
| F-249 | Email digest (daily or weekly) | partials/settings-mail | screen: Settings | Settings | restyle | |
| F-1114 | Progress email (weekly or monthly) | partials/settings-studio | screen: Settings | Settings | restyle | |
| F-1110 | Studio nudges switch | partials/settings-studio | screen: Settings | Settings | restyle | |
| F-323 | Backups (administrators): list, Back up now, download, restore note | partials/backups on `/settings` | screen: Settings | Settings | restyle | |
| F-650 | AI providers: add, edit, test, remove, per-project use, caps, "Personal providers off" | `/settings/ai`, aiadmin.js | screen: Settings | Settings | restyle | |
| F-652 | Project AI page: mode (off, ask first, local only), providers, what it may do, redaction, never-send list, budgets, recent requests | `/p/{slug}/ai`, project-ai.html | screen: Settings | Settings | restyle | |
| F-813 | AI page with AI off for the server: banner, nothing sent | project-ai.html | screen: Settings | Settings | restyle | |
| F-787 | Connect an agent: address, tool groups, config to copy, keys, "never" list | `/settings/mcp`, mcp.html | screen: Settings | Settings | restyle | |
| F-784 | Webhooks: list, enable, test, edit, rotate, delete, secret shown once, delivery log with filters and replay | `/p/{slug}/webhooks`, webhooks.html | screen: Settings | Settings | restyle | |
| F-955 | Project passphrase: what it does and does not do, set, change, options, remove, forgotten | `/p/{slug}/passphrase`, passphrase.html | screen: Settings | Settings | restyle | |
| F-963 | Search by meaning (owner): status, what would be sent, remote confirmation, pause, rebuild, purge | `/p/{slug}/semantic`, semantic.html | screen: Settings | Settings | restyle | |

### Family: Admin

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-713 | Admin tabs: People, Limits and use, Diagnostics, Mail, Pandoc, Backups, AI | partials/admin-tabs | screen: Admin | Admin | restyle | |
| F-714 | Users: filter, role, enable, disable (own confirmation page), paging | `/admin/users`, `/admin/users/{id}/disable`, admin.html | screen: Admin | Admin | restyle | |
| F-716 | Quotas: instance limits and per-person use (shown, not editable) | `/admin/quotas` | screen: Admin | Admin | restyle | |
| F-715 | Diagnostics: configuration shape, migrations, row counts, queues, download | `/admin/diagnostics` | screen: Admin | Admin | restyle | |
| F-947 | Mail relay: settings, on or off, test, Kindle domain allow-list, outbox | `/admin/mail`, admin-mail.html | screen: Admin | Admin | restyle | |
| F-952 | Pandoc bridge: state, settings, test, formats | `/admin/pandoc`, admin-pandoc.html | screen: Admin | Admin | restyle | |

### Family: Entry & desktop

| ID | Feature | Where today | Home | Family | Change | Editor mode |
|---|---|---|---|---|---|---|
| F-011 | Signed-out landing with Sign in | `/` signed out, signin.html | screen: Entry & desktop | Entry & desktop | restyle | |
| F-003 | First sign-in: Claim administration | `/auth/claim-admin`, claim.html | screen: Entry & desktop | Entry & desktop | restyle | |
| — | Error page (code, heading, Try again, back) | error.html | screen: Entry & desktop | Entry & desktop | restyle | |
| F-595 | Offline page | `/offline` | screen: Entry & desktop | Entry & desktop | restyle | |
| F-956 | Unlock a protected project: title, passphrase, wait after wrong tries | `/p/{slug}/unlock`, project-unlock.html | screen: Entry & desktop | Entry & desktop | restyle | |
| F-382 | Desktop first run: local profile (name, optional email) | `/desktop/profile` | screen: Entry & desktop | Entry & desktop | restyle | |
| F-1147 | Desktop sign-in through an outside provider: waiting, open browser, continue as, failed, again | `/desktop/signin`, desktop-external.html | screen: Entry & desktop | Entry & desktop | restyle | |
| F-1340 | Plain sign-in page served by the loopback sign-in listener | desktop_signin.go `signinPlainPage` | screen: Entry & desktop | Entry & desktop | restyle | |
| F-390 | Desktop identity: current mode, external provider form, prove sign-in, switch, back to local profile | `/desktop/identity`, desktop-identity.html | screen: Entry & desktop | Entry & desktop | restyle | |
| F-1136 | A model on this computer: look, result, use | `/desktop/local-model` | screen: Entry & desktop | Entry & desktop | restyle | |
| F-1209 | Native shell dialogs: update question, update available or downloaded, Restart to Update, open link in browser, data folder in use, could not start, menu bar | `desktop/shell/dialogs`, `menuspec` | sheet | Entry & desktop | restyle — native, outside the web language | |

---

## 2. Route index

Kind: **page** (HTML), **redirect**, **file** (bytes), **json**, **proto** (protocol endpoint), **frag** (htmx fragment that can also render a full page).

### Library, entry, files

| Route | Template or handler | Family | Kind |
|---|---|---|---|
| `GET /` | library.html and partials/shelf (signed in) or signin.html (signed out) | Library / Entry & desktop | page |
| `GET /search` | search.html | Library | page |
| `GET /canons` | canons.html | Characters & places | page |
| `GET /import` | import.html | Library | page |
| `GET /import/git` | import-repo.html | Library | page |
| `GET /import/d/{id}` | import-review.html, partials/import-review.html | Library | page |
| `GET /p/{slug}/import` | import.html (append mode) | Library | page |
| `GET /p/{slug}/import/d/{id}` | import-review.html | Library | page |
| `GET /auth/login` | handler | Entry & desktop | redirect (to the provider) |
| `GET /auth/oidc/callback` | handler | Entry & desktop | redirect |
| `GET /auth/claim-admin` | claim.html | Entry & desktop | page |
| any route that fails | error.html (code, heading, Try again or back) | Entry & desktop | page |
| `GET /offline` | offline.html (built without a session) | Entry & desktop | page |
| `GET /p/{slug}/unlock` | project-unlock.html | Entry & desktop | page |
| `GET /readyz`, `/healthz` | handler | none | json (probe) |
| `GET /sw.js`, `/manifest.webmanifest`, `/pwa/{name}`, `/favicon.ico` | pwa.go | Entry & desktop | file |
| `GET /files/{id}` | serveFile | Research | file |
| `GET /mcp` | mcp.go | Settings | proto |
| `GET /s/{token}` | share.html, share-gone.html (page when asked for a page, else JSON) | Review & share | page / json |
| `GET /card/{token}` | progress-card.html | Goals | page |
| `GET /card/{token}/card.svg`, `/card.json` | card.go | Goals | file / json |

### Writing and project pages

| Route | Template or handler | Family | Kind |
|---|---|---|---|
| `GET /p/{slug}` | write.html (opens the last document, or the first) | Writing view | page |
| `GET /p/{slug}/d/{docid}` | write.html | Writing view | page |
| `GET /p/{slug}/outline` | outline.html, partials/outline.html | Arrange | page |
| `GET /p/{slug}/cards` | cards.html, partials/boards.html | Arrange | page |
| `GET /p/{slug}/board` | board.html | Arrange | page |
| `GET /p/{slug}/timeline` | project-timeline.html, partials/timeline-parts.html | Arrange | page |
| `GET /p/{slug}/read` | read.html (landing) or redirect to `/read/{docid}` | Review & share | page / redirect |
| `GET /p/{slug}/read/{docid}` | read.html, partials/read.html | Review & share | page |
| `GET /p/{slug}/review` | review.html | Review & share | page |
| `GET /p/{slug}/share` | share-links.html | Review & share | page |
| `GET /p/{slug}/people` | people.html | Review & share | page |
| `GET /p/{slug}/editions` | editions.html | Review & share | page |
| `GET /p/{slug}/editions/{edn}` | edition.html | Review & share | page |
| `GET /p/{slug}/editions/{edn}/diff` | editiondiff.html | Review & share | page |
| `GET /p/{slug}/editions/compare` | editiondiff.html | Review & share | page |
| `GET /p/{slug}/editions/{edn}/download` | editionsui.go | Review & share | file |
| `GET /p/{slug}/search` | search.html | Research | page |
| `GET /p/{slug}/research`, `/research/board`, `/research/tags`, `/research/{note}` | research.html, research-board.html, research-tags.html, research-note.html | Research | page |
| `GET /p/{slug}/scratch` | scratch.html | Research | page |
| `GET /p/{slug}/files`, `/p/{slug}/files/{att}` | files.html, file.html | Research | page |
| `GET /p/{slug}/entities`, `/p/{slug}/e/{id}` | project-entities.html, project-entity.html | Characters & places | page |
| `GET /p/{slug}/canon` | project-canon.html | Characters & places | page |
| `GET /p/{slug}/canon/open` | handler | Characters & places | redirect (to entities or settings) |
| `GET /p/{slug}/goals` | goals.html | Goals | page |
| `GET /p/{slug}/compile` | compile.html, partials/compile-cover, compile-kindle | Finish | page |
| `GET /p/{slug}/kindle` | kindle.html | Finish | page |
| `GET /p/{slug}/cover` | cover.html | Finish | page |
| `GET /p/{slug}/git` | git.html, partials/git-parts, git-live | Finish | page |
| `GET /p/{slug}/git/force` | git-force.html | Finish | page |
| `GET /p/{slug}/git/pushes/{pid}` | git-push.html | Finish | page |
| `GET /p/{slug}/git/publish` | publish.html | Finish | page |
| `GET /p/{slug}/git/release` | release.html, partials/release-live | Finish | page |
| `GET /p/{slug}/site` | site.html | Finish | page |
| `GET /p/{slug}/ai` | project-ai.html (filled by aiadmin.js) | Settings | page |
| `GET /p/{slug}/passphrase` | passphrase.html | Settings | page |
| `GET /p/{slug}/semantic` | semantic.html | Settings | page |
| `GET /p/{slug}/webhooks` | webhooks.html | Settings | page |

### Canon pages

| Route | Template or handler | Family | Kind |
|---|---|---|---|
| `GET /c/{slug}` | canon.html | Characters & places | page |
| `GET /c/{slug}/entities` | entities.html, partials/entity-list | Characters & places | page |
| `GET /c/{slug}/e/{id}` | entity.html | Characters & places | page |
| `GET /c/{slug}/e/{id}/merge` | entity-merge.html | Characters & places | page |
| `GET /c/{slug}/fields` | entity-fields.html | Characters & places | page |
| `GET /c/{slug}/manage` | canon-manage.html | Characters & places | page |
| `GET /c/{slug}/changes`, `/c/{slug}/changes/{cid}` | canon-changes.html, canon-change.html | Characters & places | page |
| `GET /c/{slug}/timeline`, `/timeline/events/new`, `/timeline/events/{id}` | timeline.html, timeline-event.html | Characters & places | page |
| `GET /timeline/events/{id}` | tlEventRedirect | Characters & places | redirect |
| `GET /c/{slug}/research` (and `/board`, `/tags`, `/{note}`), `/c/{slug}/scratch` | research-*.html, scratch.html | Research | page |
| `GET /c/{slug}/files`, `/c/{slug}/files/{att}` | files.html, file.html | Research | page |

### Goals, settings, admin, desktop

| Route | Template or handler | Family | Kind |
|---|---|---|---|
| `GET /studio`, `/studio/goals`, `/studio/goals/{id}`, `/studio/sprints`, `/studio/data`, `/studio/card` | studio.html, studio-goals.html, studio-goal.html, studio-sprints.html, studio-data.html, studio-card.html | Goals | page |
| `GET /settings` | settings.html, partials/settings-mail, settings-studio, backups | Settings | page |
| `GET /settings/ai` | ai-settings.html (filled by aiadmin.js) | Settings | page |
| `GET /settings/mcp` | mcp.html | Settings | page |
| `GET /admin` | handler | Admin | redirect (to `/admin/users`) |
| `GET /admin/users`, `/admin/users/{id}/disable`, `/admin/quotas`, `/admin/diagnostics` | admin.html | Admin | page |
| `GET /admin/diagnostics/download` | adminui.go | Admin | file |
| `GET /admin/mail` | admin-mail.html | Admin | page |
| `GET /admin/pandoc` | admin-pandoc.html | Admin | page |
| `GET /desktop/start` | handler (launch gate) | Entry & desktop | redirect |
| `GET /desktop/profile` | desktop-profile.html | Entry & desktop | page |
| `GET /desktop/signin` | desktop-external.html | Entry & desktop | page |
| `GET /desktop/signin/handoff`, `/desktop/signin-port` | handler | Entry & desktop | redirect / json |
| `GET /desktop/signin/status`, `/desktop/save-status` | handler | Entry & desktop | json |
| `GET /desktop/identity` | desktop-identity.html | Entry & desktop | page |
| `GET /desktop/local-model` | desktop-local-model.html | Entry & desktop | page |
| `GET /desktop-idp/authorize`, `/jwks`, `/.well-known/openid-configuration` | internal/desktopidp | Entry & desktop | redirect / json (no UI) |
| `GET /dev-idp/…` | dev stub issuer (development builds) | none | json |

### Dialogs and fragments (sheets)

These answer htmx. All but shortcuts and the live-refresh fragments also render a full page without script. Mockup each once, as a sheet.

| Route | Template | Family |
|---|---|---|
| `GET /ui/projects/new` | partials/new-project, new-project.html | Library |
| `GET /ui/projects/{id}/menu` | partials/project-menu, project-actions.html | Library |
| `GET /ui/projects/{id}/purge` | partials/project-purge, project-purge.html | Library |
| `GET /ui/projects/{id}/export` | partials/project-export, project-export.html | Finish |
| `GET /ui/canons/new`, `/ui/canons/{id}/purge` | partials/canon-forms, canon-new.html, canon-purge.html | Characters & places |
| `GET /ui/shortcuts` | partials/shortcuts (fragment only, no full page) | Writing view |
| `GET /ui/projects/{id}/lookup` | partials/lookup | Writing view |
| `GET /ui/projects/{id}/tree` | partials/tree | Writing view |
| `GET /ui/docs/{id}/similar` | partials/semantic-parts | Writing view |
| `GET /ui/projects/{id}/{outline,cards,board,read/{docid},timeline/rows,timeline/check,files/list,git/status,git/force,release/{rid}}` | live refresh fragments | (their page) |
| `GET /ui/canons/{id}/{research/tree,research/board,timeline/check,files/list}` | live refresh fragments | (their page) |
| `GET /ui/import/d/{id}/{look,more,progress,row}` | partials/import-review | Library |

Every template in `web/templates/*.html` appears above or in the dialogs list (checked by script). `layout.html` is the frame, not a page. Pages that are drawn by script into an empty shell: `project-ai.html` and `ai-settings.html` (aiadmin.js), `share.html` (share.js), and the compile page's preview and result area (compile.js).

---

## 3. Writing view states

Each state a mockup must draw, with its trigger. W-numbers are for the plan. Chrome states first (the edge bar, drawer, pill and margin), then notices, then inspector content, then modes and devices.

### Page, rail, edge bar

| # | State | Trigger |
|---|---|---|
| W01 | At rest: page, rail with the current chapter named, one dot, two edge hints | Open a chapter; stop typing |
| W02 | Typing: all chrome gone, dot only | Any keystroke in the page |
| W03 | Edge bar in: sections, one count ("238 words"), "Saved 19:42", breadcrumb, AI chip, account | Pointer to the top edge, or a key |
| W04 | Edge bar with a selection count ("12 words selected") | Select text while the bar is in |
| W05 | Sprint running: time left in the edge bar | Start a sprint (menu or palette) |
| W06 | "Today N of M" figure shown | A daily goal exists |
| W07 | Rail: mark per chapter, parts grouped, one named | Always |
| W08 | Rail hover or focus: full titles (binder in editor mode) | Pointer or Tab onto the rail; editor mode keeps it open |
| W09 | Rail row menu | The row's "…" button, Menu key or Shift+F10 |
| W10 | Rail add menu | The plus button |
| W11 | Rail drag with landing rule; keyboard move (Alt+arrows) | Drag a row; Alt+Up or Down |
| W12 | Rail inline rename | F2 or the row menu |
| W13 | Rail filter results | Type in the filter box |
| W14 | Chapter trashed with Undo | Delete key or row menu |
| W15 | Empty book | A project with no chapters |
| W16 | Previous and next links at the foot of the page | Scroll to the end |

### Save, lock and notices (the nine save states and the bars)

Save states (doc.js `LABEL`): **Saved** (quiet), **Saving…** (shows after 300 ms), **Offline**, **Signed out**, **Conflict**, **Locked**, **Too large**, **Not saved**, **Paused**.

| # | State | Trigger |
|---|---|---|
| W17 | Saved | Save finishes |
| W18 | Saving | A save runs longer than 300 ms |
| W19 | Offline: "Your text is kept here and will save when the connection returns", Retry now | Network cut; the draft is in browser storage |
| W20 | Signed out: Sign in, Retry now | Session expired (401) |
| W21 | Paused: "Too many saves at once, retrying in N seconds" | 429 |
| W22 | Not saved: "Could not save. Retrying in N seconds", Retry now | 5xx or network error |
| W23 | Too large | Server refuses the size |
| W24 | Local copy cannot be kept (storage full or blocked) | Browser storage quota |
| W25 | Server keeps changing the text (echo, four tries) | Characters the server rewrites |
| W26 | Conflict, changed elsewhere: Keep mine, Keep theirs, Compare | Save answered 409 on revision |
| W27 | Conflict, open in another tab: same three buttons | 409 on lease |
| W28 | Compare: your text against the saved text, green and struck marks | Press Compare |
| W29 | Chapter in the trash, text kept, Restore it | Chapter trashed elsewhere |
| W30 | Project in the trash, Open the library | Project trashed elsewhere |
| W31 | Draft recovery: "Unsaved text from … is still in this browser", Restore, Discard; older copies note | Reopen after a failed save |
| W32 | Locked tab: read-only, Take over; caret rule | Another tab holds the lease |
| W33 | Take over in progress, then "You can write here again" | Press Take over |
| W34 | Changed somewhere else, with unsaved text, then without | Live event for this chapter |
| W35 | Read-only for role: "You can read this project but not change it" | Reader or reviewer opens a chapter |
| W36 | Long chapter warning at 15,000 words: Split chapter here, Dismiss | Cross 15,000 words |
| W37 | Chapter over 25,000 words, read-only, Split chapter here | Open a chapter at or over 25,000 |
| W38 | Markdown could not be shown as rich text, kept as source | Parse warning |
| W39 | Held editor: edits refused while a wording, ghost, stash or put-back request runs | Any of those ops pending |
| W40 | Project passphrase cover | Idle limit passes, Lock now, or a refused request |
| W41 | Update ready: Reload, Later | New service worker waiting |
| W42 | Toast with Undo, toast confirmations and failures | Trash, delete, restore, keep a version |
| W43 | Title error line | Empty or too long title |

### Selection, pill, margin

| # | State | Trigger |
|---|---|---|
| W44 | Pill on a selection: bold, italic, strike, headings, quote and lists, code, link, Revise (Another wording, Grey out, Put aside, Split), Comment, AI | Finish a selection with the pointer, or Shift+arrows |
| W45 | Pill with pressed states (bold on at the caret) | Caret or selection inside formatted text |
| W46 | Selection actions: Add to Canon, Look up, Comment | Same selection; none on a touch screen |
| W47 | Pill on a phone: docked above the keyboard (not yet drawn) | Touch selection |
| W48 | Right-click menu: selection actions; on a wording: Next, Previous, Original; on a ghost: Revive | Right click, Menu key |
| W49 | Link dialog | Alt+Shift+K, pill Link |
| W50 | Add a wording form (scope, text, errors "Type the other wording first") | Alt+Shift+A |
| W51 | Wording at rest: dotted rule; open: accent word, dot at each end | Caret or pointer in the word |
| W52 | Cycler in the margin: "2 of 3", previous, next, Original | Click the word, Alt+Shift+N, P, O |
| W53 | Original showing ("1 of 3 (original)") | Alt+Shift+O |
| W54 | Wording changed; "an" fixed before it; optional tone | Cycle a word after "a" or "an" |
| W55 | Ghosted text: dimmed, struck dotted; mini card with Revive | Alt+Shift+G; click the ghost |
| W56 | Lookup card in the margin: name, kind, book's summary, link; opens upward | Hover, rest the caret, tap |
| W57 | Ambiguous name (two entries) card | Name that matches more than one entry |
| W58 | `[[` list of titles | Type two square brackets |
| W59 | Comment composer in the margin (selection or chapter), "Only me" default, who can see | Alt+Shift+M, pill Comment |
| W60 | Comment note beside its line: author, text, Reply, Resolve; replies; private label | Open comments exist |
| W61 | Comment marks on and off | Switch in the Comments tab |
| W62 | Lab marks in the text: letter and line per kind | Check this chapter |
| W63 | AI selection menu, then preview sheet, then proposal in the margin with diff and Accept, Keep as alternative, Reject, Try again | Alt+Shift+I (AI on only) |
| W64 | AI running: Stop; AI proposal incomplete | Send in the preview |
| W65 | Upload: drop target active, progress row, refusal, Retry, Cancel | Drag a file onto the page; Add files |
| W66 | Alt text step, Insert image | After upload |

### Drawer

| # | State | Trigger |
|---|---|---|
| W67 | Drawer closed (edge mark only) | Default |
| W68 | Drawer on Characters & places: entry open for editing (portrait, aliases, summary, fields, close to) | Edge mark, Alt+Shift+C, Ctrl-click a name |
| W69 | Characters & places: search list, kind filter | Open with no entry |
| W70 | Characters & places: no entry yet for the selection, New entry form | Selection then New entry |
| W71 | Characters & places: this book's version, Clear this book's version | Entry in a book that overrides it |
| W72 | Characters & places: In this scene (point of view, place, who is named) | Scene view |
| W73 | Characters & places: Events this scene tells | This scene |
| W74 | Characters & places: not shared with you; Make one for this book | Book without a readable Canon |
| W75 | Characters & places: entry conflict Keep mine, Use theirs; saved time; offline; signed out | Save errors in the entry |
| W76 | Notes: quick notes list, search, New note, open note; chapter notes | Notes word |
| W77 | Details: synopsis, notes, status, target, point of view, location, story dates, compile switch, links from and to, scenes like this one | Details word (last) |
| W78 | History (proposed word): days, versions of a day, keep a named version | History word |
| W79 | History: view a version; compare by word or paragraph; restore with Undo toast | Row buttons |
| W80 | History: delete a named version (second press confirms) | Delete on a named version |
| W81 | Revising (proposed word): wordings list, orphaned wordings, Remove with Undo | Revising word |
| W82 | Revising: set-aside text (stash) list, search, put in chapter form, trash | Same word |
| W83 | Revising: checks (Lab): not yet checked, marks list with filter and Accept all, no marks, stale marks | Same word |
| W84 | Comments (proposed word): chapter composer, filters, thread with reply, edit, delete, lost comments | Comments word |
| W85 | Writing partner (proposed word, AI only): chat, reviews, summary proposal, extraction proposals | AI on for the project |
| W86 | Drawer as a bottom sheet on a phone, half height | Phone width under 640 px |

### Modes, palette and devices

| # | State | Trigger |
|---|---|---|
| W87 | Source view | Mod+E |
| W88 | Typewriter scrolling | Settings checkbox |
| W89 | Dimmed other paragraphs | Settings checkbox |
| W90 | Focus mode, if kept | Alt+Shift+F |
| W91 | Palette: commands, filtered, empty | Mod+K, Mod+Shift+P, Mod+/ |
| W92 | Palette in switch mode: chapters then projects | Mod+O |
| W93 | Shortcuts window by place, searched | ? or the keyboard icon |
| W94 | Sprint menu idle and running; "Today" figure | Palette or account menu |
| W95 | Reader view: no pill, no stash, comments or Lab, notice line | Reader role |
| W96 | Phone (390 px): row of marks for the rail, notes under the paragraph, bottom tab bar replaced by edge pulls | Narrow width |
| W97 | Tablet 768 to 1149 px with the drawer open: column ends at its edge | Mid width |
| W98 | Dark theme and light theme | System or Settings |
| W99 | AI off: no AI controls drawn; chip says so | AI off |
| W100 | Account menu and "This project" menu | Avatar, More |
| W101 | Armed confirmation sheet (opens on Cancel; confirm button disabled briefly) | Resolve all, Accept all, remove a wording |
| W102 | In-page question sheet: sign out with unsaved text, delete preset, delete stash item | Sign out with a dirty or locked page; Delete |
| W103 | Resolve an alternative (the Revising list) | Resolve on a wording |
| W104 | Rail toggled open and shut, all chapters | `Mod+\` |
| W105 | Next or previous chapter | Mod+Alt+Down, Mod+Alt+Up (and Alt+PageDown, Alt+PageUp) |

---

## 4. Shared patterns

One mockup per pattern can stand for the routes beside it.

| Pattern | Routes and sheets that use it |
|---|---|
| **Settings form** (labelled fields, hint, Save, "Saved" line) | `/settings` (profile, appearance, writing), project goals (daily target, targets), `/p/{slug}/compile` options and contact block, `/p/{slug}/site` options, `/p/{slug}/cover`, `/p/{slug}/passphrase`, `/p/{slug}/ai`, `/settings/ai`, `/admin/mail`, `/admin/pandoc`, `/desktop/identity`, studio goal change, Canon name and description |
| **List with row actions** | library tiles, `/admin/users`, API keys and devices in `/settings`, share links, webhooks, People, Canon people, `/p/{slug}/editions`, `/p/{slug}/files`, entities list, studio goals, import chapter list, Git remotes, research tags |
| **Danger confirmation with typed name** | project purge, Canon purge, attachment delete (when used), force push (remote name), passphrase removal, search-index purge, merge and split (typed name), desktop switch and back (issuer, name), admin disable |
| **Long-running job with progress** | `/import/d/{id}` fetch and suggest, `/import/git`, Git push banners, semantic index status, Kindle send, compile preview, AI streaming, upload progress, edition diff |
| **Empty state** (one line, one action) | library, archived, trash, research, tags, files, timeline, outline, cards, review, share links, editions, webhooks, comments, versions, stash, Lab, Canon tab, no chapters |
| **Read-only notice** | reader on a chapter, reader on any editing page (403 with text), trashed Canon scratchpad, locked tab, over-25,000-word chapter, AI off for the server, shared link seen as reader |
| **Upload or import drop zone** | `/import`, `/p/{slug}/import`, attachments, writing view drop, cover picture, Scrivener folder |
| **Diff view** (insertions underlined, deletions struck, legend) | conflict compare, History compare, Lab accept all, edition diff, merge preview, AI proposal, suggestions in review and reading view |
| **Staged preview then confirm** (what would change, then a button) | project primary Canon, Canon merge and split, entity merge, semantic enable, Kindle send, Git publish plan, import review, resolve all and accept all in review, Lab accept all, restore a version |
| **Secret shown once, with copy** | API key, share link, webhook secret, progress card link, Git deploy key, `/settings/mcp` |
| **Tabbed section nav** | admin tabs, studio tabs, research views, project tabs, Canon tabs, outline orders, search modes |
| **Filter row then results with paging** | all-project and project search, research, timeline, review, webhook log, Canon manage, entities |
| **Status line with state mark** (mark plus colour) | Git remotes, mirror, semantic index, Kindle log, site status, mail outbox, share link usage |
| **Armed confirmation and in-page question** (no browser dialogs) | resolve all, accept all, remove a wording, sign out with unsaved text, delete preset, delete stash item, delete a version (second press) |
| **Dialog sheet** | new project, project menu, export, shortcuts, link, jump, gate cover, row menu, sprint menu |
| **Card or table of figures with a text alternative** | studio cards, calendar, chart, goals history, tree strip, Compile proof |
| **Account-less page** (no frame) | `/s/{token}`, `/card/{token}`, share-gone, offline |
| **Error and notice page** | error.html, 404 and 403 pages, claim admin, desktop profile |

---

## 5. Gaps and doubts

### Features the catalogue claims that the code does not have

Checked by search of `web/templates` and `web/static/js`, and by FEATURES.md W to BL ("rows not listed are not started").

- **Presence** (F-244, so no table row, F-970 to F-975): ops and a stream frame only. `grep presence web/` is empty. No list, no setting. F-983 says so.
- **Per-project and per-person typography** (F-085, F-976 to F-981): ops and `typography.css` only. No forms. The Instrument page sets its own type; decide whether this feature is wanted at all.
- **In-app notifications** (F-248): ops only. No bell, no list.
- **Project dashboard** (F-032, F-099): not built. `/p/{slug}` is the writing page, not a dashboard.
- **Project metadata editing**: title, author, language, kind and status can be set at creation. After that no screen edits them; `project.update` is called only for goals. Project status (idea to published, F-024) has no screen at all.
- **Duplicate a project**, **project templates**, **find and replace in a document or project** (F-072, F-027, F-028): no op, template or script found.
- **Document tabs** (F-050), **split view** of Source and rich (F-086), **dictation**, **read aloud**, **Vim keys** (F-082 to F-084): no code found.
- **Suggestion review inside the writing view**: suggestions are accepted on the review page or the reading view only.
- **Planned, not built**: `comment.share` (F-1288), reading view label for private comments (F-1289), palette private note (F-1291), kept-chat retention and rolling summary job screen (F-661), AI budget meter in the writing view (F-660), per-reader progress (F-141 to F-142).
- **FEATURES.md headers that are stale**: the "no screen is built" lines on sections AA to AD, AG, AH, AJ, AK, AQ, AT, AU, AV, AW are superseded by AF, AE, AI, AL, AM, AN, AX, AY, BA. Only AZ (presence, typography) is still screenless. BE is the deleted Tauri shell; BD and BL are the record.

### Placement doubts

- **Nine inspector tabs, three drawer words.** Mapped: Details and Scenes like this one to Details; Canon and In this scene to Characters & places; quick notes to Notes. **Alternatives, Stash and Lab, Versions, Comments and AI have no word.** Proposed four: Revising (wordings list, set-aside text, checks), History (versions), Comments (chapter-level and lost threads; each live comment is also a margin note), Writing partner (AI, drawn only when on). If the owner holds at three words: Comments into Notes, History into Details as a "Versions" fold, Revising and AI become sheets opened from the pill and the palette.
- **No Instrument word for Stash or Lab.** DESIGN names "Another wording", "Grey out", "original" only. "Put aside" and "Checks" are placeholders in this file.
- **Edge bar sections** are inferred as the project tabs. DESIGN says only "sections, the one count and the saved time". Phone: DESIGN says edge chrome would come from a pull at top and bottom and does not draw it.
- **Notice line.** Every failure bar maps to "edge bar" using DESIGN's "Not drawn" rule. It was not drawn; section 3 W17 to W43 is the list to draw.
- **The save dot** is homed in the rail here (it sits with the marks), but DESIGN treats it as its own thing, "one dot that means saved". Mockups should draw it once and name it.
- **Counts that survive.** Per-row tree counts, tree total, header count, status-bar count and the library goal bar are five counts today. DESIGN keeps one. The rows marked drop? are mine; the owner may want the library goal bar and the "Today" figure back.
- **Focus mode and the Focus button** marked drop? because the page at rest is focus mode. Dimming and typewriter stay as Settings behaviours.
- **Undo and redo buttons** marked drop? for the pill, but a phone has no keys. Keep them in the phone strip.
- **Editions and edition diff** sit in Review & share because the diff produces suggestions; they could as well live under Finish or Library. Import is in Library.
- **Webhooks, Connect an agent, project passphrase and Search by meaning** are in Settings as project or account settings; they are owner tools, not writer screens.
- **Canon timeline** (story-world events) is in Characters & places; the **project timeline** (two orders) is in Arrange with the braid. The braid's "off the page" events are a data question (DESIGN: small new entity kind or dated notes).
- **Portrait** on an entity: DESIGN draws one; there is no image field on an entity today.
- **Cast gallery and research mood board** were deliberately not drawn in DESIGN; the current lists stay as restyles.
- **Themes**: five today (Paper, Sepia, Ink, Slate, Moss) with a picker; Instrument has one light and one dark. The picker in Settings has to go or be redrawn.
- **Native desktop dialogs** (update question, restart, open link, data folder in use, menu bar) are drawn by the Wails shell, not HTML. They cannot take Instrument styling, only its words.
- **The loopback sign-in listener's plain page** (`desktop_signin.go`, `signinPlainPage`) is inline HTML, not a template. It needs the same language but is easy to forget.
- **Full-page forms for dialogs.** project-actions, project-purge, project-export, new-project, canon-new, canon-purge and git-force exist as no-script pages as well as sheets (the shortcuts window and the lookup are fragments only); if the sheets are redrawn the pages must match.
- **Pages drawn by script** (project AI, AI settings, share page, Compile result) cannot be reviewed from the template alone; a mockup needs the script's markup. Compile and the import review are the heaviest screens (about 22 KB and 40 KB of template).

### Surprising

- The writing page's header mixes four things (crumb, project tabs, AI chip, tools); there is no single "project home" beyond `/p/{slug}`.
- `GET /p/{slug}/canon/open` and `/p/{slug}/read` can redirect depending on state; the mockups for those routes are the pages they land on.
- Keyboard chords are by key position (Alt+Shift+letter). The shortcuts window and tooltips read the real layout where the browser can say.
- The reading view has its own keyboard path (`]`, `[`, C, S, M, R, X, N, J, K); worth a second mockup of the margin with the caret.
