# Design

The app should feel like a well-made book in a quiet study, not a productivity dashboard.

Four rules decide most questions:

1. **The page is paper.** Flat fills, hairline rules, generous margins, one accent. No gradients, no shadows, no glass, no blur.
2. **Type is the interface.** If a control can be a word, it is a word. If a heading can be separated by space, it does not need a box.
3. **The page carries almost nothing at rest.** Every tool waits at an edge and comes in when it is asked for. Hiding a tool never hides a failure.
4. **Motion is a courtesy, not a performance.** 120–180 ms, ease-out, and nothing moves while the writer is typing.

---

## Chosen direction: Instrument

The owner chose **Instrument** on 2026-12-14 for the whole app, with a later **editor mode** that borrows from the Proof study ("Editor mode" below). The plan, its decisions and its phases are in [plans/INSTRUMENT.md](plans/INSTRUMENT.md). It replaces **Paper**, the direction the app was first built in. Paper's warm palette, its type and most of its rules carry over; its layout (a tree column, a toolbar, a tab strip, a status bar and an inspector, all on screen at once) does not.

**What is built.** This file describes Instrument. The app reaches it in phases, and until a phase lands, the screens it covers look as they did under Paper:

| Phase | Covers | Built |
|---|---|---|
| I0 | This contract, FEATURES.md section BM, the Canon rename | Yes (2026-12-14) |
| I1 | Tokens and the frame of every page | Yes (I1a colours, I1b frame, 2026-12-15); the writing page keeps its bar until I2 |
| I2 | The writing page | No |
| I3 | The drawer and sheets | No |
| I4 | Section pages | No |
| I5 | What is new (cards, braid, labels, Book details, High contrast, the italic) | No |
| I6 | Editor mode | No |

FEATURES.md section BM has a row for each part, and each row changes to Built as its phase ships.

In short:

- Warm paper, a deeper table for things laid on it, a lighter card, ink, and a single **moss** accent for where you are, links, and editorial marks.
- The writing page is the page, a **rail** of chapter marks, and one **dot** for the save state, shown at rest only when a save needs the writer. The top bar, the drawer, the margin and the pill come in at the edges.
- Away from the page, a book is a set of plain **section pages**: Write, Arrange, Characters & places, Research, Review and Finish.
- The library is a **shelf**: the book you were in face out, the others as spines.
- Structure is handled by hand: cards on a table, a landing line where a card will go, a pile for a part, and the **braid**, the book's two orders (as lived, as told) drawn as two lines with threads between them.
- The writing partner (AI) is invisible when it is off, and never on the page when it is on.

---

## Where things live

| Place | What it holds |
| --- | --- |
| **The page** | The text and its marks (another wording, a known name, a comment, a greyed-out passage, a reader's suggestion), who is in the scene, Before and Next. |
| **The rail** | Every chapter as a mark at the left edge, the current one named. Pointing at it or focusing it opens the full contents, with add, rename, drag, filter and trash. |
| **The saved dot** | Top right. Its form says the save state (below); its words are in the top bar. |
| **The top bar** | In when a chapter opens, so a new writer sees it; it goes on the first keystroke (changed by the owner, 2026-12-16). It comes back when the pointer moves, when it enters the bar's band at the top (no delay, no need to touch the edge), on `Esc`, or by Tab, and stays until the writer types again. It holds `Library › The book ▾`, the six sections (**Write · Arrange · Characters & places · Research · Review · Finish**), Find `⌘K`, the one count, "Saved 19:42" and the account. On every other page of a book it is always there. Nothing in it is anything the palette cannot do. |
| **The notice line** | One line above the page, never on it: read only, not saved, offline, a conflict, signed out, the lock. |
| **The drawer** | The right edge, or `⌘\`. Five words: **Characters & places · Notes · Comments · History · Details**, plus **Partner** when the writing partner is on. A character can be looked up, edited and made new here without leaving the chapter. |
| **The margin** | Beside its line: the wording cycler, a name's card, a comment and its reply, a partner's answer. |
| **The pill** | On a selection: Bold, Italic, Link, Look up, Comment, Grey out, Another wording, Put aside, Revising…, and Ask… when the partner is on. On the phone it docks above the keyboard. |
| **Sheets** | The palette, keyboard shortcuts, Revising (other wordings, put aside, checks), confirmations, upload, links. |
| **The book menu (▾)** | Goals for this book, Writing partner, Search, Search by meaning, Import into this book, Book details, Webhooks, Delete. |
| **Outside a book** | Library (the shelf), Studio, Canons, Search, Settings, Admin. |
| **The phone** | The page fills the screen and the rail becomes marks across the top. A tap on the dot brings up a strip at the bottom (Chapters · Cast · Notes · Find · More). Margin notes fall under their paragraph; sheets rise from the bottom. |

**Keys.** `Esc` shows or hides every edge. `⌘\` opens the rail (the chapters at the left edge), `⌘K` the palette, `⌘O` a chapter or a book, `⌥⇧F` hides even the rail and the dot, and `⌥⇧E` switches editor mode. Every key is claimed in `internal/shortcuts/registry.go` and listed in the shortcuts window; every edge can also be reached with Tab.

**The palette and `⌘O`** (I3 C). `⌘K` is one box that finds a command, a Canon entry or a chapter. At rest it lists the commands in groups, each heading in the section-label type (`.eyebrow`), each row with its key at the right: **Chapters · Write · Revise · Look up**, then **Writing partner** only while the partner is on for the book, then **Elsewhere** (the library, settings, imports, sign out). A group with no commands has no heading. Typed words add **Characters & places** (the Canon's entries, with their kind and the other name that matched) and the book's chapters; the Canon is first, the other groups follow by how well their best row matches, and a row that arrives late never takes the chosen row from the one the writer is on. Titles match whole words and prefixes only. Nothing matching says **No command matches** and what to try. The foot says what the keys do. `⌘O` is the same box with one purpose: **This book** (every row of the rail in order, a chapter's number first, its status and "you are here" on the right, the list starting on the open chapter) and **Other books** (with their kind). There is no separate chapter dialog. Both fit 390 px, with rows of 44 px and the list scrolling inside the box.

**Focus mode** as a separate mode goes away, because the page at rest is focus. Paragraph dimming and typewriter scrolling stay as settings.

**Where today's project tabs go.** Write stays Write. Outline, Cards, the status board and the timeline are Arrange (List, Cards, Board and the braid). Canon is Characters & places. Research stays Research. Review and share links are Review. Compile, the cover, editions, export, Kindle and the website are Finish. Goals, Search and the writing partner (AI) move to the book menu, and Find `⌘K` is in the bar.

**The words of Finish.** Under the page's title, a row of plain links: Manuscript · Cover · Editions · Export & backup · Kindle & mail · Website, and Git as a link to the Review section's page. Each is a page of its own, the current one darker, heavier and underlined, and each keeps its own gate: Cover and Editions answer every member of the book (and then show only those two words), the rest are for an owner or an editor and are not there for anyone else. One sheet, `finish.css`, holds what these pages add to the kit. A page preview is the card colour on the table colour, and the warning that a file leaves the server is a flat outline in the warning colour with its words in capitals.

**One count.** The chapter's words sit in the top bar. Pressing them shows the book, today's words added and the goal. The working tables (Arrange › List, Goals, Studio) show numbers because that is their job. No count, goal bar or streak sits on the page, the rail, a card or the shelf.

---

## Typography

| Role | Face | Fallback | Why |
| --- | --- | --- | --- |
| Anything read: prose, the reading view, entries, titles, margin notes, cards | **Newsreader** (OFL) | Georgia, serif | Warm, high-contrast, comfortable for long reading |
| Chrome: buttons, labels, the top bar, forms | **Instrument Sans** (OFL) | system-ui, sans-serif | Neutral, slightly bookish, excellent at 11–15 px; does not compete with the serif |
| Code, Markdown source | **IBM Plex Mono** (OFL) | ui-monospace, monospace | The source is code-shaped; mono keeps the syntax honest |
| Optional dyslexia-friendly | **OpenDyslexic** (OFL) | — | Opt-in, per person |

All self-hosted, subset to Latin and the punctuation we use, served as WOFF2 with `font-display: swap` and a preload for the prose face only. OpenDyslexic ships as an optional face. No Google Fonts. No CDN.

- **Labels** are Instrument Sans in tracked capitals (11 px, 0.15 em), not synthesised small caps: the shipped Newsreader has no small-cap feature.
- **The manuscript keeps its italics.** Newsreader's italic cut ships (decision 13, about 60 KB), so emphasis is a true italic rather than a slanted roman. Chrome stays roman.

As built (Phase 0 of the roadmap): Newsreader and Instrument Sans are subset to Latin, Latin-1, Latin Extended-A and general punctuation with all layout features and variable axes kept (159 KB and 80 KB). IBM Plex Mono is shipped unmodified, because its licence reserves the name "Plex" for unmodified copies. Four WOFF2 files, 317 KiB in all. Newsreader's italic ships as a fifth (I5, decision 13), subset with the same axes, features and characters as the roman (`newsreader-italic.woff2`, 181 KB: the estimate of about 60 KB was low, because the variable italic keeps both axes). It is fetched only when italic text is drawn, so a page without emphasis does not load it; the worker keeps it with the rest.

### Scale

| Token | Size / line-height | Use |
| --- | --- | --- |
| `--text-xs` | 12 / 16 | metadata, timestamps; labels are 11 px tracked capitals |
| `--text-sm` | 13 / 18 | secondary UI, the rail's rows |
| `--text-base` | 15 / 22 | UI default, buttons, labels; margin notes (15 / 1.45) |
| `--text-lg` | 17 / 26 | dialog titles, section heads |
| `--text-xl` | 20 / 28 | page titles |
| `--text-2xl` | 26 / 34 | library titles |
| `--text-3xl` | 34 / 40 | section titles, empty-state headlines |
| `--prose` | 19 / 31 (adjustable 16–24) | editor and reading view |
| `--prose-sm` | 17 / 29 | reading view at narrow widths |

Editor measures: default `66ch`, adjustable 52–82ch, or full width. Line height 1.65 default (1.4–1.9). Paragraphs use a 0.95em gap with no first-line indent. A project's owner or an editor may choose a first-line indent for the project (F-085), and each person may override it; it is then drawn in the writing view too. Nothing is indented until someone chooses it. Justification stays off by default; when on, `hyphens: auto` with the document language.

The Instrument mockups draw the page at 20 px, about 61 characters a line, with a first-line indent and no paragraph gap, and the chrome at 13 px rather than 15. Whether those become the defaults is an open question (OPEN-QUESTIONS.md, "Instrument: questions left"); until it is answered, the defaults above stand.

Numbers in stats use tabular figures. Fractions and quotes use proper glyphs. No letter-spacing on body text.

---

## Colour

Six themes, each with one accent. Tokens only; no colour literal in a component. Accents are named for materials and landscapes.

**Token names stay as they are.** Instrument's words map onto the tokens every stylesheet and `check-contrast.py` already use, so I1 changes values, not names:

| Instrument | Token | Use |
| --- | --- | --- |
| paper | `--bg` | the page and the app's ground |
| card | `--surface` | an index card, a note, a dialog: lighter than the paper |
| table | `--surface-2` | the surface things are laid on: the Arrange table, the drawer, inset panels |
| ink | `--fg` | text |
| quiet ink | `--fg-2`, `--muted` | the quietest text there is; also the edge of a field. Instrument has one quiet ink where today has two, and the owner chose one (2026-12-14): both tokens take the same value |
| rule | `--line` | hairlines between things; never text, never the only edge of a control |
| accent wash | `--accent-soft` | the one thing being held, the current row |

Checked on 2026-12-14 by putting these values into the stylesheet and screenshotting the writing page, the outline, the library and the Canon in both themes at 1280 and 390 px: the page is the paper and the rail the table, and nothing else changes place. One thing changes direction: in Ink today `--surface-2` is lighter than `--bg`, and Instrument's table is deeper than the paper, so a hover or meter painted with `--surface-2` gets darker in Ink, not lighter. I1 looks at each of its uses in Ink.

Instrument's third ink (`#a89e89` light, `#5b5446` dark) is for marks and rules only. It measures 2.3:1 on the paper, below the 3:1 a field's edge needs, so `--field-line` stays `--muted`.

### Paper (light, default)

```
--bg          #F4EDDD   paper
--surface     #FAF5E9   card
--surface-2   #EBE2CE   table
--fg          #2A251D   13.0:1 on paper
--fg-2        #665D4C    5.6:1 on paper, 5.0:1 on table
--muted       #665D4C
--line        #D9CFB8
--accent      #33623F   moss, 6.1:1 on paper
--on-accent   #FFFFFF
--accent-soft #DFE5CF
--danger      #9A3A2B
--warn        #7E5B1C
--ok          #33623F
--lab         #857500   the Lab's line: olive, apart from the comment underline
--sel         #D3E0CC   selection
--match       #EEDC9E   search match
```

### Ink (dark, default)

```
--bg          #1B1814   paper: a warm near-black, never #000
--surface     #25211B   card, raised from the paper
--surface-2   #131110   table, deeper than the paper
--fg          #DBD2BF   11.8:1 on paper
--fg-2        #A39A87    6.3:1 on paper
--muted       #A39A87
--line        #342F27
--accent      #93BFA0   8.6:1 on paper
--on-accent   #10201A   8.2:1 on the accent
--accent-soft #26332A
--danger      #E0907F
--warn        #D6B26A
--ok          #93BFA0
--sel         #22382D   selection, 7:1 for prose
--hover       #2F2A22   a hover or pressed fill: lighter than the page and the card (elsewhere it is --surface-2)
--match       #433816   search match, 7:1 for prose
```

**Retuned in I1.** With Instrument's paper and ink, three pairs failed `check-contrast.py`: Ink's selection wash and search match gave 6.5:1 and 5.8:1 for prose (7:1 needed), and Paper's Lab line 2.8:1 (3:1 for a graphic). The values above fix them: Ink's washes are deeper, and Paper's Lab line is an olive at 4.0:1, which also keeps it apart from the comment underline. Every theme passes.

### The other themes

| Theme | Scheme | Background | Accent |
| --- | --- | --- | --- |
| Sepia | light | `#E9DABB`: an older, browner paper | `#743C0D` |
| Slate | dark | `#1A1F26` | `#8DB4E8` |
| Moss | dark | `#161E19` | `#CDB67C` |
| High contrast (decision 12) | light and dark | `#FFFFFF` / `#000000` | light `#0000B3`, dark `#FFD60A`; body, secondary and muted text and links at 7:1 or more on every surface (WCAG AAA), held by `scripts/check-contrast.py` |

Sepia, Slate and Moss keep Instrument's layout with their own paper, ink and single accent. The mockups draw Paper and Ink only. With Instrument's Paper this warm, Sepia moved further, to an older, browner paper (the owner's call, 2026-12-14), so the two light themes are told apart at a glance: paper `#E9DABB`, card `#F2E7CF`, table `#DECCA7`, ink `#2E2216`, quiet ink `#5A4630`. In every theme the two quiet-ink tokens take one value.

Selection, comment highlight, suggestion insertion and search match each get a token, not an ad-hoc colour. Comment highlights are a 1 px underline plus a faint wash; they must never make prose harder to read. A selection is a pale wash of the accent; there is no yellow comment highlight.

**Book colours.** A book's colour (its spine, its cover tile, a portrait) is the writer's content, muted, not a second interface accent. The kit draws six; the app offers eight (Moss, Walnut, Harbour, Plum, Fern, Heather, Ochre, Peat), and I4's base adds the other two, Heather and Peat, in the same muted register (light `#5F5679` and `#54503F`, dark `#53496B` and `#49453A`; `check-contrast.py` measures the title ink on all eight, in both schemes). A stored colour keeps its value; `.cover-0` to `.cover-7` name their token through `--bk`, so a page paints `class="cover-N bk"`. Title ink on a book colour is at least 4.5:1 in both themes.

```
light  #33623F  #6A6A2E  #8D5F1C  #75434F  #4A5D72  #8A5A3C   title ink #F6EFDF
dark   #2F5A3B  #5F5E2B  #82581D  #68394A  #405468  #774E34   title ink #ECE4D1
```

**Contrast rule:** `--fg` on `--bg` ≥ 7:1; `--fg-2` ≥ 4.5:1; `--muted` ≥ 4.5:1 on every surface where it carries meaning, the accent wash of a current row included, and the edge of a field (`--field-line`) is at least 3:1 against the page. `scripts/check-contrast.py` runs in CI over all themes and fails the build.

No gradients anywhere, including the logo, covers, empty-state art and skeleton loaders. No shadows: a raised thing is a lighter fill and a hairline.

### The icon

The icon is the Ogham letter S, *sail*: a stem line with four strokes to one side, white on a moss tile. Ogham is the oldest Irish writing, cut along the edges of standing stones, and S is the first letter of Scríobh; to someone who doesn't know Ogham it reads as lines of writing coming off a margin. On the favicon's 32-unit grid (`web/static/icons/favicon.svg`, and `landing/favicon.svg`, the same file) the stem is two units wide from 6 to 26, and the strokes are eight units long and two high at 9, 13, 17 and 21, all on whole units so 16 and 32 px stay sharp. The install icons are drawn from the same numbers in `internal/pwa`; the desktop app's are drawn from `desktop/icon-source.svg` (the same mark at 28 px a unit on the macOS tile) by `node scripts/desktop-icons.mjs`. Flat, no gradient and no shadow, like everything else. Left out on purpose: the harp (the state's emblem), the shamrock and Celtic knotwork.

---

## Layout

### The writing page (wide windows)

```
                                                        ● saved
 │                                                          ▸
 │       CHAPTER 1 · PART ONE
 ┃       The Gauge                                  ┌──────────┐
 │                                                  │ tired    │
 │       The gauge at Skerrow Quay was a post of    │ spent ·  │
 │       black oak with brass numbers screwed to    │ worn     │
 │       it, and Wenna read it every morning ...    └──────────┘
 │
rail     the page: a centred column                 the margin
```

- At rest, once the writer is typing: the page and the rail at the left edge. Nothing else. The dot at the top right shows at rest only when a save needs the writer (every state but Saved and Saving; the owner, 2026-12-16), and on a touch screen, where a tap on it is the way to the bar. When a chapter opens, and whenever the pointer moves, the bar is in; there is no edge hint (the owner, 2026-12-16: the hint read as a stray mark).
- The top bar and the drawer come in over the edges by opacity and position only, as fixed layers; the page column never moves or reflows when they come or go.
- Where the window is too narrow for the drawer beside the column (below about 1340 px), the drawer covers the column's right side rather than pushing it. It is opened on purpose and closed by `Esc` or its close button, and the text under it is where it was when the drawer closes.
- The top bar keeps its section tabs whole before anything else: at 1024 to 1151 px the keyboard button gives way (`?` and the palette open the same window) and so does the time after "Saved", below 1280 px a running sprint's line gives way (the sprint menu shows it and its end is told in a toast), and from 1280 to 1439 px the keyboard button gives way to that line, and a tab that does not fit goes into More rather than being clipped.
- The page column is centred. A margin note is at most 284 px wide and sits at least 64 px from the column, on the line it belongs to, never over the text.
- **Below about 1260 px** (about 1310 px with today's column of about 670 px, until the prose defaults are settled) (any tablet, and 125% zoom on a 1440 px screen, which is 1152 CSS px), there is no room for the margin: notes fall under their paragraph as they do on the phone. I2 draws and tests 1024 and 1152 px before it ships.
- **The save states.** The dot has nine, each a form and not a colour alone, and the top bar spells the word:

  | State | The dot |
  | --- | --- |
  | Saved | solid accent |
  | Saving | ring |
  | Offline | dashed ring |
  | Signed out | dashed ring in danger |
  | Paused | ring in warning |
  | Not saved | solid danger |
  | Too large | solid danger |
  | Conflict | solid danger |
  | Read only | solid quiet ink |

  Every state but Saved and Saving also puts one line in the band above the page, under the dot, which keeps its place at the top right; the band is the room the top bar and the format bar keep, so nothing is covered, and a second line grows down it. While the bar is in, the line steps below it. On a phone the line is in flow above the rail. (Settled in I2: the dot moving to the line's right end would put two dots' worth of places on one page, and the page's padding growing would move the text.) The lock says so the same way. Nothing may be typed into a page that does not save without the page saying so.

### Section pages

Every page of a book other than Write has the top bar always shown, a side list where the section has parts (Settings, Admin, Finish), and the content on the paper. Tables of working numbers (Arrange › List, Goals, Studio) are tables. Pages outside a book have a quieter bar with Library, Studio, Canons, Search, Settings and Admin.

**Built in I1b (2026-12-15)**, in `web/static/css/frame.css`, a sheet every page loads except the writing page:

- **A book's pages.** The bar names the book in the serif after a quiet Library, centres the book's tabs, and shows the account as an initial in a ring. The tabs are the six section words, Write · Arrange · Characters & places · Research · Review · Finish (built in I4's base, FEATURES.md F-1370), and the arrow beside the book's name opens the book menu: Goals for this book, Writing partner, Search, Search by meaning, Import into this book and Webhooks. Finish is for owners and editors. From 1024 px the bar keeps only the book's name of the trail; the page's own name is its heading.
- **Outside a book.** The bar shows the wordmark and Library, Studio, Canons, Search and Settings, plus Admin for an administrator (`partials/otabs.html`). On a phone the bottom bar stays as it is until I2.
- **The shelf and the import** (I4, family 3; `css/shelf.css`). The library is one page with no header: three words (Your work, Archived, Trash) and two quiet links, then the shelf. A book is a spine in its cover colour, its title set upright along it in the serif; the width (84, 88 or 94 px) and the height (340 to 404 px) come from the book's id, never from its size, so the shelf says nothing about progress. The book you were in is a face, 288 px wide, with its title in 44 px, and carries the cover picture when there is one. A plank is a hairline and a flat band under the row; there is no shadow and no gradient. On a phone every book is a bar. Import is a column of 880 px: a caps line, the title, one sentence, two words, then the numbered steps; the review is the main column and a 340 px side column that stays in view. Search and import share the sheet; the entry and desktop pages use `quiet.css` (580 px column, wordmark only).
- **Page heads.** From 640 px up, a page title is 34 px with its line under it in the serif. A phone keeps today's head, so a list there still shows eight rows to a screen.
- **Side lists.** Settings and Admin list their parts down the left on a wide window, and as a row of words on a narrow one.
- **The kit's shared parts (I4's base, 2026-12-15)**, once, in `frame.css`, for every family to use: buttons (`.btn`, `.solid`, `.quiet`, `.danger`, `.sm`; DESIGN's three kinds, so the kit's `.primary` is the same as `.solid`), fields (`.f` with a `.caps` label, `.in`, `.help`, `.err`, `.row2`, `.row3`, `.form-foot`; the edge is the field line, DESIGN's component table wins over the kit's underline), rows (`.rows`, `.r` with `.t`, `.meta`, `.acts`, `.cur`), tables (`.tbl` with `.num`, `.mono`, `tr.cur`), tags (`.tag`, `.on`, `.bad`), the caps line (`.caps-line`, and `.caps` for a label), facts (`dl.facts` with dt and dd), folds (`details.fold`) and the book colours (`--b1` to `--b8`, `--bt`, and `.bk` / `.bk-N`).
- **Arrange (I4, family 4, 2026-12-15)**, one sheet, `arrange.css`, for Outline, Cards, Board and the book's Timeline. Each page has a title with its quiet line and four plain links under it (Outline, Cards, Board, Timeline; `partials/arrange.html`). Cards and Board are laid on the table (`--surface-2`); Outline and Timeline are read on the paper. A card is the card colour with a hairline and a 4 px radius, and carries no word counts or bars: those stay in Outline, the working table. A status is a hairline and its word (idea dotted, outline dashed, draft single, revise double, done solid in the accent). "Show" on Cards is a row of words that are plain `?status=` links. Picking a card up, the landing line, piles, flip, several chosen, labels and the drawn braid wait for I5 (F-1405 to F-1408).
- **The braid (I5, 2026-12-16)**, the book's Timeline page drawn (`arrange.css`, `partials/braid.html`, `braid.js`). Two lines on the paper: *as lived* above (story dates) and *as told* below (the chapters in reading order), joined by a hairline thread from each mark to where the other order has it; the threads of events are dotted and a mark's own thread is solid. A scene is a bar (status as on a card: outline dashed, idea dotted), an event is a hollow circle, a chapter with no day is a dashed ring above the told line, a gap of years on the lived line is a break (//) and not a stretch of empty paper. The drawing is the page's own width where it fits (a drawing up to 1,800 px wide shrinks to fit, to about three quarters of its size at the least, on a window 1440 px and wider) and scrolls inside its frame where it does not. A held mark is a card-coloured ghost with its title; the landing is an accent line across the line it will go on, with the day or the place in words beside it. A mark opens as a glance (a small card by the mark: the facts, Open the chapter or event, Edit) and an event's form as a sheet: two columns on a computer, a bottom sheet in flow on the phone. The check's findings are small numbered rings on the marks (an error is solid in the danger colour, a warning dashed), the same numbers in front of the findings below. The focus ring is the 2 px accent outline round a mark and its words. On a phone the drawing is not shown: the two orders are two lists, each row opening its glance in place. Nothing animates and nothing reflows while a mark is held.
- **Settings, Admin and the book's own pages (I4, family 8, `web/static/css/settings.css`).** Settings is Account at `/settings` and one page for each other part: Appearance, Writing, Studio, Mail, Agents & MCP, Desktop (the desktop app only); the side list groups them You, Studio and mail, Connections. Admin's side list is People (users, quotas), The server (mail, pandoc, diagnostics, backups). A book's Goals, Passphrase, Writing partner, Search by meaning, Webhooks and Import share one "This book" list (`partials/book-side.html`). Each page is a caps line, the serif title, one line of plain words, then parts separated by room, not rules. A saved form says **Saved** with a dot (`.state`), a notice or an error is a band with a rule at its left (`.band`, danger colour plus words); a secret says Set or None set and is never put back in a field, and one shown once (a new key) is a bordered block with Copy (`.once`). A device or a key is a row (`.rows`); people and backups are tables. Appearance has the six themes as swatches with a tick as well as the border, and a sample of the type chosen. The Writing partner's pages are drawn by script, and take the same look by their class names, so nothing about what leaves the computer is told by colour alone.
- **Goals and the Writing Studio (I4, family 8, `web/static/css/studio.css`).** The book's Goals page sits in the book's side list; the Studio has no side list, only its five words (Today, Goals, Sprints, Data, Card) as a row under the title. A figure is serif over a hairline that fills; a day is a flat square or a bar that grows, with the word "met" and a dashed edge for today, never a colour that means "missed". Today is short: figures, streak, goals, the activity calendar, words written; the rest moved to Data (when you write most, words by book, the comparison, export) and Sprints (the start form). Net words are not drawn on a card or a goal; they are one quiet row in Data's comparison. The card's link is shown once in a bordered block with Copy, and the public card page has no frame.
- **What waits.** The writing page keeps today's bar until I2 hides it, so for now its account mark is still the filled one. The caps line above a title (FINISH, SETTINGS) is a class now (`.caps-line` in `frame.css`); each family puts it on its pages in I4.

**Built in I4, family 5 (Characters & places and Research):**

- **The cast.** Everyone is a gallery of tiles on the table colour, each with a portrait (the shape says the kind: round for a person, square for a place, a leaf for a thing, an arch for a group, a round with one sharp corner for an idea; the fill is the entry's own colour or one of the book colours), a kind in the caps line, a name in the serif and two lines of the summary. The same entries can be shown as lines (`?view=list`, no script). Kinds are chips with one accent edge for the open one, and the search is one box.
- **An entry is a page before it is a form.** A 40 px serif name beside a large portrait, other names under it, the summary at 21 px, the description at 18.5 px in a 33 em measure, and a card on the right for fields, relationships and Manage. Edit is the one solid button; the form behind it is today's. Where it appears and the events it takes part in are rows with hairlines, never boxes.
- **A Canon's pages are the cast's pages.** Canons are cards with a spine in a book colour; one Canon is a side list of its parts and a body; merge, split and the record of each use the plain rows and the same words. A Canon reached from a book wears the book's bar with Characters & places current (FEATURES.md F-1410).
- **Research is one section.** A row of plain words (Notes, Board, Tags, Files, Scratchpad, Trash) under the caps line, a hairline under the open one, then the page. The sheet is `research.css`, which also carries the files pages.

### Tablet and phone

- The page fills the screen with 20 px gutters. The rail becomes a row of marks across the top; Chapters on the strip opens the contents as a bottom sheet with a search field, never a dropdown that opens off-screen.
- A tap on the dot brings up the strip: **Chapters · Cast · Notes · Find · More**, each with an icon and a word, 44 px targets, `padding-bottom: env(safe-area-inset-bottom)`. Its first line gives the chapter's words and the last save. `Esc` brings it up in a narrow window, where the dot is a button Tab reaches. More holds Library, Outline, Research, History and the writing partner.
- Notes raises the drawer as a sheet across the page, half the screen, at every width below 1024 px. The marks show the current chapter's mark however long the book.
- The formatting bar is the dock: one row on the keyboard that scrolls sideways, Undo, Redo, B, I, then the rest, 44 px targets, no Aa. A touch screen of any width gets it while the keyboard is up; a mouse never does.
- With a selection the pill docks in the dock's place and height, so nothing moves: Undo, Redo, B, I, Another wording, Grey out, Put aside, Comment, Look up, Revising…
- The notice line is never in the flow: it sits on the formatting bar, with the keyboard down or up. At the top, a notice with buttons is taller than the marks and would cover the chapter's title, which cannot be scrolled out from under it.
- Margin notes fall under their paragraph with a rule in the accent. Sheets rise from the bottom.
- Arrange is a column of cards; the braid is two vertical lines.

### Density

Three densities, one default: comfortable. Density changes spacing, never type size.

---

## The editor

The editor is a rich surface over a Markdown document, not a textarea.

- The rich surface parses Markdown on open and serializes it on every save. The stored text is always Markdown.
- `Mod+E` switches to **Source**: the exact Markdown in IBM Plex Mono with syntax highlighting, editable in place. On wide screens a split Source and rich view is available.
- Every rich construct has a Markdown representation. Unknown Markdown falls back to a visible source block and is never dropped. A golden round-trip test runs in CI.
- The caret is the browser's caret inside the rich surface. Mobile IME, paste, undo and selection are acceptance tests, not assumptions.
- Headings, emphasis, links, wiki links, lists, quotes, code and images render in place. Wiki links get a dotted underline and a hover card. A known name (an entry of the Canon) gets a quiet underline and its card in the margin.
- Paragraph dimming, when on, dims paragraphs other than the active one to 55%, never below 4.5:1 effective contrast for the active paragraph.
- Typewriter scrolling is opt-in and respects `prefers-reduced-motion`.
- The save state is the dot, with its words in the top bar ("Saved 19:42", "Saving…", "Offline", "Conflict"; "Saved 12 Dec" when the chapter was last saved on another day). No spinner for a 200 ms save. The time shows from 1440 px; below that the bar keeps its room for the sections, so Finish (Compile) stays on it at 1280 px. The dot never moves while writing: it sits after everything in the bar whose width changes, in a slot as wide as "Saving…" (with the time from 1440 px). A trouble word such as "Signed out" may widen the slot, and its notice comes with it.
- The word count lives in the top bar, never near the caret. Greyed-out words are excluded.
- A partner's suggestion is a decoration with `aria-hidden`; the real insertion happens only through an explicit accept. "Accept all" is one action, with a preview first and one revision.

**Reading view** is the same Markdown rendered as a book page: title, optional drop cap, scene-break ornament, footnotes at the bottom, images with captions. It is a reading surface, not a second editor.

**One decoration slot.** The editor draws a single set of decorations. Anything that marks the text without changing it (paragraph dimming, wiki-link marks, other wordings, greying out and comments) registers through `scriobh.decorate(editor, name, fn)` in the shell, where `fn(state)` returns an array of decorations, and the slot draws the union of every registered function. Calling `editor.setDecorations` directly replaces the others and is a bug. Registering a name again redraws, which is how a function announces that its answer changed.

### Markdown fidelity

Rich text is a view, and views leak. The rules that keep the file honest:

- The schema is CommonMark + GFM, plus wiki links, scene breaks, footnotes, and private `%%notes%%`.
- The serializer is deterministic: the same document produces the same bytes.
- Raw HTML is not part of the authoring schema. Pasted HTML is sanitised into schema nodes, never stored as markup.
- Anything the parser does not understand survives as text, so a stray directive cannot vanish.
- The Source view is always available, even when the rich surface has a bug.

### Other wordings, greying out, Put aside and the Lab

The page shows what is provisional without looking like a diff. In the code these are alternatives, ghosting, the stash and the Lab; on screen they are **Other wordings**, **Grey out**, **Put aside** and the checks.

- **Other wordings** get a quiet dotted rule at rest. Opened, the word takes the accent with a dot at each end, and the **cycler** sits in the margin on the same line: the wordings as a small stack of slips, "original" one touch away. The original is pinned first, labelled, and cannot be deleted; each wording shows whether the writer or the partner wrote it. On the phone it is a note under the paragraph.
- **The middle dot** sits in the text at the end of the chosen wording: hollow on the original, filled on any other. It is 4 px, not a badge.
- **Greyed-out** text renders at 10% opacity, rising to 25% on hover and fully legible on focus until the cursor leaves. It is never announced as deleted, and greyed-out words are excluded from the word count.
- **The Revising sheet** holds other wordings, Put aside and the checks (built in I3, part B): one modal dialog with three words as tabs, in the middle of the page from 1024 px and a bottom sheet below it. It is modal, so whatever lands in the text (Show in the text, Add alternative, a Lab mark's Show) shuts it first and puts the caret back; Esc in a wording's edit box only drops the edit; the toasts and the status line ride inside it while it is open. It opens from the pill's Revising…, the Revise menu, the palette and a wording's margin note ("All the wordings"). The **Lab** is a full-width screen of the same checks, reached from Checks › Open the Lab: the nine kinds as a legend (a letter, a line and a count each, so none rests on colour alone), the marks as rows with their choices at the end, and "Go to it on the page". **Try side by side** (from a wording) sets each wording of a passage in a column, measured by the three local checks (words, marks), with a field for your own and "Use this wording"; the columns stack at 390 px. Neither screen runs the model's checks. Lab marks are a 2 px dotted rule under the range with the reason beside it. A trim uses greying out, not strikethrough.
- **Accept and Dismiss** sit together beside the range, not in a modal, for a suggestion and a Lab mark alike. Accept applies in one revision; Dismiss removes the mark or the suggestion.
- **Motion:** the delete explosion is 160 ms, 10–12 particles, accent-coloured, and never interrupts typing. With reduced motion it is a 120 ms fade. Audio cues are two short tones (660 Hz on switch, 440 Hz on return), opt-in, and suppressed while the device is muted.
- **Keyboard:** `Alt+Shift+A` adds a wording, `Alt+Shift+N` and `Alt+Shift+P` cycle the wordings at the caret, `Alt+Shift+O` goes back to the original, `Alt+Shift+G` greys out the selection or brings it back, and `Alt+Shift+S` puts it aside. Every action is also in the palette.

The rule underneath all of this: **the page must still read as prose**, not as an editing console. If a mark makes the sentence harder to read, it is too loud.

---

## Components

| Component | Rules |
| --- | --- |
| Button | Three variants: solid (one per view), quiet (borderless), danger. Never icon-only without an `aria-label` and a tooltip |
| Input | 1 px `--field-line` edge, no shadow; the focus ring is a 2 px accent outline with 2 px offset |
| The pill | Words and icons in one row on a selection, 32 px (pointer) / 44 px (touch), placed in the margin beside the selection or docked above the phone's keyboard |
| The rail | One mark per chapter, the current one named and accented. Opens to the full contents on pointer or focus: tree rows 28 px tall, indent guides as hairlines, no counts, a drag handle on hover that is always reachable by keyboard (Move up, down, into) |
| The dot | 7 px. One form per save state; never colour alone |
| The notice line | One line of words above the page, with its one action. Never over the text |
| The drawer | Fixed at the right edge, on the table colour, five words as tabs. It opens on the word last used, and on Characters & places the first time; Details is the last word, not the first |
| The word row | 12 px sans, sentence case, no counts, one line. From 1340 px the drawer is 440 px and the five words fit in one row; where it is narrower (316 px, and the phone's sheet) the row scrolls sideways, a flat arrow shows while words run on to the right, and the current word is brought into view. Arrow keys move along it and choose as they go |
| Portrait | A flat shape in the entry's colour with its initial (`kit.css`: 24, 30, 36, 56 and 64 px; a circle for a character, a square for a place, a hexagon for a thing or an idea, a rounded square for a group). Drawn as a small SVG, so the colour needs no inline style. Never a gradient or a photograph |
| The shown-once panel | `.once` in `kit.css`: a hairline panel with a keyline, one line of what it is and one action, shown once and then gone. Used where a feature explains itself the first time |
| Margin note | At most 284 px wide, at least 64 px from the column, on its line; under its paragraph where there is no room |
| Popover | Fixed-position, portaled to `#popover-root`, 6 px radius, one hairline border, no arrow. Never clipped by a scroller |
| Dialog and sheet | Native `<dialog>`, max 560 px (a sheet rises from the bottom on the phone), title, one primary action, Escape and backdrop close, focus trapped. The scrim is a flat wash, not a blur |
| Toast | Bottom-left on wide screens, above the strip on the phone. One line, optional Undo, 6 s, stacking max 3 |
| Index card | On the table: the card colour, a hairline, 4 px radius, no shadow. Held: lifted with an outline and the accent wash, the place it came from left empty. Status is a hairline at the card's head plus its word, never a badge or a colour alone: Idea dotted (2 px), Outline dashed, Draft single, Revise double (3 px), Done solid accent (2 px) |
| Landing line | Where a held thing will go: an accent line in a widened gap, on the table, the braid, the rail and the phone column |
| The shelf | Books as spines (title, kind, colour); the book you were in face out; one pinned; an empty slot for a new book. On the phone, the books lie in a pile |
| Diff | Word-level, insertions as a green wash with a left rule, deletions struck in muted red. A hunk header with Accept and Reject |
| Compare on the page | History's Compare is the chapter itself, read only, never a box in the sidebar: added text underlined with the accent wash (`--accent-soft`), taken-out text struck with a flat grey wash (`--surface-2`), a 2 px accent bar in the margin by each changed paragraph, so the marks do not depend on colour. A notice line in the page's notice container says it is read only and carries Back to my text; Esc does the same. The formatting bar dims and is inert. The drawer holds a three-way control (Read it, Changes by word, By paragraph) and Go back to this version. Styles are `css/compare.css`, fetched with the first Compare |
| Progress | A 2 px ring or a 3 px bar, on the working tables only. Never a donut with a percentage in the middle |
| Heatmap | 11 px squares, one hue, five steps, no red for missed days |
| Command palette | 640 px, centred, 44 px rows, in groups with a section-label heading (Chapters, Write, Revise, Look up, Writing partner, Elsewhere; Characters & places and Other books when words are typed), a match bolded by whole words, the key on the right, a foot of what the keys do |
| Empty state | One sentence, one action, no illustration unless it earns its bytes |

Icons: one inline SVG sprite, 1.5 px stroke, 20 px grid, round caps. Around 40 icons. No icon font.

---

## Motion

| Token | Value | Use |
| --- | --- | --- |
| `--dur-1` | 120 ms | hover, focus, colour |
| `--dur-2` | 180 ms | popover, toast, an edge coming in |
| `--dur-3` | 240 ms | dialog, sheet, drawer |
| `--ease` | `cubic-bezier(.2,0,0,1)` | everything |

- Never animate text layout, width or position while typing. The edges go away on the first keystroke and never move the page.
- No bounce, no spring, no parallax, no skeleton shimmer. A skeleton is a static block.
- `prefers-reduced-motion: reduce` sets all durations to 0.01 ms and disables transforms.
- Page transitions do not animate; the server sends HTML and the browser paints.

---

## Writing surfaces compared

| Surface | Content | Font | Measure |
| --- | --- | --- | --- |
| Rich | Rendered prose being edited | Newsreader, 19 px | 66ch |
| Source | Markdown with syntax highlighting, editable | Plex Mono, 15–17 px | 72ch |
| Bare (`⌥⇧F`) | Rich or Source, with even the rail and the dot hidden | as chosen | as chosen |
| Reading | Rendered prose, read-only, book-like | Newsreader | 62ch |

Each person can set a different face and size for the rich and Source surfaces; the choice is remembered per device.

---

## Copy and tone

- Buttons are verbs: **Save**, **Export**, **Add chapter**. Not "Submit", not "OK".
- **Plain words** for features: "Characters & places", "Other wordings", "Grey out", "Put aside", "Make a manuscript", "Canon". "Ghost", "Alternatives", "Stash" and "Compile" do not appear on any screen; they remain the names in the code. Never "bible".
- **One word for turning a suggestion or a mark down: Dismiss**, everywhere (not Reject, Decline or Refuse; the owner's call, 2026-12-14). A diff hunk in a partner's rewrite keeps Accept and Reject.
- Empty states explain the next action in one sentence: "No chapters yet. Add one to begin."
- Errors state what happened and what to do: "Could not save. Your text is still here. Retrying in 3 seconds."
- No exclamation marks. No "Oops!". No celebration confetti. No emoji in system copy.
- Numbers are formatted with the person's locale but never abbreviated in the editor ("42,318", not "42k").
- Destructive confirmation names the thing: "Delete chapter 12 and its 14 versions?" with the action **Delete**, not **Yes**.

---

## Accessibility

The standard, the automated audit (`make a11y`), the manual release checklist (not yet run) and the known gaps are in [ACCESSIBILITY.md](ACCESSIBILITY.md); this section is the design rules it tests.

- Every interactive element is reachable and operable by keyboard, in a logical order, with a visible focus ring that is never removed without replacement.
- **Nothing is only on hover.** Every edge (the top bar, the drawer, the rail's contents, a margin note) is reachable by Tab and by its key, and `Esc` shows them all.
- The rail's contents are a real `role="tree"` with arrow-key navigation; drag has a keyboard equivalent (Move up, down, into). Cards and the braid can be picked up, moved and put down with the keyboard.
- The save state and the word count are announced through a polite live region, debounced so a screen reader is not spammed. The dot's state is also its words.
- Comment anchors and diff hunks have text alternatives; colour is never the only signal.
- The editor's decoration layer is `aria-hidden`; the editing surface carries the accessible name and the document's language.
- The rich editor is fully keyboard-operable: every mark, insertion and the Source toggle has a command. If a screen reader struggles with the rich surface, the Source view is a real, editable fallback.
- Zoom to 200% without horizontal scrolling on a 1280 px viewport.
- Target size 44×44 px on touch, 32×32 on pointer.
- The edge of a field is `--field-line`, at least 3:1 against the page; hairlines separate things and are never the only mark of a control. Placeholders are `--muted`.
- Forced colours: each state is also a shape. Where you are is underlined, what is chosen is outlined, the focus ring is an outline (a shadow is dropped by the system).
- Reduced motion, high contrast and the dyslexia-friendly font are settings, not media queries alone.
- Focus is restored after dialogs, sheets and edges close, including after an htmx swap.

---

## Editor mode

Editor mode is a second way of looking at the same book, for the editing and review passes, built in I6 ([plans/INSTRUMENT.md](plans/INSTRUMENT.md), section 5):

- a binder of full titles on the left, and the chapter's cast, opening in place to the full entry;
- every mark in the margin at once, each with a small letter-and-number key (E1, W2, S1, C1) that takes no width in the text, and "Show in the margin" to hide a kind;
- suggestions as tracked changes with Accept and Dismiss, change bars since a version, an edition compared on the page.

It is switched by **Write · Edit** in the top bar and by `⌥⇧E`, remembered per person per book. The page column, the type and the place in the text do not move when it switches. It keeps the one moss accent; kinds of marks are told apart by form, never by new colours.

As built, the mockup differs in two places. The left column is as wide as the room left of the title, between 264 and 396 px (the mockup draws 396 px only); where the page leaves less than 264 px, the rail and the drawer stay the sheets they always were. And Write · Edit is in the bar from 1440 px only, and not while a sprint is running: below that, where the six section words need the bar, the switch is a line in the account menu (the key and the palette work at every width). Nothing of the book is kept in the browser for the mode; the server draws it from the preference.

Below 1280 px, or where the page leaves less than 240 px beside the text, nothing of Edit sits in the text's flow (AGENTS.md, invariant 8): the notes are closed to the eye and the open one is an overlay under its paragraph, and the card for Show in the margin, the suggestions waiting and Compare is a control at the foot of the window. The keys are small, muted and raised into the line gap above the first letter of each mark, so they never touch a letter.

**The seam**, which every Instrument phase keeps:

1. One margin anchor model: every mark is an anchor in the text with a note from one server fragment. Writing mode opens one note on demand; editor mode lays them all out with a small script added on top.
2. One tree partial, rendered as the rail and as the binder.
3. One entry fragment, used by the drawer, the cast panel and the entry page.
4. Every route and op behind comments, suggestions, versions and compare, the Lab, the entity scan and edition diffs stays, even where writing mode hides its screen.
5. The mode is a class on the body (`mode-edit`), stored per person per book through `prefs.set`. The server renders the same HTML for both.

---

## What we take from quire, and what we do not

**Take:** the paper-like restraint, a Markdown Source view beside a typeset surface, dimmed paragraphs, typewriter scrolling, a warm light theme and a true dark theme, the command palette as the primary navigation, editor font and measure as first-class settings, a calm settings page.

**Do not take:** the desktop-app window chrome, the file-tree-as-whole-mental-model, the "every note is a file" constraint as the only storage story, the Android-native app, the 14-theme carousel (six is enough; more is a maintenance tax).

See [RESEARCH.md](RESEARCH.md) for the full list of what came from where.
