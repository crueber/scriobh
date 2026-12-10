#!/usr/bin/env node
// Makes the social card, the picture a link to Scríobh shows on GitHub and elsewhere, from scripts/social-card.html:
//
//   docs/media/social-dark.png    the brand on ink, the page on paper (the one GitHub uses)
//   docs/media/social-light.png   the other way round
//
//   node scripts/social-card.mjs
//
// Each is 1200x630, drawn at twice that by Chromium (Playwright) and scaled down by ffmpeg, so edges and type stay
// sharp. The fonts are the app's own (web/static/fonts). It makes no request outside the machine.
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { chromium } from "playwright";
import { findChromium, repo } from "./harness.mjs";

const work = mkdtempSync(join(tmpdir(), "scriobh-social-"));
const exe = findChromium();
const browser = await chromium.launch(exe ? { executablePath: exe } : {});
const page = await browser.newPage({ viewport: { width: 1200, height: 630 }, deviceScaleFactor: 2 });
page.on("request", (r) => { if (!r.url().startsWith("file:")) throw new Error("social card: unexpected request " + r.url()); });

try {
  for (const theme of ["dark", "light"]) {
    await page.goto(pathToFileURL(join(repo, "scripts/social-card.html")).href + "?theme=" + theme);
    await page.waitForSelector("body[data-ready]");
    await page.evaluate(() => document.fonts.ready);
    const missing = await page.evaluate(() => ["500 108px Newsreader", "400 29px Newsreader", "400 29px 'Instrument Sans'", "400 17px 'IBM Plex Mono'"].filter((f) => !document.fonts.check(f, "Scríobh")));
    if (missing.length) throw new Error("social card: fonts did not load: " + missing.join(", "));
    const big = join(work, theme + ".png");
    await page.screenshot({ path: big });
    const out = join(repo, "docs/media", `social-${theme}.png`);
    const r = spawnSync("ffmpeg", ["-v", "error", "-y", "-i", big, "-vf", "scale=1200:630:flags=lanczos", "-frames:v", "1", out], { encoding: "utf8" });
    if (r.status !== 0) throw new Error("ffmpeg failed\n" + r.stderr);
    spawnSync("oxipng", ["--opt", "4", "--strip", "all", "--quiet", out]); // smaller, when installed
    console.log(`docs/media/social-${theme}.png  ${Math.round(statSync(out).size / 1024)} KB`);
  }
} finally {
  await browser.close();
  rmSync(work, { recursive: true, force: true });
}
