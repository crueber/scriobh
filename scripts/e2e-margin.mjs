#!/usr/bin/env node
// The margin (Instrument I2, F-1358; docs/plans/INSTRUMENT.md, "The margin"). One placer (js/margin.js) puts the notes that belong to
// a line beside it when there is room right of the column, and under (or above) its paragraph when there is not, as an overlay that
// moves no text. Checked at 1024, 1152 and 1440 px, with the drawer open, near the foot of a long chapter, inside greyed-out text,
// and with two notes on one line.
import { createKit, eq, ok } from "./e2e-kit.mjs";

const kit = await createKit("e2e-margin");
kit.atRest = true;
const { api, waitFor, sleep } = kit;
const { ctx: main } = await kit.signedIn();
let book, doc;

const filler = (n) => `Paragraph ${n}. The water came up the steps and went down again, and the gulls stood on the rail and looked at nothing in particular for a long while.`;
const paras = [
  "The tide turned twice that morning, and Wenna read the gauge before she read anything else.",
  ...Array.from({ length: 40 }, (_, i) => filler(i + 2)),
  "This line is cut: Wenna never went back to [[the quay]] after the storm.",
  ...Array.from({ length: 40 }, (_, i) => filler(i + 43)),
  "At the very end Wenna closed the book and put the pencil back on its string.",
];

await kit.test("setup: a long chapter that names Wenna at its head, in its middle and at its foot, and a wording on its first line", async () => {
  book = (await api(main, "POST", "/api/v1/projects", { title: "Margin", kind: "novel" })).json.item;
  doc = (await api(main, "GET", `/api/v1/projects/${book.id}/docs`)).json.order[0];
  let rev = (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item.revision;
  rev = (await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: rev, title: "Harbour", content: paras.join("\n\n") + "\n" })).json.item.revision;
  const a = await api(main, "POST", `/api/v1/docs/${doc}/alternatives`, { base_revision: rev, scope: "word", quote: "turned", before: "tide ", after: " twice", variants: ["swung", "came round"] });
  ok(a.status < 300, "the alternative: " + a.status);
  const canon = (await api(main, "POST", "/api/v1/canons", { name: "Margin Canon", project_id: book.id })).json.item;
  ok((await api(main, "POST", `/api/v1/canons/${canon.id}/entities`, { kind: "character", name: "Wenna", summary: "Reads the gauge at Skerrow Quay every morning. Her father kept the book for thirty-one years before her." })).status < 300, "the entry");
});

const open = async (w, drawer = false) => {
  const ctx = await kit.newContext({ viewport: { width: w, height: 800 } });
  await ctx.addCookies(await main.cookies());
  const pg = await ctx.newPage();
  await pg.goto(`${kit.base()}/p/${book.slug}/d/${doc}`, { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  await pg.evaluate(() => document.fonts.ready);
  await waitFor(() => pg.evaluate(() => document.querySelectorAll(".scriobh-prose .mention").length >= 2 && !!window.scriobh.margin), "the names underlined and the placer fetched", 60000);
  if (drawer) { await pg.evaluate(() => window.scriobh.inspector.open("details")); await sleep(300); }
  return { ctx, pg };
};
// The n-th mention's word, its paragraph, the column, the drawer and every text block, as the page has them now.
const look = (pg, n) => pg.evaluate((n) => {
  const box = (e) => { const r = e.getBoundingClientRect(); return { l: r.left, r: r.right, t: r.top, b: r.bottom, w: r.width, h: r.height }; };
  const m = document.querySelectorAll(".scriobh-prose .mention")[n], dr = document.querySelector("#inspector.is-open");
  return { word: box(m), para: box(m.closest(".scriobh-prose > *")), col: box(document.querySelector(".scriobh-prose")), drawer: dr ? box(dr) : null, vw: innerWidth, vh: innerHeight };
}, n);
const card = (pg) => pg.evaluate(() => { const c = document.getElementById("men-card"); if (!c || c.hidden) return null; const r = c.getBoundingClientRect(); return { l: r.left, r: r.right, t: r.top, b: r.bottom, w: r.width }; });
const texts = (pg) => pg.evaluate(() => [...document.querySelectorAll(".scriobh-prose > *")].slice(0, 6).map((e) => { const r = e.getBoundingClientRect(); return `${Math.round(r.left)},${Math.round(r.top)},${Math.round(r.width)},${Math.round(r.height)}`; }).join("|"));
const hover = async (pg, n) => {
  const m = pg.locator(".scriobh-prose .mention").nth(n);
  await m.scrollIntoViewIfNeeded();
  await m.hover();
  await waitFor(async () => !!(await card(pg)), "the name card", 5000);
  await sleep(100);
};
const unhover = async (pg) => { await pg.keyboard.press("Escape"); await pg.mouse.move(2, 400); await sleep(1200); };
// Where the rules put a note: beside the column, or clear of its paragraph; inside the window either way.
const placed = (c, s, tag) => {
  ok(c.l >= 0 && c.r <= s.vw && c.t >= 0 && c.b <= s.vh, `${tag}: the note runs off the window: ${JSON.stringify(c)} in ${s.vw}x${s.vh}`);
  if (c.l >= s.col.r) {
    ok(Math.abs(c.l - s.col.r - 64) <= 1, `${tag}: beside, it is 64 px off the column (${Math.round(c.l - s.col.r)})`);
    ok(c.w <= 284.5, `${tag}: beside, it is at most 284 px wide (${c.w})`);
    return "beside";
  }
  ok(c.t >= s.para.b - 1 || c.b <= s.para.t + 1, `${tag}: under the column, it is on its paragraph: note ${Math.round(c.t)} to ${Math.round(c.b)}, paragraph ${Math.round(s.para.t)} to ${Math.round(s.para.b)}`);
  if (s.drawer) ok(c.r <= s.drawer.l + 1, `${tag}: under the open drawer (${Math.round(c.r)} past ${Math.round(s.drawer.l)})`);
  return "under";
};

await kit.test("1440 px: the name card sits beside its line, 64 px off the column and at most 284 px wide, and no text moves", async () => {
  const { ctx, pg } = await open(1440);
  const before = await texts(pg);
  await hover(pg, 0);
  const s = await look(pg, 0), c = await card(pg);
  eq(placed(c, s, "1440"), "beside", "where the card is at 1440 px");
  ok(Math.abs(c.t - s.word.t) <= 1, `beside, it starts on its line (${Math.round(c.t)} for ${Math.round(s.word.t)})`);
  eq(await texts(pg), before, "the text with the card open");
  await unhover(pg);
  eq(await texts(pg), before, "the text after the card went");
  await ctx.close();
});

await kit.test("1024 and 1152 px: the name card falls under its paragraph, inside the column, and no text moves", async () => {
  for (const w of [1024, 1152]) {
    const { ctx, pg } = await open(w);
    const before = await texts(pg);
    await hover(pg, 0);
    const s = await look(pg, 0), c = await card(pg);
    eq(placed(c, s, `${w}`), "under", `where the card is at ${w} px`);
    ok(c.l >= s.col.l - 1 && c.r <= s.col.r + 1, `at ${w} px it stays inside the column: ${Math.round(c.l)} to ${Math.round(c.r)} in ${Math.round(s.col.l)} to ${Math.round(s.col.r)}`);
    eq(await texts(pg), before, `the text at ${w} px with the card open`);
    await ctx.close();
  }
});

await kit.test("1440 px with the drawer open: no room beside, so the card falls under its paragraph, clear of the drawer", async () => {
  const { ctx, pg } = await open(1440, true);
  await hover(pg, 0);
  const s = await look(pg, 0), c = await card(pg);
  ok(!!s.drawer, "the drawer is open");
  eq(placed(c, s, "1440 with the drawer"), "under", "where the card is with the drawer open");
  await ctx.close();
});

await kit.test("the foot of a long chapter: the last name's card stays inside the window at 1440 and 1152 px", async () => {
  for (const w of [1440, 1152]) {
    const { ctx, pg } = await open(w);
    const n = (await pg.locator(".scriobh-prose .mention").count()) - 1;
    await pg.keyboard.press("ControlOrMeta+End");
    await pg.locator(".scriobh-prose .mention").nth(n).scrollIntoViewIfNeeded();
    await pg.evaluate(() => window.scrollBy(0, 4000)); // the last line as low on the screen as the page lets it go
    await sleep(200);
    await hover(pg, n);
    const s = await look(pg, n), c = await card(pg);
    ok(s.vh - s.word.b < 260, `at ${w} px the last name is near the foot of the window (${Math.round(s.vh - s.word.b)} px above it)`);
    placed(c, s, `${w}, the chapter's foot`);
    await ctx.close();
  }
});

// Greyed-out words are left out of name matching (F-423), so the note inside them is a link's card.
await kit.test("inside greyed-out text: a link's card is placed by the same rules at 1440 and 1152 px", async () => {
  // grey out the middle paragraph's sentence with Alt+Shift+G, as the writer would
  const { ctx: c0, pg: p0 } = await open(1440);
  await p0.evaluate(() => {
    const v = window.scriobh.write.editor.view; let from = null, to = null;
    v.state.doc.descendants((n, pos) => { if (!n.isText) return; const i = n.text.indexOf("Wenna never went back"), j = n.text.indexOf("after the storm."); if (i >= 0 && from == null) from = pos + i; if (j >= 0 && to == null) to = pos + j + "after the storm.".length; });
    v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.create(v.state.doc, from, to))); v.focus();
  });
  await p0.keyboard.press("Alt+Shift+KeyG");
  await waitFor(() => p0.evaluate(() => [...document.querySelectorAll(".scriobh-prose .scriobh-ghost")].some((g) => /Wenna never/.test(g.textContent))), "the words greyed out");
  await waitFor(() => p0.evaluate(() => document.getElementById("save-state").dataset.state === "saved" && !window.scriobh.write.unsaved()), "the save", 10000);
  await c0.close();
  await sleep(500);
  for (const w of [1440, 1152]) {
    const { ctx, pg } = await open(w);
    const link = pg.locator(".scriobh-prose .wikilink").first();
    ok(await link.evaluate((a) => !!a.closest(".scriobh-prose > *").querySelector(".scriobh-ghost")), "the link is in the greyed-out paragraph");
    await link.scrollIntoViewIfNeeded();
    await link.click();
    await pg.locator("#wiki-card").waitFor({ state: "visible" });
    await sleep(100);
    const s = await pg.evaluate(() => {
      const box = (e) => { const r = e.getBoundingClientRect(); return { l: r.left, r: r.right, t: r.top, b: r.bottom, w: r.width, h: r.height }; };
      const a = document.querySelector(".scriobh-prose .wikilink");
      return { word: box(a), para: box(a.closest(".scriobh-prose > *")), col: box(document.querySelector(".scriobh-prose")), drawer: null, vw: innerWidth, vh: innerHeight, card: box(document.getElementById("wiki-card")) };
    });
    eq(placed(s.card, s, `${w}, greyed out`), w === 1440 ? "beside" : "under", `where the link's card is at ${w} px inside greyed-out words`);
    await ctx.close();
  }
});

await kit.test("two notes on one line at 1440 and 1152 px: the cycler and the name card do not cover each other", async () => {
  for (const w of [1440, 1152]) {
    const { ctx, pg } = await open(w);
    await pg.locator(".scriobh-alt").first().click();
    await pg.locator("#alt-cyc:not([hidden])").waitFor();
    await hover(pg, 0);
    await waitFor(async () => !(await pg.locator("#alt-cyc").evaluate((e) => e.hidden)), "the cycler to stay open", 2000).catch(() => {});
    const both = await pg.evaluate(() => [document.getElementById("alt-cyc"), document.getElementById("men-card")].map((e) => (e.hidden ? null : e.getBoundingClientRect())).map((r) => r && { l: r.left, r: r.right, t: r.top, b: r.bottom }));
    if (both[0] && both[1]) {
      const [a, b] = both;
      ok(!(a.l < b.r && b.l < a.r && a.t < b.b && b.t < a.b), `at ${w} px the two notes meet: cycler ${JSON.stringify(a)}, card ${JSON.stringify(b)}`);
    } else console.log(`      at ${w} px only one note stays open at once: ${both[0] ? "the cycler" : "the card"}`);
    await ctx.close();
  }
});

await kit.test("1152 px: a pointer crosses from a name to its card under the paragraph and follows the entry's link in it", async () => {
  const { ctx, pg } = await open(1152);
  await hover(pg, 0);
  const s = await look(pg, 0), c = await card(pg);
  eq(placed(c, s, "1152"), "under", "the card is under the paragraph");
  const link = await pg.locator("#men-card .men-name").boundingBox();
  // over the rest of the paragraph's text at a hand's pace: about 700 ms, longer than the 350 ms a near card waits
  const from = s.word, steps = 14;
  for (let i = 1; i <= steps; i++) {
    await pg.mouse.move(from.l + 10 + (link.x + link.width / 2 - from.l - 10) * i / steps, from.t + 8 + (link.y + link.height / 2 - from.t - 8) * i / steps);
    await sleep(50);
  }
  ok(!!(await card(pg)), "the card is still there when the pointer reaches it");
  await pg.locator("#men-card .men-name").click(); // the entry's own page
  await pg.waitForURL(/\/e\/[^/]+$/, { timeout: 8000 });
  await ctx.close();
});

for (const [vw, vh] of [[390, 844], [375, 667]]) await kit.test(`${vw}x${vh} with the keyboard up: a link's card stays above the formatting bar and the keyboard`, async () => {
  const ctx = await kit.newContext({ viewport: { width: vw, height: vh }, hasTouch: true, isMobile: true, deviceScaleFactor: 2 });
  await ctx.addCookies(await main.cookies());
  // no real keyboard in an emulator: stand in for the visual viewport shrinking, as scripts/screens-write.mjs does
  await ctx.addInitScript(() => { const vv = window.visualViewport; Object.defineProperties(vv, { height: { get: () => window.innerHeight - (window.__kb || 0) }, width: { get: () => window.innerWidth }, offsetTop: { value: 0 } }); });
  const pg = await ctx.newPage();
  await pg.goto(`${kit.base()}/p/${book.slug}/d/${doc}`, { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  await waitFor(() => pg.evaluate(() => !!window.scriobh.margin), "the placer", 15000);
  const link = pg.locator(".scriobh-prose .wikilink").first();
  await link.scrollIntoViewIfNeeded();
  await pg.evaluate(() => { window.__kb = 300; window.visualViewport.dispatchEvent(new Event("resize")); });
  await sleep(200);
  // the card's height first, then the paragraph put where the card would fit above the keyboard but not above the formatting bar
  await pg.evaluate(() => { const a = document.querySelector(".scriobh-prose .wikilink"); window.scrollBy(0, a.getBoundingClientRect().top - 200); });
  await link.tap();
  await pg.locator("#wiki-card").waitFor({ state: "visible" });
  const g = await pg.evaluate(() => ({ h: document.getElementById("wiki-card").offsetHeight, pb: document.querySelector(".scriobh-prose .wikilink").closest(".scriobh-prose > *").getBoundingClientRect().bottom, ft: document.querySelector(".fmtbar").getBoundingClientRect().top, kb: innerHeight - window.__kb }));
  ok(g.kb - g.ft > 20, `the formatting bar sits above the keyboard (${Math.round(g.ft)} over ${g.kb})`);
  await pg.evaluate(() => { const v = window.scriobh.write.editor.view; v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.create(v.state.doc, 1))); }); // the caret off the link, so the next tap selects it again
  await pg.locator("#wiki-card").waitFor({ state: "hidden" });
  await pg.evaluate((y) => window.scrollBy(0, y), Math.round(g.pb - (g.kb - 8 - 6 - g.h - 4)));
  await sleep(200);
  // the link selected in the text, as a tap does (a tap there could land on the formatting bar, which may cover the link now)
  await pg.evaluate(() => {
    const v = window.scriobh.write.editor.view; let at = -1;
    v.state.doc.descendants((n, pos) => { if (at < 0 && n.type.name === "wiki_link") at = pos; });
    v.focus({ preventScroll: true }); v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.create(v.state.doc, at, at + 1))); // focus first: js/wiki.js shows the card only in a focused text
  });
  await pg.locator("#wiki-card").waitFor({ state: "visible" });
  await sleep(150);
  const r = await pg.evaluate(() => { const c = document.getElementById("wiki-card").getBoundingClientRect(), f = document.querySelector(".fmtbar").getBoundingClientRect(); return { ct: c.top, cb: c.bottom, ft: f.top, kbTop: innerHeight - window.__kb }; });
  ok(r.ct >= 0, `the card is on the screen (${Math.round(r.ct)})`);
  ok(r.cb <= r.ft + 1 && r.cb <= r.kbTop, `the card is above the formatting bar and the keyboard: card foot ${Math.round(r.cb)}, bar ${Math.round(r.ft)}, keyboard ${Math.round(r.kbTop)}`);
  await ctx.close();
});

await kit.finish("e2e-margin");
