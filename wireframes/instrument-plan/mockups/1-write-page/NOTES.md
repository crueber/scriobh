# Family 1: the writing page

Instrument's `write.html` and `write-chrome.html` redrawn for everything that lives on the page, the rail, the edge bar, the margin and the pill. The drawer, the palette, the shortcuts sheet, the Revising sheet, the Lab and the Writing partner are in `2-write-drawer/`; each is entered from here by a key hint, a pill item or an edge mark.

All files link `../../kit/instrument.css` and `family.css`. Chapter text is the seed's chapter 1; the book is *The Long Slack*; Ruth is the reader, Maeve is named once. There are 39 mockups against the 14 to 20 expected, because the checklist (W01 to W105) lists many separate states and the notice lines were grouped into two specimen files rather than drawn one by one. Light, dark and 390 px shots are in `shots/1-write-page/` (`<file>-desktop|phone-light|dark.png`). The three `phone-*.html` files wrap a real 390 px page (`phone/*.html`) in a frame, so the desktop shot shows the phone and the phone shot is the page itself. Each file carries a caption at the foot of the page that says what it shows.

## 1. The screens

"Today" is a file in `today/` (number only). W-numbers are INVENTORY section 3; F-numbers are section 1.

| File | What it shows | Covers | Today | Change |
|---|---|---|---|---|
| `rest.html` | At rest: page, rail with the current chapter named, one dot, two edge marks, who is in the scene, previous and next at the foot | W01 W07 W16 W98, F-060 F-040 F-043 F-049 F-116 F-401, `/p/{slug}/d/{id}` | 90, 124 | restyle |
| `edge.html` | Edge bar in; the count pressed and its menu (chapter, book, words added today, goal, sprint); "12 words selected" and the sprint time in the bar | W03 W04 W05 W06, F-075 F-151 F-152 F-1109 | 99, 121, 122 | move; counts menu is **new** |
| `menus.html` | The book menu (▾) and the account menu | W100, `project-more`, `#account` | 90 | move |
| `rail-open.html` | The rail opened to titles; add menu (opening it is by pointer, Tab or Esc, **not** `⌘\`, which now belongs to the drawer) | W08 W10 W104, F-040 F-042 F-043 F-260 | 118, 129 | move; opened rail **new** |
| `rail-row.html` | A row's menu | W09, F-040 F-280 | 119 | restyle |
| `rail-work.html` | Inline rename; a held row with a landing line; keyboard moves | W11 W12, F-040 F-280 | 90 | restyle |
| `rail-filter.html` | Filter by title; the trashed-chapter toast with Undo | W13 W14, F-026 | 118 | restyle |
| `pill.html` | A selection and its pill (partner off) | W44 W46, F-062 F-1306 F-1284 F-1320 F-431 | 99, 114 | move |
| `pill-ask.html` | The one pill with “Ask…”, bold pressed | W44 W45 W63 (entry only), F-654 | 99 | move |
| `pill-more.html` | The pill's More menu | W44 W46, F-1224 F-1257 F-1328 | 114 | move |
| `wording.html` | A wording cycling in the margin | W51 W52, F-401 F-402 | 100 | move |
| `wording-original.html` | A sentence at its original; the right-click menu | W48 W53, F-402 F-411 | 100, 114 | move |
| `wording-add.html` | The add-a-wording form, with its error line | W50, F-400 | 114 | move |
| `name.html` | A name's lookup card in the margin | W56, F-116 | 101 | move |
| `links.html` | Links to notes (found, missing) and the `[[` list | W58, F-047 | — | restyle |
| `blocks.html` | Italics, quote, scene break, private note, lists, code, picture, kept-as-source block | F-057 F-062 F-076 F-079 | 90 | restyle |
| `comment.html` | A comment's margin note | W60, F-704 F-1286 | 116, 117 | move |
| `comment-reply.html` | The thread, the reply box, and a new private comment | W59 W60, F-1280 F-1284 | 116 | move |
| `ghost.html` | A greyed-out sentence and paragraph; its card with Bring back | W55, F-420 F-421 | 108 | restyle |
| `suggestion.html` | A reader's suggestion on the page: strike, insert, margin note | F-704 (suggestions) | 117 | **new** on the writing page |
| `source.html` | The Source view (Markdown) | W87, F-061 | 106 | restyle |
| `reading.html` | The reading view with its comment margin, filters and keys | F-054 (margin only), F-704 | 117 | restyle (the screen belongs to Review) |
| `saves.html` | The nine save states: the dot, the words the bar says, the line above the page | W17–W23 W26 W32 | 123 | restyle; dot states **new** |
| `notices.html` | Every other line: local copy, echo, trash (chapter, book), recovered text, changed elsewhere (twice), write here again, long and too-long chapter, source fallback, reader, held editor, update ready, title error, a toast | W24 W25 W29 W30 W31 W33–W39 W41 W42 W43, F-069 F-245 F-275 F-594 | 123 | move |
| `locked.html` | Read only, another tab holds the chapter; “Write here instead” | W32 W33, F-069 | 123 | move |
| `failed.html` | Not saved, on the page | W22, F-069 | — | move |
| `conflict.html` | Conflict: Keep mine, Keep theirs, Compare | W26 W27 | — | move |
| `conflict-compare.html` | Compare, as a sheet with the difference marks | W28 | — | restyle |
| `reader.html` | A reader's page: no pill, quiet line, quiet dot | W35 W95, F-240 | — | restyle |
| `empty.html` | A new or empty chapter | F-043 | — | restyle |
| `empty-book.html` | A book with no chapters | W15 | — | restyle |
| `gate.html` | A locked book: an opaque cover (the page is hidden, as `gate.css` does today), passphrase | W40, F-958 | — | restyle |
| `sheets.html` | Link, armed question, in-page question, sprint length (15, 25, 45, other) | W49 W101 W102, F-1328 F-718 F-1148 F-1109 | — | restyle |
| `upload.html`, `upload-alt.html` | Dropping a file; progress, refusal, Retry; the alt-text step | W65 W66, F-113 | — | restyle |
| `keys.html` | The keyboard path: Esc, Tab into the bar, focus ring, key hints | F-164 (entry), `Esc` for edge chrome | — | **new** |
| `phone-rest.html` | 390 px at rest | W96, F-260 | 128 | move |
| `phone-strip.html` | Bottom strip up: Chapters, Cast, Notes, Find, More, and the one count | W96 | 129, 130 | **new** |
| `phone-keys.html` | A selection above the keyboard; undo and redo on the dock | W47, F-1226 | 99 | **new** |

The comment, wording, card, ghost and suggestion files also carry the phone form (the margin note becomes a note under its paragraph): look at their `*-phone-*.png`.

## 2. Decisions

- **The pill is three short rows, not one.** The kit's one-row pill cannot hold look, revise, comment, look up, put aside, ask and the twelve formatting marks (about 600 px) in the 200 px of margin below the rail. Rows: how it looks, what to do to the words (Another wording, Grey out, Comment), then Look up, Put aside, Ask… (only with the partner on) and More. Split chapter here, Add to Characters & places and Link are in More. It hangs below the rail's height; on a phone the same items are one scrolling row on the keyboard dock.
- **One count, in the bar, opening a menu.** The count button holds this chapter, the book, words added today (never net: cuts do not lower it), the goal and the sprint. Selected words show beside it. Greyed-out words are not in any figure.
- **The dot carries nine states** by form: solid accent (saved), ring (saving), dashed ring (offline), dashed ring in danger (signed out), ring in warning (paused), solid danger (not saved, too large, conflict), solid quiet ink (read only). The bar spells the word. Every trouble state also sets one line above the page, with the dot at that line's right end.
- **Notices.** `.notice.top` sits at the top edge; with the edge bar in it goes under the bar (`conflict.html`). The dot rises into it. The page's top padding is raised by one line so nothing is covered. On a phone the line is in flow above the rail.
- **Rail.** At rest it is the kit's marks. Opened (pointer onto the marks, Tab, or Esc) it becomes a panel of titles on the table colour: numbers for chapters, caps for parts, a “···” per row, a filter and a +. No counts, goals or totals in it. The row menu, the add menu, rename, drag with a landing line and the filter all live in that panel. This is the panel an editor mode would widen into the binder.
- **Margin items are asides placed in their paragraph** (as Instrument did), each with a `.notes` twin for the phone.
- **Words.** Grey out / Bring back (not Ghost / Revive), Another wording, Put aside, Look up, Characters & places, Write here instead (for Take over), Try again now. No Canon, Alternatives, Stash or Compile appears anywhere.
- **Comment tint.** A comment's words take a hairline; with the note open a pale wash of the accent. Never yellow.
- **Source** shows the stored Markdown in mono with the same label row; nothing else changes.
- **Dark** is the kit's, with no overrides. Warning and danger are only on the dot and the line.

## 3. Not drawn

| What | Why and where it would go |
|---|---|
| W02 typing (chrome gone) | The same as `rest.html` with the rail and the two marks faded and the dot left; nothing to draw. Alt+Shift+F hides even those (named in `keys.html`). |
| W90 focus mode, W99 Writing partner off | Focus mode is the page at rest (the Focus button is dropped). With the partner off nothing is drawn: no chip, no pill item; the one dim line is in the book menu (`menus.html`). |
| W105 next and previous chapter (Mod+Alt+Down, Mod+Alt+Up, and Alt+PageDown, Alt+PageUp) | Keys only; the links at the foot of `rest.html` are the same move. |
| W54 “a/an” fixed, W88 typewriter, W89 dimming | Behaviours or invisible; typewriter and dimming stay Settings (Settings family). |
| W57 two-entry name card | The same card as `name.html` with two stacked entries; not drawn separately. |
| W61 comment marks on/off | The switch is in the drawer's Comments word (2-write-drawer). |
| W62, W63 (Writing partner menu, preview sheet, proposal, W64 running), W84, W85, Lab marks in the text | Lab, Writing partner (including its margin note with Use this and Discard), Comments list and Revising are family 2 and are **not drawn here**; the caller should confirm family 2 draws the partner's margin note and the Lab's marks. Entry points here: the pill's “Ask…”, “Put aside” and “Revising…”, and “All wordings…” and “Open in the Lab” on a wording's margin note. |
| W67–W86, W91–W93 | Drawer, palette, shortcuts: family 2. |
| W97 tablet (768 to 1149 px) | The column stops at the drawer's edge; layout only, drawn with the drawer. |
| W102 delete a stash item, W101 resolve all / accept all | Armed question drawn once (`sheets.html`); the ones for Revising belong with that sheet. |
| Link dialog on a phone, row menu on a phone, add menu on a phone | The same sheet as the desktop one, rising from the bottom (kit's rule). `rail-open` at 390 px shows the list as a full-screen sheet. |
| Cover row at the top of the tree (F-1200) | Reached from Finish › Cover. |
| Focus button and menu (F-1332), Aa toggle (F-1316), switch to hide counts, “Document 3 of 12”, project total | Dropped, as decided. The Alt+Shift+F “hide even the rail and the dot” key is described in the keys caption only. |
| Account menu items beyond those drawn | Desktop identity appears only in the desktop build. |
| Typing `[[` inside a table or list; footnotes | Same markup as `links.html`; no new look. |
| Right-click on a greyed-out passage | Same menu as `wording-original.html` with Bring back first. |

## 4. Kit requests

All of these are in `family.css` now.

1. **Dot states**: `.dot.warn`, `.dot.off.bad`, `.dot.quiet`.
2. **Notice stacking**: `.notice.top.under` (below the edge bar; drawn in `conflict.html`), the dot held at the line's right end (`body.has-notice`), `.notice.warn`, `.notice .acts a.go`.
3. **A multi-row selection pill** (`.pill`), plus `.menu.aside-menu` for a menu hung beside it.
4. **An opened rail** (`.rail-panel`): list rows with marks, filter, held row, landing line.
5. **Focus ring** `.ring`: 2 px accent, 4 px offset. The kit has only `.in.focus`.
6. **Margin pieces**: a span-only `.note .np`, `.card-note`, `.ghostcard`, a title list (`.wl`), a composer (`.cf`).
7. **Page blocks**: `.wiki`, `blockquote`, lists, task list, code block, scene break, picture, kept-as-source block, `.src-page`, `.pn`.
8. **Count menu** (`.menu.count`) and bar extras (`.selw`, `.sprint`, `.sv`).
9. **Phone**: `.pstat` (the one count above the strip), `.osk` placeholder, `.kdock.up`, `.kdock .sep`.
10. **Specimen frames** (`.specs`, `.frame`, `.demos`) are mockup scaffolding, not for the product.

## 5. Landing on the code

- `web/templates/write.html` and `layout.html`: drop the top bar, status bar, format bar, tree column and inspector toggle from the chapter template; render once an `edge-top` bar, the dot, the rail and a notice line. About −350 lines, +120.
- `web/templates/partials/tree.html` becomes the rail marks plus an opened panel (same data, two renderings). About +60.
- `web/static/css/write.css` (26.5 KB gzip budget) loses the toolbar, tab bar, status bar and sidebar rules and gains `.pill`, `.rail-panel`, `.notice` stacking, the margin pieces and the dot states. Net about −2 KB gzip, so inside budget.
- JS (shell budget 40 KB gzip, about 35 KB used):
  - `edges.js`, about 60 lines (about 0.9 KB): pointer near an edge, `Esc`, hide on typing. New.
  - `selbar.js` and `revise.js` merge into one pill, about −1 KB.
  - `doc.js` `bar()` renders into the one notice line and sets the dot form: about +0.3 KB.
  - `alts.js`, `mentions.js`, `review.js`, `cwrite.js`: only where they place things (margin anchors). About 80 lines changed, no growth.
  - `tree.js`: the opened panel reuses its keyboard code. About +0.4 KB.
  - `phone.js`: the strip and dock, about +0.8 KB.
  - Net: about +1.5 KB gzip, so about 36.5 KB of 40.
- New or changed ops: none. The counts menu reads `today` and the goal from existing ops. The writing-page suggestion note uses `suggestion.accept` and `suggestion.reject`, which exist (the note says “Decline”). No `make skill`.

## New (not built today)

The rail's opening by hover, Tab or Esc, with `⌘\` now the drawer's (it toggled the tree today, W104); Esc for all edge chrome; the opened rail panel; the count menu (book total and today's added words in one place); the nine-state dot forms; the notice line stacked with the bar; suggestions on the writing page; the phone strip, its count line and the keyboard dock; the selection pill in three rows; “Bring back”, “Write here instead” and “Try again now” as wording; the account menu in the edge bar.
