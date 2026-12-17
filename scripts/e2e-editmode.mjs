#!/usr/bin/env node
// End-to-end test of Edit mode, part A (Instrument I6, F-1369): the Write · Edit switch, the binder and the cast on the left.
//
// The seam is measured: in Write and in Edit, at 1440 and at 1152 px, the title and the first two paragraphs have the same x, y, width
// and height, and the caret and the scroll survive the switch by the button, by Alt+Shift+E and by the palette. The mode is kept per
// person and per book through prefs.set, and after a reload the server draws it. Edit's four files load only once the mode is on.
// The left side: from 1280 px the binder over the chapter's cast, the cast's entries opening in place; below it, the same things as
// the page's own rail and drawer. No sideways scroll at 390 px. Nothing in the console, the CSP or off-origin.
//
//   node scripts/e2e-editmode.mjs [--only substring]
import { createKit, eq, ok } from "./e2e-kit.mjs";

const kit = await createKit("e2e-editmode");
kit.atRest = true; // the bar's edges are part of what is measured: both views open with the bar in, Edit keeps it in and Write lets it go on the first key
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
const { api, waitFor, sleep } = kit;
const base = () => kit.base();
const shots = process.env.SHOTS || ""; // a folder for screenshots, when asked for
const { ctx: main } = await kit.signedIn();
let book, book2, chapters = [], doc, canon, wenna, isak, quay;

const filler = (n) => `Paragraph ${n}. The water came up the steps and went down again, and the gulls stood on the rail and looked at nothing in particular for a long while, the way gulls do on a grey morning.`;
const isakText = [
  "Isak came up the quay road at noon with a canvas bag over one shoulder and the walk of someone who had been told the ground would be level.",
  "“You still cross your sevens,” he said to Wenna Harrow, at Skerrow Quay.",
  "“Dad did,” said Wenna. “Somebody had to.”",
  ...Array.from({ length: 30 }, (_, i) => filler(i + 4)),
  "At the end Wenna put the pencil back on its string, and Isak looked at the water.",
].join("\n\n") + "\n";

// Every page starts in the mode asked for (Write unless said): the choice is kept per book, so a step would begin where the last one ended.
const open = async (w, h = 900, url, mode = "write", b = book) => {
  await api(main, "PUT", "/api/v1/me/prefs", { items: { [`view.mode.${b.id}`]: mode } });
  const ctx = await kit.newContext({ viewport: { width: w, height: h } });
  await ctx.addCookies(await main.cookies());
  const pg = await ctx.newPage();
  kit.watch(pg, `${w}px`);
  await pg.goto(url || `${base()}/p/${book.slug}/d/${doc}`, { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  await pg.evaluate(() => document.fonts.ready);
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.mode && window.scriobh.write && window.scriobh.write.editor)), "the page's scripts", 20000);
  return { ctx, pg };
};
// The seam: the title and the first two paragraphs of the text, as numbers, to the hundredth of a pixel. The margin's notes are in the text's own element (as widgets), so
// they are left out: the seam is the text. At every width nothing of Edit is in the text's flow (beside the page from 1280 px, an overlay and a card at the window's foot
// below), so the same numbers hold in both views.
const seam = (pg) => pg.evaluate(() => {
  const r = (e) => { const b = e.getBoundingClientRect(); return [b.left, b.top + scrollY, b.width, b.height].map((n) => Math.round(n * 100) / 100).join(","); };
  const ps = document.querySelectorAll(".scriobh-prose > :not(.mn)");
  return [r(document.querySelector(".doc-title")), r(ps[0]), r(ps[1])].join(" | ");
});
// Write opens with the bar in and takes it away on the first key (Instrument I2); a person points at the top, which brings it back, then at the word.
// A press at the word's own place, with the mouse: the bar is sticky, and a locator's click would scroll the page to where the bar is in the document.
// Below 1440 px the bar has no room for it, and the account menu carries the word (then the pointer is at the avatar, not at the word).
const press = async (pg, mode) => {
  await pg.mouse.move(700, 2); await sleep(150);
  if (!(await pg.locator(".modesw").isVisible())) {
    ok(await pg.evaluate((m) => document.body.classList.contains("mode-edit") === (m === "write"), mode), "the menu's word goes the other way");
    const at = async (sel) => { const b = await pg.locator(sel).boundingBox(); await pg.mouse.click(b.x + b.width / 2, b.y + b.height / 2); };
    await at(".avatar-btn");
    await pg.locator('#account [data-mode="toggle"]').waitFor();
    await at('#account [data-mode="toggle"]');
    return;
  }
  const b = await pg.locator(`.modesw [data-mode="${mode}"]`).boundingBox();
  await pg.mouse.click(b.x + b.width / 2, b.y + b.height / 2);
};
const isEdit = (pg) => pg.evaluate(() => document.body.classList.contains("mode-edit"));
const editLoaded = (pg) => pg.evaluate(() => !!document.querySelector('link[href*="edit.css"], script[src*="edit.js"]'));
const pressed = (pg) => pg.evaluate(() => [...document.querySelectorAll(".modesw [data-mode]")].filter((b) => b.getAttribute("aria-pressed") === "true").map((b) => b.dataset.mode).join());
// Edit has settled: its script has run (S.edit) and its sheet is in.
const settled = (pg) => waitFor(() => pg.evaluate(() => !!(window.scriobh.edit && window.scriobh.edit.ready) && [...document.styleSheets].some((s) => /edit\.[0-9a-f]*\.?css|edit\.css/.test(s.href || ""))), "Edit's files", 15000);

await kit.test("setup: a book with three chapters, a Canon, and a chapter that names two of its people and a place", async () => {
  book = (await api(main, "POST", "/api/v1/projects", { title: "The Long Slack", kind: "novel" })).json.item;
  book2 = (await api(main, "POST", "/api/v1/projects", { title: "Another Book", kind: "novel" })).json.item;
  const first = (await api(main, "GET", `/api/v1/projects/${book.id}/docs`)).json.order[0];
  const mk = async (title, status) => (await api(main, "POST", `/api/v1/projects/${book.id}/docs`, { title, kind: "chapter", content: "A few words here.\n" })).json.item;
  const rev0 = (await api(main, "GET", `/api/v1/docs/${first}`)).json.item.revision;
  await api(main, "PATCH", `/api/v1/docs/${first}`, { base_revision: rev0, title: "The Gauge", status: "revise", content: "Wenna read the gauge before the post came.\n" });
  doc = (await mk("Isak")).id;
  chapters = [first, doc, (await mk("What the Tables Say")).id];
  const rev = (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item.revision;
  const st = await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: rev, title: "Isak", status: "outline", content: isakText });
  ok(st.status < 300, "the chapter: " + st.status);
  canon = (await api(main, "POST", "/api/v1/canons", { name: "Long Slack Canon", project_id: book.id })).json.item;
  const ent = async (kind, name, summary, aliases) => (await api(main, "POST", `/api/v1/canons/${canon.id}/entities`, { kind, name, summary, aliases })).json.item;
  wenna = await ent("character", "Wenna Harrow", "Keeper of the tide book at Skerrow Quay. Precise, wry, slow to forgive.", ["Wenna"]);
  isak = await ent("character", "Isak Harrow", "Her younger brother. Went out in a green dinghy eleven years ago and did not write.", ["Isak"]);
  quay = await ent("place", "Skerrow Quay", "A stone quay at the mouth of the estuary.");
  await ent("character", "Hollis Teague", "The harbour clerk, who is in no chapter yet.");
  const rel = await api(main, "POST", `/api/v1/entities/${wenna.id}/relations`, { to_entity_id: isak.id, kind: "family", label: "sibling of", symmetric: true });
  ok(rel.status < 300, "the relation: " + rel.status);
  await waitFor(async () => (await api(main, "GET", `/api/v1/docs/${doc}/scene-entities`)).json.items.length >= 3, "the names in the chapter", 20000);
});

await kit.test("Write loads none of Edit's files; the control says Write", async () => {
  const { ctx, pg } = await open(1440);
  eq(await isEdit(pg), false, "the body is not mode-edit");
  eq(await editLoaded(pg), false, "Edit's files are loaded in Write");
  eq(await pressed(pg), "write", "the word pressed");
  const files = await pg.evaluate(() => performance.getEntriesByType("resource").map((e) => e.name).filter((n) => /\/edit[.-]/.test(n)));
  eq(files.length, 0, "requests for Edit's files in Write: " + files.join());
  await ctx.close();
});

for (const w of [1440, 1152]) {
  await kit.test(`${w} px: the seam holds: the title and the first two paragraphs do not move, and the caret and the scroll survive, by the button and by the key`, async () => {
    const { ctx, pg } = await open(w);
    const before = await seam(pg);
    await pg.locator(".scriobh-prose > *").nth(5).click({ position: { x: 120, y: 10 } });
    await pg.evaluate(() => scrollTo(0, 260));
    await sleep(300);
    const at = () => pg.evaluate(() => ({ head: window.scriobh.write.editor.view.state.selection.head, y: Math.round(scrollY), focus: !!document.querySelector(".scriobh-prose").contains(document.activeElement) }));
    const was = await at();
    ok(was.focus && was.y > 100, "the caret is in the text and the page is scrolled: " + JSON.stringify(was));
    // The button (below 1440 px the bar has no room for it: the key, and the menu's word has a step of its own).
    if (w >= 1440) await press(pg, "edit"); else await pg.keyboard.press("Alt+Shift+E");
    await waitFor(() => isEdit(pg), "mode-edit");
    await settled(pg);
    await sleep(300);
    eq(await seam(pg), before, "the seam after the button");
    const e1 = await at();
    eq(JSON.stringify(e1), JSON.stringify(was), "the caret and the scroll in Edit");
    eq(await pressed(pg), "edit", "the word pressed in Edit");
    // The key goes back, and forth.
    await pg.keyboard.press("Alt+Shift+E");
    await waitFor(async () => !(await isEdit(pg)), "back in Write");
    await sleep(200);
    eq(await seam(pg), before, "the seam after the key back");
    eq(JSON.stringify(await at()), JSON.stringify(was), "the caret and the scroll back in Write");
    await pg.keyboard.press("Alt+Shift+E");
    await waitFor(() => isEdit(pg), "Edit again by the key");
    await sleep(300);
    eq(await seam(pg), before, "the seam after the key again");
    eq(JSON.stringify(await at()), JSON.stringify(was), "the caret and the scroll in Edit again");
    // Typing still goes where the caret is.
    await pg.keyboard.type("!");
    await sleep(100);
    eq(await pg.evaluate(() => window.scriobh.write.editor.view.state.selection.head), was.head + 1, "a letter typed in Edit lands at the caret");
    await pg.keyboard.press("Backspace");
    await ctx.close();
  });
}

await kit.test("1152 px: the account menu carries the word the bar has no room for, and the caret and the scroll survive it", async () => {
  const { ctx, pg } = await open(1152);
  await pg.locator(".scriobh-prose > *").nth(5).click({ position: { x: 120, y: 10 } });
  await pg.evaluate(() => scrollTo(0, 260));
  await sleep(300);
  const head = await pg.evaluate(() => window.scriobh.write.editor.view.state.selection.head);
  ok(!(await pg.locator(".modesw").isVisible()), "the bar's word is not drawn");
  await press(pg, "edit");
  await waitFor(() => isEdit(pg), "Edit from the menu");
  eq(await pg.evaluate(() => window.scriobh.write.editor.view.state.selection.head), head, "the caret");
  ok(await pg.evaluate(() => scrollY) > 100, "the scroll");
  await pg.keyboard.press("Escape");
  await press(pg, "write");
  await waitFor(async () => !(await isEdit(pg)), "Write from the menu");
  await ctx.close();
});

await kit.test("the palette offers the switch, in the words of where it goes", async () => {
  const { ctx, pg } = await open(1440);
  // The palette builds its commands a moment after the page; ask again until it lists one.
  const ask = async (q) => {
    await pg.keyboard.press(`${kit.MOD}+k`);
    try {
      return await waitFor(async () => { await pg.locator("#palette-input").fill(q); await sleep(200); return pg.locator("#palette-list [role=option]").first().innerText({ timeout: 500 }); }, `the palette to list a command for "${q}"`, 8000);
    } catch (e) {
      throw new Error(e.message + ": " + (await pg.evaluate(() => `open=${document.querySelector("#palette").open} active=${document.activeElement.id || document.activeElement.tagName} list=${document.querySelector("#palette-list").innerText.slice(0, 160)}`)));
    }
  };

  ok(/Switch to Edit view/.test(await ask("edit view")), "Switch to Edit view");
  await pg.keyboard.press("Enter");
  await waitFor(() => isEdit(pg), "mode-edit from the palette");
  ok(/Switch to Write view/.test(await ask("write view")), "Switch to Write view in Edit");
  await pg.keyboard.press("Enter");
  await waitFor(async () => !(await isEdit(pg)), "Write from the palette");
  await ctx.close();
});

await kit.test("the choice is the person's and the book's: it survives a reload, and another book is still in Write", async () => {
  const { ctx, pg } = await open(1440);
  await press(pg, "edit");
  await waitFor(() => isEdit(pg), "mode-edit");
  await waitFor(async () => ((await api(main, "GET", "/api/v1/me/prefs")).json.items || {})[`view.mode.${book.id}`] === "edit", "the preference saved");
  await pg.reload({ waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  ok(await isEdit(pg), "after a reload the server draws mode-edit");
  eq(await pressed(pg), "edit", "the word pressed after a reload");
  // The server drew it: the class is in the HTML, before any script.
  const html = await (await ctx.request.get(`${base()}/p/${book.slug}/d/${doc}`)).text();
  ok(/<body class="[^"]*\bmode-edit\b/.test(html), "the class is in the served HTML");
  const other = await (await ctx.request.get(`${base()}/p/${book2.slug}`)).text();
  ok(!/<body class="[^"]*\bmode-edit\b/.test(other), "another book is in Write");
  const prefs = (await api(main, "GET", "/api/v1/me/prefs")).json.items;
  eq(prefs[`view.mode.${book2.id}`], undefined, "the other book has no mode kept");
  // And back to Write: kept too.
  await press(pg, "write");
  await waitFor(async () => ((await api(main, "GET", "/api/v1/me/prefs")).json.items || {})[`view.mode.${book.id}`] === undefined, "Write kept (the default: the book's row is gone)");
  await ctx.close();
});

// ---- the left side ----
const side = (pg) => pg.evaluate(() => ({
  wide: document.body.classList.contains("edit-wide"),
  rail: Math.round(document.getElementById("rail").getBoundingClientRect().width),
  pinned: document.getElementById("rail").classList.contains("rail-on"),
  cast: !!document.querySelector("#edit-cast #cast-body"),
  over: document.documentElement.scrollWidth - document.documentElement.clientWidth,
}));

await kit.test("1440 px, Edit: one column left of the page, the binder over the chapter's cast; the page column is where it was", async () => {
  const w = await open(1440);
  const before = await seam(w.pg);
  await w.ctx.close();
  const { ctx, pg } = await open(1440, 900, undefined, "edit");
  await settled(pg);
  await waitFor(async () => (await side(pg)).cast, "the cast", 20000);
  const s = await side(pg);
  ok(s.wide && s.pinned, "the column is on and the rail is held open: " + JSON.stringify(s));
  ok(s.rail > 264 && s.rail <= 396, "the column is between 264 and 396 px: " + s.rail);
  eq(await seam(pg), before, "the page column in Edit, loaded in Edit, is where Write has it");
  const box = await pg.evaluate(() => { const r = document.getElementById("rail").getBoundingClientRect(), t = document.querySelector(".doc-title").getBoundingClientRect(); return { right: r.right, title: t.left }; });
  ok(box.right <= box.title, `the column ends (${box.right}) before the page's title begins (${box.title})`);
  // The binder: whole rows, the status in words, a mark by status, the current row.
  const rows = await pg.evaluate(() => [...document.querySelectorAll("#rail .tree-row")].map((r) => {
    const t = r.querySelector(".tree-title"), c = r.querySelector(".tree-count"), m = getComputedStyle(r.querySelector(".tree-link"), "::before");
    return { title: t.textContent.trim(), whole: t.scrollWidth <= t.clientWidth + 1, status: r.dataset.status, mark: m.borderTopStyle, cur: r.classList.contains("is-current"), word: getComputedStyle(c, "::before").content, words: c.textContent.trim() };
  }));
  eq(rows.length, 3, "three rows");
  ok(rows.every((r) => r.whole), "every title is whole: " + JSON.stringify(rows));
  const isak = rows.find((r) => r.title === "Isak"), gauge = rows.find((r) => r.title === "The Gauge");
  ok(isak.cur && !gauge.cur, "the current row is Isak");
  eq(isak.mark, "dashed", "an Outline row's mark is dashed");
  eq(gauge.mark, "solid", "a Revise row's mark is solid");
  ok(/Outline/.test(isak.word) && /Revise/.test(gauge.word), "the status is in words: " + isak.word + " " + gauge.word);
  ok(/\d/.test(isak.words), "the words are there: " + isak.words);
  // The cast: the head, then each name of the chapter, and not the one it does not name.
  const names = await pg.evaluate(() => [...document.querySelectorAll("#edit-cast .ce b")].map((b) => b.textContent));
  ok(["Isak Harrow", "Wenna Harrow", "Skerrow Quay"].every((n) => names.includes(n)), "the names of the chapter: " + names);
  ok(!names.includes("Hollis Teague"), "an entry the chapter does not name is not in the cast");
  const head = await pg.evaluate(() => [...document.querySelectorAll("#edit-cast .scene dt")].map((d) => d.textContent.trim()).join("|"));
  eq(head, "Told by|At|When", "the scene's head");
  const strip = await pg.evaluate(() => { const c = [...document.querySelectorAll("#edit-cast .ce")].find((x) => /Wenna/.test(x.querySelector("b").textContent)); return c.querySelectorAll(".map i").length; });
  ok(strip >= 2, "the strip shows where Wenna is named: " + strip);
  ok(await pg.evaluate(() => !document.querySelector("#lk-scene") || getComputedStyle(document.querySelector("#lk-scene")).display === "none"), "the drawer's own scene head is not drawn twice");
  if (shots) await pg.screenshot({ path: `${shots}/edit-cast-1440.png` });
  await ctx.close();
});

await kit.test("the cast: Change the point of view, and a name linked but not in the text comes after; an entry opens in place, saves, and comes back", async () => {
  const { ctx, pg } = await open(1440, 900, undefined, "edit");
  await settled(pg);
  await waitFor(async () => (await side(pg)).cast, "the cast", 20000);
  await pg.locator('#edit-cast .scene [data-field="pov"]').click();
  const dlg = pg.locator("dialog.sc-sheet");
  await dlg.waitFor();
  await dlg.locator("input").fill("Hollis");
  await waitFor(() => dlg.locator('[role=option]').count().then((n) => n > 0), "the match");
  await pg.keyboard.press("Enter");
  await waitFor(async () => ((await api(main, "GET", `/api/v1/docs/${doc}/scene-entities`)).json.pov || {}).id, "the point of view linked", 15000);
  await waitFor(() => pg.evaluate(() => /Hollis Teague/.test(document.querySelector("#edit-cast .scene").textContent)), "the head says who tells it");
  const after = await pg.evaluate(() => { const h = document.querySelector("#edit-cast .lh.tight"); return { head: h && h.textContent.trim(), group: h ? [...document.querySelectorAll("#edit-cast .ce")].filter((c) => h.compareDocumentPosition(c) & 4).map((c) => c.querySelector("b").textContent) : [] }; });
  eq(after.head, "Linked, not named in the text", "the group's name");
  eq(after.group.join(), "Hollis Teague", "who is in it");
  // In place: Open, the fields, a change that saves, and the way back.
  await pg.locator('#edit-cast .ce:has(b:text-is("Isak Harrow")) .open').click();
  await pg.locator("#edit-cast #lk-entry").waitFor();
  const ta = pg.locator("#edit-cast #es-summary");
  await ta.click();
  await pg.keyboard.press("End");
  await pg.keyboard.type(" Rowed.");
  await pg.locator("#edit-cast #lk-h, #edit-cast .lk-h").first().click().catch(() => {});
  await waitFor(async () => /Rowed\./.test((await api(main, "GET", `/api/v1/entities/${isak.id}`)).json.item.summary), "the summary saved", 15000);
  await pg.locator("#edit-cast #lk-back").click();
  await pg.locator("#edit-cast #cast-body").waitFor();
  ok(/Rowed\./.test(await pg.locator('#edit-cast .ce:has(b:text-is("Isak Harrow")) .s').innerText()), "the card says what was saved");
  await ctx.close();
});

await kit.test("the drawer's Characters & places word is the column while it is on: the Canon button, the chord and the Cast word, by real clicks and keys; Notes takes the view, and one button brings it back", async () => {
  const a = await open(1440, 900, undefined, "edit");
  await settled(a.pg);
  await waitFor(async () => (await side(a.pg)).cast, "the cast", 20000);
  const pg = a.pg;
  const drawerOpen = () => pg.evaluate(() => document.getElementById("inspector").classList.contains("is-open"));
  const inColumn = () => pg.evaluate(() => !!document.querySelector("#edit-cast #cast-body, #edit-cast #lk-main"));
  const point = async (sel) => { await pg.mouse.move(700, 2); await sleep(150); const b = await pg.locator(sel).boundingBox(); await pg.mouse.click(b.x + b.width / 2, b.y + b.height / 2); };
  await waitFor(() => pg.evaluate(() => window.scriobh.edit.hooked), "the drawer's word hooked", 15000);
  await point("#canon-open");
  await sleep(500);
  ok(!(await drawerOpen()) && (await inColumn()), "the bar's Canon button: the drawer did not open, the view is in the column");
  ok(await pg.evaluate(() => document.activeElement && document.activeElement.id === "edit-cast"), "and the keyboard is in the column");
  await pg.locator(".scriobh-prose p").first().click();
  await pg.keyboard.press("Alt+Shift+C");
  await sleep(500);
  ok(!(await drawerOpen()) && (await inColumn()), "Alt+Shift+C: the drawer did not open, the view is in the column");
  ok(await pg.evaluate(() => document.activeElement && document.activeElement.id === "edit-cast"), "the keyboard is in the column");
  // Notes is the drawer's: it takes the one view, and the column has a button that brings it back.
  await pg.evaluate(() => window.scriobh.inspector.open("notes", false));
  await waitFor(() => pg.evaluate(() => !document.querySelector("#edit-cast #lk-main")), "the view to move to Notes");
  await waitFor(() => pg.evaluate(() => !!document.querySelector("#edit-cast .edit-back:not([hidden])")), "the way back in the column");
  await pg.locator("#edit-cast .edit-back").click();
  await waitFor(async () => (await side(pg)).cast, "the cast back in the column", 15000);
  await a.ctx.close();
  for (const w of [1152, 1279]) {
    const { ctx, pg: p } = await open(w, 800, undefined, "edit");
    await settled(p);
    await sleep(600);
    const s = await side(p);
    ok(!s.wide && !s.pinned && !s.cast, `${w} px: the sheets, as they were: ` + JSON.stringify(s));
    ok(await p.evaluate(() => !document.getElementById("edit-cast")), `${w} px: no column was built`);
    eq(s.over, 0, `${w} px: no sideways scroll`);
    // The binder in the rail's panel, and the cast as the drawer's word.
    await p.locator(".scriobh-prose p").first().click();
    await p.keyboard.press(`${kit.MOD}+\\`);
    await waitFor(() => p.evaluate(() => document.getElementById("rail").classList.contains("rail-on")), "the rail's panel by its key");
    await sleep(300);
    const row = await p.evaluate(() => { const r = document.querySelector("#rail .tree-row.is-current"); return { st: getComputedStyle(r.querySelector(".tree-count"), "::before").content, mark: getComputedStyle(r.querySelector(".tree-link"), "::before").borderTopStyle, whole: r.querySelector(".tree-title").scrollWidth <= r.querySelector(".tree-title").clientWidth + 1 }; });
    ok(/Outline/.test(row.st) && row.mark === "dashed" && row.whole, `${w} px: the rail's panel draws the binder's rows: ` + JSON.stringify(row));
    await p.evaluate(() => window.scriobh.inspector.open("canon", false));
    await p.locator("#ipanel-canon #cast-body").waitFor({ timeout: 15000 });
    eq((await side(p)).over, 0, `${w} px: no sideways scroll with the drawer open`);
    await ctx.close();
  }
  // Write at 1440: nothing of it.
  const w = await open(1440);
  const s = await side(w.pg);
  ok(!s.wide && !s.pinned, "Write at 1440 has no column: " + JSON.stringify(s));
  await w.ctx.close();
});

await kit.test("390 px, in Edit: no sideways scroll; Chapters is the binder's rows and Cast is the cast, each a sheet", async () => {
  const { ctx, pg } = await open(390, 800, undefined, "edit");
  await settled(pg);
  await sleep(600);
  const s = await side(pg);
  eq(s.over, 0, "no sideways scroll");
  ok(!s.wide && !s.cast, "no column on a phone: " + JSON.stringify(s));
  if (shots) await pg.screenshot({ path: `${shots}/edit-390.png` });
  // The dot brings the strip; Cast is its word, Chapters the rail's sheet.
  const tap = async (sel) => { const b = await pg.locator(sel).first().boundingBox(); await pg.mouse.click(b.x + b.width / 2, b.y + b.height / 2); };
  await tap("#save-state");
  await pg.locator("#pstrip .insp-open[data-panel=canon]").waitFor({ state: "visible" });
  await tap("#pstrip .insp-open[data-panel=canon]");
  await pg.locator("#ipanel-canon #cast-body").waitFor({ timeout: 15000 });
  eq((await side(pg)).over, 0, "no sideways scroll with the Cast sheet open");
  ok(await pg.evaluate(() => [...document.querySelectorAll("#ipanel-canon .ce b")].map((b) => b.textContent).includes("Wenna Harrow")), "the Cast sheet lists the chapter's names");
  if (shots) await pg.screenshot({ path: `${shots}/edit-390-cast.png` });
  await pg.evaluate(() => window.scriobh.inspector.close(false));
  await pg.evaluate(() => document.getElementById("tree-toggle") && document.getElementById("tree-toggle").click());
  await waitFor(() => pg.evaluate(() => document.getElementById("rail").classList.contains("is-open")), "the Chapters sheet");
  const row = await pg.evaluate(() => { const r = document.querySelector("#rail .tree-row.is-current"); return { st: getComputedStyle(r.querySelector(".tree-count"), "::before").content, mark: getComputedStyle(r.querySelector(".tree-link"), "::before").borderTopStyle }; });
  ok(/Outline/.test(row.st) && row.mark === "dashed", "the Chapters sheet draws the binder's rows: " + JSON.stringify(row));
  eq((await side(pg)).over, 0, "no sideways scroll with the Chapters sheet open");
  if (shots) await pg.screenshot({ path: `${shots}/edit-390-chapters.png` });
  await ctx.close();
});

await kit.test("with the network cut: the column holds and the switch works, Edit's four files are in the worker's cache (a reload is answered with the offline page, as for every page)", async () => {
  const { ctx, pg } = await open(1440, 900, undefined, "edit");
  await settled(pg);
  await waitFor(async () => (await side(pg)).cast, "the cast", 20000);
  const files = await pg.evaluate(() => document.getElementById("write").dataset.edit.split(" "));
  eq(files.length, 4, "four files named");
  const worker = await (await ctx.request.get(`${base()}/sw.js`)).text();
  for (const f of files) ok(worker.includes(f), `the worker keeps ${f}`);
  kit.allowed.push(/ERR_INTERNET_DISCONNECTED/, /Failed to load resource/, /net::ERR/);
  await ctx.setOffline(true);
  await pg.evaluate(() => window.scriobh.edit.apply());
  const s = await side(pg);
  ok(s.wide && s.pinned, "the column holds with the network cut: " + JSON.stringify(s));
  await pg.keyboard.press("Alt+Shift+E");
  await waitFor(async () => !(await isEdit(pg)), "Write with the network cut");
  eq((await side(pg)).wide, false, "the column goes with Edit");
  await pg.keyboard.press("Alt+Shift+E");
  await waitFor(() => isEdit(pg), "Edit again with the network cut");
  await waitFor(async () => (await side(pg)).wide, "the column returns", 5000);
  await ctx.setOffline(false);
  await ctx.close();
});

await kit.finish("e2e-editmode");
