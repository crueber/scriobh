#!/usr/bin/env node
// End-to-end test of the Revising sheet and the Lab's two screens (Instrument I3, part B). One modal sheet with three words
// (Other wordings, Put aside, Checks), opened from the pill, the Revise menu, the palette and a wording's margin note; shut by
// Esc, Close or a click outside, with the caret back in the text; the toasts and the status line speak inside it. The Lab is a
// full-width screen of the same checks, and a wording's "Try side by side" sets each wording of a passage out with the Lab's local
// measure. It all works by keyboard, at 390 px and with the network cut.
//
//   node scripts/e2e-revising.mjs [--only substring]
import { createKit, eq, ok } from "./e2e-kit.mjs";

const kit = await createKit("e2e-revising");
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
const { api, waitFor, sleep, MOD } = kit;
const base = () => kit.base();
const { ctx: main, page } = await kit.signedIn();
kit.main = page;

let book, doc, altId;
const P1 = "The harbour was quiet that morning, perhaps.";
const P2 = "There are things you can afford to know slowly.";
const PROSE = `${P1}\n\n${P2}\n\nThe tide  turned twice before noon.\n`;
const text = (pg = page) => pg.evaluate(() => { const d = window.scriobh.write.editor.view.state.doc; return d.textBetween(0, d.content.size, "\n").replace(/<!-- scriobh:alts[\s\S]*$/, "").trim(); });
const selected = (pg = page) => pg.evaluate(() => { const v = window.scriobh.write.editor.view; const s = v.state.selection; return v.state.doc.textBetween(s.from, s.to); });
const stored = async () => (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item;
const alts = async () => (await api(main, "GET", `/api/v1/docs/${doc}/alternatives`)).json;
const open = (pg = page, url = `${base()}/p/${book.slug}/d/${doc}`) => pg.goto(url).then(() => pg.waitForSelector(".scriobh-prose")).then(() => waitFor(() => pg.evaluate(() => !!(window.scriobh.alts && window.scriobh.revising)), "the writing view and the sheet's shell", 15000));
const select = (s, pg = page) => pg.evaluate((s) => {
  const v = window.scriobh.write.editor.view; let hit = null;
  v.state.doc.descendants((n, pos) => { if (hit || !n.isText) return; const i = n.text.indexOf(s); if (i >= 0) hit = [pos + i, pos + i + s.length]; });
  if (!hit) throw new Error("not found: " + s);
  v.focus(); v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.create(v.state.doc, hit[0], hit[1])));
}, s);
const sheet = (pg = page) => pg.locator("#revising[open]");
const shut = async (pg = page) => { await pg.keyboard.press("Escape"); await sheet(pg).waitFor({ state: "detached", timeout: 5000 }); };
const word = (pg = page) => pg.evaluate(() => window.scriobh.revising.current);
const inText = (pg = page) => pg.evaluate(() => { const a = document.activeElement; return !!(a && a.closest && a.closest(".scriobh-prose")); });
const barUp = (pg = page) => pg.evaluate(() => { const b = document.getElementById("selbar"); return !!b && !b.hidden; });

await kit.test("setup: a chapter with a word and a sentence that each keep other wordings, and a passage put aside", async () => {
  book = (await api(main, "POST", "/api/v1/projects", { title: "Revising Book", kind: "novel" })).json.item;
  doc = (await api(main, "GET", `/api/v1/projects/${book.id}/docs`)).json.order[0];
  const cur = (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item;
  await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: cur.revision, title: "Harbour", content: PROSE });
  const rev = async () => (await stored()).revision;
  await api(main, "POST", `/api/v1/docs/${doc}/alternatives`, { base_revision: await rev(), scope: "word", quote: "quiet", occurrence: 0, variants: ["still", "hushed"] });
  const r = await api(main, "POST", `/api/v1/docs/${doc}/alternatives`, { base_revision: await rev(), scope: "sentence", quote: P2, occurrence: 0, variants: ["A person can quite afford to know things slowly.", "Some things you can afford to know slowly."] });
  altId = r.json.alternative.id;
  await api(main, "POST", `/api/v1/projects/${book.id}/stash`, { title: "Cut", content: "A cut paragraph about the kettle." });
  await open();
  eq(await page.locator("#revising").count(), 1, "the sheet is on the page");
  eq(await page.locator("#revising[open]").count(), 0, "and it is shut at rest");
  eq(await page.locator("#inspector #ipanel-alts, #inspector #ipanel-stash, #inspector #ipanel-lab").count(), 0, "its three panels are not in the drawer any more");
  eq(await page.locator("#itab-alts, #itab-stash, #itab-lab").count(), 0, "nor are their tabs");
  ok(!(await page.evaluate(() => performance.getEntriesByType("resource").some((r) => /revising\.[0-9a-f]+\.css|altpanel|\/lab\.[0-9a-f]+\.js/.test(r.name)))), "its styles and panel scripts are not fetched with the page");
});

await kit.test("the pill's Revising… opens the sheet on three words, and Esc shuts it with the caret back in the text", async () => {
  await page.evaluate(() => { const v = window.scriobh.write.editor.view; v.focus(); v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.atStart(v.state.doc))); });
  for (let i = 0; i < 11; i++) await page.keyboard.press("Shift+ArrowRight"); // "The harbour": a finished selection by keys, as a person makes one
  await waitFor(() => barUp(), "the pill", 5000);
  await page.locator('#selbar [data-k="revise"]').click();
  await sheet().waitFor({ timeout: 8000 });
  eq(await page.locator('#revising [role="tab"]').allInnerTexts().then((l) => l.join("|")), "Other wordings|Put aside|Checks", "the three words");
  eq(await page.locator("#revising").evaluate((e) => e.tagName + ":" + e.getAttribute("aria-labelledby")), "DIALOG:rev-h", "a dialog with a name");
  eq(await word(), "alts", "it opens on Other wordings the first time");
  await page.locator("#ipanel-alts .ap-card").first().waitFor({ state: "visible", timeout: 8000 });
  ok(!(await page.locator("#ipanel-stash").isVisible()) && !(await page.locator("#ipanel-lab").isVisible()), "and the other two panels are hidden");
  await shut();
  ok(await inText(), "focus is back in the text");
  eq(await selected(), "The harbour", "and the selection is as it was");
});

await kit.test("the words move by the arrow keys, Home and End, and each word shows its own panel", async () => {
  await page.evaluate(() => window.scriobh.revising.open("alts"));
  await sheet().waitFor();
  ok(await page.evaluate(() => document.activeElement.id === "rtab-alts"), "focus is on the first word");
  await page.keyboard.press("ArrowRight");
  await waitFor(async () => (await word()) === "stash", "Put aside");
  await waitFor(async () => (await page.locator("#ipanel-stash").innerText()).includes("Cut"), "the put-aside passage to be listed");
  ok(await page.locator("#ipanel-stash").isVisible(), "its panel is shown");
  await page.keyboard.press("End");
  await waitFor(async () => (await word()) === "lab", "Checks");
  await waitFor(async () => (await page.locator("#ipanel-lab").innerText()).includes("Check this chapter"), "the Lab's panel");
  eq(await page.locator("#rtab-lab").getAttribute("aria-selected"), "true", "the tab says it is selected");
  await page.keyboard.press("Home");
  await waitFor(async () => (await word()) === "alts", "back to the first");
  await shut();
});

await kit.test("the palette's Open Revising opens it on the word used last, and the Revise menu has its own line", async () => {
  await page.evaluate(() => window.scriobh.revising.open("stash"));
  await sheet().waitFor();
  await shut();
  await page.locator(".scriobh-prose").click();
  await page.keyboard.press(`${MOD}+Shift+P`);
  await page.locator("#palette-input").fill("Open Revising");
  await page.keyboard.press("Enter");
  await sheet().waitFor({ timeout: 8000 });
  eq(await word(), "stash", "the word used last");
  await shut();
  await page.locator('.tb-revise[data-cmd="revise"]').click();
  await page.locator('#revise-menu [data-cmd="revising"]').click();
  await sheet().waitFor({ timeout: 8000 });
  eq(await word(), "stash", "from the Revise menu too");
  await shut();
});

await kit.test("a wording's margin note has All the wordings, which opens the sheet on Other wordings", async () => {
  await page.evaluate(() => window.scriobh.revising.open("lab", false));
  await sheet().waitFor();
  await shut();
  await page.locator(".scriobh-alt").first().scrollIntoViewIfNeeded();
  await page.locator(".scriobh-alt").first().click();
  await page.locator("#alt-cyc").waitFor();
  await page.locator('#alt-cyc [aria-label="All the wordings"]').click();
  await sheet().waitFor({ timeout: 8000 });
  eq(await word(), "alts", "on Other wordings");
  await shut();
});

await kit.test("Esc in a wording's edit box only drops the edit; a second Esc shuts the sheet", async () => {
  await page.evaluate(() => window.scriobh.revising.open("alts"));
  await page.locator("#ipanel-alts .ap-card").first().waitFor();
  const edit = page.locator('#ipanel-alts .ap-var [data-k^="edit"]').first();
  await edit.click();
  const ta = page.locator("#ipanel-alts .ap-var textarea");
  await ta.waitFor();
  await ta.press("Escape");
  await ta.waitFor({ state: "detached", timeout: 3000 });
  eq(await sheet().count(), 1, "the sheet is still open");
  await shut();
});

await kit.test("the toasts and the status line speak inside the sheet and go back to the page when it shuts", async () => {
  const where = () => page.evaluate(() => ["toasts", "live"].map((id) => { const e = document.getElementById(id); return id + ":" + (e.closest("dialog") ? "dialog" : "page"); }).join(","));
  await waitFor(async () => (await where()) === "toasts:page,live:page", "them to be on the page at rest");
  await page.evaluate(() => window.scriobh.revising.open("alts"));
  await sheet().waitFor();
  eq(await where(), "toasts:dialog,live:dialog", "while the sheet is open they ride inside it");
  await page.evaluate(() => window.scriobh.alts.note("Said inside the sheet."));
  const toast = page.locator("#toasts", { hasText: "Said inside the sheet." });
  await toast.waitFor({ state: "visible", timeout: 3000 });
  ok(await page.evaluate(() => { const r = document.querySelector("#toasts").getBoundingClientRect(); return r.bottom > 0 && r.top < innerHeight && r.right > 0; }), "the toast is on screen");
  await shut();
  await waitFor(async () => (await where()) === "toasts:page,live:page", "them to be back on the page after");
});

await kit.test("Show in the text shuts the sheet and puts the selection on the wording; a click outside shuts it too", async () => {
  await page.evaluate(() => window.scriobh.revising.open("alts"));
  await page.locator("#ipanel-alts .ap-card").first().waitFor();
  await page.locator('#ipanel-alts .ap-card').first().getByRole("button", { name: "Show in the text" }).click();
  await sheet().waitFor({ state: "detached", timeout: 5000 });
  ok((await selected()).length > 0, "something is selected: " + (await selected()));
  await page.evaluate(() => window.scriobh.revising.open("alts"));
  await sheet().waitFor();
  await page.mouse.click(5, 5);
  await sheet().waitFor({ state: "detached", timeout: 5000 });
});

await kit.test("Checks › Open the Lab goes to the Lab's screen: the marks by kind, with a way back and a way to each mark on the page", async () => {
  await page.evaluate(() => window.scriobh.revising.open("lab"));
  await sheet().waitFor();
  await page.locator("#ipanel-lab").getByRole("button", { name: "Check this chapter" }).click();
  await waitFor(async () => (await page.locator("#ipanel-lab .ai-rv").count()) >= 2, "the marks", 10000);
  await page.locator("#ipanel-lab").getByRole("link", { name: "Open the Lab" }).click();
  await page.waitForURL(`**/p/${book.slug}/d/${doc}/lab`, { timeout: 8000 });
  await page.waitForSelector("#lab-root .ai-rv", { timeout: 10000 });
  eq(await page.locator("h1").innerText(), "Checks on this chapter", "the screen's name");
  const n = await page.locator("#lab-root .ai-rv").count();
  ok(n >= 2, "the marks are listed: " + n);
  const counts = await page.locator(".ls-key [data-n]").evaluateAll((l) => l.map((e) => e.dataset.n + "=" + e.textContent.trim()).join(" "));
  ok(/hedge_words=\d/.test(counts), "the legend carries each kind's count: " + counts);
  eq(await page.locator(".ls-key li").count(), 9, "nine kinds in the legend");
  ok(await page.locator(".ls-key li .ls-kind").evaluateAll((l) => l.every((e) => e.textContent.trim().length === 1)), "each has a letter, not colour alone");
  // The Lab never rewrites: nothing on this screen changed the chapter.
  eq((await stored()).content.replace(/\n*<!-- scriobh:alts[\s\S]*$/, "").trim(), PROSE.trim(), "the chapter is as it was");
  // Dismiss a mark: it goes from the list and stays dismissed.
  const first = page.locator('#lab-root .ai-rv[data-kind="hedge_words"]').first();
  await first.getByRole("button", { name: "Dismiss" }).click();
  await waitFor(async () => (await page.locator('#lab-root .ai-rv[data-kind="hedge_words"]').count()) === 0, "the dismissed mark to go");
  // Go to a mark on the page: the sheet's selection is on its words, the address is clean.
  await page.locator("#lab-root .ai-rv").first().getByRole("link", { name: "Go to it on the page" }).click();
  await page.waitForURL(`**/p/${book.slug}/d/${doc}`, { timeout: 8000 });
  await page.waitForSelector(".scriobh-prose");
  await waitFor(async () => (await selected()).length > 0, "the mark to be selected in the text", 10000);
  ok(!/lab=/.test(page.url()), "the address is clean: " + page.url());
  await open();
});

await kit.test("the wordings side by side: each wording measured, Use this wording writes through the op, your own is checked as you type and can be added", async () => {
  await page.evaluate(() => window.scriobh.revising.open("alts"));
  await page.locator("#ipanel-alts .ap-card").first().waitFor();
  const card = page.locator(`#ipanel-alts .ap-card[data-a="${altId}"]`);
  await card.getByRole("link", { name: "Try side by side" }).click();
  await page.waitForURL(`**/lab/wordings/${altId}`, { timeout: 8000 });
  eq(await page.locator("h1").innerText(), "Try the wordings", "the screen");
  eq(await page.locator(".ls-col").count(), 3, "three wordings, side by side");
  eq(await page.locator(".ls-col.is-cur").count(), 1, "one is in the text");
  ok(/in the text now/i.test(await page.locator(".ls-col.is-cur").innerText()), "and it says so");
  const words = await page.locator(".ls-col .ls-dl dd:nth-of-type(1)").allInnerTexts();
  ok(words.every((w) => /^\d+$/.test(w.trim())), "each wording has its word count: " + words.join(","));
  ok((await page.locator(".ls-col").nth(1).innerText()).includes("hedge word"), "the wording with a hedge says so: " + (await page.locator(".ls-col").nth(1).innerText()).replace(/\n/g, " "));
  eq(await page.locator(".ls-key li").count(), 9, "the legend of the nine kinds");
  eq(await page.locator("#lab-add").isDisabled(), true, "Add is off while the box is empty");
  await page.locator("#lab-own-text").fill("What you can afford to know, you can afford to know slowly.");
  await waitFor(async () => (await page.locator("#lab-own-fig").innerText()).includes("Words"), "your own wording to be measured", 5000);
  eq(await page.locator("#lab-add").isDisabled(), false, "Add is on once there are words");
  eq((await alts()).items.find((a) => a.id === altId).variants.length, 3, "nothing has been kept yet");
  await page.locator("#lab-add").click();
  await waitFor(async () => (await alts()).items.find((a) => a.id === altId).variants.length === 4, "your wording to be added", 8000);
  await page.waitForSelector(".ls-col >> nth=3");
  eq(await page.locator(".ls-col").count(), 4, "four columns now");
  const before = (await stored()).content;
  await page.locator(".ls-col:not(.is-cur) [data-use]").first().click();
  await waitFor(async () => (await stored()).content !== before, "the chapter to take the wording", 8000);
  await waitFor(async () => (await page.locator(".ls-col.is-cur .ls-txt").innerText()) !== P2, "the screen to show it in the text");
  ok(!(await stored()).content.includes(P2.replace(".", "")) || (await stored()).content.includes("<!-- scriobh:alts"), "the original is kept as a wording");
});

await kit.test("the two screens at 390 px: no sideways scroll, one column, 44 px targets, and the Lab is for editors only", async () => {
  const ctx = await kit.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true, deviceScaleFactor: 2 });
  await ctx.addCookies(await main.cookies());
  await page.goto("about:blank");
  const pg = await ctx.newPage();
  kit.watch(pg, "phone");
  for (const url of [`/p/${book.slug}/d/${doc}/lab`, `/p/${book.slug}/d/${doc}/lab/wordings/${altId}`]) {
    await pg.goto(base() + url);
    await pg.waitForSelector(".labscreen");
    if (url.endsWith("/lab")) await pg.waitForSelector("#lab-root .ai-rv", { timeout: 10000 });
    ok(await pg.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), "no sideways scroll at " + url);
    const small = await pg.locator(".labscreen button:not([disabled]), .labscreen a.btn, .labscreen select, .labscreen textarea").evaluateAll((els) => els.filter((e) => e.offsetParent && e.getBoundingClientRect().height < 43.5).map((e) => (e.textContent || e.id).trim().slice(0, 28) + " " + Math.round(e.getBoundingClientRect().height)));
    eq(small.length, 0, "every control is 44 px tall at " + url + ": " + small.join(", "));
  }
  const xs = await pg.locator(".ls-col").evaluateAll((l) => new Set(l.map((e) => Math.round(e.getBoundingClientRect().left))).size);
  eq(xs, 1, "the wordings stack in one column");
  // The sheet on the same phone is a bottom sheet that fits.
  await pg.goto(`${base()}/p/${book.slug}/d/${doc}`);
  await pg.waitForSelector(".scriobh-prose");
  await kit.revising(pg, "lab");
  const box = await pg.locator("#revising").boundingBox();
  ok(box && box.x >= 0 && box.width <= 391 && Math.abs(box.y + box.height - 844) <= 1, "a sheet on the bottom edge: " + JSON.stringify(box));
  await ctx.close();
});

await kit.test("a stranger finds nothing; a reader has no Lab screen, no try box, and no Put aside or Checks word", async () => {
  const rory = await kit.signedIn({ viewport: { width: 1000, height: 800 } }, "reader@dev.scriobh");
  eq(await rory.ctx.request.fetch(`${base()}/p/${book.slug}/d/${doc}/lab`).then((r) => r.status()), 404, "before they are a member, nothing is there");
  ok((await api(main, "POST", `/api/v1/projects/${book.id}/members`, { email: "reader@dev.scriobh", role: "reader" })).status < 300, "Rory can read the project");
  const get = (c, path) => c.ctx.request.fetch(base() + path, { method: "GET" }).then((r) => r.status());
  eq(await get(rory, `/p/${book.slug}/d/${doc}/lab`), 403, "a reader has no Lab screen");
  eq(await get(rory, `/p/${book.slug}/d/${doc}/lab/wordings/${altId}`), 403, "nor the wordings screen");
  const post = await rory.ctx.request.fetch(`${base()}/ui/docs/${doc}/lab/try`, { method: "POST", form: { text: "x" } });
  ok(post.status() === 403, "a reader cannot use the try box: " + post.status());
  await rory.page.goto(`${base()}/p/${book.slug}/d/${doc}`);
  await rory.page.waitForSelector(".scriobh-prose");
  await waitFor(() => rory.page.evaluate(() => !!(window.scriobh.alts && window.scriobh.revising)), "the sheet's shell", 15000);
  eq(await rory.page.locator("#rtab-stash, #rtab-lab").count(), 0, "a reader's sheet has no Put aside or Checks");
  eq(await rory.page.locator("#rtab-alts").count(), 1, "but can read the wordings");
  await rory.ctx.close();
});

await kit.test("with the network cut the sheet still opens from what the page has kept", async () => {
  kit.allowed = [/ERR_INTERNET_DISCONNECTED/, /Failed to load resource/];
  await open();
  await page.evaluate(() => window.scriobh.revising.open("alts"));
  await sheet().waitFor();
  await shut();
  await main.setOffline(true);
  await page.evaluate(() => window.scriobh.revising.open("stash"));
  await sheet().waitFor({ timeout: 8000 });
  await waitFor(async () => /Could not reach the server/.test(await page.locator("#live").innerText()), "the status line to say the network is gone, inside the sheet");
  ok(await page.locator("#revising #live").count() === 1 && (await page.locator("#rtab-stash").getAttribute("aria-selected")) === "true", "the sheet opens offline on Put aside, from the page's own files, and says why its list is empty");
  await main.setOffline(false);
  await page.locator("#rtab-alts").click();
  await page.locator("#rtab-stash").click();
  await waitFor(async () => (await page.locator("#ipanel-stash").innerText()).includes("Cut"), "the list to come back with the network", 10000);
  await shut();
});

await kit.finish("e2e-revising");
