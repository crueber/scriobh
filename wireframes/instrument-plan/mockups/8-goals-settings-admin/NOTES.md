# Family 8: goals, settings, admin

31 screens, each shot in light, dark, desktop and 390 px. No horizontal overflow on any. Shots: `wireframes/instrument-plan/shots/8-goals-settings-admin/`. Build: the pages are plain static HTML; `family.css` holds what the kit lacks (about 190 lines, tokens only).

Figures used on every screen, so they agree: The Long Slack 71,240 words of a 90,000 target, deadline 31 March 2027; 197 words added today; daily goal 300; streak 8 days; 9,755 words in 30 days. People: Ione Calderwick (administrator), Maeve (writer), Ruth (reader).

## 1. The screens

“Shot” is `today/<file>.png`. All screens are **restyled** unless marked.

| File | What it shows | Inventory and routes | Today shot |
|---|---|---|---|
| `book-menu.html` | The ▾ book menu open, all eight items | F-150 entry; brief’s book menu | none (moved) |
| `book-goals.html` | Today figure, daily goal, book target and pace, own target, shared target, 30-day calendar, weekly table | F-150, F-153, F-1116; `/p/{slug}/goals` | 63 |
| `book-details.html` | Title, subtitle, author, kind, colour, passphrase row, delete | brief’s “Book details”; **new** (no screen today) | none |
| `book-ai.html` | Writing partner for one book: mode, providers, what it may do, hiding names, caps, style guide, never send, use, kept chats | F-652; `/p/{slug}/ai` | 57 |
| `book-ai-off.html` | The same page with the server’s switch off | F-813 | 57 (variant) |
| `book-passphrase.html` | Passphrase, protected state: what it does, change, options and approved keys, take off, forgotten | F-955; `/p/{slug}/passphrase` | 56 |
| `book-meaning.html` | Search by meaning on: status, pause, rebuild, delete the index | F-963; `/p/{slug}/semantic` | none |
| `book-meaning-enable.html` | What would be sent, remote warning, typed host, turn on | F-963 | none |
| `studio-today.html` | Four period tiles, streak with the one primary, goals, 24-week days, 30-day words | F-1100, F-512, F-1105; `/studio` | 64 |
| `studio-goals.html` | Active goals, new goal form | F-1104; `/studio/goals` | 67 |
| `studio-goal.html` | One goal: change, past weeks, changes | F-515; `/studio/goals/{id}` | 68 |
| `studio-sprints.html` | Start form, statistics, when they ran, recent | F-1108; `/studio/sprints` | 69 |
| `studio-sprint-running.html` | A sprint running: clock, words so far, stop, set aside | F-1108 | none |
| `studio-data.html` | Compare, when you write most, words by book, export | F-1107; `/studio/data` | 66, plus panels moved from 64 |
| `studio-card.html` | Make a card, the link shown once, your cards | F-1112; `/studio/card` | 65 |
| `progress-card.html` | The public card page, no frame | F-1113; `/card/{token}` | 89 |
| `settings-account.html` | Name, time zone, language, signed-in devices | F-004, F-006; `/settings` | 70 (top, bottom) |
| `settings-appearance.html` | Colour mode, six themes, type on the page with live sample, density, motion, language | F-286, F-005 (type); `/settings` | 70 |
| `settings-writing.html` | Save after, typewriter, dim, count in the top bar, Alt+Shift+F note | F-005 | 70 |
| `settings-studio.html` | Progress email (waiting to confirm), nudges | F-1114, F-1110 | 70 |
| `settings-mail.html` | Kindle address, email digest | F-950, F-249 | 70 |
| `settings-partner.html` | Providers (one open to replace a key), which books may use them, use this month, the server’s switch and caps | F-650; `/settings/ai` | 71 |
| `settings-agents.html` | A key made and shown once, key list, make a key | F-008; `/settings#keys` | 70 (bottom) |
| `settings-agents-connect.html` | Address, tool set, configuration to paste, what a key sees, groups, never | F-787; `/settings/mcp` | 72 |
| `settings-desktop.html` | How you sign in, a model on this computer, a note on native dialogs | F-390, F-1136 as links; desktop only | none |
| `admin-users.html` | People table, filter, Switch off… | F-713, F-714; `/admin/users` | 79 |
| `admin-users-disable.html` | The own confirmation page, typed name | F-714; `/admin/users/{id}/disable` | none |
| `admin-quotas.html` | Limits, per-person use | F-716; `/admin/quotas` | 80 |
| `admin-diagnostics.html` | Bundle and download, what it holds now, queues | F-715; `/admin/diagnostics`, `/download` | 81 |
| `admin-mail.html` | Relay (password is Set / Replace), on or off, test, allowed domains, queue | F-947; `/admin/mail` | 82 |
| `admin-pandoc.html` | State, settings, test, formats | F-952; `/admin/pandoc` | 83 |
| `admin-backups.html` | Back up now, list, download, secret-key and restore notes | F-323; was `/settings#backups` | 70 (bottom) |

## 2. Decisions

- **Numbers live here on purpose.** Today, goals and Data are the places for counts. Nothing else gains a counter.
- **Never a failure mark.** No danger colour, no down arrow, no “missed” anywhere in Goals. A week that fell short has a blank Result; a week that was met says “Met” in the accent. The calendar has no red cell: an empty day is the table colour. Net words are gone from goal cards and the book’s Goals page. They remain as one quiet row, “Net words, for the record”, in Studio, Data, because Data is a working table.
- **Today got shorter.** It was about 2,850 px. Moved, not dropped: “when you write most”, “words by project”, and the “last three weeks” line to Data; the sprint start form to Sprints. Studio’s nudge row stays, as a line under the words. The chart and calendar have text and table links beside them.
- **One primary per screen.** Today: “Write 103 more words”. Forms with a Save: that is the primary; the secondary is a plain button.
- **The book’s own pages share one side list** (`This book`: Goals, Details, Passphrase, Writing partner, Search by meaning, Webhooks, Import). The ▾ menu opens each. Webhooks and Import are drawn by others; they sit in the list so the list is complete.
- **Settings side list gained “Account”** (profile F-004 and signed-in devices F-006), which the brief’s list had no home for. Order: Account, Appearance, Writing, Studio, Mail, Writing partner, Agents & MCP, Desktop.
- **Appearance holds type** (font, size, line length, line height, with the live sample), as the brief says; Writing holds behaviours (save after, typewriter, dim, count).
- **Themes:** six swatches, split into light and dark rows as today’s picker is. High contrast is in both rows and is **new**: no such theme exists today (only forced-colours CSS). Swatches carry their own hex values, the one place colour literals appear; Sepia, Slate, Moss are the real values from `themes.css`.
- **Secrets are write-only.** A secret is a row: dot, “Set” or “None needed”, then Replace. Never a value, never “ends in …” (dropped from provider cards and key lists). Shown-once moments: a new API key (`settings-agents`), a new progress card link (`studio-card`), both in a bordered `.once` block with Copy. The relay password (`admin-mail`) and a provider’s key (`settings-partner`) are Set / Replace rows.
- **Plain words.** Canon to “the Canon” or “characters and places”; Compile to “Make a manuscript”; project to “book”; AI to “Writing partner”; provider kinds named by what they are (a model on this computer, a hosted service), not by product. Example key name is “For the research agent”.
- **Admin side list** has the brief’s five plus Backups, which today’s admin tabs already link. Under “On other pages”, “Writing partner for the server” points to the admin block that now sits at the foot of Settings, Writing partner.
- **Admin disable** keeps today’s own page, drawn as a danger sheet in the page with a typed name.
- **Settings, Desktop** invents nothing: today the update question, Restart to Update, open-a-link and data-folder-in-use are native dialogs. Words only (see below). The page is two links into pages the Entry family draws.
- **Native dialog words** (drawn by the shell, quoted from `desktop/shell/dialogs`, not by us): “Open this link in your browser?” (Open, Cancel); the update question with “Check Automatically” and “Only When I Ask”; “Keep Writing” and “Update Anyway”; “Scríobh could not start”; “Scríobh has stopped”; “Scríobh is already running”; “Scríobh cannot look in its data folder”.
- **Long pages on a phone.** `admin-mail`, `book-ai` and `settings-partner` run past the shoot script’s 3,200 px cap at 390 px, so their phone shots stop short. Desktop shots are whole.

## 3. Not drawn

- **Webhooks** (F-784): another designer. It is a line in the book menu and the side list.
- **Add a provider form** (F-650): the same fields as the edit card (kind, name, address, key as Set / Replace, default model, who may use it, in use) in an open card under “Add a provider”. The key field is a plain write-only box on add.
- **Passphrase when none is set**: same page, only the “Set a passphrase” form instead of the change, options, remove and forgotten blocks.
- **Search by meaning**: the paused and failed states, and an empty-index state. Same status block with a state mark.
- **Provider Test results**, **Mail test result**, **Pandoc test result**: a one-line state under the button.
- **Calendar and chart as tables** (F-512, F-1105): the “figures as a table” links are drawn; the tables are the kit’s `.tbl`.
- **Compare two books / other dates** (F-1107): the closed disclosure is drawn.
- **Shared book target** (F-150, owners): closed disclosure drawn.
- **Empty states** for goals, sprints and cards: one line and one action, the kit’s `.empty`.
- **Admin users paging**, filter result states, and a disabled row (a quiet row with a “Switch on” word).
- **The sign-out-with-unsaved-text question** (F-006): the library family’s armed-confirm pattern.
- **Sounds** (brief): not built today.
- **Backups restore**: a command, shown as text.

## 4. Kit requests

Add these to the kit; each is small and used on more than one screen:

- `.bar.lib` and `.wm`: the header outside a book (wordmark, Library · Studio · Canons · Search · Settings, Admin, Find, account). Used by every non-book screen in this family.
- `.fig`, `.figs`, `.facts`, `.kv`: a serif figure, a row of figures, label and value rows. The place numbers live.
- `.goal` / `.gn` with `.prog.t`: a goal as title, where, figures, one hairline.
- `.secret` (Set or Not set with Replace) and `.once` (shown once with Copy): needed wherever a secret exists.
- `.state` (on, off, wait, warn, bad) and `.band` (a quiet left-ruled note, replacing today’s `.ml-note` and banners).
- `.cal`, `.mcal`, `.plot`, `.bars`: the day calendar, the month calendar, the line chart, bar rows. Flat fills only, no red.
- `.cols-2` (two panels, one column on a phone), `.split .main` width, `.r .t + .acts` pushed right.
- `.mark-new` for the “new” tag in the plan itself.

## 5. Landing on the code

Rough sizes; the writing page’s CSS budget is untouched (none of this loads on it).

- **CSS:** one new `web/static/css/instrument-pages.css` of about 260 lines (the kit’s part 2 plus `family.css`), gzip about 4 KB, loaded on section pages only. It replaces `goals.css` (about 150 lines), `studio.css` (about 330), most of `mail.css`, `admin.css`, `connect.css` and the settings block in `app.css`; net down about 300 lines.
- **Templates:** `goals.html`, `studio*.html` (6), `settings.html` (split into partials per side word, so one page per word; today it is one 10 KB page), `mcp.html`, `admin*.html` (5), `passphrase.html`, `semantic.html`, `progress-card.html`. About 30 small edits and one new template, `book-details.html`, with the `project.update` op already there.
- **JS:** none new in the shell. `aiadmin.js` (providers and per-book policy, drawn by script today) must render the new card and band markup; about 60 lines changed, no growth. `connect.js` (copy buttons) stays. `themes.js` gains the High contrast theme: two token blocks in `themes.css` and a swatch each, about 50 lines of CSS; checked by `scripts/check-contrast.py`.
- **Server:** Studio’s Today moves three panels to Data (template only). No op changes except if Book details writes title, subtitle, kind and colour through `project.update`, which then needs `make skill`.
- **New (listed for the plan):** High contrast theme, Book details screen, Alt+Shift+F, sprint clock in the top bar, “Account” word in Settings, Backups moved under Admin.
