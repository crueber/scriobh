#!/usr/bin/env node
// UX-FIXES batch B, in a real Chromium: the writing view's sidebar starts open on every chapter and closes easily (card 1), and
// focus mode hides everything but the text and the formatting bar, with a way in and out for a mouse, a keyboard and a phone (card 2).
//
//   node scripts/e2e-focus-sidebar.mjs [--only substring]
//
// The sidebar: open on a chapter at 1280 px, closed by its close button, open again on the next chapter and after a reload; Escape in
// it closes it; the tab last used is the one drawn; a phone's sheet starts closed. Focus mode: entered and left by the header button,
// the shortcut (Alt+Shift+F), the palette and Escape, the Leave focus control, a phone's tap; the caret, the selection and the scroll
// are kept; "Saved" stays visible; it goes on to the next chapter and a reload starts out of it; no animation under reduced motion.
import { createKit, eq, ok } from "./e2e-kit.mjs";

const kit = await createKit("e2e-focus-sidebar");
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
const { api, waitFor } = kit;
const { ctx: main } = await kit.signedIn();
const only = kit.only;
kit.only = ""; // the setup always runs, whichever step is named
let book, first, second;
const LONG = Array.from({ length: 60 }, (_, i) => `Paragraph ${i + 1} of the first chapter, with enough words in it to take a line or two of the page.`).join("\n\n");
await kit.test("setup: a project with two chapters, the first one long enough to scroll", async () => {
  book = (await api(main, "POST", "/api/v1/projects", { title: "Focus and Sidebar", kind: "novel" })).json.item;
  first = (await api(main, "POST", `/api/v1/projects/${book.id}/docs`, { title: "The First Chapter", kind: "chapter", content: LONG })).json.item;
  second = (await api(main, "POST", `/api/v1/projects/${book.id}/docs`, { title: "The Second Chapter", kind: "chapter", content: "A short second chapter, with a few words.\n\nAnd a second paragraph." })).json.item;
  ok(first && first.id && second && second.id, "the two chapters were made");
});
kit.only = only;

const at = (doc) => `${kit.base()}/p/${book.slug}/d/${doc.id}`;
// A writer's page at a width, the editor ready and the script that wires the sidebar (data-ext) loaded.
const open = async (w, doc = first, { touch = false, reduce = false, h = 800 } = {}) => {
  const ctx = await kit.newContext({ viewport: { width: w, height: h }, isMobile: touch, hasTouch: touch, reducedMotion: reduce ? "reduce" : "no-preference" });
  await ctx.addCookies(await main.cookies());
  const pg = await ctx.newPage();
  kit.watch(pg, `w${w}`);
  await pg.goto(at(doc), { waitUntil: "load" });
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor && window.scriobh.write.editor.view)), "the editor", 15000);
  await waitFor(() => pg.evaluate(() => performance.getEntriesByType("resource").some((r) => /\/js\/inspector\./.test(r.name))), "the inspector script", 8000);
  return { ctx, pg };
};
// A real mouse press at the middle of a control, with no scroll first (Playwright's click() scrolls the element to its centre, and the
// header is sticky at the top, so that moves the page under the caret before the press).
const press = async (pg, sel) => { const b = await pg.locator(sel).boundingBox(); await pg.mouse.click(b.x + b.width / 2, b.y + b.height / 2); };
const isOpen = (pg) => pg.evaluate(() => document.querySelector("#inspector").classList.contains("is-open"));
const shown = (pg, sel) => pg.evaluate((s) => { const e = document.querySelector(s); if (!e) return false; const r = e.getBoundingClientRect(); return getComputedStyle(e).display !== "none" && getComputedStyle(e).visibility !== "hidden" && r.width > 0 && r.height > 0; }, sel);
const focusOn = (pg) => pg.evaluate(() => document.body.classList.contains("focus-mode"));
// Puts the caret deep in the chapter and scrolls it into the middle of the window, then reports where it is on the screen.
const place = (pg) => pg.evaluate(() => {
  const v = window.scriobh.write.editor.view;
  const pos = v.state.doc.resolve(Math.min(v.state.doc.content.size - 2, 1800)).pos;
  v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.create(v.state.doc, pos, pos + 5)));
  v.focus({ preventScroll: true });
  const c = v.coordsAtPos(pos);
  window.scrollBy(0, c.top - innerHeight * 0.4);
  return true;
});
const spot = (pg) => pg.evaluate(() => {
  const v = window.scriobh.write.editor.view, s = v.state.selection, c = v.coordsAtPos(s.head);
  return { from: s.from, to: s.to, top: Math.round(c.top), y: Math.round(scrollY), focus: v.hasFocus() };
});
const keptSpot = (a, b) => {
  eq(b.from, a.from, "the caret stayed where it was");
  eq(b.to, a.to, "the selection stayed");
  ok(Math.abs(b.top - a.top) <= 4, `the caret stayed on the same line of the screen (${a.top} before, ${b.top} after)`);
  ok(b.focus, "the text still has the keyboard focus");
};

// ---- the sidebar (card 1) -----------------------------------------------------------------------------------------------
await kit.test("sidebar: open on a chapter, closed by its close button, open again on the next chapter and after a reload (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  ok(await isOpen(pg), "the sidebar is open on the first chapter");
  ok(await shown(pg, "#inspector"), "the sidebar is drawn");
  await pg.locator("#insp-close").click();
  eq(await isOpen(pg), false, "its close button closes it");
  await pg.goto(at(second), { waitUntil: "load" });
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor)), "the editor on the next chapter", 15000);
  await waitFor(() => pg.evaluate(() => performance.getEntriesByType("resource").some((r) => /\/js\/inspector\./.test(r.name))), "the inspector script again", 8000);
  ok(await isOpen(pg), "the next chapter starts with the sidebar open again");
  await pg.reload({ waitUntil: "load" });
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor)), "the editor after a reload", 15000);
  ok(await isOpen(pg), "a reload starts the sidebar open again");
  await ctx.close();
});

await kit.test("sidebar: Escape in it closes it, and the tab last used is the one drawn on the next chapter (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  await pg.locator("#itab-details").focus();
  await pg.keyboard.press("Escape");
  eq(await isOpen(pg), false, "Escape in the sidebar closes it");
  await pg.locator("#insp-open").click();
  ok(await isOpen(pg), "the Sidebar button opens it again");
  await pg.locator("#itab-versions").click();
  eq(await pg.locator("#itab-versions").getAttribute("aria-selected"), "true", "the Versions tab is chosen");
  await pg.locator("#insp-close").click();
  await pg.goto(at(second), { waitUntil: "load" });
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor)), "the next chapter", 15000);
  ok(await isOpen(pg), "the next chapter opens the sidebar");
  eq(await pg.locator("#itab-versions").getAttribute("aria-selected"), "true", "on the tab last used");
  await ctx.close();
});

await kit.test("sidebar: a phone's sheet starts closed on a chapter, and the Sidebar button is still there (390 px)", async () => {
  const { ctx, pg } = await open(390, first, { touch: true });
  eq(await isOpen(pg), false, "the sheet is not up on a phone");
  ok(await shown(pg, "#insp-open"), "the Sidebar button is shown");
  await pg.locator("#insp-open").tap();
  ok(await isOpen(pg), "tapping the Sidebar button raises the sheet");
  await ctx.close();
});

// ---- focus mode (card 2) ------------------------------------------------------------------------------------------------
await kit.test("focus: the header Focus button hides the chrome, keeps the caret, Saved and the text; Leave focus gets back (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  ok(await shown(pg, "#focus-open"), "the Focus button is in the writing header");
  eq(await pg.locator("#focus-open").getAttribute("aria-label"), "Focus", "the Focus button has its name");
  ok(!(await shown(pg, "#focus-leave")), "the Leave focus control is not shown outside focus mode");
  ok(await shown(pg, "#statusbar"), "the status bar is drawn before focus mode");
  await place(pg);
  const before = await spot(pg);
  await press(pg, "#focus-open");
  ok(await focusOn(pg), "focus mode is on");
  eq(await pg.evaluate(() => getComputedStyle(document.querySelector("#inspector")).display), "none", "the sidebar is hidden in focus mode, though it was open");
  eq(await pg.evaluate(() => getComputedStyle(document.querySelector("#statusbar")).display), "none", "the status bar is hidden");
  ok(!(await shown(pg, ".topbar .crumb")), "the header's trail is hidden");
  ok(!(await shown(pg, ".topbar .ptabs, .topbar .ptab-desktop")), "the page tabs are hidden");
  ok(await shown(pg, "#save-state"), "Saved stays visible");
  eq(await pg.locator("#save-word").innerText(), "Saved", "it says Saved");
  ok(await shown(pg, "#focus-leave"), "the Leave focus control is shown");
  ok(await shown(pg, "#paper .doc-title, #doc-title-h"), "the chapter title stays");
  ok(await shown(pg, "#fmtbar"), "the formatting bar stays");
  ok(await shown(pg, "#editor"), "the text stays");
  keptSpot(before, await spot(pg));
  await press(pg, "#focus-leave");
  ok(!(await focusOn(pg)), "Leave focus gets back to the page");
  ok(await isOpen(pg), "the sidebar is open again, as it was");
  ok(await shown(pg, "#statusbar"), "the status bar is back");
  keptSpot(before, await spot(pg));
  await ctx.close();
});

await kit.test("focus: the keyboard enters with Alt+Shift+F and leaves with the same key or Escape, and the caret is kept (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  await place(pg);
  const before = await spot(pg);
  await pg.keyboard.press("Alt+Shift+KeyF");
  ok(await focusOn(pg), "Alt+Shift+F turns focus mode on");
  keptSpot(before, await spot(pg));
  await pg.keyboard.press("Alt+Shift+KeyF");
  ok(!(await focusOn(pg)), "the same key turns it off");
  await pg.keyboard.press("Alt+Shift+KeyF");
  await pg.keyboard.press("Escape");
  ok(!(await focusOn(pg)), "Escape in the text leaves focus mode");
  keptSpot(before, await spot(pg));
  await ctx.close();
});

await kit.test("focus: the palette turns it on; Escape over the palette closes only the palette, the next Escape leaves focus (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  await place(pg);
  await pg.keyboard.press(`${kit.MOD}+KeyK`);
  await pg.waitForSelector("#palette-input", { state: "visible" });
  await pg.keyboard.type("Focus mode");
  await pg.keyboard.press("Enter");
  ok(await focusOn(pg), "the palette's Focus mode command turns it on");
  await pg.keyboard.press(`${kit.MOD}+KeyK`);
  await pg.waitForSelector("#palette-input", { state: "visible" });
  await pg.keyboard.press("Escape");
  await pg.waitForSelector("#palette-input", { state: "hidden" });
  ok(await focusOn(pg), "Escape over the palette leaves focus mode on");
  await pg.keyboard.press("Escape");
  ok(!(await focusOn(pg)), "Escape with nothing else open leaves it");
  await ctx.close();
});

await kit.test("focus: a chapter opened from focus mode stays in it, and a reload starts out of it (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  await pg.locator("#focus-open").click();
  ok(await focusOn(pg), "focus mode is on");
  await pg.goto(at(second), { waitUntil: "load" });
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor)), "the next chapter", 15000);
  ok(await focusOn(pg), "the next chapter is in focus mode");
  await pg.reload({ waitUntil: "load" });
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor)), "the chapter after a reload", 15000);
  await waitFor(() => pg.evaluate(() => !document.body.classList.contains("focus-mode")), "focus mode to end on a reload", 8000);
  ok(!(await focusOn(pg)), "a reload starts out of focus mode");
  await ctx.close();
});

await kit.test("focus: a phone enters and leaves by the header button, hides the bottom bar and keeps the formatting bar (390 px)", async () => {
  const { ctx, pg } = await open(390, first, { touch: true });
  ok(await shown(pg, ".tabbar"), "the bottom tab bar is shown before focus mode");
  ok(!(await shown(pg, "#focus-open")), "the header has no Focus button on a phone, where the chapter's name needs the room");
  await pg.locator('.tabbar button[popovertarget="account"]').tap();
  await pg.locator("#focus-more").tap();
  ok(await focusOn(pg), "focus mode is on");
  eq(await pg.evaluate(() => getComputedStyle(document.querySelector(".tabbar")).display), "none", "the bottom tab bar is hidden");
  ok(await shown(pg, "#fmtbar"), "the formatting bar stays");
  ok(await shown(pg, "#save-state"), "Saved stays visible");
  ok(await shown(pg, "#focus-leave"), "the Leave focus control is shown");
  await pg.locator("#focus-leave").tap();
  ok(!(await focusOn(pg)), "tapping Leave focus gets back");
  ok(await shown(pg, ".tabbar"), "the bottom tab bar is back");
  await ctx.close();
});

await kit.test("focus: with reduced motion the switch is instant, with no transition on the chrome (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first, { reduce: true });
  await pg.locator("#focus-open").click();
  ok(await focusOn(pg), "focus mode is on");
  const slow = await pg.evaluate(() => ["#statusbar", ".topbar", "#paper"].filter((s) => { const e = document.querySelector(s); return e && getComputedStyle(e).transitionDuration.split(",").some((d) => parseFloat(d) > 0.02); }));
  eq(slow.length, 0, "no transition runs on the chrome that focus mode changes");
  await ctx.close();
});

// ---- tablet widths (UX-FIXES batch B2): the sidebar is an overlay from 768 to 1149 px, so the text column takes its width from the page ----
// The caret goes to the end of a full line of the fourth paragraph, the writer types, and the text, the caret and the sidebar's edges are
// measured. Typing must not move the column or the sidebar.
const rightEdges = (pg) => pg.evaluate(() => {
  const v = window.scriobh.write.editor.view, c = v.coordsAtPos(v.state.selection.head), ins = document.querySelector("#inspector");
  const r = document.createRange(); let maxR = 0; const w = document.createTreeWalker(v.dom, NodeFilter.SHOW_TEXT); let t;
  while ((t = w.nextNode())) { if (!t.textContent.trim()) continue; r.selectNodeContents(t); for (const rc of r.getClientRects()) if (rc.bottom > 0 && rc.top < innerHeight && rc.right > maxR) maxR = rc.right; }
  const pr = document.querySelector(".paper").getBoundingClientRect(), ir = ins.getBoundingClientRect();
  return { caretRight: c.left, caretTop: c.top, textRight: maxR, sidebarLeft: ir.left, sidebarOpen: ins.classList.contains("is-open"), paperL: pr.left, paperR: pr.right, sidebarL: ir.left };
});
const fullLineEnd = (pg) => pg.evaluate(() => {
  const v = window.scriobh.write.editor.view; let start = 0, end = 0, n = 0;
  v.state.doc.descendants((node, p) => { if (node.isTextblock && n++ === 3) { start = p + 1; end = p + node.nodeSize - 1; return false; } });
  const top0 = v.coordsAtPos(start).top; let best = start, bl = -1;
  for (let p = start; p <= end; p++) { const cc = v.coordsAtPos(p); if (Math.abs(cc.top - top0) < 4 && cc.left > bl) { bl = cc.left; best = p; } }
  v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.create(v.state.doc, best)));
  v.focus({ preventScroll: true });
  const cc = v.coordsAtPos(best); window.scrollBy(0, cc.top - innerHeight * 0.4);
  return true;
});
for (const [w, h] of [[768, 1024], [1024, 768], [820, 1180]]) {
  for (const touch of [false, true]) {
    await kit.test(`tablet: with the sidebar open at ${w}x${h}${touch ? " (touch)" : ""}, the text and the caret stay left of it while typing at a line's end`, async () => {
      const { ctx, pg } = await open(w, first, { touch, h });
      ok(await isOpen(pg), "the sidebar is open on the chapter");
      await fullLineEnd(pg);
      await pg.waitForTimeout(150);
      const before = await rightEdges(pg);
      ok(before.sidebarOpen && before.sidebarL > 0, "the sidebar is open and drawn");
      await pg.keyboard.type("typed text here");
      await pg.waitForTimeout(250);
      await pg.evaluate(() => { const v = window.scriobh.write.editor.view; const c = v.coordsAtPos(v.state.selection.head); if (c.top < 0 || c.top > innerHeight - 40) window.scrollBy(0, c.top - innerHeight * 0.4); });
      const after = await rightEdges(pg);
      ok(after.textRight < after.sidebarLeft, `every line of text ends left of the sidebar (text ${Math.round(after.textRight)}, sidebar ${Math.round(after.sidebarLeft)})`);
      ok(after.caretRight < after.sidebarLeft, `the caret is left of the sidebar (caret ${Math.round(after.caretRight)}, sidebar ${Math.round(after.sidebarLeft)})`);
      ok(Math.abs(after.paperR - before.paperR) < 1 && Math.abs(after.paperL - before.paperL) < 1, "the column did not move while typing");
      ok(after.sidebarL === before.sidebarL, "the sidebar did not move while typing");
      await ctx.close();
    });
  }
}

await kit.test("tablet: a 700 px window starts with the sidebar closed, and the Sidebar button opens it with the text kept left of it", async () => {
  const { ctx, pg } = await open(700, first, { h: 900 });
  eq(await isOpen(pg), false, "the sidebar is not up at 700 px (about 290 px of text would be left)");
  await pg.locator("#insp-open").click();
  ok(await isOpen(pg), "the Sidebar button opens it");
  const e = await rightEdges(pg);
  ok(e.paperR <= e.sidebarLeft + 1, `the column ends at the sidebar's left edge (column ${Math.round(e.paperR)}, sidebar ${Math.round(e.sidebarLeft)})`);
  await ctx.close();
});

await kit.finish("e2e-focus-sidebar");
