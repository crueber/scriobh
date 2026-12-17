#!/usr/bin/env node
// The writing page holds still (invariant 8; Instrument I2), in a real Chromium against the real binary.
//
//   node scripts/e2e-still.mjs [--only substring]
//
// With the caret in the text, it records where the title, the first paragraph and the caret are, then brings each edge and each
// notice in and out the ways a writer does (the pointer at the top edge, Esc, Tab, a cut network, a server that refuses) and checks
// that none of the three moved by even a pixel. It also checks the saved dot's form in each state, since a state must never be told
// by colour alone, and that the hidden bar can still be reached by Tab. It runs at 1440, 1152 and 1024 px.
import { createKit, eq, ok } from "./e2e-kit.mjs";

const args = process.argv.slice(2);
const kit = await createKit("e2e-still");
kit.atRest = true; // this script tests the page at rest: no pinned bar (e2e-kit's pinEdges)
kit.deadline(6 * 60 * 1000);
kit.only = args.includes("--only") ? args[args.indexOf("--only") + 1] : "";
const { api, waitFor } = kit;

const { ctx: main } = await kit.signedIn();
const para = "The gauge at the quay was a post of black oak with brass numbers screwed to it, and she read it every morning before she read anything else.";
// A fresh chapter for each step, so the words one step types never move the next step's page.
const fresh = async () => {
  const made = (await api(main, "POST", "/api/v1/projects", { title: "Still water", kind: "novel" })).json.item;
  const id = (await api(main, "GET", `/api/v1/projects/${made.id}/docs`)).json.order[0];
  const cur = (await api(main, "GET", `/api/v1/docs/${id}`)).json.item;
  eq((await api(main, "PATCH", `/api/v1/docs/${id}`, { base_revision: cur.revision, content: [para, para, para, para].join("\n\n") })).status, 200, "seeding the chapter");
  fresh.last = made;
  return `${kit.base()}/p/${made.slug}/d/${id}`;
};

// Where the three things are: the title, the first paragraph and the caret, rounded to the pixel.
const where = (page) => page.evaluate(() => {
  const r = (el) => { const b = el.getBoundingClientRect(); return [b.left, b.top, b.width, b.height].map(Math.round).join(","); };
  const sel = getSelection(), range = sel.rangeCount ? sel.getRangeAt(0).cloneRange() : null;
  const caret = range ? (() => { const rs = range.getClientRects(); const b = rs.length ? rs[0] : range.getBoundingClientRect(); return [b.left, b.top].map(Math.round).join(","); })() : "none";
  return { title: r(document.getElementById("doc-title-h")), para: r(document.querySelector(".scriobh-prose > p")), caret };
});
const same = async (page, before, what) => {
  const now = await where(page);
  for (const k of ["title", "para", "caret"]) eq(now[k], before[k], `${what}: the ${k} moved`);
};
const dot = (page) => page.evaluate(() => {
  const d = document.querySelector("#save-state .savestate-dot"), c = getComputedStyle(d);
  return { fill: c.backgroundColor !== "rgba(0, 0, 0, 0)" && c.backgroundImage === "none" ? "solid" : "ring", line: c.borderTopStyle, seen: c.display !== "none" && +c.opacity > 0 && +getComputedStyle(d.parentElement).opacity > 0 && d.getBoundingClientRect().width > 0 };
});
// A chapter opens with the bar in (js/edges.js, from the server's class); the first key that types takes it away. This is that key,
// then the letter taken back, so the page is at rest the way a writer gets it there. The pointer is left where it was.
const rest = async (page) => {
  await page.keyboard.type("q");
  await page.keyboard.press("Backspace");
  await waitFor(async () => !(await barSeen(page)), "typing to take the bar away", 2000);
};
const edgesOn = (page) => page.evaluate(() => document.body.classList.contains("edges"));
const barSeen = (page) => page.evaluate(() => +getComputedStyle(document.querySelector(".topbar .crumb")).opacity > 0.5);

for (const w of [1440, 1152, 1024]) {
  await kit.test(`${w} px: the bar comes and goes by the top edge, Esc and Tab, and the page does not move`, async () => {
    const ctx = await kit.newContext({ viewport: { width: w, height: 900 } });
    await ctx.addCookies(await main.cookies());
    const pg = await ctx.newPage();
    await pg.goto(await fresh(), { waitUntil: "load" });
    await pg.waitForSelector(".scriobh-prose");
    await pg.evaluate(() => document.fonts.ready);
    await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
    await pg.mouse.move(w / 2, 600);
    await pg.waitForTimeout(200);
    ok(await barSeen(pg), "the bar is not in when the chapter opens");
    await rest(pg);
    ok(!(await barSeen(pg)), "the bar is shown while writing");
    await waitFor(async () => !(await dot(pg)).seen, "the dot to go at rest while saved or saving (only a state that needs the writer shows it)", 2000);
    const before = await where(pg);
    // The pointer at the top edge brings it, and the pointer back on the page leaves it in.
    await pg.mouse.move(w / 2, 2);
    await waitFor(() => barSeen(pg), "the bar at the top edge", 2000);
    await same(pg, before, "the bar coming in at the top edge");
    await pg.mouse.move(w / 2, 600);
    await pg.waitForTimeout(400);
    ok(await barSeen(pg), "the bar left when the pointer went back to the page");
    await same(pg, before, "the pointer back on the page");
    // Esc hides it; Esc again shows it; and so on; typing hides it too.
    await pg.keyboard.press("Escape");
    await waitFor(async () => !(await barSeen(pg)), "the bar to leave on Esc", 2000);
    await same(pg, before, "Esc");
    await pg.keyboard.press("Escape");
    await waitFor(() => barSeen(pg), "the bar on a second Esc", 2000);
    await same(pg, before, "a second Esc");
    await pg.keyboard.press("Shift+ArrowLeft"); await pg.keyboard.press("Shift+ArrowRight"); // a key that does not type leaves it
    ok(await edgesOn(pg), "a key that does not type took the bar away");
    const t0 = (await where(pg)).caret;
    await pg.keyboard.type("q");
    await waitFor(async () => !(await barSeen(pg)), "typing to take the bar away", 2000);
    await pg.keyboard.press("Backspace");
    eq((await where(pg)).caret, t0, "the caret after typing and deleting a letter");
    // Tab reaches the hidden bar: focus on the book's link brings it in, with the page still.
    await pg.locator(".crumb-project").focus();
    await waitFor(() => barSeen(pg), "the bar when focus is in it", 2000);
    await same(pg, { ...before, caret: (await where(pg)).caret }, "focus in the bar");
    await pg.keyboard.press("Escape");
    await waitFor(async () => !(await barSeen(pg)), "Esc from the bar to take it away", 2000);
    eq(await pg.evaluate(() => !!document.activeElement.closest(".scriobh-prose")), true, "Esc from the bar gives the text the keyboard");
    await ctx.close();
  });

  await kit.test(`${w} px: the rail opens by the pointer, Mod+\\ and Tab, closes on Esc, and the page does not move`, async () => {
    const ctx = await kit.newContext({ viewport: { width: w, height: 900 } });
    await ctx.addCookies(await main.cookies());
    const pg = await ctx.newPage();
    await pg.goto(await fresh(), { waitUntil: "load" });
    await pg.waitForSelector(".scriobh-prose");
    await pg.evaluate(() => document.fonts.ready);
    await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
    await pg.mouse.move(w / 2, 600);
    await rest(pg);
    const wide = () => pg.locator("#rail").evaluate((r) => Math.round(r.getBoundingClientRect().width));
    ok((await wide()) < 80, "the rail is open at rest");
    ok(await pg.locator("#rail .tree-row.is-current .tree-title").isVisible(), "the current chapter is not named at rest");
    const before = await where(pg);
    await pg.mouse.move(28, 450);
    await waitFor(async () => (await wide()) > 200, "the rail to open under the pointer", 2000);
    ok(await pg.locator("#tree-filter").isVisible(), "no filter in the opened rail");
    eq(await pg.locator("#rail .tree-count:visible").count(), 0, "counts in the opened rail");
    await same(pg, before, "the rail opening under the pointer");
    await pg.mouse.move(w / 2, 600);
    await waitFor(async () => (await wide()) < 80, "the rail to close when the pointer leaves", 2000);
    await pg.keyboard.press("ControlOrMeta+Backslash");
    await waitFor(async () => (await wide()) > 200, "the rail on Mod+\\", 2000);
    ok(await pg.evaluate(() => !!document.activeElement.closest("#rail .tree-row.is-current")), "Mod+\\ did not put the keyboard in the current row");
    await same(pg, { ...before, caret: (await where(pg)).caret }, "the rail on Mod+\\");
    const barBefore = await edgesOn(pg); // the pointer's walk to the rail brought the bar in; Esc in the rail leaves it as it is
    await pg.keyboard.press("Escape");
    await waitFor(async () => (await wide()) < 80, "Esc to close the rail", 2000);
    ok(await pg.evaluate(() => !!document.activeElement.closest(".scriobh-prose")), "Esc from the rail did not give the text the keyboard");
    eq(await edgesOn(pg), barBefore, "Esc in the rail also changed the bar");
    await pg.locator("#rail .tree-row.is-current").focus(); // where Tab lands in the rail
    await waitFor(async () => (await wide()) > 200, "the rail when focus is in it", 2000);
    await pg.keyboard.press("Escape");
    await waitFor(async () => (await wide()) < 80, "Esc to close the rail opened by focus", 2000);
    await ctx.close();
  });

  await kit.test(`${w} px: notices and save states come and go above the page, and the dot changes form`, async () => {
    kit.allowed = [/ERR_INTERNET_DISCONNECTED/, /status of 503/, /Failed to load resource/, /ERR_/];
    const ctx = await kit.newContext({ viewport: { width: w, height: 900 } });
    await ctx.addCookies(await main.cookies());
    const pg = await ctx.newPage();
    await pg.goto(await fresh(), { waitUntil: "load" });
    await pg.waitForSelector(".scriobh-prose");
    await pg.evaluate(() => document.fonts.ready);
    // The caret goes at the end of the first paragraph, so typing never scrolls the page; a word may wrap that paragraph onto
    // another line, so its top edge is compared, not its height.
    await pg.locator(".scriobh-prose > p").first().click();
    await pg.keyboard.press("End");
    await pg.mouse.move(w / 2, 600);
    const top = async () => { const x = await where(pg); return { title: x.title, para: x.para.split(",").slice(0, 3).join(",") }; };
    const before = await top();
    const saved = await dot(pg);
    eq(saved.fill + " " + saved.line, "solid solid", "the dot when saved");
    const st = () => pg.locator("#save-state").getAttribute("data-state");
    // Offline: a dashed ring, a notice at the top; the title and the first paragraph stay put while it comes and goes.
    await ctx.setOffline(true);
    await pg.keyboard.type(" Rain.");
    await waitFor(async () => (await st()) === "offline", "Offline", 10000);
    await waitFor(() => pg.getByRole("group", { name: "Notice" }).count(), "the offline notice", 5000);
    const off = await dot(pg);
    eq(off.fill + " " + off.line, "ring dashed", "the dot when offline");
    const n = await pg.getByRole("group", { name: "Notice" }).boundingBox();
    const t = await pg.locator("#doc-title-h").boundingBox();
    ok(n.y + n.height <= t.y, `the notice (bottom ${n.y + n.height}) covers the title (top ${t.y})`);
    const mid = await top();
    eq(mid.title, before.title, "the offline notice moved the title");
    eq(mid.para, before.para, "the offline notice moved the first paragraph");
    await pg.keyboard.press("Escape");
    await waitFor(() => barSeen(pg), "the bar on Esc with a notice up", 2000);
    const n2 = await pg.getByRole("group", { name: "Notice" }).boundingBox();
    const bar = await pg.locator("#fmtbar").boundingBox();
    ok(n2.y >= bar.y + bar.height - 1, "the notice is under the bar while the bar is in");
    eq((await top()).para, before.para, "the bar with a notice up moved the first paragraph");
    await pg.keyboard.press("Escape");
    await ctx.setOffline(false);
    await pg.evaluate(() => window.dispatchEvent(new Event("online")));
    await waitFor(async () => (await st()) === "saved", "Saved again", 15000);
    await waitFor(async () => !(await pg.getByRole("group", { name: "Notice" }).count()), "the notice to leave", 5000);
    eq((await top()).para, before.para, "the notice leaving moved the first paragraph");
    // Not saved: a solid dot in danger.
    let once = 0;
    await pg.route("**/api/v1/docs/*", (r) => (r.request().method() === "PATCH" && once++ === 0 ? r.fulfill({ status: 503, headers: { "Content-Type": "application/json" }, body: '{"error":{"code":"internal","message":"x"}}' }) : r.continue()));
    await pg.keyboard.type(" Wind.");
    await waitFor(async () => (await st()) === "error", "Not saved", 10000);
    const bad = await dot(pg);
    eq(bad.fill, "solid", "the dot when not saved");
    eq((await top()).para, before.para, "the not-saved notice moved the first paragraph");
    await pg.getByRole("group", { name: "Notice" }).getByRole("button", { name: "Retry now" }).click();
    await waitFor(async () => (await st()) === "saved", "Saved after Retry now", 10000);
    await pg.unroute("**/api/v1/docs/*");
    await ctx.close();
  });
}

await kit.test("1024 px: two notices stack inside the window, a long chapter name stops short of the text, and the drawer, the count and Alt+Shift+F move nothing", async () => {
  const ctx = await kit.newContext({ viewport: { width: 1024, height: 900 } });
  await ctx.addCookies(await main.cookies());
  const pg = await ctx.newPage();
  const url = await fresh();
  const id = url.split("/d/")[1];
  const cur = (await api(main, "GET", `/api/v1/docs/${id}`)).json.item;
  eq((await api(main, "PATCH", `/api/v1/docs/${id}`, { base_revision: cur.revision, title: "The Night the Harbour Board Sent the Heights to a Screen Forty Miles Away" })).status, 200, "a long title");
  await pg.goto(url, { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  await pg.evaluate(() => document.fonts.ready);
  await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
  await pg.mouse.move(512, 600);
  await rest(pg);
  // The current chapter's name beside its mark ends before the column starts.
  const name = await pg.locator("#rail .tree-row.is-current .tree-title").boundingBox();
  const col = await pg.locator(".scriobh-prose > p").first().boundingBox();
  ok(name && name.x + name.width <= col.x - 8, `the rail's name (right ${name && name.x + name.width}) runs into the text (left ${col.x})`);
  const before = await where(pg);
  // Two notices at once: both inside the window, neither above its top.
  await pg.evaluate(() => {
    const n = document.getElementById("notices");
    for (const t of ["First notice.", "Second notice, a little longer than the first so that it wraps if it has to."]) {
      const b = document.createElement("div"); b.className = "notice-bar"; b.setAttribute("role", "group"); b.setAttribute("aria-label", "Notice");
      const m = document.createElement("p"); m.className = "notice-msg"; m.textContent = t; b.appendChild(m); n.appendChild(b);
    }
  });
  const boxes = await pg.getByRole("group", { name: "Notice" }).evaluateAll((els) => els.map((e) => e.getBoundingClientRect().top));
  ok(boxes.length === 2 && boxes.every((t) => t >= 0), "a stacked notice is above the top of the window: " + boxes);
  await same(pg, before, "two notices");
  await pg.evaluate(() => document.querySelectorAll("#notices > .notice-bar").forEach((b) => b.remove()));
  // The drawer comes in over the page.
  await pg.evaluate(() => window.scriobh.inspector.open("details"));
  await waitFor(() => pg.locator("#inspector.is-open").count(), "the drawer to open", 2000);
  await same(pg, { ...before, caret: (await where(pg)).caret }, "the drawer opening");
  await pg.evaluate(() => window.scriobh.inspector.close(false));
  // The count's menu.
  await pg.keyboard.press("Escape");
  await waitFor(() => barSeen(pg), "the bar", 2000);
  await pg.locator("#st-counts").click();
  await waitFor(() => pg.locator("#count-menu:popover-open").count(), "the count's menu", 2000);
  ok(/\d/.test(await pg.locator("#count-book").innerText()), "the count's menu has no book total");
  await same(pg, { ...before, caret: (await where(pg)).caret }, "the count's menu");
  await pg.keyboard.press("Escape");
  await pg.locator(".scriobh-prose > p").nth(1).click({ position: { x: 40, y: 8 } });
  await pg.mouse.move(512, 600);
  // Alt+Shift+F hides the rail and the dot, and moves nothing.
  const b2 = await where(pg);
  await pg.keyboard.press("Alt+Shift+KeyF");
  await waitFor(async () => !(await pg.locator("#rail").isVisible()), "the rail to go in focus mode", 2000);
  ok(!(await dot(pg)).seen || (await pg.evaluate(() => getComputedStyle(document.getElementById("save-state")).visibility)) === "hidden", "the dot is still shown in focus mode");
  await same(pg, b2, "Alt+Shift+F");
  await pg.keyboard.press("Alt+Shift+KeyF");
  await waitFor(() => pg.locator("#rail").isVisible(), "the rail to come back", 2000);
  await ctx.close();
});

await kit.test("1024 px with touch and the keyboard up: the formatting bar is the dock, on the keyboard and drawn while typing; a mouse never gets it", async () => {
  for (const touch of [true, false]) {
    const ctx = await kit.newContext({ viewport: { width: 1024, height: 768 }, hasTouch: touch, isMobile: false });
    await ctx.addCookies(await main.cookies());
    const pg = await ctx.newPage();
    await pg.goto(await fresh(), { waitUntil: "load" });
    await pg.waitForSelector(".scriobh-prose");
    await pg.locator(".scriobh-prose").click();
    await pg.keyboard.type("Typed with the keyboard up. ");
    await pg.evaluate(() => { document.documentElement.classList.add("kb"); document.documentElement.style.setProperty("--kb", "320px"); });
    const g = await pg.evaluate(() => { const b = document.getElementById("fmtbar"), r = b.getBoundingClientRect(), first = b.querySelector('[data-cmd="bold"]'); return { pos: getComputedStyle(b).position, bottom: r.bottom, w: r.width, op: getComputedStyle(first).opacity }; });
    if (touch) {
      ok(g.pos === "fixed" && Math.abs(g.bottom - (768 - 320)) < 1 && Math.abs(g.w - 1024) < 1, `touch: the dock sits on the keyboard across the screen (${JSON.stringify(g)})`);
      eq(g.op, "1", "touch: its buttons are drawn while typing");
    } else ok(g.pos !== "fixed", `a mouse: the bar stays at the top edge (${JSON.stringify(g)})`);
    await ctx.close();
  }
});

await kit.test("1024 px with touch: a tap on the dot brings the bar in and takes it away", async () => {
  const ctx = await kit.newContext({ viewport: { width: 1024, height: 768 }, hasTouch: true, isMobile: false });
  await ctx.addCookies(await main.cookies());
  const pg = await ctx.newPage();
  await pg.goto(await fresh(), { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  ok(await barSeen(pg), "the bar is not in when the chapter opens");
  const box = await pg.locator("#save-state").boundingBox();
  ok(box.width >= 44 && box.height >= 44, `the dot's touch target is ${Math.round(box.width)} by ${Math.round(box.height)} px, under 44`);
  await pg.locator("#save-state").tap();
  await waitFor(async () => !(await barSeen(pg)), "the bar to go after a tap on the dot", 2000);
  await pg.locator("#save-state").tap();
  await waitFor(() => barSeen(pg), "the bar after a second tap", 2000);
  await ctx.close();
});

await kit.test("1440 px: Esc with the [[ list open closes the list and leaves the bar alone", async () => {
  const ctx = await kit.newContext({ viewport: { width: 1440, height: 900 } });
  await ctx.addCookies(await main.cookies());
  const pg = await ctx.newPage();
  await pg.goto(await fresh(), { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  await pg.locator(".scriobh-prose > p").last().click();
  await pg.keyboard.press("End");
  await pg.keyboard.type(" [[");
  const listUp = await waitFor(() => pg.locator("#wiki-list:not([hidden])").count(), "the [[ list", 4000).then(() => true, () => false);
  if (!listUp) { console.log("      (no [[ list in this build: skipped)"); await ctx.close(); return; }
  ok(!(await edgesOn(pg)), "typing did not take the bar away");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await pg.locator("#wiki-list:not([hidden])").count()), "Esc to close the [[ list", 2000);
  ok(!(await edgesOn(pg)), "Esc on the [[ list also brought the bar in");
  await ctx.close();
});

await kit.test("the bar's section tabs are whole at 1024, 1152, 1280 and 1440 px, with the bar brought in, with a sprint running, and in focus mode with Leave focus on the bar", async () => {
  const sizes = [[1024, false], [1152, false], [1440, false], [1024, true], [1152, true], [1280, true], [1440, true]];
  for (const [w, sprint, focus] of [...sizes, ...sizes.map(([w, s]) => [w, s, true])]) {

    const ctx = await kit.newContext({ viewport: { width: w, height: 800 } });
    await ctx.addCookies(await main.cookies());
    const pg = await ctx.newPage();
    const url = await fresh();
    if (sprint) { // a sprint shows on its own project's pages
      await api(main, "POST", "/api/v1/me/studio/sprint/abandon");
      eq((await api(main, "POST", `/api/v1/projects/${fresh.last.id}/studio/sprints`, { minutes: 25 })).status, 201, "a sprint");
    }
    await pg.goto(url, { waitUntil: "load" });
    await pg.waitForSelector(".scriobh-prose");
    await pg.evaluate(() => document.fonts.ready);
    if (focus) { // focus mode's Esc leaves it: the pointer at the top edge brings the bar instead
      await pg.locator(".scriobh-prose").click();
      await pg.keyboard.press("Alt+Shift+KeyF");
      await pg.mouse.move(w / 2, 2);
    } // not in focus mode: the bar is in as the chapter opens
    await waitFor(() => barSeen(pg), "the bar", 2000);
    const at = `at ${w} px${sprint ? " with a sprint" : ""}${focus ? " in focus mode" : ""}`;
    if (focus) {
      const l = await pg.locator("#focus-leave").boundingBox();
      ok(!!l && l.x + l.width <= w, `${at} Leave focus is on the bar and whole`);
      const tools = await pg.locator(".topbar-right > *").evaluateAll((a) => a.map((e) => e.getBoundingClientRect()).filter((r) => r.width).sort((x, y) => x.left - y.left)); // as drawn: the dot's slot is moved by order
      ok(tools.every((r, i) => i === 0 || r.left >= tools[i - 1].right - 0.5), `${at} the bar's tools overlap`);
    }
    const t = await pg.locator(".topbar .ptabs").evaluate((e) => ({ w: e.clientWidth, s: e.scrollWidth, right: e.getBoundingClientRect().right, tools: document.querySelector(".topbar-right").getBoundingClientRect().left }));
    ok(t.s <= t.w, `${at} the tabs need ${t.s} px and have ${t.w}: one is clipped`);
    ok(t.right <= t.tools, `${at} the tabs run under the bar's tools`);
    if (sprint) eq(await pg.locator("#st-sprint").isVisible(), w >= 1280, `at ${w} px the sprint's line is ${w >= 1280 ? "not " : ""}on the bar`);
    await ctx.close();
  }
  await api(main, "POST", "/api/v1/me/studio/sprint/abandon");
});

await kit.test("the dot stays put at rest at 1024, 1152 and 1440 px while the words, the time and the count change under it", async () => {
  for (const w of [1024, 1152, 1440]) {
    const ctx = await kit.newContext({ viewport: { width: w, height: 800 } });
    await ctx.addCookies(await main.cookies());
    const pg = await ctx.newPage();
    await pg.goto(await fresh(), { waitUntil: "load" }); // a chapter of its own, so no other tab holds it
    await pg.waitForSelector(".scriobh-prose");
    await pg.evaluate(() => { window.__dx = new Set(); window.__seen = new Set(); const d = document.querySelector(".savestate-dot"); const f = () => { window.__dx.add(Math.round(d.getBoundingClientRect().x * 10) / 10); window.__seen.add(document.getElementById("save-word").textContent); requestAnimationFrame(f); }; f(); });
    await pg.locator(".scriobh-prose > p").last().click();
    await pg.keyboard.press("ControlOrMeta+End");
    await pg.route("**/api/v1/docs/*", async (r) => { if (r.request().method() === "PATCH") await new Promise((z) => setTimeout(z, 500)); return r.continue(); });
    for (let i = 0; i < 2; i++) { await pg.keyboard.type(" And the count grows by a word or two each time.".repeat(4), { delay: 4 }); await pg.waitForTimeout(1800); }
    const seen = await pg.evaluate(() => [...window.__seen]), xs = await pg.evaluate(() => [...window.__dx]);
    ok(seen.includes("Saving…") && seen.includes("Saved"), `at ${w} px the words went through Saving… and Saved: ${seen.join(", ")}`);
    eq(xs.length, 1, `at ${w} px the dot's places at rest (${xs.join(", ")})`);
    await ctx.close();
  }
});

await kit.test("the pill comes and goes over a selection at 1440 and 1024 px and moves nothing; a reader's and a reviewer's hold Look up, and it works", async () => {
  const drag = async (pg) => {
    const b = await pg.locator(".scriobh-prose > p").nth(1).boundingBox();
    await pg.mouse.move(b.x + 60, b.y + 12); await pg.mouse.down(); await pg.mouse.move(b.x + 260, b.y + 12, { steps: 6 }); await pg.mouse.up();
    await pg.locator("#selbar:not([hidden])").waitFor({ timeout: 6000 });
  };
  for (const w of [1440, 1024]) {
    const ctx = await kit.newContext({ viewport: { width: w, height: 900 } });
    await ctx.addCookies(await main.cookies());
    const pg = await ctx.newPage();
    await pg.goto(await fresh(), { waitUntil: "load" });
    await pg.waitForSelector(".scriobh-prose");
    await pg.evaluate(() => document.fonts.ready);
    await pg.locator(".scriobh-prose > p").first().click();
    await pg.mouse.move(w / 2, 700);
    await rest(pg);
    const before = await where(pg);
    await drag(pg);
    const r = await pg.locator("#selbar").boundingBox();
    ok(r.x >= 0 && r.x + r.width <= w, `at ${w} px the pill runs off the window: ${Math.round(r.x)} to ${Math.round(r.x + r.width)}`);
    const mid = await where(pg);
    eq(JSON.stringify([mid.title, mid.para]), JSON.stringify([before.title, before.para]), `at ${w} px the pill moved the page`);
    const barBefore = await edgesOn(pg); // the drag brought the bar in with the pointer; Esc on the pill leaves the bar as it is
    await pg.keyboard.press("Escape");
    await waitFor(async () => !(await pg.locator("#selbar:not([hidden])").count()), "Esc to take the pill away", 2000);
    const after = await where(pg);
    eq(JSON.stringify([after.title, after.para]), JSON.stringify([before.title, before.para]), `at ${w} px the pill going moved the page`);
    eq(await edgesOn(pg), barBefore, "Esc on the pill also changed the bar");
    await ctx.close();
  }
  // a reader of the project
  const url = await fresh();
  const rd = await kit.signedIn({ viewport: { width: 1440, height: 900 } }, "reader@dev.scriobh"); // signed in once first, so the account exists
  eq((await api(main, "POST", `/api/v1/projects/${fresh.last.id}/members`, { email: "reader@dev.scriobh", role: "reader" })).status, 201, "a reader on the project");
  await rd.page.goto(url, { waitUntil: "load" });
  await rd.page.waitForSelector(".scriobh-prose");
  await drag(rd.page);
  eq(JSON.stringify(await rd.page.locator("#selbar button").allInnerTexts()), JSON.stringify(["Look up"]), "a reader's pill: a reader may not comment");
  await rd.page.locator('#selbar [data-k="look"]').click();
  await waitFor(() => rd.page.evaluate(() => document.getElementById("inspector").classList.contains("is-open") && document.getElementById("itab-canon").getAttribute("aria-selected") === "true"), "a reader's Look up to open the Canon", 8000);
  // the same account as a reviewer of another book: Look up only, since the writing page has no Comments tab for a reviewer
  const url2 = await fresh();
  eq((await api(main, "POST", `/api/v1/projects/${fresh.last.id}/members`, { email: "reader@dev.scriobh", role: "reviewer" })).status, 201, "a reviewer on the second book");
  await rd.page.goto(url2, { waitUntil: "load" });
  await rd.page.waitForSelector(".scriobh-prose");
  await drag(rd.page);
  eq(JSON.stringify(await rd.page.locator("#selbar button").allInnerTexts()), JSON.stringify(["Look up"]), "a reviewer's pill");
  await rd.ctx.close();
});

await kit.finish("e2e-still");
