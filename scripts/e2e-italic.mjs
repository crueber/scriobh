#!/usr/bin/env node
// Newsreader's true italic (F-1368) in a real Chromium: emphasis in the writing view's rich editor, in the reading view and on a
// share link's page is drawn with the italic cut that ships beside the roman, not with a roman slanted by the browser. The font
// list of the document (document.fonts) must hold a loaded italic Newsreader face, and the italic glyphs must differ in width from
// the roman's (a slanted roman keeps the roman's advances).
//
//   node scripts/e2e-italic.mjs [--shots DIR] [--before]
//
// --before only takes the screenshots, without asking for the italic face: it is how the picture of the page before the face was added is made.
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { mkdirSync } from "node:fs";

const kit = await createKit("e2e-italic", { env: { SCRIOBH_SHARE_RATE_LIMIT: "0", SCRIOBH_SHARE_LINK_RATE: "0" } });
const shots = process.argv.includes("--shots") ? process.argv[process.argv.indexOf("--shots") + 1] : "";
if (shots) mkdirSync(shots, { recursive: true });
const { api } = kit;
const want = process.argv.includes("--before") ? () => {} : ok;
const owner = await kit.signedIn({}, "writer@dev.scriobh");
const made = await api(owner.ctx, "POST", "/api/v1/projects", { title: "The Slow Tide", kind: "novel", author_name: "Wren Writer" });
const pid = made.json.item.id, slug = made.json.item.slug;
const first = (await api(owner.ctx, "GET", `/api/v1/projects/${pid}/docs`)).json.order[0];
const g = (await api(owner.ctx, "GET", `/api/v1/docs/${first}`)).json.item;
const text = "She said *nothing at all* for a long while, and then, quite *suddenly*, she laughed.\n\nA second paragraph, with **strong** and *emphasis* and an *awkward fjord of italic words*.\n";
await api(owner.ctx, "PATCH", `/api/v1/docs/${first}`, { base_revision: g.revision, title: "Chapter 1", content: text });
const link = (await api(owner.ctx, "POST", `/api/v1/projects/${pid}/shares`, { label: "reader", scope: "read" })).json.path;

// The italic faces the document has loaded for Newsreader, and what a run of italic text measures against the same text in roman.
const faces = (page) => page.evaluate(async () => {
  await document.fonts.ready;
  return [...document.fonts].filter((f) => f.family.replace(/"/g, "") === "Newsreader").map((f) => `${f.style}:${f.status}`);
});
const settled = (page) => page.evaluate(async () => { await document.fonts.ready; await new Promise((r) => setTimeout(r, 150)); });
const widths = (page, sel) => page.evaluate((s) => {
  const e = document.querySelector(s);
  const c = document.createElement("canvas").getContext("2d"), cs = getComputedStyle(e);
  const run = (style) => { c.font = `${style} ${cs.fontWeight} ${cs.fontSize} Newsreader`; return c.measureText("awkward fjord of italic words").width; };
  return { roman: run("normal"), italic: run("italic"), used: cs.fontFamily, style: cs.fontStyle };
}, sel);

await kit.test("the writing view's emphasis is drawn with the true italic", async () => {
  const page = owner.page; kit.main = page;
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`${kit.base()}/p/${slug}/d/${first}`, { waitUntil: "load" });
  await page.waitForSelector(".scriobh-prose em", { timeout: 10000 });
  eq(await page.locator(".scriobh-prose em").first().evaluate((e) => getComputedStyle(e).fontStyle), "italic", "emphasis is italic");
  const f = await faces(page);
  want(f.includes("italic:loaded"), "the italic face of Newsreader is loaded where emphasis is shown: " + f.join(", "));
  const w = await widths(page, ".scriobh-prose em");
  want(Math.abs(w.italic - w.roman) > 1, `the italic's advances differ from the roman's (${w.italic} against ${w.roman}): a slanted roman would not`);
  if (shots) {
    await settled(page);
    await page.screenshot({ path: `${shots}/italic-write-1440.png` });
    await page.emulateMedia({ colorScheme: "dark" });
    await settled(page);
    await page.screenshot({ path: `${shots}/italic-write-1440-dark.png` });
    await page.emulateMedia({ colorScheme: "light" });
    await page.setViewportSize({ width: 390, height: 800 });
    await settled(page);
    await page.screenshot({ path: `${shots}/italic-write-390.png` });
    eq(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true, "no sideways scroll at 390 px");
    kit.main = null;
  }
});

await kit.test("the reading view and a share link's page use it too", async () => {
  const page = owner.page; kit.main = page;
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`${kit.base()}/p/${slug}/read/${first}`, { waitUntil: "load" });
  await page.waitForSelector(".r-prose em", { timeout: 10000 });
  want((await faces(page)).includes("italic:loaded"), "the reading view loads the italic face");
  if (shots) {
    await settled(page);
    await page.screenshot({ path: `${shots}/italic-read-1440.png` });
    await page.emulateMedia({ colorScheme: "dark" });
    await settled(page);
    await page.screenshot({ path: `${shots}/italic-read-1440-dark.png` });
    await page.emulateMedia({ colorScheme: "light" });
    await page.setViewportSize({ width: 390, height: 800 });
    await settled(page);
    await page.screenshot({ path: `${shots}/italic-read-390.png` });
    eq(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true, "no sideways scroll at 390 px");
    kit.main = null;
  }
  const vctx = await kit.newContext({ viewport: { width: 1280, height: 800 } });
  const v = await vctx.newPage(); kit.watch(v, "visitor"); kit.main = v;
  await v.goto(kit.base() + link, { waitUntil: "load" });
  await v.waitForSelector(".r-prose em", { timeout: 10000 });
  want((await faces(v)).includes("italic:loaded"), "a share link's page loads it");
  await v.close(); kit.main = null;
});

await kit.finish("e2e-italic");
