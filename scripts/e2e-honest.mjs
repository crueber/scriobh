#!/usr/bin/env node
// The writing view tells one story about a chapter's words (the header, the status bar in the page and in Source, the server);
// a run of clicks on the wordings cycler leaves one version in History, not one per click; and the Synopsis box shows every
// line it holds, at 1280 px, at 125% zoom (1024 px wide) and at 390 px.
//
//   node scripts/e2e-honest.mjs [--only substring]
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { seedDemo } from "./readme-seed.mjs";

const kit = await createKit("e2e-honest");
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
const { api, waitFor, sleep } = kit;
const { ctx: main, page } = await kit.signedIn();
kit.main = page;

let book, ids, doc;
const stored = async () => (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item;
const num = (s) => parseInt(String(s).replace(/[^\d]/g, ""), 10);
const shown = () => page.evaluate(() => ({ header: document.querySelector("#meta-words").textContent, status: document.querySelector("#st-words").textContent }));
const settled = () => waitFor(async () => !(await page.evaluate(() => window.scriobh.write.unsaved())), "the page to be saved", 10000);
const select = (s) => page.evaluate((s) => {
  const v = window.scriobh.write.editor.view; let hit = null;
  v.state.doc.descendants((n, pos) => { if (hit || !n.isText) return; const i = n.text.indexOf(s); if (i >= 0) hit = [pos + i, pos + i + s.length]; });
  if (!hit) throw new Error("not found: " + s);
  v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.create(v.state.doc, hit[0], hit[1]))); v.focus();
}, s);
const caretIn = (s, off = 1) => page.evaluate(([s, off]) => {
  const v = window.scriobh.write.editor.view; let hit = null;
  v.state.doc.descendants((n, pos) => { if (hit || !n.isText) return; const i = n.text.indexOf(s); if (i >= 0) hit = pos + i + off; });
  v.dispatch(v.state.tr.setSelection(v.state.selection.constructor.near(v.state.doc.resolve(hit)))); v.focus();
}, [s, off]);
const open = async (id) => {
  doc = id;
  await page.goto(`${kit.base()}/p/${book.slug}/d/${id}`);
  await page.waitForSelector(".scriobh-prose");
  await waitFor(() => page.evaluate(() => !!(window.scriobh && window.scriobh.alts)), "alts.js", 15000);
  await page.waitForSelector(".scriobh-prose .scriobh-alt", { timeout: 20000 });
};
const agree = async (what) => {
  const s = await stored(), v = await shown();
  eq(num(v.header), s.word_count, `${what}: the header and the server`);
  eq(num(v.status), s.word_count, `${what}: the status bar and the server`);
};

await kit.test("setup: the seeded novel", async () => {
  const s = await seedDemo(kit, main);
  book = s.book; ids = s.ids;
  await open(ids["The Gauge"]);
  await agree("as opened");
});

await kit.test("a ghost made in the page: the status bar, the header and the server agree, in the page and in Source", async () => {
  const before = (await stored()).word_count;
  await select("Nobody asked her to.");
  await page.keyboard.press("Alt+Shift+KeyG");
  await waitFor(async () => (await page.locator(".scriobh-prose .scriobh-ghost").count()) >= 1, "the ghost is drawn");
  await settled();
  eq((await stored()).word_count, before - 4, "the ghosted words are not counted");
  await waitFor(async () => num((await shown()).status) === before - 4, "the status bar to follow the ghost");
  await agree("after a ghost");
  await page.locator('[data-cmd="source"]').click();
  await waitFor(async () => (await page.evaluate(() => window.scriobh.write.editor.mode())) === "source", "Source view");
  await sleep(500);
  const md = await page.evaluate(() => window.scriobh.write.editor.getMarkdown());
  ok(md.includes("<scriobh-ghost>") && md.includes("<!-- scriobh:alts"), "Source shows the tags and the comment line");
  await agree("in Source");
  await page.locator('[data-cmd="source"]').click();
  await waitFor(async () => (await page.evaluate(() => window.scriobh.write.editor.mode())) === "rich", "rich view");
  await agree("back in the page");
});

await kit.test("a sentence wording with another length: the status bar follows the cycler", async () => {
  await caretIn("There are things you can afford to know slowly.", 5);
  const before = (await stored()).word_count;
  await page.keyboard.press("Alt+Shift+KeyN");
  await waitFor(async () => (await stored()).word_count !== before, "the stored count to change");
  await settled();
  await waitFor(async () => num((await shown()).status) === (await stored()).word_count, "the status bar to follow the wording");
  await agree("after a wording");
});

await kit.test("a run of clicks on the cycler leaves one version in History", async () => {
  await open(ids["The Gauge"]);
  await caretIn("flat, tired look", 8);
  const versions = async () => (await api(main, "GET", `/api/v1/docs/${doc}/revisions`)).json.items.filter((r) => r.reason === "alternative" && /^Alternative \(/.test(r.note));
  const before = (await versions()).length;
  for (let i = 0; i < 5; i++) { await page.keyboard.press("Alt+Shift+KeyN"); await sleep(150); }
  await settled();
  const after = await versions();
  ok(after.length - before <= 1, `five clicks wrote ${after.length - before} versions`);
  ok((await stored()).content.length > 0, "the chapter is there");
});

for (const [name, size] of [["1280 px", { width: 1280, height: 800 }], ["125% zoom (1024 px)", { width: 1024, height: 640 }], ["390 px", { width: 390, height: 800 }]]) {
  await kit.test(`the Synopsis box shows every line it holds at ${name}`, async () => {
    await page.setViewportSize(size);
    for (const title of ["The Gauge", "Isak", "What the Tables Say", "The Causeway", "The Lamplighters", "Part One: Slack Water"]) {
      await open0(ids[title]);
      const r = await page.evaluate(() => { const t = document.querySelector("#in-syn-s"); return { sh: t.scrollHeight, ch: t.clientHeight, len: t.value.length }; });
      ok(r.sh <= r.ch + 1, `${title}: the box is ${r.ch} px high and holds ${r.sh} px of text`);
    }
  });
}

await kit.test("growing the Synopsis box while typing does not move the writing surface", async () => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await open0(ids["Isak"]);
  const rect = () => page.evaluate(() => { const r = document.querySelector(".scriobh-prose").getBoundingClientRect(); return [r.left, r.top, r.width]; });
  const before = await rect();
  await page.locator("#in-syn-s").click();
  await page.keyboard.press("End");
  await page.keyboard.type(" " + "A long clause that runs on and on about the tide and the book. ".repeat(4));
  const r = await page.evaluate(() => { const t = document.querySelector("#in-syn-s"); return { sh: t.scrollHeight, ch: t.clientHeight }; });
  ok(r.sh <= r.ch + 1 || r.ch >= 100, "the box grew with the text, up to its cap");
  eq(JSON.stringify(await rect()), JSON.stringify(before), "the page did not move");
});

// The drawer's Notes word (the synopsis moved there from Details), opened wherever the layout keeps it.
async function open0(id) {
  doc = id;
  await page.goto(`${kit.base()}/p/${book.slug}/d/${id}`);
  await page.waitForSelector(".scriobh-prose, #in-syn-s", { state: "attached" });
  if (!(await page.locator("#in-syn-s").isVisible())) {
    await kit.tab(page, "notes"); // the bar's Sidebar button, or Notes on the phone's strip
  }
  await page.locator("#in-syn-s").waitFor({ state: "visible", timeout: 8000 });
  await sleep(200);
}

await kit.finish("e2e-honest");
