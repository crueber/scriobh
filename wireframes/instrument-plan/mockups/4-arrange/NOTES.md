# Arrange: Cards · List · Board · Braid

Sixteen screens in Instrument's language, all in this folder, all linking `../../kit/instrument.css` and `family.css`. Shots are in `wireframes/instrument-plan/shots/4-arrange/` (light, dark, desktop 1440, phone 390; no horizontal overflow, no outbound requests). The seed's word counts are small, so List uses figures that add up to the top bar's 71,240 (Part One 59,540, Part Two 11,684, front and back matter 16).

**Ordering persists through the existing ops.** Moving a card, a row or a scene on the lived/told lines calls the existing `doc.move` (the move the Alt+arrows, Earlier/Later buttons and Move to… use today). A status change is `doc.update`. Moving an event in "as the book tells it" is the existing `timeline.order.set` (and `timeline.order.set` with reset for "Go back to the order the scenes give"). Dropping a scene on the lived line sets its story date through `doc.update`; an event's date is `timeline.event.update`. Nothing here writes a second way, so REST, CLI and MCP stay the same surface and `make skill` is not needed unless "labels" (below) is accepted.

## 1. The screens

| File | What it shows | INVENTORY IDs and routes | Today's shot | Change |
|---|---|---|---|---|
| `cards.html` | The table at rest: front matter, Part One spread, Part Two squared into a pile, back matter. Status filter (was the "Show" dropdown) and label chips, Choose several, Square up, part Earlier/Later. | F-091 `/p/{slug}/cards` | 09-arrange-cards, 132-arrange-cards-phone | restyled; pile **new**; label chips **new** |
| `cards-held.html` | A card in the hand, the landing line in a widened gap, the empty place it came from, a card turned to its first line, the pile, "The book now reads". Below: the keyboard path in four small steps and the line read aloud. | F-091 pick up and drop, flip, pile | none (no drag today) | **new** (card drag, pile, flip, Space pick-up); keyboard fallback restyled |
| `cards-selected.html` | Several cards chosen (box at the foot of each card), the selection bar at the top edge with Set status, Move to part, Add a label, Clear. Phone: Set status as a sheet. | F-091 | 142-arrange-cards-selected (one card only) | **new** (several at once) |
| `cards-actions.html` | One card chosen with its words hanging below (Edit synopsis, Earlier, Later, Move to…, Open the chapter), the Move to menu, synopsis edited in place with Save/Cancel/⌘↵/Esc, and the Keep mine / Use theirs conflict. Phone: Move to as a bottom sheet. | F-091, F-044 | 142-arrange-cards-selected | restyled |
| `cards-filter.html` | Status filter on: "Showing 3 of 8 cards, status Draft. Clear the filter to reorder cards.", no grips, and the "No card has the status Done" empty result. | F-091 status filter | 09-arrange-cards | restyled |
| `list.html` | The outline: order switch (Manuscript order, Story timeline, Point of view), Columns, project total with progress and status mix, front matter, part rows with roll-ups, chapters with number, synopsis, status, words, target and progress, back matter, the Add form with its kinds, a row being dragged with its landing line. | F-090, F-043, F-040 drag, F-102, F-103 `/p/{slug}/outline` | 08-arrange-outline, 126 (dark), 131 (phone) | restyled; per-chapter counts kept here only |
| `list-edit.html` | Row states: status menu open; a focused row with its words (Edit, Earlier, Later, Outdent, Indent, Add scene / Add chapter, Move to…, Alt keys); synopsis and target edited in place; the Keep mine / Use theirs conflict. | F-044, F-040 | 141-arrange-outline-synopsis-edit | restyled |
| `list-orders.html` | Story timeline order with Columns open (story date, point of view, status, words), the "2 without a date come last / moving is only possible in manuscript order" note, and the Point of view groups. | F-102, F-103 | 139, 140 | restyled |
| `board.html` | One column per status; "Isak" held over Revise with a landing line, "What the Tables Say" focused with ← Outline, Revise →, Move to…; the empty-column line. Phone: one status at a time from a row of words, Move to as a sheet. | F-054 `/p/{slug}/board` | 10-arrange-board, 143 | restyled; drag **new** |
| `braid.html` | The braid: two lines (as lived, as told), threads, an event (hollow circle) and scene marks, the part brackets, the axis break, "The first day", a scene being dragged onto the lived line. Drawn / As a table, filter line, Check the timeline, New event. Phone: two vertical lines. | F-093 `/p/{slug}/timeline`, strip folded in | 11-arrange-timeline | **new** (signature); strip replaced |
| `braid-event.html` | One event's detail hung beside its mark (date, place, who, told in, Edit, Open in the Canon). Phone: a sheet. | F-093 event detail | 30-arrange-timeline-event-short, 28 | restyled, as a glance |
| `braid-edit.html` | The event form as a sheet: title, starts, ends, story label, place, who took part with roles and Add another, description, the scenes that tell it (Unlink, book, Show its scenes), Move to the trash. | `/timeline/events/{id}`, `timeline.event.*`, `timeline.scene.link` | 28-arrange-canon-timeline-event | restyled, as a sheet |
| `braid-new.html` | A new event as a sheet, pencilled at the place clicked on the line. | `/c/{slug}/timeline/events/new` | 29 | restyled; click-the-line **new** |
| `braid-check.html` | The check: marks on the braid numbered to match, findings as sentences with their links, errors first, then warnings, the headline, and the nothing-found text. | F-120 `/ui/projects/{id}/timeline/check` | 11-arrange-timeline | restyled; numbered marks **new** |
| `braid-table.html` | The same braid as a table: the "no story date" notice, When it happens / As the book tells it, Go back to the order the scenes give, filters (who or where, from, to, Show, Clear the filters, hints), count, table with Earlier/Later on events, Moving-is-off note when filtered. | F-093, F-121 | 11-arrange-timeline | restyled |
| `empty.html` | A new book on Cards, then List (with the Add form), Board and Braid. | empty states | none (empty text only today) | restyled |

12-arrange-project-root is not a screen: `/p/{slug}` lands on the writing page.

## 2. Decisions

- **Cards and Board are laid on the table (deeper fill); List and Braid are on paper.** Cards are things you pick up; List and Braid are things you read.
- **No counts on cards or board cards.** Today's "238 words of 800" and progress bars move to List, which is the working table (part roll-ups, project total, status mix). A board column shows how many cards it holds, not words.
- **"Show" becomes a row of words**: Every status · Idea · Outline · Draft · Revise · Done, beside label chips. Same `status` filter as today; the text "Clear the filter to reorder cards" is kept, and cards lose their grips while a filter is on.
- **A card's actions hang below it** (the hand), never over a neighbour, so a chosen card keeps the table readable. Earlier / Later / Move to… keep today's meaning; Alt+arrows stay.
- **A part is a pile you can square up or spread.** Its Earlier/Later (part) are quiet words at the head of the band. Front and back matter sit in "Before the parts" and "After the parts" (today "Outside the parts" twice).
- **Choosing several is Shift+Space and a box at the foot of the card**; the actions go to a bar at the top edge, above the cards (not over them). A pill would sit on the cards, so I used the edge.
- **List keeps every control**: row actions are words (Edit, Earlier, Later, Outdent, Indent, Add scene, Move to…) that show on hover or focus; the grip shows on focus; Alt keys are listed on the row. Status is a hairline form plus a word, as on the cards; clicking it opens the menu.
- **Board keeps Left/Right and Move to…**, and adds Space pick-up for parity with Cards. On the phone only one status shows, chosen from a row of words.
- **The braid's "off the page" events are the Canon's existing timeline events** (Isak leaves Skerrow, Wenna takes over the tide book, the causeway walk, the highest spring tide), so DESIGN's open data question has an answer: no new entity kind. The braid reads the book's dated scenes, scenes' links to events and the book's narrative order. A scene with no story date sits as "no day yet" and can be dragged onto the line.
- **The "Over story time" strip is folded into the lived axis.** Its per-year table and block counts are replaced by the table view; "List 1998" links become filtering by from/to.
- **The check keeps its real wording** (labels, sentences, explanations, links) and gains numbered marks on the braid. The kinds drawn are Before a birth, Two places at once and Told out of order; the other kinds read the same way.
- **The event form is a two-column sheet** (it is long today). Phone: it is a bottom sheet drawn in flow so the whole form shows.
- Plain words: "the Canon", "Characters & places", "Make a manuscript" never appear here. Chrome is roman; the one place an italic was kept today ("No synopsis yet") is roman and quiet.

## 3. Not drawn

- **Label management** (naming, colouring, removing a label) and where a label is set on a chapter: it would be a field in the writing drawer's Details. No document label field exists in the code today (I searched the templates and domain), so the chips are **new** and need a field and op. If the owner declines, remove the chips and "Add a label"; nothing else changes.
- **Events in the trash** (`Filter.Trash`, restore): a "Trash" word beside the table's filters; not drawn.
- **Date filters that fail** ("1998-4x" gives an `aria-invalid` field and the hint line): a field error under the input, as in the kit's `.f.bad`.
- **Live-update notices** while someone else edits a row: one-line notice at the top edge (kit `.notice`), not drawn.
- **The Canon's own timeline** (`/c/{slug}/timeline`) is a Characters & places screen; it uses the same braid-table and event sheet without scenes or the check's scene findings.
- **Reduced motion** for the held card's turn: no animation is drawn; the turn is static.

## 4. Kit requests

All of these live in `family.css` and are general enough to move into the kit:
- `.hland`: a horizontal landing line (rows, columns); the kit only has the vertical `.landing`.
- `.pick` and `.card.sel`: a choosing box and a chosen card.
- `.hand`: an action strip attached under one chosen card.
- `.selbar`: a bar at the top edge for actions on a selection.
- `.tools` and `.seg` as a filter row; `.sr-only`.
- `.sheet.tall` / `.sheet.flow`: a sheet that holds a long form, two columns on a computer and in flow on the phone.
- `.only-d` / `.only-p`.
- The card should not be fixed at 176 px; family.css lets it grow and clamps the synopsis to three lines.

## 5. Landing on the code

| Where | Change | Rough size |
|---|---|---|
| `web/templates/cards.html`, `partials/boards.html` (`cards-body`, `board-body`, `card`, `bcard`) | New band markup, pile, flip, pick box and hand; filter becomes a row of words; counts out. | about -60 / +120 lines |
| `web/static/css/boards.css` | Replaced by table, card, pile, landing and hand rules from `family.css`. | about +180 / -150 lines, +1.5 KB gzip |
| `web/static/js/boards.js` (21 KB) | Pointer drag, Space pick-up and arrows, landing line, pile open and close, flip, several chosen; keeps the Earlier/Later/Move to… calls. | about +250 lines, about +3 KB gzip; loaded on Arrange pages only, so the shell budget (about 35 of 40 KB) is not touched |
| `web/templates/outline.html`, `partials/outline.html` | Row grid, status menu, Columns menu, row words; summary and roll-ups as today. | about ±80 lines |
| `web/static/css/outline.css`, `web/static/js/outline.js`, `outsort.js` | Restyle; drag shows the landing line and a ghost row. | about ±150 lines; JS +40 lines |
| `web/templates/board.html` | Same card as Cards; phone status row. | about ±40 lines |
| `web/templates/project-timeline.html`, `partials/timeline-parts.html`, `web/static/js/timeline.js` (13.7 KB), `css/timeline.css` | Drawn view as one server-rendered inline SVG from the dated rows and narrative order; the table kept as "As a table" with the same filters and Move form; the strip's blocks go; the check panel gains numbered marks. | about +200 lines of Go/template for the SVG, JS +300 lines for drag on both lines and the keyboard path, +2.5 KB gzip, Arrange pages only |
| `web/templates/timeline-event.html` | Becomes a sheet fragment (`hx-get`, with the full page kept for no-script). | about ±60 lines |
| `docs/FEATURES.md`, `make skill` | Lines for drag, piles, several chosen, the braid; `make skill` only if the label op is accepted. | small |

The writing page's CSS budget (26.5 KB gzip) is untouched: nothing here loads on the writing page.
