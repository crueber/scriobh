# Plan: Scríobh in Instrument

**Status, 2026-12-14: chosen, phase I0 (the contract) under way.** The owner chose Instrument as the design for the whole app on 2026-12-14 and accepted every decision in section 4 as written. The look is built in phases I1 to I6 (section 6). Until a phase lands, the screens it covers look as they did. [DESIGN.md](../DESIGN.md) is the contract for the look. The rows in [FEATURES.md](../FEATURES.md) section BM say what each phase builds and how far it has got.

The phases are named I0 to I6 so they are not confused with the phases of [ROADMAP.md](../ROADMAP.md).

The mockups behind this plan, 248 screens in light and dark at 1440 and 390 px plus 7 of editor mode, each set beside a screenshot of the same screen today, are committed for reference in `wireframes/instrument-plan/` (the owner's call, 2026-12-14): the mockup pages by family under `mockups/`, each family's notes, the shared stylesheet `kit/instrument.css` (which uses the app's own fonts from `web/static/fonts/`), and the inventory of 335 features and states in `INVENTORY.md`. The screenshots, over 350 MB, are not committed; open a page in a browser to see it. The values the build needs (the colours, the nine save states, the status forms, the book colours and the sizes) are also written here and in DESIGN.md. The mockups are a reference, not the contract: where they and DESIGN.md differ, DESIGN.md wins.

## 1. What changes

Instrument redraws every feature Scríobh has today. Nothing is left out because the new design is quieter.

- **The writing page carries almost nothing at rest:** the page, a rail of chapter marks and one dot that means saved. Everything else waits at an edge: the top bar, the right drawer, the margin beside a line, and a pill on a selection.
- **Away from the page, the app is a set of plain section pages** in the same paper and ink: Arrange, Characters & places, Research, Review and Finish. Library, Studio, Settings and Admin sit outside a book.
- **No op changes are needed for the restyle.** The few new things that need an op are listed in section 4.
- **Editor mode** is a second rendering of the same data, designed now and built last (section 5). The Instrument build must keep the seam it needs.

## 2. Where things live

The table in DESIGN.md ("Where things live") is the contract. In short:

- the page;
- the rail;
- the saved dot;
- the top bar, hidden while writing;
- one notice line above the page;
- the drawer, with five words: Characters & places, Notes, Comments, History and Details, plus Partner when the writing partner is on;
- the margin;
- the pill on a selection;
- sheets;
- the book menu;
- the phone's strip and keyboard dock.

Focus mode as a separate mode goes away, because the page at rest is focus.

## 3. The screens, by family

| Family | Screens drawn | What changes most |
|---|---|---|
| 1 · Writing page | 39 | The toolbar, tab strip, tree column and status bar leave the page. All nine save states and every notice line are drawn. The phone gets the strip and the keyboard dock. |
| 2 · Drawer, palette, partner | 35 | Nine inspector tabs become five words. Other wordings, Put aside and the Lab's checks move to a Revising sheet; the Lab gets a full-width screen. The partner is not shown when it is off. |
| 3 · Library, import, entry | 36 | The shelf, with the book you were in face out. Import is one chooser and a two-column review. One quiet layout covers sign-in, errors, unlock and the desktop pages. |
| 4 · Arrange | 16 | Cards on a table (pick up, landing line, pile, flip), a List that keeps its working counts, Board, and the braid: the book in story order and in told order. |
| 5 · Characters & research | 38 | A gallery of the cast. An entry reads as a page (formatted text, relations, chapters, timeline) with Edit. Canons and their sharing get their own pages. |
| 6 · Review, share, Git | 28 | Comments across the book with filters, the reading copy with its keys, share links, the reader's own page, Git as Status, Remotes, Release and Publish, and webhooks. |
| 7 · Finish | 24 | Make a manuscript splits into format, contents and options, with a real Shunn page preview. Cover, Editions, Export, Kindle and Website become their own words. |
| 8 · Goals, settings, admin | 32 | Goals and Studio hold the numbers. Words added count; net words appear once, quietly, in Data. Settings and Admin get side lists, and secrets stay write-only. |
| 9 · Editor mode | 7 | Binder and cast on the left, every mark in the margin with letter keys, tracked suggestions, changes and editions on the page. |

## 4. Decisions (made by the owner, 2026-12-14)

Each changes behaviour or adds something. The FEATURES.md row for each is in section BM.

**On the page**

1. `Esc` shows the edges, and `⌥⇧F` hides even the rail and the dot. The Focus button goes. *Changed by the owner on 2026-12-16, after trying it:* the bar was too hard to find, needing the pointer held at the very top. The bar is now in when a chapter opens and goes on the first keystroke; a pointer move, the bar's band at the top, `Esc` or Tab bring it back, and the edge hint goes.
2. **One count**, in the top bar, with a menu for the book and today. The tree's per-row counts, the status bar's counts, the header count and the library's goal bar go.
3. **The Revising sheet** holds other wordings, Put aside and the checks. The Lab becomes a full-width screen of the same checks. Trying wordings side by side, measured by the checks, is accepted and comes after the checks screen.
4. **The jump-to-chapter dialog goes.** The rail, the palette and `⌘O` cover it.

**Arrange**

5. **The braid, card drag, piles and flip** are new. Order still goes through `doc.move` and `timeline.order.set`, and the braid's events are the Canon's timeline events, so no new entity kind is needed.
6. **Choosing several cards at once** is new.
7. **Labels on chapters** are new: a label field on a chapter, its op, and the chips on cards.

**Characters, review and finish**

8. **An entry opens read-first, with Edit.** Today it opens straight into the form.
9. **A share link's reader can suggest a change.** Today they can only comment. Share routes are not registry ops (a caller there is a link, not a person; see `internal/server/share.go`), so this is a new endpoint in the share table beside the comment one, behind the same guard, not an auth rule on `suggestion.create` (settled 2026-12-15, section 7).
10. **Make a manuscript** shows two Shunn pages side by side and a print spread. Cover, Kindle and Export leave the Compile page for their own words.

**Settings and themes**

11. **Book details** is new: today no screen edits a book's title, subtitle, kind or colour after it is made. It uses `project.update`, which gains the kind (`make skill`).
12. **High contrast is added.** The docs promise six themes; the code has five. It must pass `check-contrast.py` at the stricter level.
13. **Newsreader's italic ships** (the OFL italic cut, about 60 KB, self-hosted) instead of a slanted roman.
14. **Settings gets Account and Admin gets Backups.** Both pages exist and had no word in the side list.
15. **One word for turning down a suggestion: Dismiss**, and `⌥⇧E` switches editor mode. The plan said Refuse; on 2026-12-14 the owner chose Dismiss instead ("refuse is a strong word"), the word a Lab mark already uses.
16. **Canon in the code too.** Done on 2026-12-14 (FEATURES.md F-1353; OPEN-QUESTIONS.md, "The Canon rename").

## 5. Editor mode, designed now and built later

Editor mode suits the editing and review passes:

- a binder of full titles on the left, and the chapter's cast with summaries and relations, opening in place to the full entry;
- every mark in the margin at once, with "Show in the margin" to hide a kind;
- suggestions as tracked changes with Accept and Dismiss, change bars since a version, and an edition compared on the page.

It is switched by **Write · Edit** in the top bar, remembered per person per book, and by `⌥⇧E`. The page column, the type and the place in the text do not move when it switches. It keeps the one moss accent; kinds of marks are told apart by form (line style, a letter key, position), never by new colours.

**The seam the Instrument build must keep:**

1. **One margin anchor model.** Every mark is an anchor in the text with a note drawn from one server fragment. Writing mode opens one note on demand. Editor mode lays them all out with a small layout script (about 70 lines) added on top, not replacing anything.
2. **One tree partial, two renderings:** the rail and the binder.
3. **One entry fragment**, used by the drawer, the cast panel and the entry page.
4. **Every route and op stays** behind comments, suggestions, versions and compare, the Lab, the entity scan and edition diffs, even where writing mode hides their screens. Nothing on the "goes" list in section 6 may be one of these.
5. **The mode is a class on the body** (`mode-edit`), stored as a per-person, per-book preference through `prefs.set`. The server renders the same HTML for both. The new pref key changes an op's description, so it needs `make skill`.

Edit's CSS is estimated at about 6.3 KB gzip and its script at 1.5 KB. Both load only when the mode is on, outside the writing page's budget; `TestCSSBudgetPerPage` gets its own line for them. As built (I6), the two sheets are 5,038 B gzip together and the scripts are 4,071 B (`js/edit.js`) and 17,690 B (`js/edit-marks.js`), with 2,004 B for the loader and the switch in `js/mode.js`; the estimate was for the switch and the left side alone.

## 6. Landing it on the code

The build is a restyle with a few moves, not a rewrite. The op registry, routes, data and the four surfaces (HTML, REST, CLI, MCP) do not change, apart from the ops named in section 4. Each phase ships on its own, passes the AGENTS.md checks (390 px, the keyboard alone, a reload with the network cut, the desktop smoke test, contrast, CSP), and is judged from real-browser screenshots against the mockups.

| Phase | What | Risk |
|---|---|---|
| I0 · The contract | DESIGN.md rewritten for Instrument; FEATURES.md section BM; this plan; the Canon rename (done). | Low |
| I1 · Tokens and frame | Instrument's colours and components become the stylesheet's tokens and a shared section sheet, with the contrast fixes in DESIGN.md ("Colour"). The bar outside a book, the top bar and side lists on every section page. The kit's other parts (facts lists, folds, the shown-once panel, portrait sizes, two more book colours, a horizontal landing line, the saved dot scoped to the writing page) land with the first screen that uses each one, in I2 to I5, so no sheet carries rules no page uses (changed 2026-12-15). **Built.** | Low: looks only |
| I2 · The writing page | First the 1024 and 1152 px widths, which the mockups skip (section 7). Then the rail, the dot, the edge bar, the notice line, the pill, margin placement, and the phone's strip and dock. Every one of the nine save states and the lock must still say what is happening. | **High**: invariant 8 and trust in saving |
| I3 · The drawer and sheets | Five words, the Revising sheet, the Lab screen, the palette's groups, the partner's place. | Medium |
| I4 · Section pages | Library, Characters & places, Research, Review, Finish, Goals, Settings, Admin and the entry pages, family by family. Mostly template and CSS; each family is estimated at one section sheet of 4 to 6 KB gzip, replacing several of today's per-page sheets. | Low, but large |
| I5 · What is new | Card drag, pile and flip; the braid; choosing several; labels on chapters; Book details; the share-page suggest; High contrast; the italic. Each is its own card, with an op where one is needed. | Medium |
| I6 · Editor mode | The binder rendering, the cast panel, the margin layout script, tracked-change marks, and the Write · Edit switch. | Medium |

**Budgets** ([ARCHITECTURE.md](../ARCHITECTURE.md)), measured on 2026-12-14:

| Budget | Limit (gzip) | Today | After I2 (estimate) |
|---|---|---|---|
| Shell JS | 40,960 bytes | 35,086 | about +1.5 KB: the edges, the pill and the notice line, with the selection bar and the Revise menu merged into the pill taking some back |
| Writing page CSS on load | 26,500 bytes | 26,461 | about −2 KB: the toolbar, tab strip, status bar and sidebar rules leave. The 39 bytes left today mean I2 must remove before it adds. |

The cards, braid and editor-mode scripts load only on their own screens and do not touch the shell budget. The braid and the cards are estimated at about 3 KB each.

**What goes** (none of it is needed by editor mode):

- the formatting toolbar on the page at rest;
- the project's tab strip on the writing page, which becomes the top bar, including the More menu that keeps it from clipping (F-1352);
- the status bar's counters;
- the Focus button and `focus.js`;
- the nine-tab inspector strip;
- the corkboard's "Show" menu;
- the jump dialog.

**What stays even if hidden** is section 5, point 4.

The sidebar has started open on every chapter since 2026-11-30. In Instrument the page carries nothing at rest, so the drawer is closed until it is asked for. Scripts that assume today's open sidebar change with I3.

### How I2 lands (settled 2026-12-15, before its code)

- **Room first.** The writing page had 9 bytes of its 26,500-byte CSS budget left after I1. Rules in `app.css` that only other pages use (Settings and its theme picker, the library's tiles) move to `frame.css`, which every page but the writing page loads; bare pages load it too. That frees about 2.5 KB without raising the budget. Menus and the opened rail are not lazy-loaded, because a first selection would restyle the page while the writer types. The pill is the exception (changed 2026-12-15): it is a fixed layer placed from its own adopted sheet, as the selection bar is today, so its rules cannot reflow the column and need not sit in the page's budget.
- **A safety net before any change.** Each of the nine save states and the lock gets an end-to-end step on today's page, keyed on the words it says, so the same steps hold after the restyle.
- **The column never moves.** A notice line takes space reserved for it rather than pushing the page down (DESIGN.md wins over the family's notes here). A reflow step records the first paragraph and the caret, brings each edge, notice, dot state, the rail and the pill in and out, and checks nothing moved.
- **Hidden is not gone.** The edge bar fades by opacity and stays in the tab order (`:focus-within` brings it in), never `display: none`, `visibility` or `inert`. A tablet with a coarse pointer gets a way in without hover: a tap on the dot, as on the phone.
- **The drawer is still the inspector.** It starts closed from I2, because the page carries nothing at rest and the margin needs about 1260 px. It opens with its button in the edge bar, as a fixed layer over the page: below about 1340 px it covers the right of the column rather than pushing it, since the column never moves.
- **Esc.** On the page or in the bars it shows or hides the edges, taken before the editor's own Esc. Whatever is open over the text keeps its Esc first: menus, dialogs, the rail, the sidebar, the selection's bar, a rename, the `[[` list and the link's card, a name's card, the wording cycler, the right-click menu and the partner's proposal.
- **Touch from 1024 px.** A tablet has no top edge to point at: a tap on the dot brings the bar in or out, and the dot stays in focus mode as the way back. `⌘\` keeps opening the manuscript (now the opened rail) until I3 gives that key to the drawer.
- **A mouse in focus mode (settled 2026-12-15).** With the dot hidden, Leave focus takes the dot's slot in the bar, so the top edge or Tab brings a way out, and the tabs stay whole at 1024 px. Save trouble still reaches the writer as a notice; e2e-saves checks offline, a server error, too large and a conflict in focus mode.
- **Today's tabs and words.** The edge bar carries the same tabs as the section pages (one partial); every bar switches to the six section words together in I4. Words such as "Take over" stay until F-1362 (I3 and I4).
- **Every link stays reachable.** Each destination in today's tab strip and `project-more` is reachable from the writing page once the strip leaves, with its role gate.
- **The pill (settled 2026-12-15, before its code).** It grows out of today's selection bar (`js/selbar.js`, fetched at the first finished selection): the same rules of when it shows and hides, never taking focus, placed by an adopted sheet. On a finished selection it holds Bold, Italic, Link, Look up, Comment, Grey out, Another wording, Put aside, Revising… and, when the partner is on, Ask…. A reader or a reviewer gets Look up: the writing page has no Comments tab for them (a reviewer comments from the review page), and until now the bar was for editors only. Until I3 brings the Revising sheet, Revising… opens today's Revise menu under the pill, which also holds "Split the chapter here". Each item runs the path its chord runs, and every item has a chord, so the keyboard never needs the pill. Add to Canon leaves the bar for `⌥⇧C`, the right-click menu and the Canon panel's New entry. From 1024 px the format bar stays an edge (it comes in with the top bar), so strike, headings, lists, quote, code, image, the scene break, undo and Source keep their buttons; the phone's formatting bar is replaced by the docked pill with F-260. The pill sits above the selection (below it when there is no room). It stays there when the margin comes: its ten items run about 670 px across, which no margin holds, and the margin's notes stack clear of it instead. A coarse pointer keeps the native selection handles and gets the docked pill with F-260. The pill uses DESIGN's words (Grey out, Another wording, Put aside); the Revise menu and the drawer's tabs take them with the Revising sheet in I3.
- **The margin (settled 2026-12-15, before its code).** One placer, `S.margin(node, anchor)` in its own `js/margin.js` (the glue had no room; `js/alts.js` fetches it once the page is up), places every margin note through one adopted sheet: the writing page has 19 bytes of CSS left, so the margin adds no rules, and the placer pays for itself by replacing the placing code in each caller. Where there is room beside the column (at least 64 px from it and 284 px wide, after the open drawer if there is one: from about 1260 px with the drawer shut), a note sits beside its line, 284 px wide at most. Where there is not, it falls under its paragraph: an overlay on the next lines, never in the flow, so no text moves (invariant 8); with no room below the paragraph it goes above it. A note never runs off the window: beside the line it moves up until its foot fits. A second note stacks under the first when they would meet, so the pill and the cycler never cover each other. I2 moves the name card, the link card and the wording cycler onto it, and treats the pill as a note to keep clear of. The partner's answer keeps its own wide card at the foot of the page until I3: a diff does not fit in 284 px, and I3 redraws the partner. A comment and its reply beside their line also come with I3's Review tab, because comments live in the drawer today and the writing page draws them for editors only. The completion list for `[[` and the Revise menu stay at the caret, since they are menus, not notes.
- **The phone (settled 2026-12-15, before its code).** It lands in three slices, each green before the next: the strip and the marks, then the dock, then the notes and sheets. (Slice 1 also took the drawer's sheet down to every width below 1024 px: a test that measured mid-slide had hidden that the 640 to 767 px side panel covered the text. Its first full run also found that a long book's marks widened a phone's page; both are covered now.) The dock, the docked pill and the notice line then landed together in one change (the notice sits on the formatting bar with the keyboard down too: at the top, the a11y walk found a notice with buttons covering the title and Leave focus, and the page cannot scroll the title out from under it), and `focus.js` stays: it is focus mode itself (see F-066).
  - **What switches it.** The phone layout is today's narrow layout, below 1024 px, whatever the pointer. A narrow desktop window or 200% zoom gets it too, so the strip also comes on `Esc` and by Tab, as the bar does from 1024 px. The dock follows the pointer, not the width: a coarse pointer gets it at any width (a tablet at 1024 px and up included), a fine pointer never does.
  - **Bytes first.** Each slice deletes what it replaces on the writing page before it adds anything, and the figure is printed before and after: the phone's top bar rules, the bottom tab bar on the writing page, and with the strip the phone rules of `focus.js` (the way out of focus mode on a phone is a tap on the dot, as on a tablet; focus mode below 1024 px is then the page at rest with the marks hidden, as it is from 1024 px).
  - **Where today's phone controls go.** The menu button (the manuscript) → Chapters on the strip, a bottom sheet with its filter. The chapter's name → the marks' current title. The AI chip → More (Writing partner). History → More. The sidebar button → Notes, which opens the drawer as a sheet on the word last used (Details until I3 brings Notes). "Saved" → the dot, and the strip's count line ("238 words in this chapter · Saved 19:42"). The account → More. The bottom tab bar's places (Library and the book's sections) → More. Cast opens the drawer's Canon tab as a sheet; Find opens the palette.
  - **The dock.** With the keyboard up on a coarse pointer, the formatting bar is the dock: one row that scrolls sideways, 44 px targets, Undo and Redo first, then B and I, then the rest of today's formatting. With a selection the pill docks in the same place, at the same height, so nothing moves: Undo, Redo, B, I, Another wording, Grey out, Put aside, Comment, Look up, Revising… (the mockup's `keys`). So `selbar.js` gains a docked mode, and e2e-selbar's "not offered on a phone" step becomes "docked on a phone".
  - **The notice line on a phone** is not in the flow, whatever the mockup's note says, because a notice that comes while the writer types would move the text (invariant 8). With the keyboard down it overlays the marks at the top edge, and the marks give way while it shows. With the keyboard up it sits just above the dock, as an overlay (today's `--kb` rule), because on iOS a fixed element at the top scrolls out of view while the keyboard is up, which is when a save notice comes.
  - **Tests first.** A kit helper opens the strip and its Chapters sheet. The scripts that enter by today's phone controls move to it; the list is printed by `grep -lE 'tree-toggle|\.tabbar|focus-more' scripts/e2e-*.mjs` before slice 1 starts.
- **One integration branch.** Slices land on `instrument-i2` and reach main only when the page is whole and the save-state steps pass.

## 7. Risks

- **I3, the drawer and sheets (settled 2026-12-15, before its code).** The mockups are `wireframes/instrument-plan/mockups/2-write-drawer/` and its NOTES.md. It lands as four parts built side by side, each green on its own, then merged and run whole:
  - **A · The drawer's five words.** Characters & places · Notes · Comments · History · Details, and Partner when the partner is on, at 12 px sans, sentence case, no counts. Characters & places is today's Canon and In this scene as one word: `scene.js` folds into `lookup.js` (a scene head over the search) and its point-of-view and place picker becomes a small sheet (`scene-link.html`). Notes takes the synopsis from Details, with the chapter's notes, quick notes and the scratchpad. Details is last. Panel names stay as the scripts know them (`canon`, `comments`, `versions`, `details`, `ai`, and a new `notes`); `scene` opens `canon`, and `alts`, `stash` and `lab` open the Revising sheet on their word. The kit's shown-once panel and its portrait sizes land here.
  - **B · The Revising sheet and the Lab.** One sheet with three words, Other wordings · Put aside · Checks, holding today's `altpanel.js`, `stash.js` and `lab.js` panels moved out of the drawer, opened by a `revising.js` shell (`S.revising.open(word)`) from the pill's Revising…, the palette and a wording's margin note. The Lab becomes a full-width screen of today's checks (`lab.html`), reached from Checks › Open the Lab, with the same scripts and ops. Then the wordings proposal (`lab-wordings-proposal.html`, accepted as decision 3): one sentence in each wording, each measured by the same local checks, from a wording's Try side by side.
  - **C · The palette and the shortcuts window.** The palette groups its commands (Chapters, Write, Revise, Look up, and Partner when it is on) and finds Canon entries and chapters as well as commands. `⌘O` is the one list of chapters and books; the jump dialog and `jump.js` go. The shortcuts window's tabs become Everywhere · Writing · Revising · Arrange · Characters & places · Reading, with an Edges group for `Esc`, `⌥⇧F` and the dot. `⌘\` keeps the rail (settled in I2), not the drawer as the mockups' notes have it.
  - **D · History's compare on the page.** The drawer cannot hold a chapter, so Compare hands the page a read-only comparison: changes underlined and struck in the text, a notice line saying it is read only, Back to my text (and `Esc`) as the way out; the drawer holds Read it / Changes by word / By paragraph and Go back to this version.
  - **Budgets.** The writing page's CSS stays under 26,500 B: each part takes out the rules of what it replaces before it adds, and a screen of its own (the Lab, the proposal) or a lazily loaded sheet (Revising) brings its own stylesheet. No part adds an op; if the Lab or the proposal needs a route, it gets one with its auth declared and `make skill`.
- **I4, the section pages (settled 2026-12-15, before its code).** The mockups are families 3 to 8 in `wireframes/instrument-plan/mockups/`, each with its NOTES.md. It lands as a shared base, then the six families side by side, each green on its own, then merged and run whole:
  - **The base, first.** The book's bar becomes the six section words, Write · Arrange · Characters & places · Research · Review · Finish (one partial, `partials/ptabs.html`, on every page of a book, the writing page's edge bar included). Arrange is current on Outline, Cards, Board and Timeline; Characters & places on the Canon and its entries; Review on comments across the book, sharing and Git; Finish on Compile and what it makes, for owners and editors only. Goals, Search, Search by meaning, the Writing partner, Import and Webhooks move to the book menu (▾) beside the book's name, as section 2 of the plan has it; Book details joins it in I5. The kit's shared parts go into `frame.css` once, for every family to use: buttons, fields, rows, tables and tags (DESIGN.md wins where the kit differs), the caps line above a page's title, facts lists, folds, and two more book colours.
  - **Then the families, side by side, each touching its own templates and bringing one section sheet** (4 to 6 KB gzip) that replaces the per-page sheets it makes redundant: 3 · Library, import, the entry pages and the desktop pages; 4 · Arrange restyled (Cards, List, Board; the new behaviours wait for I5); 5 · Characters & places and Research, with an entry opening read-first and Edit (decision 8); 6 · Review, share, Git and webhooks; 7 · Finish (Make a manuscript, Cover, Editions, Export, Kindle, Website as their own words, decision 10); 8 · Goals, Studio, Settings (with Account) and Admin (with Backups, decision 14).
  - **Rules for every family.** No op changes unless the family's NOTES names one; a route a family adds declares its auth and is covered by the sweep. Every page still works at 390 px, by keyboard, offline after a reload, and in both themes; contrast and CSP checks pass. Where a mockup draws something with no data behind it, it is left out and said so on the card.
- **I5, what is new (settled 2026-12-15, before its code).** The mockups are family 4 (cards, board, list, the braid), family 6 (`reader*.html`) and family 8 (`book-details.html`, the theme picker). Two streams run side by side, never more, on the integration branch `instrument-i5`:
  - **Arrange, one stream, in this order**, because every part shares `arrange.css` and the card scripts: labels on chapters (F-1367), then the cards (F-091, F-1405) with the kit's horizontal landing line, choosing several (F-1366), the board's drag and phone status row (F-1406), the list's row words and chips (F-1408), and last the braid (F-093, F-1407), which reuses the cards' drag and landing line. A chapter's label is one short text, set through `doc.update` (a new field, so `make skill`) from the drawer's Details and from the cards' selection bar; the chips are the book's labels in use, told apart by their words, not by colour. Label management (renaming or removing one label across the book) is not drawn and is not built. The label column comes in a migration in the documents' range and is carried wherever a chapter's fields go today: export, backup and restore, duplicate, import and the mirror. Order still goes through `doc.move` and `timeline.order.set`; no new entity kind.
  - **Everything else, the second stream:**
    - *Dismiss.* Turning down a suggestion says Dismiss everywhere it says Reject today (the review queue, the reading margin, the hints, an import's tracked changes). The op keeps its name, `suggestion.reject`. Git's "Refused", the Canon's "Refuse the move" and a model's refusal mean something else and stay.
    - *Book details* (F-023), a word in the book menu for owners: title, subtitle, author, kind and colour (Heather and Peat included) through `project.update`, which gains the kind. The passphrase row links to today's lock page. Delete stays where it is today.
    - *A reader's suggestion* (F-243): `POST /s/{token}/api/suggestions`, a row in `shareEndpoints` behind `shareHandler`, allowed when the link allows comments (no new link permission), counted against the same per-link limit and hourly meter as a reader's comments, and covered by the share sweep in `share_test.go`. The suggestion records the link and the reader's name as a comment from a link does (a migration in the review range if the table needs it), shows in Review with "(from a link)", and is accepted or dismissed like any other. The reader sees their own sent suggestion; Withdraw is built only if a reader's comments can already be withdrawn.
    - *High contrast* (F-291), one theme in both rows of the picker, so six themes: Paper, Sepia, Ink, Slate, Moss and High contrast, light and dark. `check-contrast.py` holds it to 7:1 for body and secondary text.
    - *The italic* (F-1368): Newsreader's OFL italic, subset with the same axes and character ranges as the roman, self-hosted beside it, in the service worker's list for offline.
  - **Bytes.** Every sheet together was 98,203 of the 96 KB sprawl cap after I4, and the new screens need roughly 6 KB more (the cards and the braid most of it). Dead rules are cut first. The owner raised the cap to 104 KB on 2026-12-16 (ARCHITECTURE.md, budgets). Each page's own limit stays: High contrast and the other named themes may move out of the sheet every page loads into one linked only when a named theme is in use, which gives the tightest pages (the Canon entry, the writing page) room. The italic's `@font-face` line is counted in the writing page's 26,500.
- **I6, editor mode (settled 2026-12-16, before its code).** The mockups are `wireframes/instrument-plan/mockups/9-editor-mode/` and its NOTES.md; section 5 is the contract, and where NOTES.md differs, section 5 and this bullet win. Two helpers side by side, never more, on `instrument-i6` (branched from `instrument-i5`), each running its tests on two cores at most:
  - **A · The switch and the left side.** Write · Edit at the start of the top bar's right-hand group, `⌥⇧E` (claimed in `internal/shortcuts/registry.go`) and "Switch to Edit view" in the palette. The mode is the body class `mode-edit`, stored per person per book through `prefs.set` under `view.mode.<projectID>` (`write|edit`; `make skill`), drawn by the server from the preference, so nothing of the book is kept in the browser (no `localStorage` mirror). In Edit the top bar stays in. The left side is one 396 px column, the binder (the rail's list rendered as whole rows: full title, status mark, words; one partial, two renderings) over the chapter's cast (the scene head, then an entry per name in the chapter from the one entry fragment, compact, opening in place to its fields through `entity.field.set`). From 761 to 1279 px and on a phone, the binder and the cast are the phone's sheets. The page column, the type, every line break, the caret and the scroll do not move across the switch; a test measures it. Edit applies to the chapter page only (Arrange › List in Edit is not drawn and is not built).
  - **B · The margin of every mark.** One layout script (`js/edit-marks.js`) on top of I2's `S.margin`, placing every mark's note beside its line at 1280 px and up and below that as an overlay under its paragraph (the one open note only, placed by `S.margin`, never in the text's flow), one note open at a time; the key letters and numbers drawn with `::after` so they take no width; "Show in the margin" with a count per kind and hiding a kind without moving the text; suggestions as tracked changes with Accept and **Dismiss** (decision 15, not Refuse); change bars since a version with Compare and Go back; an edition compared on the page with a double bar and Suggest this change. Kinds are told apart by form, never by a new colour. No new op or route: every mark comes from an op the page already calls.
  - **Files and bytes.** A owns `css/edit.css`, `js/edit.js` and the loader that fetches Edit's files only when `mode-edit` is set; B owns `css/edit-marks.css` and `js/edit-marks.js`, which the loader also fetches. The writing page's 26,500 B and the shell's 40,960 B do not grow; Edit's files have their own lines in `TestCSSBudgetPerPage` and `lazyJS`. Every sheet together must stay under the 104 KB cap: Edit's CSS has about 5.5 KB of room, below the mockup's 6.3 KB, so it reuses the kit and I2's rules rather than copying `family.css`.
- **Trust in the writing page.** Hiding chrome must never hide a failure. The dot's forms and the notice line are drawn for all nine save states and the lock. I2 does not ship until each one has an e2e step that sees the words.
- **Discoverability.** Hover edges have no phone equivalent, and a new person may not find the drawer. The answers are the bar being in when a chapter opens and on any pointer move (2026-12-16), `Esc`, the phone strip, a one-time key hint, and the palette listing everything. Try I2 on someone who has never used the app.
- **The margin on narrow windows and at 125% zoom is not drawn.** A centred column of about 566 px with a 284 px note 64 px beside it needs a window of about 1260 px; today's column, about 670 px, needs about 1310 px (measured in I2), and the prose defaults (Q1) decide which. Below that (125% zoom on a 1440 px screen is 1152 CSS px, and any tablet), notes fall under their paragraph as on the phone. I2 draws and tests 1024 and 1152 px before it ships, with long notes near a chapter's end and notes inside greyed-out text on the bench's long chapter.
- **The size of I4.** About 150 templates are touched, mostly a little. Family by family keeps every release whole.
- **The mockups are static.** Typing, hover and live updates are described, not shown. Some figures in them were written for the mockups and are not data.
