# Family 5: Characters & places and Research

38 screens in `mockups/5-characters-research/`, shot light, dark, desktop and 390 px into `shots/5-characters-research/`. No horizontal overflow, no page errors, no outbound requests. Styles beyond the kit are in `family.css` (31 KB raw, 6 KB gzip, tokens only; the only colour names are the `--b1`..`--b6` book colours on portraits, tag dots and spines).

Today shots below are in `today/`. "none" means today has no shot of that state.

## 1. The screens

### Characters & places

| File | Shows | INVENTORY IDs and routes | Today shot | Change |
|---|---|---|---|---|
| `everyone-gallery.html` | Everyone as tiles on the table, kind filter, search, Tiles/List, keyboard focus on a tile | F-114, F-484 `/c/{slug}/entities`, `/p/{slug}/entities` | 19, 13 | new (gallery); portraits are colour plus initial |
| `everyone-list.html` | The same as a list, sorted by sort name | F-114, F-484 | 19, 13 | restyled |
| `everyone-add.html` | New entry sheet over the gallery (name, kind, Add and write another) | F-114 `#add` | 146 | restyled, now a sheet |
| `everyone-empty.html` | A Canon with nobody in it | F-114 | none | restyled |
| `entry.html` | An entry read first: portrait, other names, summary, body as formatted text, Appears in, On the timeline, side card (fields, relations, Manage) | F-115, F-116, F-117, F-118, F-483, F-479 `/c/{slug}/e/{id}` | 20, 14, 94 | restyled; read-first is **new**; timeline section is **new** (moved from the timeline page's who filter) |
| `entry-edit.html` | Editing: summary, other names with the clash message and merge link, body (Write/Preview), fields, relations with Add a relationship, name, sort name and colour | F-115, F-116, F-117, F-118 (display options), F-115 save | 20 | restyled |
| `entry-book-version.html` | This book's version: name, summary, fields with "the Canon says…", "show nothing", private notes | F-484 `/p/{slug}/e/{id}` | 14 | moved: a switch in the head of every entry |
| `entry-states.html` | Save conflict (Keep mine, Use theirs), merge arrival and old address, in the trash with Restore, reader's read-only line | F-484 conflict, F-115 trash, F-479 redirect note | none | restyled |
| `fields.html` | Custom fields by kind; one open to change (choices, Remove with the "also delete values" box) | F-479 `/c/{slug}/fields` | 22 | restyled |
| `fields-add.html` | Add a field as a sheet (kind, name, key, type) | F-479 | 22 | restyled, now a sheet |
| `entry-merge-pick.html` | Merge step one: pick the entry that stays | F-479 `/c/{slug}/e/{id}/merge` | 21 | restyled |
| `entry-merge-plan.html` | Merge step two: what will happen, fields that differ, summary and notes choices, Merge | F-479 | 21 | restyled |
| `changes.html` | Record of merges and splits | F-962 `/c/{slug}/changes` | 24 | restyled |
| `change.html` | One record: counts, what moved, entries merged away, names dropped | F-962 `/c/{slug}/changes/{cid}` | none | restyled |
| `timeline.html` | The Canon's timeline: strip over story time, Check timeline, filters, events in story order (stacks on the phone) | F-121, F-120 `/c/{slug}/timeline` | 27 | restyled |
| `timeline-event.html` | One event: dates, label, place picker, who took part, description, scenes that tell it, Remove | F-121, F-481 `…/timeline/events/{id}`, `/new` | 28, 29, 30 | restyled |
| `canons.html` | Canons at account level: tiles, Active/Archived/Trash | F-470 `/canons` | 02 | moved (word "Canons" in the library bar) |
| `canon-new.html` | New Canon sheet | F-470 `/ui/canons/new` | 02 | restyled |
| `canon-purge.html` | Trash view and the typed-name delete-for-good sheet | F-470 `/ui/canons/{id}/purge` | none | restyled |
| `canon.html` | The Canon's page: books that use it, people and roles, other Canons it reads, name, archive and delete; side list to Timeline, notes, Files, Scratchpad, Merge and split | F-471, F-476, F-475, F-470 `/c/{slug}` | 18, 26 | restyled; side list is **new** |
| `canon-books.html` | Which Canon a book reads: main Canon with the "what would change" preview, read as a whole, single entries | F-472, F-961, F-483 `/p/{slug}/canon` | 15, 16 | restyled |
| `canon-manage.html` | Merge into another Canon, split entries off | F-960 `/c/{slug}/manage` | 23 | restyled |
| `canon-merge-preview.html` | Merge preview with a clash to settle, books that lose entries, typed confirmation | F-960 | 23 | restyled |
| `canon-files.html` | Files attached to a Canon | F-113 `/c/{slug}/files` | 25 | restyled |

### Research

| File | Shows | INVENTORY IDs and routes | Today shot | Change |
|---|---|---|---|---|
| `notes.html` | Notes list with its tree; side list of kind, tags and the Trash; Add row | F-110, F-480 `/p/{slug}/research`, `/c/{slug}/research` | 133, 31 | restyled; Trash moved to the side list |
| `notes-search.html` | Research search with the "slower search answered" notice | F-160 | 133 | restyled |
| `note.html` | One note: status, tags, folder, text with Write/Preview, files it links to | F-111, F-113 | 134, 32 | restyled |
| `note-clipping.html` | A clipping: source line, Open the source asks first, kept passage as a quotation | F-111 | 135 | restyled |
| `note-conflict.html` | The version saved elsewhere, beside yours; failed save above the page | F-111 | none | restyled |
| `board.html` | Research board by status, a carried card with its landing line, the Move to box | F-110 `/research/board` | 136, 33 | restyled; drag is **new** |
| `tags.html` | New tag, tag list, one open to rename, recolour, merge, delete | F-169 | 137, 34 | restyled |
| `files.html` | Files: room used, drop place, kind filter, cards with a picture or page | F-113 `/p/{slug}/files` | 54 | restyled |
| `file-image.html` | One picture: Markdown to copy, where used, name and alt text | F-113 `…/files/{att}` | none | restyled |
| `file-pdf.html` | One PDF with preview open; delete refused while in use, typed name | F-113 | none | restyled |
| `scratchpad.html` | The private pad | F-098 | 138, 35 | restyled |
| `search.html` | Search this book by words | F-160 `/p/{slug}/search` | none (03 is the all-books page) | restyled |
| `search-meaning.html` | Search by meaning, says where the question goes | F-170, F-965 | none | restyled |
| `empty-states.html` | Empty: notes, board, tags, files, trash, a tag with no notes | shared pattern | none | restyled |

## 2. Decisions

- **Everyone is one screen for both routes.** The book's list (`/p/{slug}/entities`) and the Canon's list (`/c/{slug}/entities`) look the same. The book's own change shows as a mark on a tile ("This book's version") and as a switch in the entry's head.
- **Tiles sit on the table** (`body.table`, tile on `--card`). A portrait is the entry's colour plus its initial. The **shape says the kind**: circle person, square place, cut-corner thing, arch group, drop idea. An entry with no colour is an outline. There is no image field, so none is drawn.
- **Kinds: five, not four.** The code has character, place, item, org and concept. The words are People, Places, Things, Groups and **Ideas**, so none is dropped. The kind filter is chips, never counts.
- **No counts at rest** on tiles, `.words` or tree rows. The tile foot says where an entry first appears ("First in The Gauge"). Counts survive only where the list is a working table (Appears in, tags, the usage limit of Files, search totals).
- **Read first, edit on request.** Today's editors land in a form. Here the page is the entry as formatted text with Edit. Readers see the same page without the buttons. Editing keeps today's Markdown box with Preview.
- **The Canon's own pages have no section word.** Timeline, Files, Research notes and Scratchpad on a Canon are reached from a side list on the Canon's page, and from the entry (events) and the library bar (Canons). I did not add a fifth word.
- **Trash for research** left the words (Notes · Board · Tags · Files · Scratchpad). It is in the notes side list under "Kept". Entry trash is Manage on the entry and "Show the trash" under the gallery.
- **The account bar** (outside a book) is the same `.bar` with the wordmark and Library · Studio · Canons · Search · Settings.
- **The writing page's drawer** is not here. What is in this family that it reuses: portraits, the aliases row, the relations rows, the form of a new entry (`everyone-add`).
- **Failures sit above the page.** A conflict or failed save is a `.notice` at the top edge plus a ring on the dot; the text stays where it was.
- **Every destructive step is staged**: preview, then a typed name (merge, split, purge, file delete when in use). The button stays off until the name matches.
- **Content I wrote.** The seed has no research, files, timeline events or second Canon. These are mine: the notes and clippings, the files (the chart and the gauge are inline SVG in tokens), the events and dates, the Canons "Notes from the Tidal Flats: Canon" and "The Winter Ledger: Canon", the record names "Skerrow Places", "Skerrow Harbour", "Birds of the Estuary", the stray entry "H. Teague" (so there is something to merge), "Mrs Pell" (a name being added) and "Orla Voss" (a trashed entry).

## 3. Not drawn

| Item | Why | Where it would go |
|---|---|---|
| "Use in another book" form (F-483) | A one-select sheet | A sheet from Manage on the entry: book, Link into the book |
| "Make a new Canon for this book" form | Same fields as `canon-new` | The closed fold at the foot of `canon-books.html` |
| Research board by tag | Same cards, columns are tags | The "By tag" switch on `board.html` |
| New event, timeline trash, date-error hints, the strip as a table | Same page with empty boxes or one line | `timeline-event.html`, `timeline.html` |
| Split preview | Same page as the merge preview with "into a new Canon" | `canon-merge-preview.html` |
| Trashed or archived Canon notice, read-only note, trashed note | One notice line, as in `entry-states.html` and `note-conflict.html` | Top edge, above the page |
| Canon-level research and scratchpad pages (`/c/{slug}/research`, `/scratch`) | Same screens as the book's, owner is the Canon | Reached from the side list on `canon.html` |
| Export as Markdown zip (F-479) | A download link | Head of Everyone and the side list |
| "Back to writing" (F-1264) and the `/canon/open` redirect (F-1265) | The top bar's Write section replaces them; the redirect has no screen | Edge bar |
| Phone strip, selection pill | They belong to the writing page | Not used on these section pages |
| Eight tag colours | The kit has six `--b` colours | See kit requests |

## 4. Kit requests

All of these are in `family.css` now; none edits the kit.

- Portrait sizes `.pt.xs`, `.pt.lg`, `.pt.xl` and kind shapes `.pt.grp` (arch) and `.pt.idea`, with `.pt.line` for no colour.
- The account bar: `.bar .wm` (wordmark) for screens outside a book.
- `.md`: headings, lists and quotations in reading text (`.prose` has none).
- `.kinds` chips, `.twoway` switch, `.crumbline`, `.fold` (a quiet disclosure), `.frame` (state frames), `.savebar`.
- `.tile.cast`, `.fcard` (file card), `.board .col .rc` (index cards in columns), `.strip` (blocks over time), `.rtree` (indented rows).
- `.notice.edge`: a notice in the stage's top edge, flush with the page.
- A stacked small-screen form of `.tbl` (`.tbl.tl`): the kit's `.tbl` scrolls sideways on the phone and a five-column timeline is unreadable that way.
- **Tag colours:** today there are eight (slate, clay, ochre, moss, teal, blue, plum, rose). The kit has six book colours, so I drew six. Either add two more `--b` tokens or drop to six.
- `.saved` in the kit is fixed to the top right for the writing page. On section pages I draw the saved word inline instead. Scoping `.saved` to `.write` would remove the trap.

## 5. Landing on the code

- **Templates** (about 3,000 lines today in the files below, mostly form markup that stays):
  - `entities.html` becomes the gallery and list (about 80 lines changed).
  - `entity.html` (13 KB) splits into a read page and an edit page (the edit form is today's markup; about 120 new lines for the read page and the head).
  - `partials/entry.html`, `partials/where.html`, `project-entity.html` (the switch).
  - `entity-fields.html`, `entity-merge.html` (the pair of cards and the "what will happen" list; restyle).
  - `canons.html`, `partials/canon-card.html`, `partials/canon-forms.html`, `canon.html` (side list), `project-canon.html`, `canon-manage.html`, `canon-changes.html`, `canon-change.html`.
  - `timeline.html`, `timeline-event.html`, `partials/timeline-parts.html` (stacked rows on the phone).
  - `research.html`, `research-note.html`, `research-board.html`, `research-tags.html`, `scratch.html`, `files.html`, `file.html`, `search.html`, `partials/research-tree.html`, `partials/research-board.html`, `partials/attach-list.html`.
- **Words:** `en.json` changes Canon to Canon, entity to entry, attachment to file (about 150 strings). Nothing in an op, route or id changes.
- **CSS:** `entities.css`, `entry.css`, `canon.css`, `cmanage.css`, `timeline.css` and the research and attachment sheets collapse into the kit plus this family sheet. `family.css` is 6 KB gzip, so the whole family adds about 6 KB to the section pages' CSS and removes the old sheets (roughly 12 to 15 KB gzip today). The writing page's CSS budget (26.5 KB gzip) is not touched.
- **JS** (shell budget 40 KB gzip, about 35 KB used, so about 5 KB of room):
  - Gallery keyboard movement (arrows, Enter, N, /): about 40 lines.
  - Tiles/List choice: a `?view=` parameter, no script.
  - Research board drag: about 60 lines on top of the existing Move to box and Left/Right keys.
  - `entity.js` and the research and attachment scripts stay.
  - Total new JS is about 100 lines, under 2 KB gzip.
- **Ops:** none new. The entry's "On the timeline" reuses the timeline listing with the entity filter that exists today. No `make skill` needed.
