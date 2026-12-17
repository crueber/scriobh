#!/usr/bin/env node
// End-to-end test of four things a writer meets on the seeded novel: Look up opens the entry the selected words name (and otherwise
// searches with the words in the box); the book's six section words stay whole when the header is crowded (1152, 1024 and 390 px);
// the reading view's comment panel says where the open comments are when the button counts some elsewhere; a project opens on the
// chapter last written in, and on its first chapter when it was never opened.
//
//   node scripts/e2e-nav-fixes.mjs [--only substring]
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { seedDemo } from "./readme-seed.mjs";

const kit = await createKit("e2e-nav-fixes");
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
kit.deadline(8 * 60 * 1000);
const { waitFor, sleep } = kit;
const { ctx, page } = await kit.signedIn();
kit.main = page;
const demo = await seedDemo(kit, ctx);
const slug = demo.book.slug, ids = demo.ids;
const url = (p) => kit.base() + p;
const at = () => page.url().replace(kit.base(), "");

// A real double click on a word of the text selects it and raises the selection bar.
async function selectWord(word) {
  const b = await page.evaluate((w) => {
    const walker = document.createTreeWalker(document.querySelector(".scriobh-prose"), NodeFilter.SHOW_TEXT);
    for (let n; (n = walker.nextNode());) {
      const i = n.nodeValue.indexOf(w);
      if (i >= 0) { const r = document.createRange(); r.setStart(n, i + 1); r.setEnd(n, i + 2); const q = r.getBoundingClientRect(); return { x: q.x + q.width / 2, y: q.y + q.height / 2 }; }
    }
    throw new Error("not in the text: " + w);
  }, word);
  await page.mouse.dblclick(b.x, b.y);
  await waitFor(async () => (await page.locator("#selbar").isVisible()), "the selection bar");
}
async function dragWords(from, to) {
  const b = await page.evaluate(([a, z]) => {
    const walker = document.createTreeWalker(document.querySelector(".scriobh-prose"), NodeFilter.SHOW_TEXT);
    let start = null, end = null;
    for (let n; (n = walker.nextNode());) {
      const i = n.nodeValue.indexOf(a);
      if (i >= 0 && !start) { const r = document.createRange(); r.setStart(n, i); r.setEnd(n, i + 1); start = r.getBoundingClientRect(); }
      const j = n.nodeValue.indexOf(z);
      if (j >= 0 && !end) { const r = document.createRange(); r.setStart(n, j + z.length - 1); r.setEnd(n, j + z.length); end = r.getBoundingClientRect(); }
    }
    return { x1: start.left + 1, y1: start.top + start.height / 2, x2: end.right - 1, y2: end.top + end.height / 2 };
  }, [from, to]);
  await page.mouse.move(b.x1, b.y1); await page.mouse.down(); await page.mouse.move(b.x2, b.y2, { steps: 8 }); await page.mouse.up();
  await waitFor(async () => (await page.locator("#selbar").isVisible()), "the selection bar");
}
const lookUp = async () => { await page.locator("#selbar button", { hasText: "Look up" }).click(); };

// first: opening a chapter in the writing view is what records the last document
await kit.test("a project opens on the chapter last written in, and on its first chapter when it never was opened", async () => {
  const fresh = await page.evaluate(async (id) => (await (await fetch(`/api/v1/projects/${id}`)).json()).item.last_document_id, demo.book.id);
  eq(fresh, "", "the seeded book has no last document");
  await page.goto(url(`/p/${slug}`), { waitUntil: "load" });
  ok(at() === `/p/${slug}`, "no redirect");
  eq(await page.locator("#write").getAttribute("data-doc"), ids["The Gauge"], "a book never opened lands on its first chapter, not the dedication");
  await page.goto(url(`/p/${slug}/d/${ids["Isak"]}`), { waitUntil: "load" });
  await sleep(1200);
  await page.goto(url("/"), { waitUntil: "load" });
  ok((await page.locator(".under .cont a").getAttribute("href")).includes(ids["Isak"]), "the library's Continue goes to the chapter");
  await page.goto(url(`/p/${slug}`), { waitUntil: "load" });
  eq(await page.locator("#write").getAttribute("data-doc"), ids["Isak"], "the project resumes on the chapter last opened");
});

await kit.test("Look up on a whole name opens the entry; on a part of a name, the search has the words in the box", async () => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(url(`/p/${slug}/d/${ids["The Gauge"]}`), { waitUntil: "load" });
  await page.waitForSelector(".scriobh-prose");
  await dragWords("Wenna Harrow", "Wenna Harrow");
  eq(await page.evaluate(() => getSelection().toString()), "Wenna Harrow", "the words selected");
  await lookUp();
  await waitFor(async () => (await page.locator("#ipanel-canon #lk-entry").count()) === 1, "the entry of Wenna Harrow");
  ok((await page.locator("#lk-h, #lk-entry h2, #lk-entry h3").first().innerText()).includes("Wenna Harrow"), "the entry is Wenna Harrow's");
  await page.goto(url(`/p/${slug}/d/${ids["The Gauge"]}`), { waitUntil: "load" });
  await page.waitForSelector(".scriobh-prose");
  // A first name is not a whole name: the likely entries are listed, with the word in the search box.
  await selectWord("Wenna");
  await lookUp();
  await waitFor(async () => (await page.locator("#ipanel-canon #lk-q").count()) === 1, "the search");
  eq(await page.locator("#lk-q").inputValue(), "Wenna", "the search box holds the selected word");
  ok((await page.locator("#lk-rows").innerText()).includes("Wenna Harrow"), "the likely entry is listed");
  eq(await page.locator("#lk-entry").count(), 0, "no entry is opened for a first name");
});

await kit.test("the reading view says where the open comments are, when the button counts some on other pages", async () => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(url(`/p/${slug}/read/${ids["The Gauge"]}`), { waitUntil: "load" });
  await waitFor(async () => (await page.locator("#rv-count").innerText()) === "1", "the count on the button");
  await waitFor(async () => /1 open in other chapters/.test(await page.locator("#rv-empty").innerText()), "the margin says where the comment is");
  ok(await page.locator("#rv-empty").isVisible() || (await page.locator("#rv-empty").evaluate((e) => e.hidden)) === false, "the empty line is shown");
  await page.goto(url(`/p/${slug}/read/${ids["Isak"]}`), { waitUntil: "load" });
  await waitFor(async () => (await page.locator("#rv-list .rv-card").count()) === 1, "the comment of this chapter in the margin");
  ok(await page.locator("#rv-empty").evaluate((e) => e.hidden), "no empty line over a comment");
});

await kit.test("the book's six section words stay whole when the header is crowded (1440, 1152 and 1024 px), and the book menu is within reach (and 390 px)", async () => {
  const NAMES = ["Write", "Arrange", "Characters & places", "Research", "Review", "Finish"];
  const probe = () => page.evaluate(() => {
    const n = document.querySelector(".ptabs"), r = n.getBoundingClientRect(), t = document.querySelector(".topbar-right").getBoundingClientRect();
    return { sw: n.scrollWidth, cw: n.clientWidth, right: r.right, tools: t.left, tabs: [...n.querySelectorAll(":scope > a")].map((a) => a.textContent.trim()), more: !!document.querySelector(".ptabs-more") };
  });
  for (const w of [1440, 1152, 1024]) {
    await page.setViewportSize({ width: w, height: 720 });
    await page.goto(url(`/p/${slug}/d/${ids["Isak"]}`), { waitUntil: "load" });
    await sleep(300);
    const p = await probe();
    ok(p.sw <= p.cw + 1, `${w} px: the words are cut off (${p.sw} of ${p.cw} px) and scroll`);
    ok(p.right <= p.tools + 1, `${w} px: the words reach under the header's tools`);
    eq(p.tabs.join(" | "), NAMES.join(" | "), `${w} px: every word stays in the strip`);
    eq(p.more, false, `${w} px: there is no More to hide a word in`);
    // with the keyboard alone: the arrow beside the book's name takes focus, Enter opens the book menu, Escape closes it and gives the focus back
    await page.locator(".book-menu-btn").focus();
    await page.keyboard.press("Enter");
    await waitFor(() => page.locator("#book-menu").evaluate((e) => e.matches(":popover-open")), `${w} px: the arrow opens the book menu`);
    for (const h of ["/goals", "/ai", "/search"]) ok(await page.locator(`#book-menu a[href$="${h}"]`).isVisible(), `${w} px: ${h} is in the open menu`);
    const box = await page.locator("#book-menu").boundingBox(), vh = page.viewportSize().height;
    ok(box.y >= 0 && box.y + box.height <= vh, `${w} px: the whole menu is on screen (${box.y} to ${box.y + box.height} of ${vh})`);
    await page.keyboard.press("Escape");
    await waitFor(async () => !(await page.locator("#book-menu").evaluate((e) => e.matches(":popover-open"))), `${w} px: Escape closes the menu`);
    eq(await page.evaluate(() => document.activeElement.className), "icon-btn book-menu-btn", `${w} px: the focus is back on the arrow`);
  }
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto(url(`/p/${slug}/d/${ids["Isak"]}`), { waitUntil: "load" });
  eq(await page.locator(".ptabs").evaluate((e) => getComputedStyle(e).display), "none", "390 px: no top tabs on a phone");
  ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "390 px: the page does not scroll sideways");
  await kit.strip(page);
  ok(await page.locator('#pstrip [popovertarget="account"]').isVisible(), "390 px: the phone's More is on its strip");
  await page.locator("#pstrip").evaluate((p) => p.hidePopover());
});

await kit.finish("e2e-nav-fixes");
