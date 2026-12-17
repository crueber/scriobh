#!/usr/bin/env node
// The command palette and the chapter switcher (Instrument I3, part C), in a real Chromium, on the seeded novel of the README.
//
//   node scripts/e2e-palette.mjs [--only substring] [--shots DIR]
//
// ⌘K lists its commands under Chapters, Write, Revise and Look up (and the writing partner only when it is on for the book), each with
// its key. Typed words find the Canon's entries and the book's chapters as well as commands, and an answer that comes late never moves
// the row that is chosen. "No command matches" is said once nothing is still on its way. ⌘O is the one list of chapters (in order, with
// their number and status) and of the other books; the chapter jump dialog is gone, and so is every way into it.
import { mkdirSync } from "node:fs";
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { seedDemo } from "./readme-seed.mjs";
import { startFake } from "./fake-ai.mjs";

const kit = await createKit("e2e-palette", { env: { SCRIOBH_SECRET_KEY: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", SCRIOBH_AI_RATE_PER_MIN: "1000" } });
const arg = (n) => (process.argv.includes(n) ? process.argv[process.argv.indexOf(n) + 1] : "");
const wanted = arg("--only");
kit.only = ""; // the setup always runs
kit.deadline(8 * 60 * 1000);
const shots = arg("--shots");
if (shots) mkdirSync(shots, { recursive: true });
const { api, waitFor, sleep, MOD } = kit;
const fake = await startFake();
const me = await kit.signedIn();
const ada = await kit.signedIn({ viewport: { width: 1000, height: 800 } }, "admin@dev.scriobh");
const page = me.page;
kit.main = page;
let demo, slug, ids;
const url = (p) => kit.base() + p;
const at = () => page.url().replace(kit.base(), "");

const openWrite = async (id) => {
  await page.goto(url(`/p/${slug}/d/${id}`));
  await page.waitForSelector(".scriobh-prose");
  await waitFor(() => page.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.palette && window.scriobh.tree)), "the page's scripts", 12000);
  await sleep(150);
};
const pal = async (key) => {
  await page.keyboard.press(`${MOD}+${key}`);
  await page.locator("dialog#palette[open]").waitFor();
  await sleep(120);
};
const shut = async () => {
  if (await page.locator("dialog#palette[open]").count()) await page.keyboard.press("Escape");
  await waitFor(async () => !(await page.locator("dialog#palette[open]").count()), "the palette to close");
};
const heads = () => page.locator("#palette-list [role=group] > .eyebrow").evaluateAll((h) => h.map((x) => x.textContent)); // the heads are drawn in capitals; their words are not
const rows = () => page.locator("#palette-list [role=option]").evaluateAll((r) => r.map((x) => x.innerText.replace(/\s+/g, " ").trim()));
const chosen = () => page.locator("#palette-list [aria-selected=true]").evaluateAll((r) => r.map((x) => x.innerText.replace(/\s+/g, " ").trim()).join("|"));
const group = (name) => page.evaluate((n) => {
  const h = [...document.querySelectorAll("#palette-list [role=group]")].find((g) => g.querySelector(".eyebrow").textContent === n);
  return h ? [...h.querySelectorAll("[role=option]")].map((x) => x.innerText.replace(/\s+/g, " ").trim()) : null;
}, name);

await kit.test("setup: the README's novel (a Canon with Wenna and the tide book, six chapters in two parts, two other books), and a provider for the partner", async () => {
  demo = await seedDemo(kit, me.ctx);
  slug = demo.book.slug;
  ids = demo.ids;
  const pv = await api(ada.ctx, "POST", "/api/v1/ai/providers", { kind: "openai_compatible", name: "Fake", base_url: fake.base, local: true, default_model: "fake-model", scope: "instance" });
  ok(pv.status < 300, "provider: " + JSON.stringify(pv.json));
  demo.provider = pv.json.item.id;
});

kit.only = wanted;

await kit.test("the chapter jump dialog is gone, and so is every way into it", async () => {
  await openWrite(ids["The Gauge"]);
  eq(await page.locator("#jump, #jump-open, #jump-input, #jump-list, #jump-empty").count(), 0, "no jump dialog, button, field or list on the page");
  eq(await page.evaluate(() => [...document.querySelectorAll("[id^=j-]")].length), 0, "no row of the old list");
  eq(await page.evaluate(() => [...document.scripts].filter((s) => /jump/.test(s.src)).length), 0, "no script of it");
});

await kit.test("⌘K at rest: the commands are grouped as Chapters, Write, Revise and Look up, each with its key, and the partner has no group while it is off", async () => {
  await pal("k");
  eq((await heads()).join("|"), "Chapters|Write|Revise|Look up|Elsewhere", "the groups, in order (no partner group while it is off)");
  eq(await page.locator("#palette-input").getAttribute("placeholder"), "Type a command, a name or a chapter", "the box says names and chapters are found too");
  const ch = await group("Chapters");
  ok(ch[0].startsWith("Go to a chapter or book") && /(⌘O|Ctrl\+O)$/.test(ch[0]), "the first line is the way to the switcher, with its key: " + ch[0]);
  ok((await group("Chapters")).some((r) => /^Next chapter/.test(r)), "Next chapter is under Chapters");
  const w = await group("Write");
  ok(w.some((r) => /^Add chapter/.test(r)) && w.some((r) => /Split/.test(r) && /(⌥⇧B|Alt\+Shift\+B)$/.test(r)), "Write has Add chapter and Split, with its key: " + w.join(" / "));
  const r = await group("Revise");
  ok(r.some((x) => /^Ghost the selection/.test(x) && /(⌥⇧G|Alt\+Shift\+G)$/.test(x)) && r.some((x) => /^Comment on the selected words/.test(x)), "Revise has the wordings, the ghost and the comments: " + r.join(" / "));
  const l = await group("Look up");
  ok(l.some((x) => /^Look up in the Canon/.test(x) && /(⌥⇧C|Alt\+Shift\+C)$/.test(x)) && l.some((x) => /^Keyboard shortcuts.*\?$/.test(x)), "Look up has the Canon and the shortcuts: " + l.join(" / "));
  eq(await group("Writing partner"), null, "no partner group");
  ok(!(await page.locator("#palette-list").innerText()).includes("Ask the writing partner"), "and no partner command");
  eq(await page.locator("#palette-foot").innerText(), "↑ ↓ to move · ↵ to run · esc to close", "the foot says what the keys do");
  eq(await page.locator("#palette-empty").isVisible(), false, "no empty message with rows");
  // arrows go through the groups' rows, not the headings
  const first = await chosen();
  await page.keyboard.press("ArrowDown");
  ok((await chosen()) !== first, "ArrowDown moves to the next row");
  await page.keyboard.press("End");
  const lastRow = (await rows()).at(-1);
  eq(await chosen(), lastRow, "End is the last row of the last group (nothing is cut off)");
  await page.keyboard.press("Home");
  eq(await chosen(), first, "Home is the first");
  if (shots) await page.screenshot({ path: `${shots}/palette-empty.png` });
  await shut();
});

await kit.test("typed words find the Canon's entries and chapters as well as commands, and Enter on an entry opens it in the drawer", async () => {
  await openWrite(ids["The Gauge"]);
  await pal("k");
  await page.locator("#palette-input").fill("tide");
  await waitFor(async () => (await heads()).includes("Characters & places"), "the Canon's entries");
  const h = await heads();
  eq(h[0], "Characters & places", "the Canon first: " + h.join("|"));
  ok(h.indexOf("Characters & places") < h.indexOf("Chapters"), "then the chapters: " + h.join("|"));
  const ents = await group("Characters & places");
  ok(ents.some((r) => /^The tide book item$/.test(r)), "the tide book, with its kind: " + ents.join(" / "));
  ok(ents.some((r) => /^Wenna Harrow character · also known as The tide-keeper$/.test(r)), "Wenna, found by her other name, which is said: " + ents.join(" / "));
  const chs = await group("Chapters");
  ok(chs.some((r) => /^Spring Tide 6 · Part Two: Ebb$/.test(r)), "the chapter, with its number and part: " + chs.join(" / "));
  if (shots) await page.screenshot({ path: `${shots}/palette-typed.png` });
  // arrow to the tide book and open it
  await page.locator("#palette-list [role=option]", { hasText: "The tide book" }).hover();
  await page.keyboard.press("Enter");
  await waitFor(() => page.evaluate(() => document.querySelector("#inspector.is-open") && /tide book/i.test((document.querySelector("#ipanel-canon") || {}).innerText || "")), "the drawer to open on the entry");
  eq(await page.locator("#palette[open]").count(), 0, "the palette closed");
  await page.locator("#inspector .insp-close, #insp-close").first().click().catch(() => {});
});

await kit.test("an answer that lands late does not move the chosen row; Enter runs what was chosen", async () => {
  await openWrite(ids["The Gauge"]);
  await page.route("**/api/v1/projects/*/entities*", async (route) => { await sleep(700); await route.continue(); });
  await pal("k");
  await page.locator("#palette-input").fill("tide");
  await sleep(250);
  const before = await chosen();
  ok(/Spring Tide/.test(before), "before the Canon answers the chosen row is the chapter: " + before);
  eq(await page.locator("#palette-empty").isVisible(), false, "no empty message");
  await waitFor(async () => (await heads()).includes("Characters & places"), "the late answer");
  eq(await chosen(), before, "the same row is still chosen after it landed");
  await page.keyboard.press("Enter");
  await page.waitForURL(`**/d/${ids["Spring Tide"]}`);
  await page.unroute("**/api/v1/projects/*/entities*");
});

await kit.test("nothing matches: 'No command matches' is said, but not while an answer is still on its way", async () => {
  await openWrite(ids["The Gauge"]);
  await page.route("**/api/v1/projects/*/entities*", async (route) => { await sleep(600); await route.continue(); });
  await pal("k");
  await page.locator("#palette-input").fill("wibble");
  await sleep(250);
  eq(await page.locator("#palette-empty").isVisible(), false, "not said while the Canon is still being asked");
  await waitFor(() => page.locator("#palette-empty").isVisible(), "the empty state");
  eq(await page.locator("#palette-empty-h").innerText(), "No command matches", "its words");
  ok(/Names and chapters of this book are found here too/.test(await page.locator("#palette-empty-p").innerText()), "and what to try");
  eq(await page.locator("#palette-list [role=option]").count(), 0, "no rows");
  await page.keyboard.press("Enter"); // nothing to run: the palette stays
  eq(await page.locator("dialog#palette[open]").count(), 1, "Enter with no row does nothing");
  await page.locator("#palette-input").fill("");
  await waitFor(async () => (await rows()).length > 10, "the commands to come back");
  eq(await page.locator("#palette-empty").isVisible(), false, "the empty message goes");
  await page.unroute("**/api/v1/projects/*/entities*");
  await shut();
});

await kit.test("⌘O is the one list: this book's chapters in order with number and status, the other books, and it starts on this chapter", async () => {
  await openWrite(ids["The Gauge"]);
  await pal("o");
  eq((await heads()).join("|"), "This book|Other books", "the groups");
  eq(await page.locator("#palette-input").getAttribute("placeholder"), "Go to a chapter or a book", "the box");
  eq(await page.locator("#palette-foot").innerText(), "↑ ↓ to move · ↵ to go there · esc to close", "the foot");
  const book = await group("This book");
  eq(book.join(" / "), [
    "Dedication Done", "Part One: Slack Water Draft", "1 The Gauge Revise · you are here", "2 Isak Draft", "3 What the Tables Say Draft",
    "Part Two: Ebb Outline", "4 The Causeway Draft", "5 The Lamplighters Outline", "6 Spring Tide Idea", "Acknowledgements Idea",
  ].join(" / "), "every row of the rail, in order");
  eq((await group("Other books")).sort().join(" / "), "Field Notes collection / Hedgerow short story / Notes from the Tidal Flats essay / The Winter Ledger novella", "the other books with their kind (this book is not among them)");
  eq(await chosen(), "1 The Gauge Revise · you are here", "it starts on this chapter");
  if (shots) await page.screenshot({ path: `${shots}/palette-go.png` });
  // no commands in this list
  ok(!(await page.locator("#palette-list").innerText()).includes("Add chapter"), "no commands in the switcher");
  await page.locator("#palette-input").fill("isak");
  eq((await rows()).join(" / "), "2 Isak Draft", "typed words narrow it");
  await page.keyboard.press("Enter");
  await page.waitForURL(`**/d/${ids["Isak"]}`);
  // a number finds its chapter
  await page.waitForSelector(".scriobh-prose");
  await waitFor(() => page.evaluate(() => !!(window.scriobh && window.scriobh.palette && window.scriobh.tree)), "the scripts");
  await pal("o");
  await page.locator("#palette-input").fill("chapter 4");
  ok((await rows())[0].startsWith("4 The Causeway"), "'chapter 4' finds the fourth chapter: " + (await rows()).join(" / "));
  await page.locator("#palette-input").fill("hedge");
  eq((await heads()).join("|"), "Other books", "a book is found");
  await page.keyboard.press("Enter");
  await page.waitForURL(/\/p\/hedgerow/);
});

await kit.test("a status changed in Details shows in ⌘O at once, with no reload", async () => {
  await openWrite(ids["Isak"]);
  await kit.tab(page, "details");
  await page.locator("#in-status").selectOption("done");
  await waitFor(async () => /Saved/.test(await page.locator("#insp-saved").innerText()), "the change to save");
  await pal("o");
  eq((await group("This book")).filter((r) => /Isak/.test(r)).join(""), "2 Isak Done · you are here", "Done, on the row of this chapter");
  await shut();
  // the same through the rail's own fragment: a reload shows what the server holds
  await openWrite(ids["Isak"]);
  await pal("o");
  eq((await group("This book")).filter((r) => /Isak/.test(r)).join(""), "2 Isak Done · you are here", "and a reload agrees");
  await shut();
});

await kit.test("off the writing page the palette has no chapters, no Canon and no Write group; ⌘O lists the books", async () => {
  await page.goto(url("/"));
  await waitFor(() => page.evaluate(() => !!(window.scriobh && window.scriobh.palette)), "the palette script");
  await pal("k");
  const h = await heads();
  ok(!h.includes("Chapters") && !h.includes("Write") && !h.includes("Revise") && h.includes("Look up") && h.includes("Elsewhere"), "the library's groups: " + h.join("|"));
  eq(await page.locator("#palette-input").getAttribute("placeholder"), "Type a command", "the box");
  await page.locator("#palette-input").fill("tide");
  await sleep(500);
  ok(!(await heads()).includes("Characters & places"), "no Canon entries off the writing page");
  await shut();
  await pal("o");
  eq((await heads()).join("|"), "Books", "one list of books");
  ok((await group("Books")).some((r) => /^The Long Slack novel$/.test(r)), "the novel is in it: " + (await group("Books")).join(" / "));
  await shut();
});

await kit.test("with the writing partner on for the book, its group is in the palette, with its keys; off, it is gone", async () => {
  const pol = await api(me.ctx, "PUT", `/api/v1/projects/${demo.book.id}/ai/policy`, { mode: "ask", providers: [demo.provider], actions: ["selection", "alternatives", "chat", "critique", "summaries", "continuity", "extraction", "lab"] });
  ok(pol.status < 300, "policy: " + JSON.stringify(pol.json));
  await openWrite(ids["The Gauge"]);
  await pal("k");
  eq((await heads()).join("|"), "Chapters|Write|Revise|Look up|Writing partner|Elsewhere", "the partner's group comes after Look up");
  const p = await group("Writing partner");
  ok(p[0].startsWith("Ask the writing partner about the selection") && /(⌥⇧I|Alt\+Shift\+I)$/.test(p[0]), "its first command and key: " + p[0]);
  await page.locator("#palette-input").fill("ask");
  eq((await heads())[0], "Writing partner", "typed 'ask' finds it: " + (await heads()).join("|") + " " + (await rows()).join(" / "));
  if (shots) await page.screenshot({ path: `${shots}/palette-partner.png` });
  await shut();
  const off = await api(me.ctx, "PUT", `/api/v1/projects/${demo.book.id}/ai/policy`, { mode: "off", providers: [], actions: [] });
  ok(off.status < 300, "policy off: " + JSON.stringify(off.json));
  await openWrite(ids["The Gauge"]);
  await pal("k");
  await page.locator("#palette-input").fill("ask the writing");
  await sleep(500);
  ok(!(await heads()).includes("Writing partner"), "off, nothing of the partner is found");
  await shut();
});

await kit.test("at 390 px: the palette fits the screen, scrolls inside itself, and the switcher is usable by touch", async () => {
  const c = await kit.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true });
  await c.addCookies(await me.ctx.cookies());
  const ph = await c.newPage();
  kit.watch(ph, "phone");
  await ph.goto(url(`/p/${slug}/d/${ids["The Gauge"]}`));
  await ph.waitForSelector(".scriobh-prose");
  await waitFor(() => ph.evaluate(() => !!(window.scriobh && window.scriobh.palette && window.scriobh.tree)), "the scripts", 12000);
  await ph.evaluate(() => window.scriobh.palette.open(""));
  await ph.locator("dialog#palette[open]").waitFor();
  const box = await ph.evaluate(() => { const d = document.getElementById("palette").getBoundingClientRect(), l = document.getElementById("palette-list"); return { l: d.left, r: d.right, b: d.bottom, w: innerWidth, h: innerHeight, scroll: l.scrollHeight > l.clientHeight, overflow: document.documentElement.scrollWidth > innerWidth }; });
  ok(box.l >= 0 && box.r <= box.w && box.b <= box.h && box.scroll && !box.overflow, "fits and scrolls inside: " + JSON.stringify(box));
  const small = await ph.locator("#palette-list [role=option]").evaluateAll((r) => r.filter((x) => x.getBoundingClientRect().height < 44).length);
  eq(small, 0, "every row is 44 px or more");
  if (shots) await ph.screenshot({ path: `${shots}/palette-390.png` });
  await ph.keyboard.press("Escape");
  await ph.evaluate(() => window.scriobh.palette.open("switch"));
  await ph.locator("dialog#palette[open]").waitFor();
  await ph.locator("#palette-list [role=option]", { hasText: "Isak" }).tap();
  await ph.waitForURL(`**/d/${ids["Isak"]}`);
  await c.close();
});

await kit.finish("e2e-palette");
