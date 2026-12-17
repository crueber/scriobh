#!/usr/bin/env node
// The writing page's bar comes in with the chapter and goes on the first keystroke (Instrument I2, changed 2026-12-16), in a real
// Chromium against the real binary.
//
//   node scripts/e2e-arrival.mjs [--only substring]
//
// At 1440, 1152 and 1024 px: the bar and the formatting row are in when a chapter opens (the server draws .edges, so nothing flashes);
// the first typed key takes them away and the text does not move; a small pointer jitter does not bring them back, a move of 30 px
// does, and they stay while the pointer is on the page; typing takes them away again; the pointer entering the bar's band at the top
// brings them back at once, even from a few pixels away; and no hint line is drawn at rest. Focus mode keeps its own rules, a
// narrow window is not touched, and Edit keeps its bar in.
import { createKit, eq, ok } from "./e2e-kit.mjs";

const args = process.argv.slice(2);
const kit = await createKit("e2e-arrival");
kit.atRest = true; // this script tests the page as it opens: no pinned bar (e2e-kit's pinEdges)
kit.deadline(4 * 60 * 1000);
kit.only = args.includes("--only") ? args[args.indexOf("--only") + 1] : "";
const { api, waitFor } = kit;

const { ctx: main } = await kit.signedIn();
const para = "The gauge at the quay was a post of black oak with brass numbers screwed to it, and she read it every morning before she read anything else.";
const fresh = async () => {
  const made = (await api(main, "POST", "/api/v1/projects", { title: "First sight", kind: "novel" })).json.item;
  const id = (await api(main, "GET", `/api/v1/projects/${made.id}/docs`)).json.order[0];
  const cur = (await api(main, "GET", `/api/v1/docs/${id}`)).json.item;
  eq((await api(main, "PATCH", `/api/v1/docs/${id}`, { base_revision: cur.revision, content: [para, para, para, para].join("\n\n") })).status, 200, "seeding the chapter");
  fresh.slug = made.slug; fresh.id = made.id; fresh.doc = id;
  return `${kit.base()}/p/${made.slug}/d/${id}`;
};
const open = async (w, url, ctxOpts = {}, cookies = []) => {
  const ctx = await kit.newContext({ viewport: { width: w, height: 900 }, ...ctxOpts });
  await ctx.addCookies([...(await main.cookies()), ...cookies]);
  const pg = await ctx.newPage();
  kit.watch(pg, `${w}px`);
  await pg.goto(url || (await fresh()), { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  await pg.evaluate(() => document.fonts.ready);
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.edges)), "edges.js", 10000);
  return { ctx, pg };
};
// What is on the screen: the title, the first paragraph and the caret.
const where = (page) => page.evaluate(() => {
  const r = (el) => { const b = el.getBoundingClientRect(); return [b.left, b.top, b.width].map((n) => Math.round(n * 100) / 100).join(","); };
  const sel = getSelection(), range = sel.rangeCount ? sel.getRangeAt(0).cloneRange() : null;
  const rs = range ? range.getClientRects() : [];
  const b = rs.length ? rs[0] : range ? range.getBoundingClientRect() : null;
  return { title: r(document.getElementById("doc-title-h")), para: r(document.querySelector(".scriobh-prose > p")), caret: b ? [b.left, b.top].map(Math.round).join(",") : "none" };
});
const same = async (page, before, what) => {
  const now = await where(page);
  for (const k of ["title", "para"]) eq(now[k], before[k], `${what}: the ${k} moved`);
};
const op = (page, sel) => page.evaluate((s) => +getComputedStyle(document.querySelector(s)).opacity, sel);
const barIn = async (page) => (await op(page, ".topbar .crumb")) > 0.5 && (await op(page, '#fmtbar > *')) > 0.5;
const barOut = async (page) => (await op(page, ".topbar .crumb")) < 0.05 && (await op(page, '#fmtbar > *')) < 0.05;
const settle = async (page, f, what) => { await waitFor(() => f(page), what, 2000); await page.waitForTimeout(150); };
const bandBottom = (page) => page.evaluate(() => Math.round(document.querySelector(".topbar").getBoundingClientRect().bottom));
const hint = (page) => page.evaluate(() => getComputedStyle(document.querySelector(".topbar"), "::after").content);

for (const w of [1440, 1152, 1024]) {
  await kit.test(`${w} px: the bar is in on arrival, goes on the first key, comes back on a real move or the band, and stays until the next key`, async () => {
    const { ctx, pg } = await open(w);
    // On arrival: in, drawn by the server (the class is there before any script), no hint line.
    ok(await pg.evaluate(() => document.body.classList.contains("edges")), "the body does not carry edges on arrival");
    ok(await barIn(pg), "the bar and the formatting row are not in on arrival");
    eq(await hint(pg), "none", "a line is drawn on the bar's band on arrival");
    const first = await where(pg);
    await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
    await pg.mouse.move(w / 2, 600);
    await pg.waitForTimeout(300);
    ok(await barIn(pg), "the pointer on the page took the arrival's bar away");
    ok(await pg.evaluate(() => document.body.classList.contains("edges")), "the pointer on the page took the edges class away");
    await same(pg, first, "a click and the pointer");
    const before = await where(pg);
    // The first key that types takes it away, and nothing moves.
    await pg.keyboard.type("q");
    await settle(pg, barOut, "the first typed key to take the bar away");
    await same(pg, before, "the first key");
    eq(await hint(pg), "none", "a line is drawn at rest");
    // At rest the dot shows only a state that needs the writer: not Saved or Saving, but Offline yes.
    await waitFor(async () => (await pg.locator("#save-state").getAttribute("data-state")) === "saved", "the save", 5000);
    ok((await op(pg, "#save-state")) < 0.05, "the dot is shown at rest while saved");
    kit.allowed = [/ERR_INTERNET_DISCONNECTED/, /status of 503/, /Failed to load resource/, /ERR_/];
    await ctx.setOffline(true);
    await pg.keyboard.type("w");
    await waitFor(async () => (await pg.locator("#save-state").getAttribute("data-state")) === "offline", "the offline state", 8000);
    await settle(pg, async (p) => (await op(p, "#save-state")) > 0.9, "the dot to show Offline at rest");
    ok(!(await barIn(pg)), "an offline save brought the bar in");
    await ctx.setOffline(false);
    await waitFor(async () => (await pg.locator("#save-state").getAttribute("data-state")) === "saved", "the save after the network is back", 15000);
    await settle(pg, async (p) => (await op(p, "#save-state")) < 0.05, "the dot to go once saved again");
    // A resting hand: jitter inside 30 px of where the pointer was.
    for (const [dx, dy] of [[6, 3], [-5, 4], [9, -6], [-8, 8], [12, 2], [-10, -9], [3, 0]]) {
      await pg.mouse.move(w / 2 + dx, 600 + dy);
      await pg.waitForTimeout(40);
    }
    await pg.waitForTimeout(300);
    ok(await barOut(pg), "a small jitter brought the bar back");
    // A real move, 30 px or more, brings it back.
    await pg.mouse.move(w / 2 + 40, 600);
    await settle(pg, barIn, "a 30 px move to bring the bar back");
    await same(pg, before, "the bar coming back on a move");
    // On the page it stays: the pointer wandering over the text, then resting, does not hide it.
    for (const [x, y] of [[w / 2 - 200, 500], [w / 2 + 100, 700], [w / 2, 300], [w / 2, 640]]) { await pg.mouse.move(x, y); await pg.waitForTimeout(60); }
    await pg.waitForTimeout(500);
    ok(await barIn(pg), "the pointer on the page took the bar away");
    await same(pg, before, "the pointer on the page");
    // Typing takes it away again, and the page still does not move.
    await pg.keyboard.type("q");
    await settle(pg, barOut, "typing to take the bar away again");
    await same(pg, before, "the second key");
    await pg.keyboard.press("Backspace"); await pg.keyboard.press("Backspace");
    // The band: a pointer a few pixels below the bar, a key, then a few pixels up into it. Under 30 px, so only the band can do it.
    const band = await bandBottom(pg);
    await pg.mouse.move(w / 2 + 300, band + 12);
    await pg.waitForTimeout(100);
    await pg.keyboard.type("q");
    await settle(pg, barOut, "typing with the pointer just under the band");
    await pg.mouse.move(w / 2 + 300, band - 4);
    await waitFor(() => barIn(pg), "the pointer entering the band to bring the bar at once", 600);
    await same(pg, before, "the band");
    // Typing again, the pointer left in the band: it does not come back by itself; a jitter in the band is not an entry.
    await pg.keyboard.type("q");
    await settle(pg, barOut, "typing with the pointer in the band");
    await pg.mouse.move(w / 2 + 304, band - 6);
    await pg.waitForTimeout(300);
    ok(await barOut(pg), "a jitter inside the band brought the bar back");
    // Esc and Tab still do it; Esc hides it again; the dot hides and shows it.
    await pg.keyboard.press("Escape");
    await settle(pg, barIn, "Esc to bring the bar");
    await pg.keyboard.press("Escape");
    await settle(pg, barOut, "a second Esc to take it away");
    await pg.locator(".crumb-project").focus();
    await settle(pg, barIn, "focus in the bar to bring it");
    await pg.keyboard.press("Escape");
    await settle(pg, barOut, "Esc in the bar to take it away");
    await pg.locator("#save-state").dispatchEvent("click"); // a tap: it has no pointer path through the band (a mouse's walk to the dot brings the bar by itself)
    await settle(pg, barIn, "a click on the dot to bring the bar");
    await pg.locator("#save-state").dispatchEvent("click");
    await settle(pg, barOut, "a second click on the dot to take it away");
    ok((await op(pg, "#save-state .savestate-dot")) > 0.5, "the dot is not shown at rest");
    // A mouse reaching for the dot passes through the band, which brings the bar; its click on the dot keeps it.
    await pg.locator("#save-state").click();
    await pg.waitForTimeout(300);
    ok(await barIn(pg), "a mouse's click on the dot took away the bar its walk there had brought");
    await ctx.close();
  });
}

await kit.test("focus mode keeps its own rules: out on arrival from the cookie, a move does not bring the bar, the top edge does, and the page takes it away", async () => {
  const url = await fresh();
  const { ctx, pg } = await open(1440, url, {}, [{ name: "scriobh_focus", value: "1", url: kit.base() }]);
  ok(await pg.evaluate(() => document.body.classList.contains("focus-mode")), "the chapter does not open in focus mode with the cookie");
  ok(!(await pg.evaluate(() => document.body.classList.contains("edges"))), "the server drew the bar in for focus mode");
  ok(await barOut(pg), "the bar is in on arrival in focus mode");
  await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
  await pg.mouse.move(700, 600);
  for (const [x, y] of [[300, 400], [900, 700], [700, 300], [1100, 500]]) { await pg.mouse.move(x, y); await pg.waitForTimeout(60); }
  await pg.waitForTimeout(300);
  ok(await barOut(pg), "a pointer move brought the bar in in focus mode");
  await pg.mouse.move(700, 30); // the band, but not the top edge
  await pg.waitForTimeout(300);
  ok(await barOut(pg), "the band brought the bar in in focus mode");
  await pg.mouse.move(700, 2);
  await settle(pg, barIn, "the top edge to bring the bar in focus mode");
  await pg.mouse.move(700, 600);
  await settle(pg, barOut, "the pointer going down the page to take the bar away in focus mode");
  // Esc leaves focus mode, as it did.
  await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await pg.evaluate(() => document.body.classList.contains("focus-mode"))), "Esc to leave focus mode", 2000);
  // Going into it from a chapter that opened with the bar in sends the bar away.
  await ctx.close();
  const b = await open(1440);
  ok(await barIn(b.pg), "the bar is not in on arrival");
  await b.pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
  await b.pg.keyboard.press("Alt+Shift+KeyF");
  await waitFor(() => b.pg.evaluate(() => document.body.classList.contains("focus-mode")), "focus mode on", 2000);
  await settle(b.pg, barOut, "the bar to go as focus mode opens");
  await b.ctx.close();
});

await kit.test("below 1024 px nothing changes: no bar in the way, and the dot's strip as before", async () => {
  const { ctx, pg } = await open(800);
  eq(await pg.evaluate(() => getComputedStyle(document.querySelector(".topbar-right > #save-state")).display !== "none"), true, "the dot is not on the phone's bar");
  await pg.mouse.move(400, 500); await pg.mouse.move(600, 100);
  eq(await pg.evaluate(() => document.body.scrollWidth <= innerWidth), true, "sideways scroll");
  await ctx.close();
});

await kit.test("Edit keeps its bar in: typing does not take it away", async () => {
  const url = await fresh();
  await api(main, "PUT", "/api/v1/me/prefs", { items: { [`view.mode.${fresh.id}`]: "edit" } });
  const { ctx, pg } = await open(1440, url);
  ok(await pg.evaluate(() => document.body.classList.contains("mode-edit")), "the chapter does not open in Edit");
  ok((await op(pg, ".topbar .crumb")) > 0.5, "the bar is not in on arrival in Edit");
  await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
  await pg.keyboard.type("q");
  await pg.waitForTimeout(300);
  ok((await op(pg, ".topbar .crumb")) > 0.5, "typing took the bar away in Edit");
  await pg.mouse.move(300, 300); await pg.mouse.move(800, 700); await pg.waitForTimeout(300);
  ok((await op(pg, ".topbar .crumb")) > 0.5, "a pointer move took the bar away in Edit");
  await ctx.close();
});

// Screenshots on arrival and after typing, light and dark, when SHOTS names a folder.
const shots = process.env.SHOTS || "";
if (shots) await kit.test("screenshots at 1440 px: on arrival and after typing, light and dark", async () => {
  for (const scheme of ["light", "dark"]) {
    const { ctx, pg } = await open(1440, undefined, { colorScheme: scheme });
    await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
    await pg.mouse.move(900, 700);
    await pg.waitForTimeout(400);
    await pg.screenshot({ path: `${shots}/arrival-${scheme}.png` });
    await pg.keyboard.type("q");
    await pg.waitForTimeout(500);
    await pg.screenshot({ path: `${shots}/typing-${scheme}.png` });
    await ctx.close();
  }
});

await kit.finish("e2e-arrival");
