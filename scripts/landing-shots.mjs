#!/usr/bin/env node
// Makes the landing page's pictures of the app in use: the seeded demo novel (scripts/readme-seed.mjs) on a throwaway
// development instance, real Chromium, drawn at twice the resolution, light and dark. Everything shown is invented.
//
//   node scripts/landing-shots.mjs [--out landing/media]
//
// It writes, as NAME-light.png and NAME-dark.png:
//   path-plan, path-write, path-revise, path-book   the four close-ups at the top of the page (840x1050)
//   writing                                          the writing view with a Compendium entry open (2880x1800)
// Needs Go (the dev server) and Playwright (cd scripts && npm ci). oxipng, when installed, makes the PNGs smaller.
// It makes no request outside the machine.
import { spawnSync } from "node:child_process";
import { mkdirSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { createKit } from "./e2e-kit.mjs";
import { repo } from "./harness.mjs";
import { seedDemo } from "./readme-seed.mjs";

const argv = process.argv.slice(2);
const OUT = resolve(repo, argv.includes("--out") ? argv[argv.indexOf("--out") + 1] : "landing/media");
mkdirSync(OUT, { recursive: true });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const made = [];

const kit = await createKit("landing-shots");
kit.deadline(10 * 60 * 1000);
process.on("uncaughtException", async (e) => { console.error(e); try { await kit.browser.close(); } catch {} try { await kit.srv.stop(); } catch {} process.exit(1); });
const { ctx: boot, page: bp } = await kit.signedIn();
const demo = await seedDemo(kit, boot);
const cookies = await boot.cookies();
await bp.close();
const slug = demo.book.slug, gauge = demo.ids["The Gauge"], base = kit.base();

const go = async (page, path) => { await page.goto(base + path, { waitUntil: "load" }); await page.evaluate(() => document.fonts.ready); await sleep(700); };
// A close-up is a clip of the 1440x900 window, in CSS pixels: 420x525 is 840x1050 in the file.
const shot = async (page, name, scheme, clip) => {
  await sleep(400);
  const path = join(OUT, `${name}-${scheme}.png`);
  await page.screenshot({ path, ...(clip ? { clip: { ...clip, width: 420, height: 525 } } : {}) });
  made.push(path);
  console.log("shot", `${name}-${scheme}`);
};
// No spell-check marks on invented names, and no caret or selection in the picture.
const quiet = (page) => page.evaluate(() => {
  document.querySelectorAll("[contenteditable], textarea").forEach((e) => e.setAttribute("spellcheck", "false"));
  const v = window.scriobh?.write?.editor?.view;
  if (v) { const TS = v.state.selection.constructor; v.dispatch(v.state.tr.setSelection(TS.near(v.state.doc.resolve(0)))); }
  document.activeElement?.blur(); getSelection().removeAllRanges();
});
const select = (page, words) => page.evaluate((w) => {
  const v = window.scriobh.write.editor.view; let from = -1;
  v.state.doc.descendants((n, pos) => { if (from < 0 && n.isText) { const i = n.text.indexOf(w); if (i >= 0) from = pos + i; } });
  if (from < 0) throw new Error("no " + w);
  const TS = v.state.selection.constructor;
  v.dispatch(v.state.tr.setSelection(TS.create(v.state.doc, from, from + w.length)));
  v.focus();
}, words);

for (const scheme of ["light", "dark"]) {
  const ctx = await kit.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2, colorScheme: scheme });
  await ctx.addCookies(cookies);
  const page = await ctx.newPage();
  kit.watch(page, scheme);

  await go(page, `/p/${slug}/outline`);
  await shot(page, "path-plan", scheme, { x: 240, y: 310 });

  // The writing view with the Compendium entry of the character the selection names, open beside the text.
  await go(page, `/p/${slug}/d/${gauge}`);
  await page.waitForSelector(".scriobh-prose .scriobh-alt");
  await quiet(page);
  await page.evaluate(() => window.scriobh.inspector.close());
  await shot(page, "path-write", scheme, { x: 495, y: 130 });
  await select(page, "Wenna Harrow");
  await page.evaluate(() => window.scriobh.inspector.compendium("sel"));
  await page.locator("#ipanel-compendium").getByText("Wenna Harrow", { exact: true }).first().click();
  await sleep(1500);
  await quiet(page);
  await page.mouse.move(1430, 600); // off the text, so no hover card opens over a name
  await page.keyboard.press("Escape").catch(() => {});
  await sleep(800);
  await shot(page, "writing", scheme);
  await page.evaluate(() => window.scriobh.inspector.close());
  await sleep(500);

  // A word with three wordings, the second in place.
  await page.locator(".scriobh-prose .scriobh-alt").first().click();
  await page.locator("#alt-cyc").waitFor({ timeout: 5000 });
  await page.getByRole("button", { name: "Next wording" }).click();
  await sleep(900);
  await shot(page, "path-revise", scheme, { x: 640, y: 170 });
  await page.getByRole("button", { name: "Show the original" }).click(); // the next theme starts from the same words
  await sleep(500);

  // Chapter one as a page of the compiled book.
  await go(page, `/p/${slug}/compile`);
  await page.waitForSelector("#cmp-preset option", { state: "attached" });
  await page.selectOption("#cmp-preset", "epub3");
  { const n = page.getByLabel("Pages to show"); const o = await n.locator("option").evaluateAll((x) => x.map((y) => y.value)); await n.selectOption(o[o.length - 1]); }
  await page.getByRole("button", { name: "Preview", exact: true }).click();
  await page.waitForSelector("#cmp-paper .cmp-page");
  for (let i = 0; i < 3; i++) { await page.getByRole("button", { name: "Next page" }).click(); await sleep(600); }
  await page.evaluate(() => window.scrollTo(0, 0));
  await sleep(600);
  await shot(page, "path-book", scheme, { x: 690, y: 412 });
  await ctx.close();
}
const r = spawnSync("oxipng", ["--opt", "4", "--strip", "all", "--quiet", ...made], { encoding: "utf8" });
if (r.error || r.status !== 0) console.log("oxipng not available or failed; the PNGs are as Chromium wrote them");
console.log("landing-shots:", made.length, "files,", Math.round(made.reduce((n, f) => n + statSync(f).size, 0) / 1024), "KB in", OUT);
await kit.finish("landing-shots"); // exits
