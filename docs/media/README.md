# README media

The screenshots and the demo video used by the README (and free to reuse on a landing page). Everything shown is invented: a small novel called *The Long Slack* by an invented author, with an invented Compendium, comment and writing history. No real person, account or host appears in any of it.

Made by `node scripts/readme-media.mjs` from a seeded throwaway instance (`scripts/readme-seed.mjs`); see "Remaking them" below. File names are stable: link to them by name.

## The video

| File | What it is |
| --- | --- |
| `demo.webm` | The 50-second demo, 1280x720, VP8, no sound. The file to play. |
| `demo.mp4` | The same video as H.264 (`yuv420p`, `faststart`), for a player or a browser that wants MP4. |
| `demo.webp` | An 800-pixel animated WebP of the same video. It plays inside a README, where GitHub will not play a `<video>`; link it to `demo.webm`. |
| `demo-poster.png` | One still of the writing view, 1280x720, for a `<video poster>` or a social card. |

The demo: the library, opening a project, typing a sentence, cycling an alternative wording in place, the outline, the Writing Studio, and compiling an EPUB, with a caption for each step.

## The screenshots

Desktop shots are 1440x900. Each comes in a light and a dark theme: `NAME-light.png` and `NAME-dark.png`.

| Name | What it shows |
| --- | --- |
| `library` | The library: a shelf of five projects and a card to continue where you left off. |
| `write` | The writing view, calm, with the manuscript tree and the toolbar. |
| `alternatives` | A word with three wordings being cycled in place; the text holds the chosen one. |
| `review` | The reading view with a comment anchored to a phrase, in the margin. |
| `outline` | The outline: synopses, status and word targets per part and chapter. |
| `compendium` | The Compendium: the entities of the book's bible. |
| `studio` | The Writing Studio dashboard: words by period, streak, and the year's calendar. |
| `compile` | The Compile page with the EPUB 3 preset and a preview of the title page. |
| `phone-write` | The writing view at phone width (390 px wide, drawn at twice the resolution, 780x1688). |

## Remaking them

```sh
cd scripts && npm ci                 # once: Playwright
cd ..
node scripts/readme-media.mjs        # the stills and the video into docs/media
node scripts/readme-media.mjs --shots   # stills only
node scripts/readme-media.mjs --video   # video only
```

It builds the development server, starts it on an ephemeral loopback port with the stub issuer, seeds it through the REST ops (the writing history through the Go helper `TestSeedStudioHistory`, which is why a Go toolchain is needed), and drives a real Chromium. Needs `ffmpeg` (with libx264 and libvpx) and `img2webp` (`brew install ffmpeg webp`); `oxipng` (`brew install oxipng`) is used for the PNGs when it is there. It makes no request outside the machine. `--out DIR` writes somewhere else, `--only NAME` takes one still.

## The long-form videos

There are two longer videos alongside the short demo, recorded at 1920x1080 and published on YouTube: [A book from scratch](https://www.youtube.com/watch?v=a1POO7Q4MuI) and [Revising a draft](https://www.youtube.com/watch?v=807b1-jLrug). They are not kept in the repository. The script that makes them is, so they can be remade whenever the app changes.

| Name | What it shows |
| --- | --- |
| `book-from-scratch` | About four minutes. It starts with an empty library and a new project. Then it makes the outline: a part, the first chapter moved into it with the keyboard, a synopsis and a target. It shows the index cards, a new Compendium and its first entry, and the daily goal. In the writing view it types the first sentence, and later a line further on, while today's count goes up. A name from the Compendium is shown on hover. It ends by compiling Part One to an EPUB and previewing a 6x9 paperback. |
| `revising-a-draft` | About two and a half minutes. The same book with Part One drafted. It keeps a named version, comments on a phrase, cuts a sentence and ghosts a paragraph. It adds two alternative wordings and cycles through them, rewrites a line and opens an entry from the text. Then it compares the chapter with the kept version, shows the reading view with the note in the margin, searches the book, and makes a standard manuscript (DOCX). |

The book in both is *A Tithe of Light* by Corwen Hale. The book, the author and every name in it are invented for these videos, and every word of it was written for them. Its outline, Compendium and the four drafted chapters of Part One are in `scripts/videos/tithe/`.

```sh
node scripts/videos.mjs              # both, into build/videos (ignored by git)
node scripts/videos.mjs --book       # the first only
node scripts/videos.mjs --edit       # the second only
```

Each video is written as `NAME.mp4` (H.264 at a high quality, since the video site encodes it again) and `NAME-poster.png`. The recording is the page's own frames, taken through the browser's screencast at full size. Playwright's own recorder would scale them and blur small text. Some work is too slow to film, such as the other eleven chapters, the other Compendium entries or the rest of a chapter. That work is done through the REST ops between shots, and the video cuts there with a card that says so. Nothing is shown being typed that was not typed. Every step waits for what it expects to see and stops the run if it doesn't appear, so a change to the app stops the recording rather than filming the wrong screen. When a step fails, the script saves a picture of the screen at that moment as `NAME-failed.png`. It needs `ffmpeg` with libx264 and makes no request outside the machine.

## The social card

`social-dark.png` is the picture a link to the repository shows (GitHub: Settings, Social preview), 1200x630. `social-light.png` is the same card with the faces swapped. The README opens with the card, and shows the light one to a reader in the light theme and the dark one in the dark theme.

The line down the middle is an Ogham stem line, the edge of a standing stone, with SCRÍOBH cut along it and read upward the way the stones are: S, C, R, I, O, B, H. The S and B strokes cut into one face, C and H into the other, and R's diagonals and the vowels cross the edge. One face is the ink theme with the name; the other is a page in the paper theme with the first sentence of *A Tithe of Light* (see the long-form videos above). Flat fills, the app's own fonts and palette.

Made by `node scripts/social-card.mjs` from `scripts/social-card.html`; it needs Playwright's Chromium and ffmpeg, and makes no request outside the machine.
