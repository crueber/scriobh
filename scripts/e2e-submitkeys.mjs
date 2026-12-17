#!/usr/bin/env node
// The submit key of a text box, with Command (a Mac) and with Control: the comment, reply and edit boxes of the writing page's Comments
// tab and of the reading view. Every box takes both, so a person on a Mac is not told "Ctrl+Enter" and left without the key.
//
//   node scripts/e2e-submitkeys.mjs [--only substring]
//   E2E_ENGINE=webkit node scripts/e2e-submitkeys.mjs     (WebKit, the engine of Safari and of the macOS app's window)
import { createKit, eq, ok } from "./e2e-kit.mjs";

const kit = await createKit("e2e-submitkeys");
kit.deadline(8 * 60 * 1000);
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
const { api, waitFor, sleep } = kit;
const base = () => kit.base();
const KEYS = ["Meta+Enter", "Control+Enter"];
const wren = await kit.signedIn({}, "writer@dev.scriobh");
const ada = await kit.signedIn({}, "admin@dev.scriobh");
const pg = wren.page;
kit.main = pg;

const TARGET = "The tide ran on; the tide turned, and the lamps were lit along the quay for the night.";
const BODY = `Opening line of the chapter.\n\n${TARGET}\n\nThe last paragraph says goodbye.\n`;
const made = await api(wren.ctx, "POST", "/api/v1/projects", { title: "Submit Keys", kind: "novel" });
ok(made.json && made.json.item, `project: ${made.status}`);
const P = made.json.item, cbase = `/api/v1/projects/${P.id}/comments`;
const doc = (await api(wren.ctx, "GET", `/api/v1/projects/${P.id}/docs`)).json.order[0];
const seed = await api(wren.ctx, "PATCH", `/api/v1/docs/${doc}`, { base_revision: 1, title: "Chapter One", content: BODY });
ok(seed.status === 200, `seed: ${seed.status}`);
const mem = await api(wren.ctx, "POST", `/api/v1/projects/${P.id}/members`, { email: "admin@dev.scriobh", role: "editor" });
ok(mem.status < 300, `add editor: ${mem.status}`);
const threads = async () => (await api(wren.ctx, "GET", `${cbase}?document_id=${doc}&plain=true&status=all&limit=100`)).json.items;
const withBody = async (text) => (await threads()).find((t) => t.body === text || (t.replies || []).some((r) => r.body === text));

const openWrite = async (page) => {
  await page.goto(`${base()}/p/${P.slug}/d/${doc}`);
  await page.waitForSelector(".scriobh-prose");
  await waitFor(() => page.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.alts && window.scriobh.inspector && window.scriobh.chords && window.scriobh.chords.KeyM)), "the page's scripts", 12000);
  await sleep(250);
};
const at = (page, needle, delta = 0) => page.evaluate(([n, d]) => {
  let p = -1;
  window.scriobh.write.editor.view.state.doc.descendants((node, pos) => { if (p < 0 && node.isText && node.text.indexOf(n) >= 0) p = pos + node.text.indexOf(n) + d; });
  if (p < 0) throw new Error("no such text: " + n);
  return p;
}, [needle, delta]);
// The page has finished with a submission when the card is drawn and focus is back in the text (it is put back after the post is answered).
const done = (page, text) => waitFor(() => page.evaluate((t) => [...document.querySelectorAll(".rv-card")].some((c) => c.textContent.includes(t)) && window.scriobh.write.editor.view.dom.contains(document.activeElement), text), `the card "${text}" and focus back in the text`);
const select = (page, from, to) => page.evaluate(([f, t]) => { const ed = window.scriobh.write.editor; ed.alts.select(f, t); ed.view.focus(); }, [from, to]);

for (const key of KEYS) {
  await kit.test(`the writing page's Comments tab: ${key} adds a comment on the chapter, on selected words, and a reply, and saves an edit`, async () => {
    const tag = key.split("+")[0];
    await openWrite(pg);
    await kit.tab(pg, "comments");
    // on the chapter
    await pg.locator("#cw-chap").click();
    await pg.keyboard.type(`${tag} chapter note`);
    await pg.keyboard.press(key);
    await waitFor(async () => !!(await withBody(`${tag} chapter note`)), `${key} added the chapter comment`);
    await done(pg, `${tag} chapter note`);
    // on selected words
    const from = await at(pg, "lamps were lit"), to = from + "lamps were lit".length;
    await select(pg, from, to);
    await pg.keyboard.press("Alt+Shift+KeyM");
    await waitFor(() => pg.locator("#cw-sel").count().then((n) => n > 0), "the composer for the selected words");
    await pg.keyboard.type(`${tag} words note`);
    await pg.keyboard.press(key);
    await waitFor(async () => !!(await withBody(`${tag} words note`)), `${key} added the comment on the words`);
    // a reply
    const card = pg.locator(".rv-card", { hasText: `${tag} chapter note` }).first();
    await card.getByRole("button", { name: "Reply" }).click();
    const ta = pg.locator('textarea[id^="rv-r-"]');
    await ta.waitFor({ timeout: 5000 });
    await ta.fill(`${tag} reply`);
    await pg.keyboard.press(key);
    await waitFor(async () => !!(await withBody(`${tag} reply`)), `${key} sent the reply`);
    // an edit of the comment
    const card2 = pg.locator(".rv-card", { hasText: `${tag} chapter note` }).first();
    await card2.getByRole("button", { name: "Edit" }).first().click();
    const ed = pg.locator('textarea[id^="cw-e-"]');
    await ed.waitFor({ timeout: 5000 });
    await ed.fill(`${tag} chapter note, edited`);
    await pg.keyboard.press(key);
    await waitFor(async () => !!(await withBody(`${tag} chapter note, edited`)), `${key} saved the edit`);
  });
}

const readURL = () => `${base()}/p/${P.slug}/read/${doc}`;
const pick = (page, needle) => page.evaluate((needle) => {
  for (const b of document.querySelectorAll(".r-prose p")) {
    const txt = b.textContent, i = txt.indexOf(needle);
    if (i < 0) continue;
    const tw = document.createTreeWalker(b, NodeFilter.SHOW_TEXT);
    let n, pos = 0, r = document.createRange(), started = false;
    while ((n = tw.nextNode())) {
      const len = n.nodeValue.length;
      if (!started && i < pos + len) { r.setStart(n, i - pos); started = true; }
      if (started && i + needle.length <= pos + len) { r.setEnd(n, i + needle.length - pos); break; }
      pos += len;
    }
    const sel = getSelection(); sel.removeAllRanges(); sel.addRange(r);
    return true;
  }
  return false;
}, needle);
for (const key of KEYS) {
  await kit.test(`the reading view: ${key} adds a comment and a reply`, async () => {
    const tag = "R" + key.split("+")[0];
    const page = ada.page; kit.main = page;
    await page.goto(readURL(), { waitUntil: "load" });
    await page.waitForSelector("#rv-margin");
    ok(await pick(page, "the lamps were lit"), "found the words");
    await page.keyboard.press("c");
    await page.waitForSelector("#rv-new");
    await page.keyboard.type(`${tag} comment`);
    await page.keyboard.press(key);
    await waitFor(async () => !!(await withBody(`${tag} comment`)), `${key} added the comment in the reading view`);
    const card = page.locator(".rv-card", { hasText: `${tag} comment` }).first();
    await card.getByRole("button", { name: "Reply" }).click();
    const ta = page.locator('textarea[id^="rv-r-"]');
    await ta.waitFor({ timeout: 5000 });
    await ta.fill(`${tag} reply`);
    await page.keyboard.press(key);
    await waitFor(async () => !!(await withBody(`${tag} reply`)), `${key} sent the reply in the reading view`);
  });
}

// The outline's and the corkboard's editors: a synopsis, saved by the key.
const synopsis = async (id) => (await api(wren.ctx, "GET", `/api/v1/docs/${id}`)).json.item.synopsis_short;
for (const key of KEYS) {
  const tag = key.split("+")[0];
  await kit.test(`the outline: ${key} saves a synopsis`, async () => {
    kit.main = pg;
    await pg.goto(`${base()}/p/${P.slug}/outline`);
    await pg.waitForSelector(".orow");
    await pg.locator(`#o-${doc} .orow-syn`).click();
    await pg.getByRole("button", { name: "Edit Chapter One" }).click();
    await pg.getByLabel("Synopsis").fill(`${tag} outline synopsis`);
    await pg.keyboard.press(key);
    await waitFor(async () => (await synopsis(doc)) === `${tag} outline synopsis`, `${key} saved the outline synopsis`);
  });
  await kit.test(`the corkboard: ${key} saves a synopsis`, async () => {
    kit.main = pg;
    await pg.goto(`${base()}/p/${P.slug}/cards`);
    await pg.waitForSelector(".ccard");
    await pg.locator(`#c-${doc} .ccard-syn, .ccard[data-id="${doc}"] .ccard-syn`).first().click();
    await pg.getByRole("button", { name: "Edit the synopsis of Chapter One" }).click();
    const t = pg.getByRole("textbox", { name: "Synopsis of Chapter One" });
    await t.fill(`${tag} card synopsis`);
    await pg.keyboard.press(key);
    await waitFor(async () => (await synopsis(doc)) === `${tag} card synopsis`, `${key} saved the card synopsis`);
  });
}

// The Notes tab's Canon notes (a new note, a note's own page in the tab) and the Revising sheet's Put aside item: boxes with a Save button
// that take the same key.
const notes = async () => (await api(wren.ctx, "GET", `/api/v1/projects/${P.id}/research`)).json.items;
const stash = async () => (await api(wren.ctx, "GET", `/api/v1/projects/${P.id}/stash`)).json.items;
for (const key of KEYS) {
  const tag = key.split("+")[0];
  await kit.test(`the Notes tab: ${key} makes a note and saves it again`, async () => {
    kit.main = pg;
    await openWrite(pg);
    await kit.tab(pg, "notes");
    await pg.locator("#lk-nnew").click();
    await pg.locator("#lkn-title").fill(`${tag} note`);
    await pg.locator("#lkn-body").fill(`${tag} first words`);
    await pg.keyboard.press(key);
    await waitFor(async () => (await notes()).some((n) => n.title === `${tag} note`), `${key} made the note`);
    await pg.locator("#lk-nform .lk-savebar button", { hasText: "Save the note" }).waitFor();
    await pg.locator("#lkn-body").fill(`${tag} second words`);
    await pg.keyboard.press(key);
    const id = (await notes()).find((n) => n.title === `${tag} note`).id;
    await waitFor(async () => (await api(wren.ctx, "GET", `/api/v1/projects/${P.id}/research/${id}`)).json.item.body === `${tag} second words`, `${key} saved the note`);
  });
  await kit.test(`the Put aside item: ${key} saves an edit`, async () => {
    kit.main = pg;
    const made = await api(wren.ctx, "POST", `/api/v1/projects/${P.id}/stash`, { title: `${tag} cut`, content: "A cut paragraph." });
    ok(made.status === 201, `stash: ${made.status}`);
    await openWrite(pg);
    await kit.revising(pg, "stash");
    const card = pg.locator("#ipanel-stash .ap-card", { hasText: `${tag} cut` }).first();
    await card.getByRole("button", { name: `Edit ${tag} cut` }).click();
    const ta = pg.locator('#ipanel-stash textarea[aria-label="Text, in Markdown"]');
    await ta.fill(`${tag} cut, edited`);
    await pg.keyboard.press(key);
    await waitFor(async () => (await stash()).some((i) => i.title === `${tag} cut` && i.content === `${tag} cut, edited`), `${key} saved the item`);
  });
}

// What is not a send: Alt held as well, and the Enter that ends an input method's composition (WebKit sends it with isComposing off and keyCode 229).
await kit.test("Alt+Command+Enter and an input method's Enter send nothing; the next Command+Enter does", async () => {
  const page = ada.page; kit.main = page;
  await page.goto(readURL(), { waitUntil: "load" });
  await page.waitForSelector("#rv-margin");
  ok(await pick(page, "Opening line of the chapter"), "found the words");
  await page.keyboard.press("c");
  await page.waitForSelector("#rv-new");
  await page.keyboard.type("NOSEND comment");
  await page.keyboard.press("Alt+Meta+Enter");
  await page.locator("#rv-new").evaluate((t) => t.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", metaKey: true, keyCode: 229, bubbles: true, cancelable: true })));
  await page.locator("#rv-new").evaluate((t) => t.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", metaKey: true, isComposing: true, bubbles: true, cancelable: true })));
  await sleep(600);
  ok(!(await withBody("NOSEND comment")), "nothing was sent");
  eq(await page.locator("#rv-new").inputValue(), "NOSEND comment", "the words are still in the box");
  await page.keyboard.press("Meta+Enter");
  await waitFor(async () => !!(await withBody("NOSEND comment")), "the plain Command+Enter sent it");
});

await kit.finish("e2e-submitkeys");
