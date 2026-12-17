#!/usr/bin/env node
// End-to-end test of the Phase 2 writing view: the inspector, the Versions panel (three clicks to restore
// yesterday's chapter, with a clock-shifted history), wiki links, front and back matter, and the
// "today" figure, in a real Chromium.
//
//   node scripts/e2e-write2.mjs [--only substring]
//
// "Yesterday" is made with the development build's clock hook: the first server runs with its clock a day
// back and writes the history through the ordinary ops; the second runs on the same data with the real clock.
import { armOk, createKit, eq, ok } from "./e2e-kit.mjs";
import { signIn, startServer } from "./harness.mjs";

const now = new Date();
const yesterdayNoon = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1, 12, 0, 0);
const offset = Math.round((yesterdayNoon.getTime() - now.getTime()) / 1000);
const kit = await createKit("e2e-write2", { env: { SCRIOBH_DEV_CLOCK_OFFSET_SECONDS: String(offset), SCRIOBH_SESSION_HOURS: "400", SCRIOBH_SESSION_IDLE_MINUTES: "100000" } });
const only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
const { api, waitFor, sleep, MOD } = kit;
const base = () => kit.base();
const { ctx: main, page: pg } = await kit.signedIn();
kit.main = pg;

const V1 = "The harbour was quiet at dawn.\n\nMarta counted the boats twice.\n";
const V2 = "The harbour was quiet at dawn, and the tide had gone out.\n\nMarta counted the boats twice, then a third time.\n\nNobody came.\n";
const V3 = "Today's rewrite starts somewhere else entirely.\n";

let book, doc, harbour, cutDoc;
const text = () => page().evaluate(() => window.scriobh.write.editor.getMarkdown());
const stored = async (id) => (await api(main, "GET", `/api/v1/docs/${id}`)).json.item;
const panel = async (p, name) => {
  // Details has no toggle of its own since U5: the Sidebar toggle opens the inspector on the tab used last,
  // so the Details tab is chosen after it.
  if (name === "Details") {
    const side = p.getByRole("button", { name: "Sidebar", exact: true });
    if ((await side.getAttribute("aria-expanded")) !== "true") await side.click();
    const tab = p.getByRole("tab", { name: "Details", exact: true });
    if ((await tab.getAttribute("aria-selected")) !== "true") await tab.click();
    return;
  }
  // The drawer's Versions tab is the way in: its bar button from 1024 px, Notes on the phone's strip below (e2e-kit's kit.tab).
  if (name === "Versions") return kit.tab(p, "versions");
  const b = p.getByRole("button", { name, exact: true });
  if ((await b.getAttribute("aria-expanded")) !== "true") await b.click();
};
const open = async (path = `/p/${book.slug}/d/${doc}`) => {
  await page().goto(base() + path);
  await page().waitForSelector(".scriobh-prose");
  await waitFor(() => page().evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.inspector)), "the lazy parts to load", 10000);
};

await kit.test("setup: a history written yesterday, then a restart on the real clock", async () => {
  const made = await api(main, "POST", "/api/v1/projects", { title: "Versions book", kind: "novel" });
  ok(made.json && made.json.item, "project: " + made.status + JSON.stringify(made.json));
  book = made.json.item;
  const l = (await api(main, "GET", `/api/v1/projects/${book.id}/docs`)).json;
  doc = l.order[0];
  const h = await api(main, "POST", `/api/v1/projects/${book.id}/docs`, { title: "Harbour", kind: "note", content: "A place." });
  harbour = h.json.item.id;
  let rev = (await stored(doc)).revision;
  eq((await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: rev, title: "The Quiet Harbour", content: V1 })).status, 200, "save v1");
  eq((await api(main, "POST", `/api/v1/docs/${doc}/revisions`, { label: "First draft" })).status, 201, "snapshot 1");
  rev = (await stored(doc)).revision;
  eq((await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: rev, content: V2 })).status, 200, "save v2");
  eq((await api(main, "POST", `/api/v1/docs/${doc}/revisions`, { label: "Second draft" })).status, 201, "snapshot 2");
  await pg.close();
  await kit.srv.stop();
  kit.srv = await startServer(kit.bin, kit.dataDir, { SCRIOBH_SESSION_HOURS: "400", SCRIOBH_SESSION_IDLE_MINUTES: "100000" });
  const page = await main.newPage();
  kit.watch(page, "main");
  kit.main = page;
  await pg.close().catch(() => {});
  globalThis.__pg = page;
  rev = (await stored(doc)).revision;
  eq((await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: rev, content: V3 })).status, 200, "save v3 today");
  const days = (await api(main, "GET", `/api/v1/docs/${doc}/revisions/days?utc_offset=${-now.getTimezoneOffset()}`)).json.days;
  ok(days.length >= 1, "history has a day: " + JSON.stringify(days.map((d) => d.day)));
});
kit.only = only; // the setup always runs
const page = () => globalThis.__pg;

await kit.test("versions: with the drawer open, three clicks restore yesterday's chapter", async () => {
  const p = page();
  await p.goto(`${base()}/p/${book.slug}/d/${doc}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector)), "the inspector script", 10000);
  eq(await p.evaluate(() => window.scriobh.write.editor.getMarkdown()), V3.trimEnd() === V3 ? V3 : V3.replace(/\n$/, "") + "\n", "starts on today's text");
  const credit = async () => (await api(main, "GET", `/api/v1/projects/${book.id}/stats/today`)).json.words_added;
  const creditBefore = await credit();
  await kit.tab(p, "versions");                                                                // click 1 (the drawer starts closed since Instrument I2: kit.tab opens it first)
  await p.getByRole("button", { name: /^Yesterday/ }).click();                            // click 2
  await p.getByRole("button", { name: /^Restore the version/ }).first().click();          // click 3
  await waitFor(async () => (await p.evaluate(() => window.scriobh.write.editor.getMarkdown())).includes("a third time"), "the editor to hold yesterday's text");
  await waitFor(async () => (await stored(doc)).content === V2, "the server to hold yesterday's text");
  eq(await credit(), creditBefore, "a restore is not counted as words added (V2 is longer than V3)");
  // History is append-only: the text it replaced is still there.
  const list = (await api(main, "GET", `/api/v1/docs/${doc}/revisions?limit=20`)).json.items;
  ok(list.some((r) => r.reason === "restore"), "a restore version was written: " + list.map((r) => r.reason).join(","));
  let found = false;
  for (const r of list) {
    const c = (await api(main, "GET", `/api/v1/docs/${doc}/revision?revision_id=${r.id}`)).json;
    if (c && c.content === V3) found = true;
  }
  ok(found, "today's replaced text is kept in the history");
});

await kit.test("versions: typing that has not been saved yet survives a restore", async () => {
  const p = page();
  await p.goto(`${base()}/p/${book.slug}/d/${doc}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector)), "the inspector script", 10000);
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+End`);
  await p.keyboard.type(" Unsaved tail.");
  await panel(p, "Versions");
  await p.getByRole("button", { name: /^Yesterday/ }).click();
  const first = p.getByRole("button", { name: /^Restore the version/ });
  await first.last().click(); // the oldest of yesterday's versions
  await waitFor(async () => !(await p.evaluate(() => window.scriobh.write.editor.getMarkdown())).includes("Unsaved tail"), "the editor to take the restored text");
  const items = (await api(main, "GET", `/api/v1/docs/${doc}/revisions?limit=30`)).json.items;
  let kept = false;
  for (const r of items) {
    const c = (await api(main, "GET", `/api/v1/docs/${doc}/revision?revision_id=${r.id}`)).json;
    if (c && c.content.includes("Unsaved tail")) kept = true;
  }
  ok(kept, "the unsaved text was written to the history before it was replaced");
});

await kit.test("versions: view, compare, name, rename and delete", async () => {
  const p = page();
  await p.goto(`${base()}/p/${book.slug}/d/${doc}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector)), "the inspector script", 10000);
  await panel(p, "Versions");
  await p.getByRole("button", { name: /^Yesterday/ }).click();
  // Compare is drawn on the page itself (see "versions: Compare shows the changes on the page" below); here it opens, and the way back is the drawer's.
  await p.getByRole("button", { name: /^Compare the version/ }).first().click();
  await p.locator("#cmp-page").waitFor();
  ok((await p.locator("#cmp-page ins, #cmp-page del").count()) > 0, "the comparison marks insertions or deletions on the page");
  ok(/underlined/.test(await p.locator("#ipanel-versions").innerText()), "the legend says how changes are marked");
  await p.getByRole("button", { name: /All versions/ }).click();
  await p.locator("#cmp-page").waitFor({ state: "detached" });
  // Name the current text, then delete the named version.
  await p.getByLabel("Name for this version").fill("Before the rewrite");
  await p.getByRole("button", { name: "Keep a version now" }).click();
  await waitFor(async () => (await api(main, "GET", `/api/v1/docs/${doc}/revisions?reason=manual`)).json.items.some((r) => r.label === "Before the rewrite"), "the named version");
  await p.getByRole("button", { name: /^Today/ }).click();
  await p.getByRole("button", { name: /^Delete the named version/ }).first().click();
  await p.getByRole("button", { name: /^Confirm/ }).first().click();
  await waitFor(async () => !(await api(main, "GET", `/api/v1/docs/${doc}/revisions?reason=manual`)).json.items.some((r) => r.label === "Before the rewrite"), "the named version to go");
});

await kit.test("versions: a big cut keeps the text before it, and a restore gets it back", async () => {
  // Its own chapter, so the steps around it keep the text they expect.
  const long = Array.from({ length: 40 }, (_, i) => `Paragraph ${i + 1} holds a few ordinary words about the harbour and the boats that came in at dawn.`).join("\n\n") + "\n";
  const made = await api(main, "POST", `/api/v1/projects/${book.id}/docs`, { title: "The cut chapter", kind: "chapter", content: long });
  ok(made.json && made.json.item, "the chapter: " + made.status);
  const cut = made.json.item.id;
  cutDoc = cut;
  const p = page();
  await p.goto(`${base()}/p/${book.slug}/d/${cut}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector)), "the inspector script", 10000);
  // Delete most of the chapter in the editor: select all and type one line.
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+a`);
  await p.keyboard.type("A short line.");
  await waitFor(async () => (await stored(cut)).content.startsWith("A short line"), "the cut to be saved", 10000);
  await panel(p, "Versions");
  const row = p.locator("li.ver-item", { hasText: "Before a large cut" });
  await row.first().waitFor();
  ok((await p.getByText("Before a large cut", { exact: true }).count()) > 0, "the Versions list says Before a large cut");
  await row.getByRole("button", { name: /^Restore the version/ }).first().click();
  await waitFor(async () => (await stored(cut)).content.includes("Paragraph 40"), "the server to hold the text back", 10000);
  await waitFor(async () => (await p.evaluate(() => window.scriobh.write.editor.getMarkdown())).includes("Paragraph 40"), "the editor to hold the text back", 10000);
});

// ---- Compare is drawn on the page: read only, and the way back gives the page as it was ---------------------------
// The chapter is the long one of the step before (40 paragraphs), so the page scrolls and the caret can be far down it.
const cmpOpen = async (p, label = "Before a large cut") => {
  await panel(p, "Versions");
  await p.locator("li.ver-item", { hasText: label }).first().getByRole("button", { name: /^Compare the version/ }).click();
  await p.locator("#cmp-page").waitFor();
};
const cmpReady = async (p) => {
  await p.goto(`${base()}/p/${book.slug}/d/${cutDoc}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector && window.scriobh.write)), "the inspector script", 10000);
};
const caret = (p) => p.evaluate(() => { const st = window.scriobh.write.editor.view.state.selection; return { anchor: st.anchor, head: st.head, y: Math.round(window.scrollY) }; });

await kit.test("versions: Compare shows the changes on the page, read only, and Back to my text gives the page back as it was", async () => {
  const p = page();
  await cmpReady(p);
  // A change to compare, and the caret far down the page.
  const para = p.locator(".scriobh-prose p", { hasText: "Paragraph 30 " });
  await para.scrollIntoViewIfNeeded();
  await para.click();
  await p.keyboard.press("End");
  await p.keyboard.type(" Fresh words here.");
  await waitFor(async () => (await stored(cutDoc)).content.includes("Fresh words here"), "the change to be saved", 10000);
  await panel(p, "Versions"); // the drawer opens first: the page settles its scroll to keep the caret clear of it, and that is the place to come back to
  await p.waitForTimeout(800);
  const before = await caret(p), mdBefore = await text(), revBefore = (await stored(cutDoc)).revision;
  ok(before.y > 300, "the page is scrolled down: " + before.y);
  const ways = ["the notice", "the drawer", "Esc from the drawer", "Esc from the page"];
  for (const way of ways) {
    await cmpOpen(p);
    ok(await p.locator("#cmp-page").isVisible() && !(await p.locator(".scriobh-prose").isVisible()), way + ": the comparison stands where the text was");
    ok((await p.locator("#cmp-page ins").allInnerTexts()).join(" ").includes("Fresh words here"), way + ": what was added is underlined in the text");
    ok((await p.locator("#cmp-page .chg").count()) >= 1, way + ": the changed paragraph has its bar");
    const bar = await p.locator("#nb-cmp").innerText();
    ok(/read only/.test(bar) && /Back to my text/.test(bar), way + ": the notice line says it is read only: " + bar);
    ok(/underlined/.test(await p.locator("#ipanel-versions").innerText()), way + ": the drawer says how the changes are marked");
    for (const name of ["Read it", "Changes by word", "By paragraph", "Go back to this version", "Back to my text"]) ok(await p.getByRole("button", { name, exact: true }).first().isVisible(), way + ": the drawer has " + name);
    eq(await p.locator("#doc-title").evaluate((e) => e.readOnly), true, way + ": the title is read only too");
    // Nothing typed, no command, no edit from outside gets into the text.
    await p.locator("#cmp-page").click();
    await p.keyboard.type("zzz");
    await p.keyboard.press(`${MOD}+b`);
    await p.keyboard.press(`${MOD}+e`);
    await p.evaluate(() => { const ed = window.scriobh.write.editor; ed.view.dispatch(ed.view.state.tr.insertText("QQQ", 1)); ed.exec("bold"); });
    await p.waitForTimeout(900);
    eq(await text(), mdBefore, way + ": the text did not change");
    eq(await p.evaluate(() => window.scriobh.write.editor.mode()), "rich", way + ": still the text view");
    eq((await stored(cutDoc)).revision, revBefore, way + ": nothing was saved");
    if (way === "the notice") await p.locator("#nb-cmp").getByRole("button", { name: "Back to my text" }).click();
    else if (way === "the drawer") await p.locator("#ipanel-versions").getByRole("button", { name: "Back to my text" }).click();
    else if (way === "Esc from the drawer") { await p.locator("#ipanel-versions .cmp-hd").focus(); await p.keyboard.press("Escape"); }
    else { await p.locator("#cmp-page").focus(); await p.keyboard.press("Escape"); }
    await p.locator("#cmp-page").waitFor({ state: "detached" });
    ok(await p.locator(".scriobh-prose").isVisible(), way + ": the text is back");
    ok(await p.locator("#inspector.is-open").count() === 1, way + ": the drawer is still open");
    eq(await p.locator("#nb-cmp").count(), 0, way + ": the notice is gone");
    eq(await p.locator("#doc-title").evaluate((e) => e.readOnly), false, way + ": the title is writable again");
    const after = await caret(p);
    eq(after.anchor + "," + after.head, before.anchor + "," + before.head, way + ": the caret is where it was");
    ok(Math.abs(after.y - before.y) <= 2, way + ": the page is scrolled as it was: " + before.y + " then " + after.y);
    ok(await p.evaluate(() => !!document.activeElement.closest(".scriobh-prose")), way + ": the caret is in the text");
    eq(await text(), mdBefore, way + ": the text is as it was");
    eq((await stored(cutDoc)).revision, revBefore, way + ": still nothing saved");
  }
  // And typing goes on at the caret.
  await p.keyboard.type("Q");
  const c = await p.evaluate(() => { const v = window.scriobh.write.editor.view, h = v.state.selection.head; return v.state.doc.textBetween(h - 1, h); });
  eq(c, "Q", "a typed letter lands at the caret");
  await waitFor(async () => (await stored(cutDoc)).content.includes("Fresh words here.Q"), "the letter to be saved", 10000);
});

await kit.test("versions: Read it and By paragraph", async () => {
  const p = page();
  await cmpReady(p);
  await cmpOpen(p);
  await p.getByRole("button", { name: "By paragraph", exact: true }).click();
  await waitFor(() => p.getByRole("button", { name: "By paragraph", exact: true }).getAttribute("aria-pressed").then((v) => v === "true"), "paragraph mode");
  ok((await p.locator("#cmp-page ins, #cmp-page del").count()) > 0, "whole paragraphs are marked");
  eq(await p.evaluate(() => document.activeElement && document.activeElement.textContent), "By paragraph", "focus stays on the choice");
  await p.getByRole("button", { name: "Read it", exact: true }).click();
  await waitFor(() => p.locator("#nb-cmp").innerText().then((t) => /^Reading/.test(t)), "the notice to say Reading");
  eq(await p.locator("#cmp-page ins, #cmp-page del").count(), 0, "reading has no marks");
  ok((await p.locator("#cmp-page").innerText()).includes("Paragraph 40 holds"), "the version's own text is on the page");
  await p.keyboard.press("Escape");
  await p.locator("#cmp-page").waitFor({ state: "detached" });
});

await kit.test("versions: text typed a moment ago is saved first; text that cannot be saved stops the comparison and is kept", async () => {
  const p = page();
  await cmpReady(p);
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+End`);
  await p.keyboard.type(" Typed a moment ago.");
  await cmpOpen(p); // no wait: the save is still pending when Compare is pressed
  ok((await p.locator("#cmp-page").innerText()).includes("Typed a moment ago."), "the text typed a moment ago is on the compared page");
  ok((await stored(cutDoc)).content.includes("Typed a moment ago."), "and it was saved");
  await p.keyboard.press("Escape");
  await p.locator("#cmp-page").waitFor({ state: "detached" });
  ok((await text()).includes("Typed a moment ago."), "and it is in the editor");
  // The save is refused by the network: Compare does not start, and nothing is lost.
  kit.allowed.push(/ERR_FAILED/); // the refused saves are the point of this step
  await p.route("**/api/v1/docs/**", (r) => (r.request().method() === "PATCH" ? r.abort() : r.continue()));
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+End`);
  await p.keyboard.type(" Held back words.");
  await p.locator("li.ver-item", { hasText: "Before a large cut" }).first().getByRole("button", { name: /^Compare the version/ }).click();
  await p.getByText(/not saved yet, so nothing was compared/).waitFor();
  eq(await p.locator("#cmp-page").count(), 0, "no comparison");
  ok(await p.locator(".scriobh-prose").isVisible(), "the text is still the page");
  ok((await text()).includes("Held back words."), "the unsaved words are still in the editor");
  await p.unroute("**/api/v1/docs/**");
  await p.evaluate(() => window.scriobh.write.flushAll());
  await waitFor(async () => (await stored(cutDoc)).content.includes("Held back words."), "the held-back words to be saved once the network is back", 20000);
});

await kit.test("versions: Go back to this version, from the comparison, with its Undo", async () => {
  const p = page();
  await cmpReady(p);
  await cmpOpen(p);
  await p.getByRole("button", { name: "Go back to this version", exact: true }).click();
  await waitFor(async () => !(await text()).includes("Fresh words here"), "the editor to hold the older text", 10000);
  await p.locator("#cmp-page").waitFor({ state: "detached" });
  ok(await p.locator(".scriobh-prose").isVisible(), "the page is the text again");
  await waitFor(async () => !(await stored(cutDoc)).content.includes("Fresh words here"), "the server to hold the older text", 10000);
  await p.locator("#toasts").getByRole("button", { name: "Undo", exact: true }).click();
  await waitFor(async () => (await text()).includes("Fresh words here") && (await text()).includes("Held back words."), "Undo to bring back the text from before", 10000);
  await waitFor(async () => (await stored(cutDoc)).content.includes("Held back words."), "the server to hold it again", 10000);
});

await kit.test("phone: Compare on the page with the drawer as the sheet", async () => {
  const ctx = await kit.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true });
  const p = await ctx.newPage();
  kit.watch(p, "phone compare");
  await p.goto(`${base()}/auth/login`);
  await p.goto(`${base()}/p/${book.slug}/d/${cutDoc}`);
  if (/auth|dev-idp/.test(p.url())) {
    await p.getByRole("button", { name: /Sign in as writer/ }).click();
    await p.waitForURL((u) => !/dev-idp|auth/.test(u.pathname));
    await p.goto(`${base()}/p/${book.slug}/d/${cutDoc}`);
  }
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector)), "the inspector script", 10000);
  await kit.more(p); await p.locator("#account").getByRole("button", { name: "History", exact: true }).tap(); // History in the strip's More (DESIGN.md "The phone")
  await p.locator("li.ver-item", { hasText: "Before a large cut" }).first().getByRole("button", { name: /^Compare the version/ }).tap();
  await p.locator("#cmp-page").waitFor();
  const box = await p.locator("#inspector").boundingBox();
  ok(box && box.y > 200, "the drawer is the sheet at the bottom: " + JSON.stringify(box));
  eq(await p.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth), false, "no sideways scroll");
  ok((await p.locator("#cmp-page ins, #cmp-page del").count()) > 0, "the changes are on the page");
  const small = await p.evaluate(() => [...document.querySelectorAll("#inspector button")].filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height > 0 && (r.height < 43.5 || r.width < 43.5); }).map((b) => b.textContent.trim()));
  ok(small.length === 0, "touch targets under 44 px: " + small.join(", "));
  const back = p.locator("#ipanel-versions").getByRole("button", { name: "Back to my text", exact: true });
  await back.scrollIntoViewIfNeeded();
  const r = await back.boundingBox();
  ok(r && r.y + r.height <= 844 && r.x >= 0 && r.x + r.width <= 390, "Back to my text is on the screen: " + JSON.stringify(r));
  await back.tap();
  await p.locator("#cmp-page").waitFor({ state: "detached" });
  ok(await p.locator(".scriobh-prose").isVisible(), "the text is back");
  await ctx.close();
});

await kit.test("wiki links: completion, found and missing, create a note, follow", async () => {
  const p = page();
  await p.goto(`${base()}/p/${book.slug}/d/${doc}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.wiki)), "the wiki script", 10000);
  await sleep(500);
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+End`);
  await p.keyboard.type(" See [[Har");
  const list = p.locator("#wiki-list");
  await list.waitFor({ state: "visible" });
  ok((await list.locator("[role=option]").count()) >= 1, "titles are offered");
  eq(await p.locator("#wiki-list [role=option]").first().getAttribute("aria-selected"), "true", "the first option is active");
  ok((await p.locator(".scriobh-prose").getAttribute("aria-activedescendant")) !== null, "the editor points at the active option");
  await p.keyboard.press("Enter");
  await list.waitFor({ state: "hidden" });
  ok((await p.evaluate(() => window.scriobh.write.editor.getMarkdown())).includes("[[Harbour]]"), "the link was inserted by Enter: " + (await text()));
  // Escape closes the list and inserts nothing.
  await p.keyboard.type(" and [[Zz");
  await list.waitFor({ state: "visible" });
  await p.keyboard.press("Escape");
  await list.waitFor({ state: "hidden" });
  ok(!(await text()).includes("[[Zz]]"), "Escape inserted nothing");
  // A missing note is marked, a found one is not.
  await p.keyboard.press("Backspace"); await p.keyboard.press("Backspace"); await p.keyboard.press("Backspace"); await p.keyboard.press("Backspace");
  await p.keyboard.type("[[Lighthouse]] ");
  await waitFor(() => p.locator(".wikilink-missing").count().then((n) => n === 1), "the missing link to be marked");
  eq(await p.locator(".wikilink-found").count(), 1, "one found link");
  ok((await p.evaluate(() => getComputedStyle(document.querySelector(".wikilink-missing"), "::after").content)).includes("?"), "the missing link carries a question mark, not just a colour");
  // Following the found link with Mod+Enter, from a selected link.
  await p.locator(".wikilink-found").click();
  await p.locator("#wiki-card").waitFor({ state: "visible" });
  ok(/Open note/.test(await p.locator("#wiki-card").innerText()), "the card offers Open note");
  await waitFor(async () => !(await p.evaluate(() => window.scriobh.write.unsaved())), "the text to be saved");
  await p.keyboard.press(`${MOD}+Enter`);
  await p.waitForURL(new RegExp(`/d/${harbour}$`));
  await p.waitForSelector(".scriobh-prose");
  // Back, then create the missing note from its card.
  await p.goBack();
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.wiki)), "the wiki script", 10000);
  await sleep(500);
  await p.locator(".wikilink-missing").click({ timeout: 4000 }).catch(async (e) => { throw new Error("no missing link after going back: " + (await p.evaluate(() => document.querySelector(".scriobh-prose").innerHTML)).slice(-400)); });
  await p.locator("#wiki-card").getByRole("button", { name: "Create note" }).click();
  await p.waitForURL((u) => /\/d\/doc_/.test(u.pathname) && !u.pathname.endsWith(doc) && !u.pathname.endsWith(harbour));
  await p.waitForSelector(".scriobh-prose");
  eq(await p.locator("#doc-title").inputValue(), "Lighthouse", "the new note has the link's title");
  const all = (await api(main, "GET", `/api/v1/projects/${book.id}/docs`)).json.items.filter((d) => d.title === "Lighthouse");
  eq(all.length, 1, "exactly one Lighthouse note");
});

await kit.test("wiki links: Mod+Enter still inserts a scene break away from a link", async () => {
  const p = page();
  await p.goto(`${base()}/p/${book.slug}/d/${harbour}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.wiki)), "the wiki script", 10000);
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+End`);
  await p.keyboard.press(`${MOD}+Enter`);
  ok((await text()).includes("***") || (await text()).includes("---") || (await p.locator(".scriobh-prose hr, .scriobh-prose .scene-break").count()) > 0, "a scene break was inserted: " + (await text()));
});

await kit.test("inspector: details are saved with the revision, backlinks and links show, focus stays in the editor", async () => {
  kit.allowed = [/status of 409/]; // a details save may meet a text save in flight; it takes the new revision and retries
  const p = page();
  await p.goto(`${base()}/p/${book.slug}/d/${harbour}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector)), "the inspector script", 10000);
  await panel(p, "Details");
  ok(await p.locator("#inspector").isVisible(), "the inspector opened");
  const fromDoc = p.locator("#il-in li");
  await waitFor(async () => (await fromDoc.count()) >= 1, "a backlink from the chapter that links here");
  ok((await fromDoc.first().innerText()).includes("The Quiet Harbour"), "the backlink names the linking chapter: " + (await fromDoc.first().innerText()));
  await kit.tab(p, "notes"); // the synopsis is in Notes since Instrument I3; the rest stays in Details
  await p.locator("#in-syn-s").fill("Where the boats come in.");
  await kit.tab(p, "details");
  await p.locator("#in-status").selectOption("revise");
  await p.locator("#in-target").fill("1200");
  await p.locator("#in-pov").fill("Marta");
  await p.locator("#in-loc").fill("The quay");
  await p.locator("#in-sd").fill("1923-04-02");
  await waitFor(async () => { const d = await stored(harbour); return d.synopsis_short === "Where the boats come in." && d.status === "revise" && d.target_words === 1200 && d.pov === "Marta" && d.location === "The quay" && d.story_date === "1923-04-02"; }, "the details to be saved");
  // The editor still saves after the inspector changed the revision: no conflict bar.
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+End`);
  await p.keyboard.type(" More about the quay.");
  await waitFor(async () => (await stored(harbour)).content.includes("More about the quay"), "the text to save after the inspector's save");
  eq(await p.locator("#nb-conflict").count(), 0, "no conflict bar");
  // Typing in the editor never moves focus into the inspector, and a save never steals it.
  await p.keyboard.type(" Still typing.");
  await sleep(1800);
  eq(await p.evaluate(() => document.activeElement.closest(".scriobh-prose") !== null), true, "focus stayed in the editor");
  // A reload keeps the details.
  await open(`/p/${book.slug}/d/${harbour}`);
  await panel(p, "Details");
  eq(await p.locator("#in-syn-s").inputValue(), "Where the boats come in.", "synopsis after reload");
  eq(await p.locator("#ipanel-details #in-syn-s").count(), 0, "and it is in Notes, not in Details");
  // Escape closes it and returns focus to the button that opened it.
  await kit.tab(p, "notes");
  await p.locator("#in-syn-s").focus();
  await p.keyboard.press("Escape");
  eq(await p.evaluate(() => document.activeElement.id), "insp-open", "focus returns to the opener");
  ok(!(await p.locator("#inspector").isVisible()), "the inspector closed");
});

await kit.test("inspector: one refused field does not hold back the others", async () => {
  kit.allowed = [/status of 422/];
  const p = page();
  await open(`/p/${book.slug}/d/${harbour}`);
  await panel(p, "Details");
  await p.locator("#in-target").fill("-5");
  await p.locator("#in-target").blur();
  await waitFor(async () => (await p.locator('[data-err="target_words"]').isVisible()), "the refusal to be shown");
  await p.locator("#in-pov").fill("Anselm");
  await waitFor(async () => (await stored(harbour)).pov === "Anselm", "the next field to save in spite of the refused one");
  await p.locator("#in-target").fill("900");
  await waitFor(async () => (await stored(harbour)).target_words === 900, "the corrected field to save");
  ok(!(await p.locator('[data-err="target_words"]').isVisible()), "the refusal clears");
});

await kit.test("focus dimming and the wiki marks are drawn together", async () => {
  const p = page();
  eq((await api(main, "PUT", "/api/v1/me/prefs", { items: { focus_dim: "true" } })).status, 200, "turn focus dimming on");
  await open(`/p/${book.slug}/d/${doc}`);
  await waitFor(() => p.evaluate(() => !!(window.scriobh.wiki)), "the wiki script", 10000);
  await sleep(600);
  await p.locator(".scriobh-prose").click();
  await waitFor(async () => (await p.locator(".scriobh-prose .is-active").count()) >= 1, "the active paragraph to be marked");
  ok((await p.locator(".wikilink-found, .wikilink-missing").count()) >= 1, "the wiki marks survive focus dimming");
  await api(main, "PUT", "/api/v1/me/prefs", { items: { focus_dim: "false" } });
});

await kit.test("front and back matter come from the add menu and are not numbered", async () => {
  const p = page();
  await p.goto(`${base()}/p/${book.slug}/d/${doc}`);
  await p.waitForSelector(".scriobh-prose");
  await sleep(300);
  await kit.rail(p); // the add button is in the rail's open contents (Instrument I2)
  await p.locator("#add-btn").click();
  const before = p.url();
  await p.getByRole("menuitem", { name: "Add front matter" }).click();
  await p.waitForURL((u) => u.href !== before && /\/d\/doc_/.test(u.pathname));
  await p.waitForSelector(".scriobh-prose");
  await sleep(300);
  await kit.rail(p);
  await p.locator("#add-btn").click();
  const before2 = p.url();
  await p.getByRole("menuitem", { name: "Add back matter" }).click();
  await p.waitForURL((u) => u.href !== before2 && /\/d\/doc_/.test(u.pathname));
  await p.waitForSelector(".scriobh-prose");
  const rows = await p.locator("#tree .tree-row").evaluateAll((l) => l.map((r) => r.dataset.kind + "|" + (r.querySelector(".tree-num") ? r.querySelector(".tree-num").textContent : "")));
  eq(rows[0].split("|")[0], "front_matter", "front matter first: " + rows.join(","));
  eq(rows[rows.length - 1].split("|")[0], "back_matter", "back matter last: " + rows.join(","));
  ok(rows.every((r) => r.split("|")[0].endsWith("matter") ? r.split("|")[1] === "" : true), "matter has no chapter number: " + rows.join(","));
  ok(/back matter/i.test(await p.locator("#doc-meta").innerText()), "the page labels it Back matter: " + (await p.locator("#doc-meta").innerText()));
});

await kit.test("the today figure follows the saves and the wiki list does not reflow the page", async () => {
  const p = page();
  await open(`/p/${book.slug}/d/${doc}`);
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+End`);
  const box = await p.locator(".scriobh-prose").boundingBox();
  await p.keyboard.type(" Twenty brand new words to count toward the day: one two three four five six seven eight nine ten.");
  await waitFor(async () => /Today \d+/.test(await p.locator("#st-today").textContent()), "the today figure, in the count's menu", 12000);
  const after = await p.locator(".scriobh-prose").boundingBox();
  eq(Math.round(after.x), Math.round(box.x), "the page did not move sideways");
});

await kit.test("signing out first saves a detail typed a moment ago", async () => {
  const p = page();
  await open(`/p/${book.slug}/d/${harbour}`);
  await panel(p, "Details");
  await p.locator("#in-pov").fill("Typed just before signing out");
  // No blur, no pause: straight to the account menu.
  await p.getByRole("button", { name: /^Account/ }).click();
  await p.locator("#account").getByRole("button", { name: "Sign out" }).click();
  // Earlier steps left text the server never had in this browser (a held field and a draft), so the page asks before it discards it.
  // The browser's own confirm() is gone (a webview may have none); the question is the page's, and the answer is yes.
  ok((await armOk(p)) >= 1, "the page asked before discarding the text this browser held");
  await p.waitForURL((u) => !/^\/p\//.test(u.pathname), { timeout: 15000 });
  await signIn(p, base());
  eq((await stored(harbour)).pov, "Typed just before signing out", "the field was saved before the session ended");
});

await kit.test("phone: the inspector is a bottom sheet and the Versions panel fits", async () => {
  const ctx = await kit.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true });
  const p = await ctx.newPage();
  kit.watch(p, "phone");
  await p.goto(`${base()}/auth/login`);
  await p.goto(`${base()}/p/${book.slug}/d/${doc}`);
  if (/auth|dev-idp/.test(p.url())) {
    await p.getByRole("button", { name: /Sign in as writer/ }).click();
    await p.waitForURL((u) => !/dev-idp|auth/.test(u.pathname));
    await p.goto(`${base()}/p/${book.slug}/d/${doc}`);
  }
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector)), "the inspector script", 10000);
  await kit.more(p); await p.locator("#account").getByRole("button", { name: "History", exact: true }).tap(); // History in the strip's More (DESIGN.md "The phone")
  const box = await p.locator("#inspector").boundingBox();
  ok(box && box.width >= 380 && box.y > 200, "the inspector is a sheet at the bottom: " + JSON.stringify(box));
  await p.getByRole("button", { name: /^Yesterday/ }).tap();
  const overflow = await p.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth);
  eq(overflow, false, "no sideways scroll");
  // One evaluation: the list may be redrawn by a live refresh between a locator's match and its measure, and a detached button measures 0 x 0.
  const small = await p.evaluate(() => [...document.querySelectorAll("#inspector button")].filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height > 0 && (r.height < 43.5 || r.width < 43.5); }).map((b) => b.textContent.trim().slice(0, 20)));
  ok(small.length === 0, "touch targets under 44 px: " + small.join(", "));
  await p.getByRole("tab", { name: "Details" }).tap();
  const small2 = await p.evaluate(() => [...document.querySelectorAll("#inspector button, #inspector input, #inspector select, #inspector textarea")].filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height > 0 && b.type !== "checkbox" && (r.height < 43.5 || (r.width < 43.5 && b.tagName === "BUTTON")); }).map((b) => (b.id || b.textContent.trim()).slice(0, 20)));
  ok(small2.length === 0, "details: touch targets under 44 px: " + small2.join(", "));
  eq(await p.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth), false, "details: no sideways scroll");
  await ctx.close();
});

// ---- when versions are kept: the header's line, the explainer, Keep a version now ----------------------------
// The clock: a chapter's history is written by a server whose clock is 20 minutes behind, so its newest version is
// 20 minutes old when the real clock's server reads it. Then the window has passed, and a save inside it can be tested.
const cadenceOf = async (id) => (await api(main, "GET", `/api/v1/docs/${id}/revisions?limit=1`)).json.cadence;
const hhmm = (iso) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
const LONG = Array.from({ length: 40 }, (_, i) => `Paragraph ${i + 1} holds a few ordinary words about the harbour and the boats that came in at dawn.`).join("\n\n") + "\n";
let late;
const openVersions = async (p) => {
  await p.goto(`${base()}/p/${book.slug}/d/${late}`);
  await p.waitForSelector(".scriobh-prose");
  await waitFor(() => p.evaluate(() => !!(window.scriobh && window.scriobh.inspector)), "the inspector script", 10000);
  await panel(p, "Versions");
  await p.locator("#ipanel-versions .ver-now").waitFor();
};

await kit.test("cadence: a last version twenty minutes old says the next one comes with your next change", async () => {
  await kit.srv.stop();
  kit.srv = await startServer(kit.bin, kit.dataDir, { SCRIOBH_DEV_CLOCK_OFFSET_SECONDS: "-1200", SCRIOBH_SESSION_HOURS: "400", SCRIOBH_SESSION_IDLE_MINUTES: "100000" });
  const made = await api(main, "POST", `/api/v1/projects/${book.id}/docs`, { title: "Cadence chapter", kind: "chapter", content: "The first text of the chapter." });
  ok(made.json && made.json.item, "the chapter: " + made.status);
  late = made.json.item.id;
  eq((await api(main, "PATCH", `/api/v1/docs/${late}`, { base_revision: (await stored(late)).revision, content: "The second text of the chapter." })).status, 200, "a save, 20 minutes behind");
  await kit.srv.stop();
  kit.srv = await startServer(kit.bin, kit.dataDir, { SCRIOBH_SESSION_HOURS: "400", SCRIOBH_SESSION_IDLE_MINUTES: "100000" });
  const c = await cadenceOf(late);
  ok(c.newest && c.newest.reason === "autosave", "the newest version is an autosave: " + JSON.stringify(c.newest));
  ok(Date.parse(c.next_at) < Date.now(), "the window has passed on the real clock: " + c.next_at);
  const p = page();
  await openVersions(p);
  const t = await p.locator("#ipanel-versions .ver-now").innerText();
  ok(t.includes(`Last version kept ${hhmm(c.newest.kept_at)} (Autosaved)`), "the newest version's time and reason: " + t);
  ok(t.includes("with your next change"), "after the window it says so: " + t);
});

await kit.test("cadence: inside the window it names the next time; a big cut is named as one", async () => {
  const p = page();
  // A longer text keeps the text before it now (the window has passed), so the window is open from this moment.
  eq((await api(main, "PATCH", `/api/v1/docs/${late}`, { base_revision: (await stored(late)).revision, content: LONG })).status, 200, "a longer save");
  const c = await cadenceOf(late);
  ok(c.newest && c.newest.reason === "autosave" && Date.parse(c.next_at) > Date.now(), "the window is open: " + JSON.stringify(c.newest) + " next " + c.next_at);
  await openVersions(p);
  let t = await p.locator("#ipanel-versions .ver-now").innerText();
  ok(t.includes(`Last version kept ${hhmm(c.newest.kept_at)} (Autosaved)`), "the newest version: " + t);
  ok(t.includes(`The next automatic version is kept with your first change after ${hhmm(c.next_at)}.`), "the next one is named: " + t);
  // A cut of more than 200 words keeps the long text before it, labelled.
  eq((await api(main, "PATCH", `/api/v1/docs/${late}`, { base_revision: (await stored(late)).revision, content: "A short line.\n" })).status, 200, "a big cut");
  eq((await cadenceOf(late)).newest.reason, "cut", "the big cut is the newest version");
  await openVersions(p);
  t = await p.locator("#ipanel-versions .ver-now").innerText();
  ok(t.includes("(Before a large cut)"), "after a big cut: " + t);
});

await kit.test("cadence: Keep a version now adds one at the top, by mouse and by keyboard", async () => {
  const p = page();
  await openVersions(p);
  const count = async () => (await api(main, "GET", `/api/v1/docs/${late}/revisions?limit=200`)).json.items.length;
  const before = await count();
  await p.getByRole("button", { name: "Keep a version now" }).click();
  await waitFor(async () => (await count()) === before + 1, "a version kept by the button", 10000);
  await waitFor(async () => (await p.locator("#ipanel-versions .ver-item").first().locator(".ver-reason").innerText()) === "Kept by hand", "the new version at the top of the list", 10000);
  // By keyboard: focus the name box and press Enter with nothing typed.
  await p.getByLabel("Name for this version (optional)").focus();
  await p.keyboard.press("Enter");
  await waitFor(async () => (await count()) === before + 2, "a version kept from the keyboard", 10000);
});

await kit.test("cadence: the explainer opens and shows the server's numbers", async () => {
  const p = page();
  await openVersions(p);
  const c = await cadenceOf(late);
  await p.getByText("How versions work", { exact: true }).click();
  ok(await p.locator("#ipanel-versions details.ver-how").evaluate((d) => d.open), "the explainer opens");
  const how = await p.locator("#ipanel-versions details.ver-how").innerText();
  ok(how.includes(`each ${c.autosave_interval_seconds / 60} minutes`), "the interval: " + how);
  ok(how.includes(`more than ${c.cut_words} words, or more than one in ${c.cut_one_in} of the chapter's words`), "the cut rule: " + how);
  ok(how.includes(`from the last ${c.policy.autosave_days} days`), "the pruning window: " + how);
  ok(how.includes("never deletes anything"), "restoring never deletes: " + how);
});

await kit.test("cadence: nothing on the page moves while typing with the panel open", async () => {
  const p = page();
  await openVersions(p);
  const prose = () => p.evaluate(() => { const r = document.querySelector(".scriobh-prose").getBoundingClientRect(); return [Math.round(r.x), Math.round(r.y), Math.round(r.width)]; });
  await p.locator(".scriobh-prose").click();
  await p.keyboard.press(`${MOD}+End`);
  const before = await prose();
  await p.keyboard.type(" Typed while the panel is open.");
  await waitFor(async () => (await stored(late)).content.includes("Typed while the panel"), "the typing to be saved", 10000);
  await kit.sleep(800);
  eq(JSON.stringify(await prose()), JSON.stringify(before), "the text stayed where it was while typing and saving");
});

await kit.finish("e2e-write2");
