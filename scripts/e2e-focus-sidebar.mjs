#!/usr/bin/env node
// UX-FIXES batch B, in a real Chromium, as Instrument I2 left it: the writing view's sidebar (the drawer) starts closed on every chapter
// and opens on the tab last used (card 1, reversed by I2: the page at rest carries nothing), and focus mode hides everything but the
// text, with a way in and out for a mouse, a keyboard and a phone (card 2; from 1024 px it hides even the rail and the dot).
//
//   node scripts/e2e-focus-sidebar.mjs [--only substring]
//
// The sidebar: closed on a chapter at 1280 px, opened by its button, closed by its close button and by Escape, closed again on the
// next chapter and after a reload, and opened there on the tab last used; a phone's sheet starts closed. Focus mode: entered and left by
// the shortcut (Alt+Shift+F), the palette and Escape, the Leave focus control in the bar a pointer brings, a phone's tap; the caret, the
// selection and the scroll are kept; it goes on to the next chapter and a reload starts out of it; no animation under reduced motion.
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
let left = []; // a step that failed early leaves its page open, and its event stream with it: the next step closes it
const open = async (w, doc = first, { touch = false, reduce = false, h = 800 } = {}) => {
  for (const c of left.splice(0)) await c.close().catch(() => {});
  const ctx = await kit.newContext({ viewport: { width: w, height: h }, isMobile: touch, hasTouch: touch, reducedMotion: reduce ? "reduce" : "no-preference" });
  await ctx.addCookies(await main.cookies());
  left.push(ctx);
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
const nextChapter = async (pg, doc, what) => {
  await pg.goto(at(doc), { waitUntil: "load" });
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor)), what, 15000);
  await waitFor(() => pg.evaluate(() => performance.getEntriesByType("resource").some((r) => /\/js\/inspector\./.test(r.name)) && !!window.scriobh.inspector), "the inspector script", 8000);
};
await kit.test("sidebar: closed on a chapter, opened by its button, closed by its close button, closed again on the next chapter and after a reload (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  eq(await isOpen(pg), false, "the sidebar is closed on the first chapter (the page at rest carries nothing)");
  await pg.locator("#insp-open").click();
  ok(await isOpen(pg), "its button opens it");
  ok(await shown(pg, "#inspector"), "the sidebar is drawn");
  await pg.locator("#insp-close").click();
  eq(await isOpen(pg), false, "its close button closes it");
  await pg.locator("#insp-open").click();
  await nextChapter(pg, second, "the editor on the next chapter");
  eq(await isOpen(pg), false, "the next chapter starts with it closed, though it was open");
  await pg.reload({ waitUntil: "load" });
  await waitFor(() => pg.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor)), "the editor after a reload", 15000);
  eq(await isOpen(pg), false, "a reload starts with it closed");
  await ctx.close();
});

await kit.test("sidebar: Escape in it closes it, and its button opens it on the tab last used on the next chapter (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  await pg.locator("#insp-open").click();
  await pg.locator("#itab-details").focus();
  await pg.keyboard.press("Escape");
  eq(await isOpen(pg), false, "Escape in the sidebar closes it");
  await pg.locator("#insp-open").click();
  ok(await isOpen(pg), "the Sidebar button opens it again");
  await pg.locator("#itab-versions").click();
  eq(await pg.locator("#itab-versions").getAttribute("aria-selected"), "true", "the Versions tab is chosen");
  await pg.locator("#insp-close").click();
  await nextChapter(pg, second, "the next chapter");
  eq(await isOpen(pg), false, "the next chapter starts with it closed");
  await pg.locator("#insp-open").click();
  ok(await isOpen(pg), "its button opens it there");
  eq(await pg.locator("#itab-versions").getAttribute("aria-selected"), "true", "on the tab last used");
  await ctx.close();
});

await kit.test("sidebar: a phone's sheet starts closed on a chapter, and Notes on the strip raises it (390 px)", async () => {
  const { ctx, pg } = await open(390, first, { touch: true });
  eq(await isOpen(pg), false, "the sheet is not up on a phone");
  await kit.strip(pg);
  await pg.locator("#pstrip .insp-open:not([data-panel])").tap();
  ok(await isOpen(pg), "Notes on the strip raises the sheet");
  eq(await pg.locator("#pstrip:popover-open").count(), 0, "and the strip goes");
  await ctx.close();
});

// ---- focus mode (card 2) ------------------------------------------------------------------------------------------------
await kit.test("focus: Alt+Shift+F hides the rail, the dot and the sidebar, keeps the caret and the text; the bar a pointer brings holds Leave focus (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first);
  eq(await pg.locator("#focus-open").count(), 0, "no Focus button in the bar (Instrument I2: the page at rest is focus)");
  await pg.locator("#insp-open").click();
  ok(await isOpen(pg), "the sidebar is open before focus mode");
  ok(await shown(pg, "#rail") && await shown(pg, ".savestate-dot"), "the rail and the dot are drawn before focus mode");
  await place(pg);
  const before = await spot(pg);
  await pg.keyboard.press("Alt+Shift+KeyF");
  ok(await focusOn(pg), "focus mode is on");
  eq(await pg.evaluate(() => getComputedStyle(document.querySelector("#inspector")).display), "none", "the sidebar is hidden in focus mode, though it was open");
  ok(!(await shown(pg, "#rail")), "the rail is hidden");
  ok(!(await shown(pg, ".savestate-dot")), "the dot is hidden");
  ok(await shown(pg, "#paper .doc-title, #doc-title-h"), "the chapter title stays");
  ok(await shown(pg, "#editor"), "the text stays");
  keptSpot(before, await spot(pg));
  // a pointer at the top edge brings the bar, with Leave focus in it
  await pg.mouse.move(640, 500); // off the bar, where the press on the sidebar's button left it
  await pg.evaluate(() => { window.__atRest = true; window.scriobh.edges.hide(); }); // the kit holds the bar in for other scripts; here the page is at rest (as after a first key) and the edge brings it
  await pg.waitForTimeout(300);
  eq(await pg.evaluate(() => { let o = 1, x = document.getElementById("focus-leave"); while (x && x !== document) { o *= +getComputedStyle(x).opacity; x = x.parentElement; } return o; }), 0, "Leave focus is not drawn at rest");
  await pg.mouse.move(640, 2);
  await waitFor(() => pg.evaluate(() => { let o = 1, x = document.getElementById("focus-leave"); while (x && x !== document) { o *= +getComputedStyle(x).opacity; x = x.parentElement; } return o === 1 && getComputedStyle(document.getElementById("focus-leave")).display !== "none"; }), "Leave focus in the bar the pointer brought", 3000);
  // and Tab: back in the text, Shift+Tab walks out to the bar and reaches Leave focus, which brings the bar in
  await pg.mouse.move(640, 500);
  await pg.locator(".scriobh-prose").click();
  let n = 0;
  while (n++ < 40 && !(await pg.evaluate(() => document.activeElement && document.activeElement.id === "focus-leave"))) await pg.keyboard.press("Shift+Tab");
  ok(n < 40, "Shift+Tab from the text reaches Leave focus");
  ok(await pg.evaluate(() => document.body.classList.contains("edges")), "the bar is brought in with Leave focus focused");
  await pg.keyboard.press("Enter");
  ok(!(await focusOn(pg)), "Leave focus gets back to the page");
  ok(await shown(pg, "#rail") && await shown(pg, ".savestate-dot"), "the rail and the dot are back");
  ok(await isOpen(pg), "the sidebar is open again, as it was");
  ok((await spot(pg)).from === before.from, "the caret is where it was");
  await ctx.close();
});

await kit.test("focus: on a 1024 px touch screen the dot stays in focus mode, and a tap on it leaves", async () => {
  const { ctx, pg } = await open(1024, first, { touch: true, h: 768 });
  await place(pg);
  await pg.keyboard.press("Alt+Shift+KeyF");
  ok(await focusOn(pg), "focus mode is on");
  ok(await shown(pg, "#save-state"), "the dot is kept: a touch has no top edge to reach");
  await pg.locator("#save-state").tap();
  ok(!(await focusOn(pg)), "a tap on the dot leaves focus mode");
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
  await place(pg);
  await pg.keyboard.press("Alt+Shift+KeyF");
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

await kit.test("focus: a phone enters from the strip's More, hides the marks, keeps the dot and the formatting bar, and leaves by Leave focus or the dot (390 px)", async () => {
  const { ctx, pg } = await open(390, first, { touch: true });
  ok(!(await shown(pg, ".tabbar")), "no bottom tab bar on the writing page (DESIGN.md \"The phone\")");
  ok(await shown(pg, "#rail .is-current .tree-title"), "the marks name the chapter before focus mode");
  await kit.more(pg);
  await pg.locator("#focus-more").tap();
  ok(await focusOn(pg), "focus mode is on");
  ok(!(await shown(pg, "#rail")), "the marks are hidden");
  ok(await shown(pg, "#fmtbar"), "the formatting bar stays");
  ok(await shown(pg, "#save-state"), "the dot stays");
  ok(await shown(pg, "#focus-leave"), "the Leave focus control is shown");
  await pg.locator("#focus-leave").tap();
  ok(!(await focusOn(pg)), "tapping Leave focus gets back");
  ok(await shown(pg, "#rail .is-current .tree-title"), "the marks are back");
  await kit.more(pg);
  await pg.locator("#focus-more").tap();
  ok(await focusOn(pg), "focus mode is on again");
  await pg.locator("#save-state").tap();
  ok(!(await focusOn(pg)), "a tap on the dot leaves too");
  eq(await pg.locator("#pstrip:popover-open").count(), 0, "and does not bring up the strip");
  await ctx.close();
});

await kit.test("focus: with reduced motion the switch is instant, with no transition on the chrome (1280 px)", async () => {
  const { ctx, pg } = await open(1280, first, { reduce: true });
  await place(pg);
  await pg.keyboard.press("Alt+Shift+KeyF");
  ok(await focusOn(pg), "focus mode is on");
  const slow = await pg.evaluate(() => [".rail", ".topbar", "#paper"].filter((s) => { const e = document.querySelector(s); return e && getComputedStyle(e).transitionDuration.split(",").some((d) => parseFloat(d) > 0.02); }));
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
  return { sidebarT: ir.top, sidebarR: ir.right, caretRight: c.left, caretTop: c.top, textRight: maxR, sidebarLeft: ir.left, sidebarOpen: ins.classList.contains("is-open"), paperL: pr.left, paperR: pr.right, sidebarL: ir.left };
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
    await kit.test(`tablet: with the drawer open at ${w}x${h}${touch ? " (touch)" : ""}, the caret stays clear of it while typing at a line's end`, async () => {
      const { ctx, pg } = await open(w, first, { touch, h });
      await kit.tab(pg, "details"); // it starts closed (Instrument I2); below 1024 px Notes on the strip opens it
      ok(await isOpen(pg), "the sidebar is open on the chapter");
      let was = -1; // until it has finished sliding in
      await waitFor(async () => { const l = await pg.evaluate(() => { const r = document.querySelector("#inspector").getBoundingClientRect(); return r.left + "," + r.top; }); const still = l === was; was = l; return still; }, "the drawer to come to rest", 3000);
      await fullLineEnd(pg);
      await pg.waitForTimeout(150);
      const before = await rightEdges(pg);
      ok(before.sidebarOpen && before.sidebarR > before.sidebarL, "the drawer is open and drawn");
      await pg.keyboard.type("typed text here");
      await pg.waitForTimeout(250);
      await pg.evaluate(() => { const v = window.scriobh.write.editor.view; const c = v.coordsAtPos(v.state.selection.head); if (c.top < 0 || c.top > innerHeight - 40) window.scrollBy(0, c.top - innerHeight * 0.4); });
      const after = await rightEdges(pg);
      // From 1024 px the drawer covers the column's right side instead of pushing it (Instrument I2, DESIGN.md "The writing page"): it
      // moves nothing when it comes or goes. Below 1024 px it is the phone's sheet, across the page, and the caret stays above it.
      if (w < 1024) {
        ok(after.sidebarL === 0 && Math.abs(after.sidebarR - w) < 1, `the drawer is a sheet across the page (${Math.round(after.sidebarL)} to ${Math.round(after.sidebarR)})`);
        ok(after.caretTop < after.sidebarT, `the caret is above the sheet (caret ${Math.round(after.caretTop)}, sheet ${Math.round(after.sidebarT)})`);
      }
      ok(Math.abs(after.paperR - before.paperR) < 1 && Math.abs(after.paperL - before.paperL) < 1, "the column did not move while typing");
      ok(after.sidebarL === before.sidebarL, "the sidebar did not move while typing");
      await ctx.close();
    });
  }
}

await kit.test("tablet: a 700 px window starts with the drawer closed, and Notes on the strip raises it as a sheet across the page", async () => {
  const { ctx, pg } = await open(700, first, { h: 900 });
  eq(await isOpen(pg), false, "the sidebar is not up at 700 px (about 290 px of text would be left)");
  await kit.tab(pg, "details"); // Notes on the phone's strip: below 1024 px the page is the phone's (DESIGN.md "The phone")
  ok(await isOpen(pg), "Notes on the strip opens it");
  let was = "";
  await waitFor(async () => { const l = await pg.evaluate(() => String(document.querySelector("#inspector").getBoundingClientRect().top)); const still = l === was; was = l; return still; }, "the sheet to come to rest", 3000);
  const e = await rightEdges(pg);
  ok(e.sidebarL === 0 && Math.abs(e.sidebarR - 700) < 1 && e.sidebarT >= 900 / 2 - 60, `a sheet across the page from the bottom (${Math.round(e.sidebarL)} to ${Math.round(e.sidebarR)}, top ${Math.round(e.sidebarT)}): no column under a panel`);
  await ctx.close();
});

await kit.finish("e2e-focus-sidebar");
