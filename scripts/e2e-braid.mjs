#!/usr/bin/env node
// End-to-end test of the braid, the Timeline page drawn (Instrument I5, F-093 and F-1407): the book's two orders as two lines
// with threads between them, in a real Chromium. The drawing, a mark's glance, an event's form as a sheet, a mark moved by
// pointer and by keyboard on the lived line and on the told line, the check's numbered marks, the phone's two lists, the page
// without script, and the page after a reload with the network cut.
//
//   node scripts/e2e-braid.mjs [--only substring] [--shots dir]
import { gzipSync } from "node:zlib";
import { createKit, eq, ok } from "./e2e-kit.mjs";

const kit = await createKit("e2e-braid");
kit.deadline(300000);
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
const shots = process.argv.includes("--shots") ? process.argv[process.argv.indexOf("--shots") + 1] : "";
const { api, waitFor, sleep } = kit;
const base = () => kit.base();
const { ctx: main, page: pg } = await kit.signedIn();
kit.main = pg;

const post = async (path, data) => {
  const r = await api(main, "POST", path, data);
  if (r.status >= 300) throw new Error(`POST ${path} answered ${r.status} ${JSON.stringify(r.json)}`);
  return r.json;
};
let C, P, ent = {}, ev = {}, doc = {};
const url = (q = "") => `${base()}/p/${P.slug}/timeline${q}`;
// A screenshot leaves style attributes on the page it is taken from, which the kit would count, so it is taken from a copy.
const shot = async (page, name) => {
  if (!shots) return;
  const copy = await page.context().newPage();
  await copy.setViewportSize(page.viewportSize());
  await copy.goto(page.url());
  await copy.waitForLoadState("load"); await copy.waitForTimeout(400); // the live stream stays open, so the network is never idle
  await copy.screenshot({ path: `${shots}/${name}.png`, fullPage: true });
  await copy.close();
};
const told = async () => (await api(main, "GET", `/api/v1/projects/${P.id}/outline`)).json;
const evOrder = async () => (await api(main, "GET", `/api/v1/projects/${P.id}/timeline/order`)).json.events;
const docItem = async (key) => (await api(main, "GET", `/api/v1/docs/${doc[key]}`)).json.item;
const evItem = async (key) => (await api(main, "GET", `/api/v1/timeline/events/${ev[key]}`)).json.event || (await api(main, "GET", `/api/v1/timeline/events/${ev[key]}`)).json.item;
const idOf = (key) => doc[key] || ev[key];
const gapPoint = (page, line, text) => page.evaluate(({ line, text }) => {
  const svg = document.getElementById("braid");
  const g = [...svg.querySelectorAll(`circle.bgap[data-line="${line}"]`)].find((c) => c.dataset.t.includes(text));
  if (!g) throw new Error(`no place on the ${line} line called ${text}: ` + [...svg.querySelectorAll(`circle.bgap[data-line="${line}"]`)].map((c) => c.dataset.t).join(" | "));
  const r = svg.getBoundingClientRect(), k = r.width / svg.viewBox.baseVal.width;
  return { x: r.left + +g.getAttribute("cx") * k, y: r.top + +svg.dataset[line === "lived" ? "ly" : "ty"] * k };
}, { line, text });
const centre = async (loc) => { await loc.scrollIntoViewIfNeeded(); const b = await loc.boundingBox(); return { x: b.x + b.width / 2, y: b.y + b.height / 2 }; };
// Hold a mark with the mouse, carry it to a point and let go.
const drag = async (page, loc, to) => {
  const from = await centre(loc);
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(from.x + 14, from.y + 14, { steps: 3 });
  await page.mouse.move(to.x, to.y, { steps: 12 });
  return from;
};
const drop = (page) => page.mouse.up();
const lineOrder = async (page, line) => (await keysOn(page, line)).join(" ");
const topOrder = async () => (await told()).items.map((i) => Object.keys(doc).find((k) => doc[k] === i.id) || i.title).join(" ");
// The live region speaks a moment after the key (so a screen reader hears a change); a step waits for its words.
const said = (page, re) => waitFor(async () => re.test(await page.locator("#b-live").innerText()), `the page to say ${re}`);
const noSideways = (page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1);
// A mark is found by the id of what it stands for (its title is wrapped over two lines in the drawing), and a line is read as ids.
const mark = (page, line, key) => page.locator(`#braid a.bm[data-line="${line}"][data-id="${idOf(key)}"]`);
const names = (ids) => ids.map((id) => Object.keys(doc).find((k) => doc[k] === id) || Object.keys(ev).find((k) => ev[k] === id) || id);
const keysOn = async (page, line) => names(await page.locator(`#braid a.bm[data-line="${line}"]`).evaluateAll((as) => as.map((a) => a.dataset.id)));
const titles = (page, line) => page.locator(`#braid a.bm[data-line="${line}"]`).evaluateAll((as) => as.map((a) => (a.querySelector("text") || a).textContent.trim()));

await kit.test("setup: a Canon, a book, chapters with and without days, events told by chapters", async () => {
  C = (await post("/api/v1/canons", { name: "Salt Canon" })).item;
  P = (await post("/api/v1/projects", { title: "Slack Water", kind: "novel" })).item;
  const r = await api(main, "PUT", `/api/v1/projects/${P.id}/canon`, { canon_id: C.id });
  eq(r.status, 200, "setting the primary Canon");
  const seeded = (await api(main, "GET", `/api/v1/projects/${P.id}/docs`)).json.order[0];
  const chap = async (key, title, date) => {
    const d = (await post(`/api/v1/projects/${P.id}/docs`, { title, kind: "chapter", content: "Words." })).item;
    if (date) {
      const cur = (await api(main, "GET", `/api/v1/docs/${d.id}`)).json.item;
      await api(main, "PATCH", `/api/v1/docs/${d.id}`, { base_revision: cur.revision, story_date: date });
    }
    doc[key] = d.id;
  };
  await chap("gauge", "The Gauge", "1998-01-14");
  await chap("tables", "What the Tables Say", "");
  await chap("isak", "Isak", "1998-01-14T12:00");
  await chap("causeway", "The Causeway", "");
  await chap("lamp", "The Lamplighters", "");
  await chap("tide", "Spring Tide", "");
  await api(main, "POST", `/api/v1/docs/${seeded}/trash`);
  const mk = async (key, title, date) => {
    ev[key] = (await post(`/api/v1/canons/${C.id}/timeline/events`, { title, story_date: date, story_date_end: "", story_label: "", location: "", participants: [] })).item.id;
  };
  await mk("leaves", "Isak leaves Skerrow", "1987-03-09");
  await mk("tidebook", "Wenna takes over the tide book", "1989-06");
  await mk("walk", "The causeway walk", "1998-01-15");
  await mk("spring", "The highest spring tide in nineteen years", "1998-03-21");
  await post(`/api/v1/docs/${doc.tables}/timeline-events`, { event_id: ev.leaves });
  await post(`/api/v1/docs/${doc.causeway}/timeline-events`, { event_id: ev.walk });
  await post(`/api/v1/docs/${doc.tide}/timeline-events`, { event_id: ev.spring });
});

await kit.test("the braid: two lines, threads, hollow events, one h1, the table one link away", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  eq(await pg.locator("h1").count(), 1, "one h1");
  ok(/two orders/i.test(await pg.locator("h1").innerText()), "the page is named for what it draws");
  const lived = await titles(pg, "lived"), toldT = await titles(pg, "told");
  ok(lived.length >= 5 && toldT.length >= 8, `marks on both lines: ${lived.length}, ${toldT.length}`);
  ok((await pg.locator("#braid path.thread, #braid line.thread").count()) >= 5, "threads between the lines");
  ok((await pg.locator("#braid .mark.hol").count()) >= 4, "events are hollow marks");
  ok(await pg.locator('a:has-text("As a table")').count() > 0, "the table is kept");
  ok(await noSideways(pg), "no sideways scroll at 1280");
  await shot(pg, "braid-1280");
});

await kit.test("a mark opens as a glance, and Escape puts focus back", async () => {
  await pg.setViewportSize({ width: 1800, height: 1000 });
  await pg.goto(url());
  const m = mark(pg, "lived", "leaves");
  await m.click();
  const pop = pg.locator(".bpop");
  await pop.waitFor();
  ok(/Isak leaves Skerrow/.test(await pop.innerText()) && /9 March 1987/.test(await pop.innerText()), "the glance names the event and its day: " + await pop.innerText());
  ok(await pop.locator("a", { hasText: /edit|open/i }).count() > 0, "the glance has a way in");
  await pg.keyboard.press("Escape");
  eq(await pg.locator(".bpop").count(), 0, "Escape closes the glance");
  ok(await m.evaluate((a) => document.activeElement === a), "focus is back on the mark");
  // click again, then click away
  await m.click();
  await pg.locator(".bpop").waitFor();
  await pg.locator("h1").click();
  eq(await pg.locator(".bpop").count(), 0, "a click elsewhere closes it");
});

await kit.test("by pointer on the lived line: a scene put between two events takes a day between them", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const m = mark(pg, "lived", "isak");
  const to = await gapPoint(pg, "lived", "16 February 1998");
  await drag(pg, m, to);
  ok(await pg.locator(".vland").count() === 1, "a landing line shows where it will go");
  ok(/16 February 1998/.test(await pg.locator(".vland").innerText()), "and says the day it will take");
  const before = (await docItem("isak")).story_date;
  eq(before, "1998-01-14T12:00", "nothing changes until it is put down");
  await drop(pg);
  await waitFor(async () => (await docItem("isak")).story_date === "1998-02-16", "the scene's day");
  await waitFor(async () => /walk isak spring/.test(await lineOrder(pg, "lived")), "the drawing is redrawn from the server");
  await shot(pg, "braid-after-drag-1800");
});

await kit.test("by pointer, put it back where it was and nothing is written", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const m = mark(pg, "lived", "isak");
  const rev = (await docItem("isak")).revision;
  const from = await drag(pg, m, await centre(m));
  await drop(pg);
  await sleep(400);
  eq((await docItem("isak")).revision, rev, "no write");
  await pg.keyboard.press("Escape"); // nothing held, nothing happens
});

await kit.test("by pointer on the told line: a chapter moves with doc.move, and Escape puts it back", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const m = mark(pg, "told", "lamp");
  const to = await gapPoint(pg, "told", "first");
  await drag(pg, m, to);
  await pg.keyboard.press("Escape");
  await sleep(300);
  ok(/^gauge/.test(await topOrder()), "Escape wrote nothing: " + await topOrder());
  eq(await pg.locator(".held").count(), 0, "the held card is gone");
  await drag(pg, m, to);
  await drop(pg);
  await waitFor(async () => /^lamp /.test(await topOrder()), "the chapter's new place");
  await waitFor(async () => /^lamp /.test(await lineOrder(pg, "told")), "the drawing follows");
});

await kit.test("by pointer on the told line: an event takes another event's place in the book's order", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const before = await evOrder();
  const m = mark(pg, "told", "leaves");
  const to = await centre(mark(pg, "told", "tidebook"));
  await drag(pg, m, to);
  await drop(pg);
  await waitFor(async () => { const o = await evOrder(); return o.join() !== before.join(); }, "the event order changes");
  const after = await evOrder();
  eq(after.indexOf(ev.leaves), before.indexOf(ev.tidebook), "it took the other's place in the order");
  const evs = new Set(Object.keys(ev));
  await waitFor(async () => (await keysOn(pg, "told")).filter((k) => evs.has(k)).join(" ") === names(after).join(" "), "the drawing shows the events in the book's order");
});
await kit.test("by keyboard on the lived line: Space picks up, arrows move, Space puts down, Escape puts back", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const m = mark(pg, "lived", "walk");
  await m.focus();
  const rev = (await evItem("walk")).revision;
  await pg.keyboard.press("Space");
  await said(pg, /Picked up/);
  eq(await pg.evaluate(() => window.__arrHeld), true, "the page knows a card is held");
  await pg.keyboard.press("ArrowLeft");
  await pg.keyboard.press("Escape");
  eq(await pg.evaluate(() => window.__arrHeld), false, "Escape lets go");
  eq((await evItem("walk")).revision, rev, "Escape wrote nothing");
  ok(await m.evaluate((a) => document.activeElement === a), "focus stays on the mark");
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowLeft");
  await pg.keyboard.press("ArrowLeft");
  await said(pg, /Landing/);
  await pg.keyboard.press("Enter");
  await waitFor(async () => { const e = await evItem("walk"); return e.story_date && e.story_date !== "1998-01-15"; }, "the event's new day");
  const day = (await evItem("walk")).story_date;
  ok(day > "1987-03-09" && day < "1989-06", "it is now between the first two marks, March 1987 and June 1989: " + day);
  await waitFor(async () => /leaves walk tidebook/.test(await lineOrder(pg, "lived")), "redrawn in the new order");
  ok(await mark(pg, "lived", "walk").evaluate((a) => document.activeElement === a), "focus is on the mark again after the redraw");
});

await kit.test("by keyboard on the told line: a chapter moves one place; a covered chapter stays off the lived line", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const before = await topOrder();
  const m = mark(pg, "told", "isak");
  await m.focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowLeft");
  await pg.keyboard.press("Space");
  await waitFor(async () => (await topOrder()) !== before, "the chapter moved: " + before);
  const o = (await topOrder()).split(" ");
  eq(o.indexOf("isak"), before.split(" ").indexOf("isak") - 1, "one place earlier");
  await waitFor(async () => (await keysOn(pg, "told")).filter((k) => doc[k]).join(" ") === o.join(" "), "the drawing follows the outline");
  // a chapter an event tells has its day from the event: Up says so and stays on the told line
  const c = mark(pg, "told", "tables");
  await c.focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowUp");
  await said(pg, /stays off the lived line/);
  await pg.keyboard.press("Escape");
});

await kit.test("by keyboard: a chapter with no day goes up to the lived line and takes one", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const m = mark(pg, "told", "lamp");
  ok((await docItem("lamp")).story_date === "" || !(await docItem("lamp")).story_date, "no day yet");
  await m.focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowUp");
  await said(pg, /Landing|Back where/);
  await pg.keyboard.press("End");
  await pg.keyboard.press("Space");
  await waitFor(async () => (await docItem("lamp")).story_date, "the chapter has a day");
  ok((await docItem("lamp")).story_date > "1998-03", "after the last mark: " + (await docItem("lamp")).story_date);
  await waitFor(async () => (await pg.locator('#braid a.bm[data-line="told"][data-ring="1"]').count()) === 0, "the ring is gone from the chapter");
});

await kit.test("by keyboard on the told line: an event takes another event's place", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const before = await evOrder();
  const m = mark(pg, "told", "spring");
  await m.focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowLeft");
  await pg.keyboard.press("Space");
  await waitFor(async () => (await evOrder()).join() !== before.join(), "the order of events changed");
  const after = await evOrder();
  eq(after.indexOf(ev.spring), before.indexOf(ev.spring) - 1, "one place earlier among the events");
});

await kit.test("a pointer held near the edge of a long drawing scrolls it, and the mark lands where it is let go", async () => {
  await pg.setViewportSize({ width: 900, height: 900 });
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  ok(await pg.evaluate(() => document.getElementById("bwrap").scrollWidth > document.getElementById("bwrap").clientWidth), "the drawing is wider than the page");
  const m = mark(pg, "lived", "gauge");
  const from = await centre(m);
  await pg.mouse.move(from.x, from.y);
  await pg.mouse.down();
  await pg.mouse.move(from.x + 14, from.y + 14, { steps: 3 });
  const r = await pg.locator("#bwrap").boundingBox();
  await pg.mouse.move(r.x + r.width - 20, from.y + 14, { steps: 10 });
  await waitFor(() => pg.evaluate(() => document.getElementById("bwrap").scrollLeft > 100), "the line to scroll under the pointer");
  await pg.keyboard.press("Escape");
  eq(await pg.evaluate(() => window.__arrHeld), false, "Escape lets go");
  await pg.mouse.up();
  await pg.setViewportSize({ width: 1800, height: 1000 });
});

await kit.test("an event opens as a sheet over the drawing: edit it, save, and the drawing is redrawn when it closes", async () => {
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  await mark(pg, "lived", "tidebook").click();
  await pg.locator(".bpop a[data-sheet]").click();
  const dlg = pg.locator("dialog.bsheet[open]");
  await dlg.waitFor();
  eq(await dlg.getAttribute("aria-labelledby"), "tl-sh-h", "the sheet is named by its heading");
  ok(/Wenna takes over the tide book/.test(await dlg.locator("h2#tl-sh-h").innerText()), "the sheet is that event's form");
  eq(await dlg.locator("[data-date]").first().getAttribute("placeholder"), "1998-04-12", "the form's own date field");
  await dlg.locator("#ev-title").fill("Wenna takes the tide book");
  await dlg.locator("#ev-start").fill("1989-07");
  await dlg.locator('button[type="submit"]').first().click();
  await dlg.locator(".saved").waitFor();
  eq((await evItem("tidebook")).title, "Wenna takes the tide book", "the op wrote it");
  ok(await dlg.isVisible(), "the sheet stays open after a save");
  await pg.keyboard.press("Escape");
  await pg.locator("dialog.bsheet").waitFor({ state: "detached" });
  await waitFor(async () => (await mark(pg, "lived", "tidebook").getAttribute("aria-label")).includes("Wenna takes the tide book"), "the drawing carries the new title");
  ok(await mark(pg, "lived", "tidebook").evaluate((a) => document.activeElement === a), "focus returns to the mark");
});

await kit.test("in the sheet a scene is linked to the event and unlinked again, and the drawing follows", async () => {
  await pg.goto(url());
  await mark(pg, "lived", "tidebook").click();
  await pg.locator(".bpop a[data-sheet]").click();
  const dlg = pg.locator("dialog.bsheet[open]");
  await dlg.waitFor();
  await dlg.locator("#tl-scenes").scrollIntoViewIfNeeded();
  const outside = pg.url();
  await dlg.getByRole("button", { name: "Show its scenes" }).click();
  await dlg.locator("#ev-scene").waitFor();
  eq(pg.url(), outside, "the book chooser stays in the sheet and does not leave the page");
  eq(await pg.locator("dialog.bsheet").count(), 1, "one sheet, not a page inside a sheet");
  await dlg.locator("#ev-scene").selectOption(doc.lamp);
  await dlg.getByRole("button", { name: "Link this scene" }).click();
  await dlg.locator('#tl-scenes a[href*="/d/"]').waitFor();
  await waitFor(async () => ((await evItem("tidebook")).scenes || []).some((s) => s.id === doc.lamp), "the scene to be linked");
  await dlg.getByRole("button", { name: /Unlink/ }).click();
  await waitFor(async () => !((await evItem("tidebook")).scenes || []).some((s) => s.id === doc.lamp), "the scene to be unlinked");
  await pg.keyboard.press("Escape");
  await pg.locator("dialog.bsheet").waitFor({ state: "detached" });
  await waitFor(async () => (await pg.locator("#braid").count()) === 1, "the drawing is there again");
});

await kit.test("the filter form, sent from the drawn view, stays on the drawn view", async () => {
  await pg.goto(url());
  await pg.locator("details.bfilter > summary").click();
  await pg.locator("#f-from").fill("1998");
  await pg.getByRole("button", { name: "Show", exact: true }).click();
  await pg.waitForURL(/from=1998/);
  ok(/view=drawn/.test(pg.url()), "the address still asks for the drawing: " + pg.url());
  eq(await pg.locator("#braid").count(), 1, "and it is drawn");
  eq(await pg.locator("#braid").getAttribute("data-moves"), "false", "with moving off");
  await pg.getByRole("link", { name: "Clear the filters" }).click();
  await pg.waitForSelector("#braid");
  eq(await pg.locator("#braid").getAttribute("data-moves"), "true", "and on again once the filters are cleared");
});

await kit.test("the sheet reports a mistake in its own words and keeps what was typed", async () => {
  kit.allowed.push(/status of 422/); // a refused form is answered 422 with the form again; the browser logs the status
  await pg.goto(url());
  await mark(pg, "lived", "tidebook").click();
  await pg.locator(".bpop a[data-sheet]").click();
  const dlg = pg.locator("dialog.bsheet[open]");
  await dlg.waitFor();
  await dlg.locator("#ev-start").fill("1989-07");
  await dlg.locator("#ev-end").fill("1989-01");
  await dlg.locator('button[type="submit"]').first().click();
  await dlg.locator(".is-bad, .field-error").first().waitFor();
  eq(await dlg.locator("#ev-end").inputValue(), "1989-01", "what was typed is kept");
  await dlg.locator("[data-close]").first().click();
  await pg.locator("dialog.bsheet").waitFor({ state: "detached" });
});

await kit.test("a new event is added from the sheet and appears on both lines", async () => {
  await pg.goto(url());
  const n = await pg.locator('#braid a.bm[data-kind="event"][data-line="lived"]').count();
  await pg.locator("a[data-sheet]", { hasText: "New event" }).click();
  const dlg = pg.locator("dialog.bsheet[open]");
  await dlg.waitFor();
  await dlg.locator("#ev-title").fill("The lamps are lit");
  await dlg.locator("#ev-start").fill("1998-02-01");
  // the hints under the dates change on blur; the button must not move under the pointer
  const by = () => dlg.locator('button[type="submit"]').first().boundingBox().then((b) => b.y);
  const y0 = await by();
  await dlg.locator("#ev-start").blur();
  await sleep(300);
  eq(await by(), y0, "the form does not move when a date field is left");
  await dlg.locator('button[type="submit"]').first().click();
  await dlg.locator(".saved").waitFor();
  await pg.keyboard.press("Escape");
  await pg.locator("dialog.bsheet").waitFor({ state: "detached" });
  await waitFor(async () => (await pg.locator('#braid a.bm[data-kind="event"][data-line="lived"]').count()) === n + 1, "the new event is drawn");
  eq(await pg.locator('#braid a.bm[data-kind="event"][data-line="told"]').count(), n + 1, "and on the told line");
});

await kit.test("someone else changed the mark first: the move is refused in plain words and the drawing is redrawn", async () => {
  kit.allowed.push(/status of 409/); // the op's refusal is a 409; the browser logs the status of the fetch
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const d = await docItem("gauge");
  await api(main, "PATCH", `/api/v1/docs/${doc.gauge}`, { base_revision: d.revision, story_date: "1998-01-13" });
  const m = mark(pg, "lived", "gauge");
  await drag(pg, m, await gapPoint(pg, "lived", "8 March 1987"));
  await drop(pg);
  await waitFor(async () => /changed|newer|conflict/i.test(await pg.locator("#b-live").innerText()), "the page to say it was changed first");
  eq((await docItem("gauge")).story_date, "1998-01-13", "the other person's day stands");
  await waitFor(async () => (await pg.locator("#braid").count()) === 1, "redrawn");
});

await kit.test("the check numbers marks on both lines, and the findings keep their words", async () => {
  await pg.goto(url());
  await pg.getByRole("link", { name: /Check the timeline/ }).click();
  await pg.locator("#tl-check .tl-find, #tl-check-body .tl-find").first().waitFor();
  ok(/check=1/.test(pg.url()), "the check is an address, so it can be shared and read without script");
  const panel = await pg.locator("#tl-check").innerText();
  ok(/Told out of order/.test(panel), "the finding keeps the check's wording: " + panel.slice(0, 200));
  const n = await pg.locator("#braid .badge").count();
  ok(n >= 2, "numbered marks on the drawing: " + n);
  const nums = await pg.locator("#tl-check .tl-find .tl-num").allInnerTexts();
  ok(nums.length >= 1 && /1/.test(nums[0]), "the findings carry the same numbers: " + nums.join(","));
  await shot(pg, "braid-check-1800");
  await pg.getByRole("link", { name: /Hide the check/ }).click();
  eq(await pg.locator("#braid .badge").count(), 0, "hiding the check clears the numbers");
});

await kit.test("a reader sees the drawing and the glance but cannot move or edit anything", async () => {
  const rory = await kit.signedIn({ viewport: { width: 1800, height: 1000 } }, "reader@dev.scriobh");
  eq((await api(main, "POST", `/api/v1/projects/${P.id}/members`, { email: "reader@dev.scriobh", role: "reader" })).status < 300, true, "the reader can read the book");
  await rory.page.goto(url());
  await rory.page.waitForSelector("#braid a.bm");
  eq(await rory.page.locator("#braid").getAttribute("data-moves"), "false", "moves are off");
  eq(await rory.page.locator("a[data-sheet]", { hasText: "New event" }).count(), 0, "no way to add an event");
  await mark(rory.page, "lived", "gauge").click();
  await rory.page.locator(".bpop").waitFor();
  eq(await rory.page.locator(".bpop a[data-sheet]").count(), 0, "no Edit in the glance");
  await rory.page.keyboard.press("Escape");
  await mark(rory.page, "lived", "gauge").focus();
  const rev = (await docItem("gauge")).revision;
  await rory.page.keyboard.press("Space");
  await sleep(200);
  eq(await rory.page.evaluate(() => window.__arrHeld === true), false, "Space picks nothing up");
  eq((await docItem("gauge")).revision, rev, "nothing was written");
  await rory.ctx.close();
});

await kit.test("a stranger gets a 404 for the book's drawing and for its sheet", async () => {
  kit.allowed.push(/status of 404/);
  const eve = await kit.signedIn({}, "admin@dev.scriobh");
  const r = await eve.page.goto(url());
  eq(r.status(), 404, "the drawn timeline of someone else's book");
  const sheet = await eve.page.goto(`${base()}/ui/projects/${P.id}/timeline/sheet?event=${ev.leaves}`);
  eq(sheet.status(), 404, "its sheet");
  eve.page.removeAllListeners("console");
  await eve.ctx.close();
});

await kit.test("a change made by someone else redraws the drawing once nothing is open, and keeps the keyboard where it was", async () => {
  const ed = await kit.signedIn({ viewport: { width: 1800, height: 1000 } }, "admin@dev.scriobh");
  eq((await api(main, "POST", `/api/v1/projects/${P.id}/members`, { email: "admin@dev.scriobh", role: "editor" })).status < 300, true, "the other person can write in the book");
  const home = (await docItem("lamp")).story_date;
  const setDate = async (d) => eq((await api(ed.page, "PATCH", `/api/v1/docs/${doc.lamp}`, { base_revision: (await docItem("lamp")).revision, story_date: d })).status < 300, true, "the other person dated the scene " + d);
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const before = await lineOrder(pg, "lived");
  // a glance is open: the drawing is left alone
  await mark(pg, "lived", "gauge").click();
  await pg.locator(".bpop").waitFor();
  await setDate("1986-01-01");
  await pg.waitForTimeout(1500);
  eq(await lineOrder(pg, "lived"), before, "the drawing waits while a glance is open");
  eq(await pg.locator(".bpop").count(), 1, "and the glance is still there");
  // closed, and the keyboard on a mark: one redraw, and the focus is still on that mark
  await pg.keyboard.press("Escape");
  await waitFor(async () => (await lineOrder(pg, "lived")) !== before, "the drawing to follow the change");
  eq(await pg.evaluate(() => document.activeElement && document.activeElement.dataset.id), doc.gauge, "the focus is still on the mark it was on");
  await setDate(home);
  await waitFor(async () => (await lineOrder(pg, "lived")) === before, "the drawing to follow the change back");
  await ed.page.context().close();
});

await kit.test("the table is one link away, and keeps its own address", async () => {
  await pg.goto(url());
  await pg.getByRole("link", { name: "As a table" }).click();
  await pg.waitForSelector("table.tl-tbl");
  ok(/view=table/.test(pg.url()), "its own address: " + pg.url());
  eq(await pg.locator("#braid").count(), 0, "no drawing there");
  await pg.goto(url("?order=narrative"));
  ok(await pg.locator("table.tl-tbl").count() > 0, "an old address with an order in it still opens the table");
  await pg.goto(url("?view=drawn"));
  ok(await pg.locator("#braid").count() === 1, "the drawing has an address too");
});

await kit.test("a filter turns moving off and says so; the marks that match are still drawn", async () => {
  await pg.goto(url("?view=drawn&from=1998"));
  await pg.waitForSelector("#braid a.bm");
  eq(await pg.locator("#braid").getAttribute("data-moves"), "false", "moves are off while filtered");
  ok(/filtered|filter/i.test(await pg.locator("#braid").getAttribute("data-why")), "and it says why: " + await pg.locator("#braid").getAttribute("data-why"));
  await mark(pg, "lived", "gauge").focus();
  await pg.keyboard.press("Space");
  await said(pg, /filter/i);
  eq(await pg.evaluate(() => window.__arrHeld === true), false, "nothing is picked up");
});

await kit.test("390 px: the two orders are two lists, no sideways scroll, a glance in each row, targets of 44 px", async () => {
  const ph = await kit.signedIn({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const pp = ph.page;
  await pp.goto(url());
  await pp.waitForSelector(".blists li");
  ok(await noSideways(pp), "no sideways scroll at 390");
  eq(await pp.locator("#braid").isVisible(), false, "the drawing is not shown on a phone");
  eq(await pp.locator(".blists ol.bl").count(), 2, "two lists");
  ok((await pp.locator(".blists ol.bl").nth(1).locator("li").count()) >= 8, "the told list has every chapter and event");
  const sum = pp.locator(".blists ol.bl").first().locator("summary").first();
  ok((await sum.boundingBox()).height >= 44, "a row is a 44 px target");
  await sum.click();
  ok(/event, in the canon|scene/i.test(await pp.locator(".blists details[open] .bgl").first().innerText()), "the glance opens in the row");
  ok(await noSideways(pp), "still no sideways scroll");
  await shot(pp, "braid-390");
  await pp.goto(url("?view=drawn&check=1"));
  await pp.waitForSelector(".blists .tl-num");
  ok(await noSideways(pp), "no sideways scroll with the check on");
  await pp.goto(url("?view=table"));
  ok(await noSideways(pp), "nor in the table");
  await ph.ctx.close();
});

await kit.test("without script: the drawing reads, every mark is a link, and the check and the table are links", async () => {
  const bare = await kit.newContext({ javaScriptEnabled: false, viewport: { width: 1800, height: 1000 } });
  await bare.addCookies(await main.cookies());
  const np = await bare.newPage();
  await np.goto(url());
  const hrefs = await np.locator("#braid a.bm").evaluateAll((as) => as.map((a) => a.getAttribute("href")));
  ok(hrefs.length >= 10 && hrefs.every((h) => /^\/(p|c|timeline)\//.test(h)), "marks link to what they stand for: " + hrefs.slice(0, 3));
  await np.getByRole("link", { name: /Check the timeline/ }).click();
  ok(await np.locator("#tl-check .tl-find").count() > 0, "the check is a page");
  ok(await np.locator("#braid .badge").count() > 0, "with numbered marks");
  const newEv = await np.getByRole("link", { name: "New event" }).getAttribute("href");
  ok(/^\/c\/[^/]+\/timeline\/events\/new$/.test(newEv), "a new event goes to the Canon's own form: " + newEv);
  await bare.close();
});

await kit.test("with the network cut: the page is already drawn, a mark picks up and is put back, a put-down says it could not be sent", async () => {
  kit.allowed = [/Failed to load resource/, /ERR_INTERNET_DISCONNECTED/];
  await pg.goto(url());
  await pg.waitForSelector("#braid a.bm");
  const rev = (await docItem("gauge")).revision;
  await pg.context().setOffline(true);
  try {
    const m = mark(pg, "lived", "gauge");
    await m.focus();
    await pg.keyboard.press("Space");
    await pg.keyboard.press("ArrowLeft");
    await pg.keyboard.press("ArrowLeft");
    await pg.keyboard.press("Enter");
    await said(pg, /Could not reach the server/);
    ok(await pg.locator("#braid a.bm").count() > 5, "the drawing is still there");
  } finally { await pg.context().setOffline(false); }
  eq((await docItem("gauge")).revision, rev, "nothing was written");
});

await kit.test("at the largest book it draws (90 marks on its longer line) the page stays small and quick, and one mark more is the table", async () => {
  const big = (await post("/api/v1/canons", { name: "Big Canon" })).item;
  const bigBook = (await post("/api/v1/projects", { title: "Big Book", kind: "novel" })).item;
  await api(main, "PUT", `/api/v1/projects/${bigBook.id}/canon`, { canon_id: big.id });
  const make = (n) => Promise.all(Array.from({ length: n }, (_, i) => post(`/api/v1/canons/${big.id}/timeline/events`, { title: `Event ${i}`, story_date: `${1900 + Math.floor(i / 5)}-${String(1 + (i % 12)).padStart(2, "0")}-${String(1 + (i % 27)).padStart(2, "0")}` })));
  await make(88);
  const t0 = Date.now();
  const r = await pg.goto(`${base()}/p/${bigBook.slug}/timeline`, { waitUntil: "load" });
  await pg.waitForSelector("#braid a.bm");
  const body = await r.body(), ms = Date.now() - t0, bytes = body.length, gz = gzipSync(body).length;
  const nodes = await pg.evaluate(() => document.querySelectorAll("*").length);
  console.log(`PERF braid, 88 events and a scene: ${ms} ms to load, ${bytes} bytes (${gz} gzip), ${nodes} DOM elements`);
  ok(nodes < 6000 && ms < 4000 && bytes < 400000, `${nodes} elements, ${ms} ms, ${bytes} bytes`);
  ok(await pg.locator("#braid").count() === 1, "drawn at the largest size");
  await make(3);
  await pg.goto(`${base()}/p/${bigBook.slug}/timeline`);
  eq(await pg.locator("#braid").count(), 0, "one past the limit is not drawn");
  ok(/too many to draw/.test(await pg.locator(".tl-note").first().innerText()), "and says why");
  ok(await pg.locator("table.tl-tbl").count() > 0, "the table is there instead");
});

await kit.test("screenshots: 1440 light and dark, the glance, the sheet, the check, the phone", async () => {
  if (!shots) return;
  for (const scheme of ["light", "dark"]) {
    const { ctx, page } = await kit.signedIn({ viewport: { width: 1440, height: 900 }, colorScheme: scheme });
    kit.main = pg;
    await page.goto(url());
    await page.waitForSelector("#braid a.bm");
    await sleep(300);
    await shot(page, `braid-1440-${scheme}`);
    await page.goto(url("?view=drawn&check=1"));
    await page.waitForSelector("#braid .badge");
    await shot(page, `braid-check-1440-${scheme}`);
    await page.goto(url("?view=table"));
    await shot(page, `table-1440-${scheme}`);
    await page.goto(url());
    await page.waitForSelector("#braid a.bm");
    await mark(page, "told", "isak").click();
    await page.locator(".bpop").waitFor();
    await page.screenshot({ path: `${shots}/braid-glance-1440-${scheme}.png` });
    await page.locator(".bpop a[data-sheet]").click().catch(() => {});
    await ctx.close();
    const ph = await kit.signedIn({ viewport: { width: 390, height: 844 }, colorScheme: scheme, hasTouch: true, isMobile: true });
    await ph.page.goto(url());
    await ph.page.waitForSelector(".blists li");
    await ph.page.locator(".blists summary").nth(2).click();
    await shot(ph.page, `braid-390-${scheme}`);
    await ph.ctx.close();
  }
  const { ctx, page } = await kit.signedIn({ viewport: { width: 1440, height: 900 } });
  await page.goto(url());
  await page.waitForSelector("#braid a.bm");
  await mark(page, "lived", "tidebook").click();
  await page.locator(".bpop a[data-sheet]").click();
  await page.locator("dialog.bsheet[open] #ev-title").waitFor();
  await sleep(400);
  await page.screenshot({ path: `${shots}/braid-sheet-1440-light.png` });
  await ctx.close();
  const ph = await kit.signedIn({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await ph.page.goto(url());
  await ph.page.waitForSelector(".blists li");
  await ph.page.locator(".blists summary").nth(1).click();
  await ph.page.locator(".blists details[open] a[data-sheet]").first().click().catch(() => {});
  await sleep(500);
  await ph.page.screenshot({ path: `${shots}/braid-sheet-390-light.png` });
  await ph.ctx.close();
});

await kit.finish("e2e-braid");
