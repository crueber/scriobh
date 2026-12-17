# Family 6: Review and share (with Git and webhooks)

28 HTML files and `family.css`. Every file links `../../kit/instrument.css` first, then `family.css`. Tokens only: no colour literal, no gradient, no shadow. Both themes, 1440 and 390 px, no horizontal overflow in any shot (the one wide thing, the push manifest, scrolls inside its own frame). Shots are in `../../shots/6-review-share/`.

Words used: Review has four words (Comments, Reading copy, Share links, People). Git is drawn under Finish with a segmented row, Status, Remotes, Release, Publish. Webhooks hang from the book menu. “Dealt with” for resolve, “Refuse” for reject, “greyed-out” text, “other wordings”, “the Canon”, “book” (never project), “make a manuscript”.

## 1. The screens

“Today” is a file in `wireframes/instrument-plan/today/`. N = new, R = restyled, M = moved.

| File | What it shows | Inventory and routes | Today | |
|---|---|---|---|---|
| `comments.html` | Comments across the book, by chapter, in book order. Filters: Open, Dealt with, Mine, Mentions me; From, Kind, Words; chapter chips. A lost-words thread. Comments / Suggestions toggle. | F-703, F-1287; `/p/{slug}/review` | `094-review-queue.png` | R. “Dealt with” filter is N here |
| `comments-suggestions.html` | The second state of the same page: four suggestions, one stale, one from a Word file. Accept or Refuse. “Accept the suggestions in The Gauge” staged plan, Cancel focused, one skipped for overlap. | F-137; `#rq-sug` | `094-review-queue.png` | R |
| `comments-all.html` | Sheet “Deal with these comments”: a preview plan, Cancel focused. | F-140; `#rq-plan` | `094-review-queue.png` | R |
| `reading.html` | Reading copy: place notice, tools row, contents menu, Ruth’s comment and a suggestion in the margin, pager with ← K and → J. | F-054, F-700; `/p/{slug}/read`, `/read/{docid}` | `038-write-reading-view.png`, `096-review-read-chapter.png` | R. Contents drop per-chapter word counts (M: reading view lives here, not in Write) |
| `reading-keys.html` | The keyboard path: keys strip always visible, caret paragraph, a selection with the C / S pill, the comment composer in the margin. | F-701, F-700 | `096-review-read-chapter.png` | R. Keys strip always shown is N |
| `reading-suggest.html` | Suggesting on: Replace, Delete, Before, After composer. | F-702; `suggest.js` | `096-review-read-chapter.png` | R |
| `share-links.html` | Link shown once, four links (Works, Expired, Revoked) with usage, one open to change, revoke armed in place. | F-706; `/p/{slug}/share` | `105-finish-share.png` | R |
| `share-link-new.html` | Make a link: read or comment, whole book or chosen parts (tree), passphrase, expiry, download, greyed-out text. | F-706 | `105-finish-share.png` | R |
| `people.html` | Roles explained, members, change role, armed Remove, add by email with the Canon choice. | F-240; `/p/{slug}/people` | `073-characters-people.png` | R, M (lives under Review) |
| `reader.html` | `/s/{token}`: the public page. Account-less header, contents, text, margin comments, Comment / Suggest a change pill. | F-707; `/s/{token}` | `138-entry-share-read-link.png` | R. Suggest a change is N |
| `reader-comment.html` | A reader’s composer (Comment or Suggest a change), their own sent suggestion with Withdraw. | F-707 | `137-entry-share-comment-link.png` | R, N |
| `reader-unlock.html` | Passphrase gate with an error. | F-707 | `138-entry-share-read-link.png` | R |
| `card.html` | `/card/{token}`: the index card of figures, the same again as text, download. | F-1113; `/card/{token}` | `140-entry-progress-card.png` | R |
| `empty-states.html` | Eight empty states (comments, filtered, suggestions, no chapters, no links, no remote, no pushes, no webhooks) and the “link is not available” page. | F-703, F-137, F-054, F-706, F-940, F-784, F-707 | `139-entry-share-gone.png` | R |
| `git.html` | Status: remotes rows, “Up to date.”, facts, six-entry push history. | F-940, F-355; `/p/{slug}/git` | `106-finish-git.png` | R |
| `git-pushing.html` | A push running: headline, Cancel, progress line, four steps. | F-355 | `106-finish-git.png` | R. Steps and bar are N |
| `git-refused.html` | The host has other commits: two ways forward (look first; replace with typed confirmation). | F-355, F-356 | `106-finish-git.png` | R |
| `git-force.html` | Force push sheet: remote name typed, button off until it matches, bundle path. | F-356; `/p/{slug}/git/force` | `109-finish-git-force.png` | R |
| `git-secret.html` | Secret-scan stop naming the file and the rule, Mark as fine, the marked list. | F-357 | `106-finish-git.png` | R |
| `git-push.html` | One push: commit, message, what changed in words, SHA-256 manifest. | F-361; `/p/{slug}/git/pushes/{pid}` | none (new page for today’s detail) | R |
| `git-connect.html` | Add a remote: presets, name, address, what it carries, branch, when to push, author, signing. | F-940 | `106-finish-git.png` | R |
| `git-setup.html` | Setup in three steps: deploy key, host key compared and accepted, test. | F-940 | `106-finish-git.png` | R |
| `git-remote.html` | One remote: side list of Settings, What it carries, Signing, After a push, Markdown copy, Remove. | F-940, F-221 | `106-finish-git.png` | R |
| `git-release.html` | Release an edition: format, preview, publish the asset. | F-945; `/p/{slug}/git/release` | `108-finish-git-release.png` | R |
| `git-publish.html` | Publish to a repository: account, repository, plan with left-out list, typed name for a public one. | F-944; `/p/{slug}/git/publish` | `107-finish-git-publish.png` | R |
| `webhooks.html` | List with state in words, one open to change, rotate, armed delete; delivery log with filters and Send again. | F-784; `/p/{slug}/webhooks` | `112-finish-webhooks.png` | R, M (book menu, not a section) |
| `webhooks-new.html` | Secret shown once, then the make-a-webhook form. | F-784 | `112-finish-webhooks.png` | R |
| `webhooks-menu.html` | The book menu open on Webhooks over the empty state. | F-784 | `112-finish-webhooks.png` | M |

28 files against an estimate of 16 to 22. The extra six are the Git screens that are each a different state a person meets (pushing, refused, secret, setup, remote) and the empty-state sheet.

## 2. Decisions

- Review has four words and Suggestions is a state of Comments (a toggle), not a fifth word. “Dealt with” is the filter name for resolved. It exists today only in the reading margin; the queue gains it.
- The reading copy drops the per-chapter word counts from its contents (counts at rest). The reader’s page keeps a small “n words” per chapter because a reader weighs a long read.
- The reading copy shows its keys strip all the time (`]` `[`, C, S, M, R, X, N, ← →) so the keyboard path is found without help.
- On a phone a margin note sits under its paragraph (kit `.notes`). The paragraph never changes width.
- The public page is the quiet face: a plain `.pubhead` with the book and author, no bar, no account links, paper and one page of text. Same tokens, both themes.
- Suggestions are the reader’s too: the `/s/{token}` pill offers Comment or Suggest a change. Today a link reader can only comment. This is new (see Landing).
- Git sits under Finish as four sub-words in a `.seg` row: Status, Remotes, Release, Publish. Today it is one very long page. Status is the page you land on.
- A push shows steps (check for secrets, build the commit, send, the host accepts) with a progress line. The server already passes through those states; today the page says only “running” with Cancel. This is new.
- Danger is quiet and always in place: Remove, Delete and Revoke arm an inline row with Cancel first. Force push is the only sheet, with a typed name and the bundle path shown before the button turns on.
- Public repository publishing and force push both need a typed name. Nothing is chosen for the writer: audience has no default.
- Webhooks live in the book menu, not in a section, as today. Only the owner sees them.
- Secrets are never shown after the first time. The hint (`whsec_c71…`) is the only trace.
- Counts appear only where they are the point: the filter facets on Comments (Open 6, Dealt with 4) and the Comments / Suggestions toggle. They are the queue’s own tally, not a counter at rest on a page of text. If that reads as too much, drop them from the toggle first.
- Nothing animates. The progress line is a width, set from the server’s state each poll.

## 3. Not drawn

| What | Why | Where it would go |
|---|---|---|
| Editions and the edition diff | Belong to Finish by the brief | Family 7 |
| Import from a Git repository (F-358) | Library family. `git-refused.html` links to it | Family 3 |
| `/card/{token}/card.svg` and `.json` | Drawn by the server, not a page | Server renderer |
| The progress card maker (F-1112) | Goals family; only the public page (F-1113) is here | Family 8 |
| Share page without JS (noscript line), print view | Plain text with no layout choice; print uses reading-copy type | Print rules in `read.css` |
| Static site and Kindle | Finish | Family 7 |
| The book menu itself | Belongs to the book-menu mockup; only the Webhooks row is shown selected | Family 2 or 3 |
| Writing-view comment drawer (F-1287 attach and keep) | Writing view family; lost thread is shown on `comments.html` | Family 2 |

## 4. Kit requests

Everything below sits in `family.css` today and could be promoted.

1. `.btn.focus`: the focus ring on a button, for a Cancel that opens focused.
2. `.facts`: a definition list (label above or beside the value) for commit, remote and push facts.
3. `.status`: a state sentence, dot, headline, one line of help, actions at the right.
4. `.th` and `.sg`: a comment thread card and a suggestion card (who, when, quote, body, actions).
5. `.compose`: the margin composer that sits beside a paragraph (and under it on a phone).
6. `x-n`: an inline-aside element for margin notes inside a paragraph. A `div` or `p` inside a `p` closes it. A `.note` variant that is valid inside a `p` (a `span`) would remove the trick.
7. `.pubhead` and `.pubfoot`: the account-less header and footer for public pages.
8. `.pl`: push list row (state dot, headline, meta, “What was sent”).
9. `.armed`: the in-page confirm row for Revoke, Remove, Delete.
10. `.once`: the shown-once panel for a link or a secret, with Copy.
11. `body.sheeted`: for a mockup of a sheet, one screen with the scrim over it.

## 5. Landing on the code

Templates (sizes today): `review.html` 10 KB, `read.html` 5.8 KB, `share-links.html` 9.4 KB, `share.html` 3.2 KB, `share-gone.html` 0.3 KB, `people.html` 5.9 KB, `git.html` 5.6 KB, `git-push.html` 3.4 KB, `git-force.html` 0.6 KB, `publish.html` 18.8 KB, `release.html` 4.3 KB, `webhooks.html` 13 KB, `progress-card.html` 1 KB; with `partials/git-*.html` and `release-live.html`. About 80 KB of template to rework. Most is class renaming and moving blocks; the real changes:
- `git.html` splits into Status, Remotes (list, connect, setup, one remote) with the `.seg` row. New templates for `git-connect`, `git-setup`, `git-remote`. Routes stay; add `?tab=` or sub-paths. About +6 KB net.
- `partials/git-live.html` gains the steps list and progress width. States already exist; no new op.
- `review.html` gains the “Dealt with” filter. One query parameter on the review route; the data is there.
- `share.html` gains the Suggest a change tool.

CSS: the per-page sheets `review.css` (11 KB), `share.css` (7.4 KB), `git.css` (10 KB), `publish.css` (2.1 KB) and `read.css` (4.8 KB), 35.6 KB raw, are replaced by one `instrument-review.css` of about 18 KB raw (this `family.css` is 17.8 KB raw, with the mock-only rules removed it will be near 14 KB), about 3.5 KB gzip. It is served on these pages only. The writing-page CSS (26.5 KB gzip) is not touched.

JS: no framework change. `review.js` (47 KB raw, not in the shell budget; page script) keeps its keys; the strip is markup only. `suggest.js` (18 KB) is reused for the share page; `share.js` (24 KB) gains a small mode switch (about 1 KB gzip) and posts through the same suggest op. `git.js` (3.7 KB) gains polling of steps (about 0.4 KB gzip). The shell budget (40 KB gzip, about 35 KB used) is not affected: all of these are page scripts, not shell.

Ops: suggesting from a link is the only change that touches an op. If the suggest op does not accept a link-holder as an author, it needs one new auth rule (link, comment scope) and then `make skill` and the Authz sweep. If it already does, this is UI only. To check before building. The “Dealt with” filter and push steps need no op.

Rough size: 2 to 3 days for the Review and Share templates and CSS, 2 for the Git split and publish, 1 for webhooks, 1 for the reader’s suggestion path and its test, and a day for 390 px, keyboard and contrast passes.
