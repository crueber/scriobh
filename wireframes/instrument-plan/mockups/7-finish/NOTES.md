# 7-finish: notes

Family: Finish. Second-level words: Manuscript · Cover · Editions · Export & backup · Kindle & mail · Website · Git (a link only, drawn by the Git family). Book: *The Long Slack*, Ione Calderwick, 71,240 words. Every file links `../../kit/instrument.css` and `family.css` (one sheet, tokens only). Shots are in `../../shots/7-finish/` (light, dark, desktop, phone). Checked at 390 px with no horizontal overflow, with a separate checker, since the shoot script's flag does not fire under mobile emulation.

## The screens

"Today" is the shot id of the screen as it is now. "Kind": new, restyled, moved.

| File | What it shows | INVENTORY / route | Today | Kind |
|---|---|---|---|---|
| `manuscript.html` | Make a manuscript, start: format list, what goes in, left out, how it will look, empty preview | F-709, F-231; `/p/{slug}/compile` | 43-finish-compile | restyled |
| `manuscript-format.html` | Choosing a format (standard manuscript, paperback PDF, EPUB, Word, Markdown, Pandoc formats), saved presets, name box | F-709 | 43-finish-compile | restyled, the format list is new |
| `manuscript-options.html` | Options by group, contact block form | F-709, F-711 | 43-finish-compile | restyled |
| `manuscript-preview-shunn.html` | A real Shunn manuscript page, two pages side by side | F-398 | 145-finish-compile-preview | restyled, two pages is new |
| `manuscript-preview-print.html` | Printed page at trim: first pages, a chapter-opening spread, printer's checklist | F-398, F-790 | 145-finish-compile-preview | restyled, the opening spread is new |
| `manuscript-making.html` | Making the file, with a hairline progress | F-709 | 43-finish-compile | restyled, hairline is new |
| `manuscript-made.html` | The result: download, what was made (manifest, hashes, left out), download again | F-399, F-231 | 43-finish-compile | restyled |
| `cover.html` | Cover: generated or picture, shapes, trim, alt text, drop zone | F-1204 | 44-finish-cover | moved out of Compile, restyled |
| `cover-wrap.html` | Full wrap picture, measured size, spine, dpi, guides | F-1204 | 44-finish-cover | restyled |
| `cover-print.html` | Paperback measure: paper, pages, bleed, spine, wrap size, drawn flat with guides | F-694, F-793 | 43-finish-compile | moved from Compile, restyled |
| `cover-conflict.html` | "Yours" and "saved" side by side, warnings, clear | F-1204 | 44-finish-cover | restyled |
| `editions.html` | Imported books, one row each, what to do first | F-992; `/p/{slug}/editions` | 59-finish-editions | moved from Review & share |
| `editions-none.html` | Empty state | F-992 | 45-finish-editions-none | moved, restyled |
| `edition.html` | One edition: facts, checksum, original file, chapters as read | F-992; `.../editions/{edn}` | 60-finish-edition-detail | moved, restyled |
| `edition-changes.html` | Changes since this edition: chapters, statuses, guessed pairings | F-996; `.../diff` | 61-finish-edition-diff | moved, restyled |
| `edition-changes-chapter.html` | One chapter's word-by-word differences, Suggest, Put this chapter back | F-996 | 61-finish-edition-diff | moved, restyled |
| `editions-compare.html` | Two editions, picker above the result, no Suggest or Put back | F-996; `.../editions/compare` | 62-finish-editions-compare | moved, restyled |
| `export.html` | Export & backup as a screen: starting points, every choice, what you will get | F-712 | sheet, no shot | sheet became a screen |
| `kindle.html` | Send to Kindle, ready, with log | F-238, F-951; `/p/{slug}/kindle` | 46-finish-kindle | restyled, joins the Compile section |
| `kindle-preview.html` | What will be sent, the leaves-this-server warning, single use | F-238 | 46-finish-kindle | restyled |
| `mail.html` | Settings › Mail: Kindle address, email digest, and the same when mail is off | F-950, F-249 | none | drawn once, see Decisions |
| `website.html` | Status, armed publish, warnings, posts, pages, left out, one document's settings open, a small front page | F-780, F-781, F-782 | 47-finish-site | restyled, front page is new |
| `website-options.html` | All site options, five link colours | F-783 | 47-finish-site | restyled |
| `website-off.html` | Publishing switched off | F-780 | 47-finish-site | restyled |

## Decisions

- **Editions moved to Finish.** INVENTORY puts them in Review & share because the diff makes suggestions. They are imported books, and the question they answer is "what changed since the file I was handed", which is closing-the-book work. Suggest stays on the chapter page where it works today.
- **An edition is an imported book, not a made file.** The list says so, and there is no history of manuscripts. Make a manuscript records its own files; those show in `manuscript-made.html`.
- **Compare is not Changes.** `editions-compare.html` has no Suggest and no Put back, as in the code. Both are only on the chapter page of Changes since this edition, with the keep-a-version note.
- **Words added and removed are two figures,** never a net one.
- **Guessed pairings are labelled** with their confidence and ask to be checked.
- **Kindle left the Compile page.** The Compile section (F-951) and the Kindle page are one screen under Kindle & mail. Cover is no longer a section of the Manuscript page either; the paperback measure (F-694, F-793) went to `cover-print.html`.
- **Export is a screen,** and the same body opens as a sheet from the book's menu. The three starting points only set the choices. Words are plain: put aside, greyed-out text, other wordings, left out of the manuscript.
- **The Kindle address and the digest live in Settings.** `mail.html` is drawn so the link has somewhere to go, and takes the Settings family's side list and header when they are drawn; its last block shows the mail-off state. Kindle & mail in a book links to it.
- **The leaves-this-server warning is a flat warning outline with words in caps.** It is the one loud thing on its page.
- **Progress is one hairline** with the same single status line as today. No invented stages.
- **Paper is `--card` on `--table`.** Cover art is flat inline SVG with token fills.
- **Numbers agree across files:** chapters 17,310 / 17,860 / 18,020 / 18,050; Shunn about 289 pages; print 6×9, 272 pages, spine 0.613 in, wrap 12.863 × 9.25 in.
- **Wording that is mine, not the code's:** the reasons under "Left out" (the code has keys), and the three starting points on Export.

## Not drawn

- **Git** (F-940, F-355, F-361, F-356, F-357, F-944, F-945, F-221): the Git family draws them. Git is a link in the words.
- **Server backups** (F-323): Settings and Admin. `export.html` links there.
- **Kindle off and no-address states:** said in words on `kindle.html` and `mail.html` only.
- **Preset delete confirm:** uses the kit sheet. The name box is in `manuscript-format.html`.
- **Edition download, and the browser's save dialog.**
- **One edition with a failed import,** and the over-limit message (10 editions, 50 MB): the limits are in the text on `editions.html`.
- **Cover upload errors** beyond the conflict screen.

## Kit requests

1. Cover and book colours: the cover has eight backgrounds, the kit six `--b*`. I used `--b1`..`--b6` plus `--ink2` and `--ink3` for Peat and Heather.
2. Site link colours: five (Moss, Slate, Sepia, Meadow, High contrast) in light and dark forms. I mapped them to `--b*` and `--ink`; they want named tokens.
3. A paper token for page previews (I use `--card`).
4. A definition list for facts (`.facts`).
5. A hairline indeterminate progress.
6. A radio-list component for formats (`.fmt`).
7. Kit `.num` is scoped to the bar and tables; a general one is needed for figures in running text.

## Landing on the code

- `compile.html` is split: a screen for choosing and making (`compile.html`), the format list (new partial), the options partial, and the preview markup. The Cover section moves to `cover.html`; the Kindle partial (`compile-kindle`) is removed. About 400 lines of template move, 150 are new.
- `cover.html` takes the paperback measure and its drawing from `compile-print.js` (the measure form, about 60 lines of markup).
- `editions.html`, `edition.html`, `editiondiff.html`: restyle, links in the words change. Routes do not.
- `project-export` becomes a page with a sheet variant, one template, about 120 lines.
- `kindle.html` takes the Compile Kindle section. `settings-mail` is the home of the address and digest.
- `site.html` restyle, plus a small front-page sketch rendered server-side from the same data (about 40 lines).
- CSS: `family.css` is 32 KB raw, 6.4 KB gzip as a whole sheet; much of it is the Shunn and print page drawing and would go with the compile screen. The writing-page budget (26.5 KB gzip) is not touched: none of these are on the writing page.
- JS: no new shell JS. The two-page preview and the hairline progress are CSS and the existing compile scripts. Shell budget (40 KB gzip, about 35 used) is not affected.
- Routes and ops do not change. i18n: the new strings are the starting points on Export, the format list descriptions, and the Settings link lines.
