#!/usr/bin/env node
// End-to-end test of the book's bar (Instrument I4, the base; docs/FEATURES.md F-1370): six section words, the one the page belongs to
// marked current, the book menu (the arrow beside the book's name) holding Goals, the Writing partner, Search, Search by meaning, Import and
// Webhooks, who sees what (an owner, an editor and a reviewer), the writing page's edge bar carrying the same partial, and the phone.
//
//   node scripts/e2e-bar.mjs [--only substring]
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { seedDemo } from "./readme-seed.mjs";

const kit = await createKit("e2e-bar");
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
kit.deadline(8 * 60 * 1000);
const { waitFor } = kit;
const { ctx, page } = await kit.signedIn();
kit.main = page;
const demo = await seedDemo(kit, ctx);
// an editor and a reviewer of the book: each signs in once first, so the account exists
const rev = await kit.signedIn({}, "reader@dev.scriobh"), edi = await kit.signedIn({}, "admin@dev.scriobh");
for (const [email, role] of [["admin@dev.scriobh", "editor"], ["reader@dev.scriobh", "reviewer"]]) {
  const r = await kit.api(ctx, "POST", `/api/v1/projects/${demo.book.id}/members`, { email, role });
  if (r.status >= 300) throw new Error(`member ${email}: ${r.status} ${JSON.stringify(r.json)}`);
}
// the same third account is a reader of another book of the writer's (the dev sign-in has three accounts)
const shelf = (await kit.api(ctx, "POST", "/api/v1/projects", { title: "The Reader's Copy", kind: "novel" })).json.item;
{ const r = await kit.api(ctx, "POST", `/api/v1/projects/${shelf.id}/members`, { email: "reader@dev.scriobh", role: "reader" }); if (r.status >= 300) throw new Error(`reader: ${r.status} ${JSON.stringify(r.json)}`); }
const slug = demo.book.slug, ids = demo.ids, rslug = shelf.slug;
const url = (p) => kit.base() + p;
const SIX = ["Write", "Arrange", "Characters & places", "Research", "Review", "Finish"];
const strip = (pg) => pg.locator("nav.ptabs-fit > a").allInnerTexts();
const current = (pg) => pg.locator("nav.ptabs-fit > a[aria-current=page]").allInnerTexts();

// A page of the book, by the word it belongs to (null: a page of the book menu, which marks no word but the arrow).
const PAGES = [
  ["Write", `/p/${slug}/d/${ids["Isak"]}`],
  ["Arrange", `/p/${slug}/outline`], ["Arrange", `/p/${slug}/cards`], ["Arrange", `/p/${slug}/board`], ["Arrange", `/p/${slug}/timeline`],
  ["Characters & places", `/p/${slug}/canon`], ["Characters & places", `/p/${slug}/entities`],
  ["Research", `/p/${slug}/research`], ["Research", `/p/${slug}/files`], ["Research", `/p/${slug}/scratch`],
  ["Review", `/p/${slug}/review`], ["Review", `/p/${slug}/share`], ["Review", `/p/${slug}/people`], ["Review", `/p/${slug}/git`],
  ["Finish", `/p/${slug}/compile`], ["Finish", `/p/${slug}/cover`], ["Finish", `/p/${slug}/editions`], ["Finish", `/p/${slug}/site`],
  [null, `/p/${slug}/goals`], [null, `/p/${slug}/details`], [null, `/p/${slug}/search`], [null, `/p/${slug}/ai`], [null, `/p/${slug}/semantic`], [null, `/p/${slug}/webhooks`],
];

await kit.test("the bar says six words, and marks the one the page belongs to", async () => {
  await page.setViewportSize({ width: 1440, height: 900 });
  for (const [word, path] of PAGES) {
    const r = await page.goto(url(path), { waitUntil: "load" });
    ok(r.status() < 400, `${path} opens (${r.status()})`);
    eq((await strip(page)).join(" | "), SIX.join(" | "), `${path}: the six words, in order`);
    eq((await current(page)).join(" | "), word || "", `${path}: the word that is current`);
    eq(await page.locator(".book-menu-btn").getAttribute("aria-current"), word ? null : "true", `${path}: the arrow is marked on a page of the book menu`);
  }
  // an entry page of the book is Characters & places too
  await page.goto(url(`/p/${slug}/entities`), { waitUntil: "load" });
  const entry = page.locator('main a[href*="/entities/"]').first();
  if (await entry.count()) { await entry.click(); await page.waitForLoadState("load"); eq((await current(page)).join(), "Characters & places", "an entry page"); }
});

await kit.test("every word goes where it should", async () => {
  await page.goto(url(`/p/${slug}/outline`), { waitUntil: "load" });
  const hrefs = await page.locator("nav.ptabs-fit > a").evaluateAll((a) => a.map((x) => x.getAttribute("href")));
  eq(hrefs.slice(1).join(" "), [`/p/${slug}/outline`, `/p/${slug}/canon/open`, `/p/${slug}/research`, `/p/${slug}/review`, `/p/${slug}/compile`].join(" "), "the links");
  ok(/^\/p\/[^/]+(\/d\/[^/]+)?$/.test(hrefs[0]), "Write goes back to the writing page: " + hrefs[0]);
  const cp = await page.goto(url(`/p/${slug}/canon/open`), { waitUntil: "load" });
  ok(cp.status() < 400, "Characters & places opens a page (the book's Canon, or its list of entries)");
  await page.goto(url(`/p/${slug}/outline`), { waitUntil: "load" });
  for (const w of ["Review", "Finish", "Research", "Arrange"]) {
    await page.locator("nav.ptabs-fit > a", { hasText: w }).click();
    await page.waitForLoadState("load");
    eq((await current(page)).join(), w, `${w} opens a page of its own section`);
  }
});

await kit.test("the book menu holds what is not a section, and works with the mouse and with the keyboard", async () => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(url(`/p/${slug}/outline`), { waitUntil: "load" });
  const btn = page.locator(".book-menu-btn");
  ok(await btn.isVisible(), "the arrow is in the bar");
  eq(await btn.getAttribute("aria-label"), "This book's menu", "it has a name");
  ok(!(await page.locator("#book-menu").evaluate((e) => e.matches(":popover-open"))), "it starts shut");
  await btn.click();
  await waitFor(() => page.locator("#book-menu").evaluate((e) => e.matches(":popover-open")), "the menu opens");
  const items = await page.locator("#book-menu .menu-item").allInnerTexts();
  eq(items.map((t) => t.trim()).join(" | "), "Goals for this book | Book details | Writing partner | Search | Search by meaning | Import into this book | Webhooks", "the owner's menu");
  const box = await page.locator("#book-menu").boundingBox(), arrow = await btn.boundingBox();
  ok(box.y >= 0 && box.x >= 0 && box.y + box.height <= 900 && box.x + box.width <= 1440, "the whole menu is on screen");
  ok(Math.abs(box.x - arrow.x) <= 2 && box.y >= arrow.y + arrow.height, `the menu drops from the arrow (${box.x} against ${arrow.x})`);
  await page.keyboard.press("Escape");
  await waitFor(async () => !(await page.locator("#book-menu").evaluate((e) => e.matches(":popover-open"))), "Escape shuts it");
  eq(await page.evaluate(() => document.activeElement.className), "icon-btn book-menu-btn", "the focus is back on the arrow");
  await page.keyboard.press("Enter");
  await waitFor(() => page.locator("#book-menu").evaluate((e) => e.matches(":popover-open")), "Enter opens it");
  await page.keyboard.press("Tab");
  ok(await page.evaluate(() => !!document.activeElement.closest("#book-menu")), "Tab from the arrow goes into the open menu");
  eq((await page.evaluate(() => document.activeElement.textContent)).trim(), "Goals for this book", "it lands on the first word");
  await page.keyboard.press("Escape");
  const GO = [["Goals for this book", "/goals"], ["Book details", "/details"], ["Writing partner", "/ai"], ["Search", "/search"], ["Search by meaning", "/semantic"], ["Import into this book", "/import"], ["Webhooks", "/webhooks"]];
  for (const [name, path] of GO) {
    await page.goto(url(`/p/${slug}/outline`), { waitUntil: "load" });
    await btn.click();
    await page.locator("#book-menu .menu-item", { hasText: name }).first().click();
    await page.waitForLoadState("load");
    ok(page.url().includes(`/p/${slug}${path}`), `${name} goes to ${path}: ${page.url()}`);
    ok((await page.locator("h1").first().innerText()).length > 0, `${name}: the page has its heading`);
    if (path !== "/import") {
      await btn.click();
      eq((await page.locator('#book-menu .menu-item[aria-current=page]').innerText()).trim(), name, `${name} is marked in the menu on its own page`);
      await page.keyboard.press("Escape");
    }
  }
});

await kit.test("Book details (F-023): the owner changes the title, subtitle, author, kind and colour; nobody else finds the page", async () => {
  kit.allowed.push(/status of (404|422)/);
  await page.setViewportSize({ width: 1440, height: 900 });
  const before = (await kit.api(ctx, "GET", `/api/v1/projects/${demo.book.id}`)).json.item;
  await page.goto(url(`/p/${slug}/details`), { waitUntil: "load" });
  eq((await page.locator("h1").innerText()).trim(), "Details", "the page's heading");
  eq(await page.locator('input[name=cover_color]').count(), 8, "eight book colours, Heather and Peat among them");
  const names = (await page.locator(".swatch .sr-only").allInnerTexts()).join(",");
  ok(names.includes("Heather") && names.includes("Peat"), "the colours are named: " + names);
  ok((await page.locator("a", { hasText: "Set a passphrase" }).getAttribute("href")).endsWith(`/p/${slug}/passphrase`), "the passphrase row links to the lock page");
  ok((await page.locator("a", { hasText: "Delete the book" }).getAttribute("href")).includes("/menu"), "Delete is the library's menu");
  // by keyboard: the title, then a colour by its radio, then Save
  await page.fill("#bd-title", "The Long Slack");
  await page.fill("#bd-sub", "A novel of the peat");
  await page.fill("#bd-author", "Ione Calderwick");
  await page.selectOption("#bd-kind", "novella");
  await page.locator('.swatch', { hasText: "Heather" }).click();
  await page.locator("#bd button[type=submit]").focus();
  await Promise.all([page.waitForURL(/\/details\?saved=1$/), page.keyboard.press("Enter")]);
  ok(page.url().endsWith(`/p/${slug}/details?saved=1`), "saved: " + page.url());
  ok(await page.locator(".saved").isVisible(), "the page says Saved.");
  const got = (await kit.api(ctx, "GET", `/api/v1/projects/${demo.book.id}`)).json.item;
  eq([got.title, got.subtitle, got.author_name, got.kind, got.cover_color].join("|"), "The Long Slack|A novel of the peat|Ione Calderwick|novella|#5A4E7A", "stored through project.update");
  eq(got.slug, slug, "the address did not change with the title");
  await page.fill("#bd-title", "");
  await page.locator("#bd button[type=submit]").click();
  await page.waitForSelector("#bd .err[role=alert]");
  ok((await page.locator("#bd-title").getAttribute("aria-invalid")) === "true", "an empty title is refused beside its field");
  await page.goto(url(`/p/${slug}/details`), { waitUntil: "load" });
  eq(await page.locator("#bd-title").inputValue(), "The Long Slack", "a refused save changed nothing");
  eq((await edi.page.goto(url(`/p/${slug}/details`))).status(), 404, "an editor cannot open it");
  eq((await rev.page.goto(url(`/p/${slug}/details`))).status(), 404, "a reviewer cannot open it");
  await kit.api(ctx, "PATCH", `/api/v1/projects/${demo.book.id}`, { title: before.title, subtitle: before.subtitle, author_name: before.author_name, kind: before.kind, cover_color: before.cover_color });
});

await kit.test("who sees what: a reviewer and a reader see no Finish, a reader no Review, an editor no Search by meaning or Webhooks", async () => {
  kit.allowed.push(/status of 40[34]/); // Finish is a 404 to a reviewer and a reader, and Review a 403 to a reader, as they always were
  const FOUR = ["Write", "Arrange", "Characters & places", "Research"];
  const CASES = [
    ["editor", edi, SIX, ["Goals for this book", "Writing partner", "Search", "Import into this book"]],
    ["reviewer", rev, SIX.slice(0, 5), ["Goals for this book", "Search"]],
    ["reader", rev, FOUR, ["Goals for this book", "Writing partner", "Search"], rslug],
  ];
  let measured = 0;
  for (const [who, c, words, menu, bk = slug] of CASES) {
    const pg = c.page;
    await pg.setViewportSize({ width: 1440, height: 900 });
    for (const path of ["outline", "research", "cards", "goals"].map((x) => `/p/${bk}/${x}`)) {
      const r = await pg.goto(url(path), { waitUntil: "load" });
      eq(r.status(), 200, `${who} ${path} opens`);
      eq((await strip(pg)).join(" | "), words.join(" | "), `${who} ${path}: the words`);
      eq(await pg.locator("nav.ptabs-fit a", { hasText: "Finish" }).count(), who === "editor" ? 1 : 0, `${who} ${path}: Finish`);
      await pg.locator(".book-menu-btn").click();
      eq((await pg.locator("#book-menu .menu-item").allInnerTexts()).map((t) => t.trim()).join(" | "), menu.join(" | "), `${who} ${path}: the book menu`);
      await pg.keyboard.press("Escape");
      measured++;
    }
    // the phone's More carries the same gates
    await pg.setViewportSize({ width: 390, height: 844 });
    await pg.goto(url(`/p/${bk}/outline`), { waitUntil: "load" });
    await pg.locator('.tabbar button[popovertarget="account"]').click();
    const more = (await pg.locator("#account .menu-item").allInnerTexts()).map((t) => t.trim());
    eq(more.includes("Finish"), who === "editor", `${who}: Finish in More`);
    eq(more.includes("Review"), who !== "reader", `${who}: Review in More`);
    eq(more.includes("Webhooks") || more.includes("Search by meaning"), false, `${who}: no owner's words in More`);
    await pg.keyboard.press("Escape");
  }
  eq(measured, 12, "every page was measured");
  eq((await rev.page.goto(url(`/p/${slug}/compile`))).status(), 404, "a reviewer cannot open Finish");
  eq((await rev.page.goto(url(`/p/${rslug}/compile`))).status(), 404, "a reader cannot open Finish");
  eq((await rev.page.goto(url(`/p/${rslug}/review`))).status(), 403, "a reader cannot open Review, which is why the bar does not offer it");
  await rev.page.goto(url(`/p/${slug}/review`), { waitUntil: "load" });
  ok(rev.page.url().includes(`/p/${slug}/read/`), "a reviewer's Review is the reading view: " + rev.page.url());
  const ed = await edi.page.goto(url(`/p/${slug}/review`), { waitUntil: "load" });
  eq(ed.status(), 200, "an editor's Review is the review page");
  eq((await current(edi.page)).join(), "Review", "and Review is current there");
});

await kit.test("the writing page's edge bar carries the same words, and its book menu works", async () => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(url(`/p/${slug}/d/${ids["Isak"]}`), { waitUntil: "load" });
  await waitFor(async () => (await strip(page)).length === 6, "the words in the edge bar");
  eq((await strip(page)).join(" | "), SIX.join(" | "), "the edge bar's words");
  eq((await current(page)).join(), "Write", "Write is current on the writing page");
  await page.locator(".book-menu-btn").click();
  await waitFor(() => page.locator("#book-menu").evaluate((e) => e.matches(":popover-open")), "the menu opens on the writing page");
  ok(await page.locator("#book-menu .menu-item", { hasText: "Goals for this book" }).isVisible(), "Goals is in it");
  const arrow = await page.locator(".book-menu-btn").boundingBox(), box = await page.locator("#book-menu").boundingBox();
  ok(Math.abs(box.x - arrow.x) <= 2 && box.y >= arrow.y + arrow.height, `the menu drops from the arrow on the writing page too (${box.x} against ${arrow.x})`);
  ok(box.y >= 0 && box.x >= 0 && box.y + box.height <= 900 && box.x + box.width <= 1440, "the whole menu is on screen");
  await page.keyboard.press("Escape");
  await page.locator("nav.ptabs-fit > a", { hasText: "Arrange" }).click();
  await page.waitForLoadState("load");
  ok(page.url().endsWith(`/p/${slug}/outline`), "Arrange leaves the writing page for the outline");
});

await kit.test("1152 and 1024 px: the six words and the arrow fit, none cut off", async () => {
  for (const w of [1152, 1024]) {
    await page.setViewportSize({ width: w, height: 800 });
    for (const path of [`/p/${slug}/outline`, `/p/${slug}/d/${ids["Isak"]}`]) {
      await page.goto(url(path), { waitUntil: "load" });
      const m = await page.evaluate(() => {
        const n = document.querySelector("nav.ptabs-fit"), r = n.getBoundingClientRect(), b = document.querySelector(".book-menu-btn").getBoundingClientRect(), t = document.querySelector(".topbar-right").getBoundingClientRect();
        return { sw: n.scrollWidth, cw: n.clientWidth, right: r.right, tools: t.left, btnShown: b.width > 0, doc: document.documentElement.scrollWidth <= window.innerWidth };
      });
      ok(m.sw <= m.cw + 1, `${w} px ${path}: the words are cut off (${m.sw} of ${m.cw})`);
      ok(m.right <= m.tools + 1, `${w} px ${path}: the words reach under the header's tools`);
      ok(m.btnShown && m.doc, `${w} px ${path}: the arrow shows, the page does not scroll sideways`);
    }
  }
});

await kit.test("390 px: no top words; the phone's bar and More carry them, and nothing scrolls sideways", async () => {
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto(url(`/p/${slug}/outline`), { waitUntil: "load" });
  eq(await page.locator("nav.ptabs-fit").evaluate((e) => getComputedStyle(e).display), "none", "no top words on a phone");
  eq(await page.locator(".book-menu-btn").evaluate((e) => getComputedStyle(e).display), "none", "and no arrow");
  eq((await page.locator(".tabbar a.tab").allInnerTexts()).map((t) => t.trim()).join(" | "), "Library | Write | Arrange | Characters & places | Research", "the bottom bar");
  eq((await page.locator(".tabbar a.tab[aria-current=page]").allInnerTexts()).join(), "Arrange", "Arrange is current");
  ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "the page does not scroll sideways");
  const tab = await page.locator(".tabbar a.tab", { hasText: "Characters" }).boundingBox();
  ok(tab.height >= 44 && tab.width >= 44, "the longest word keeps a full touch target: " + JSON.stringify(tab));
  await page.locator('.tabbar button[popovertarget="account"]').click();
  await waitFor(() => page.locator("#account").evaluate((e) => e.matches(":popover-open")), "More opens");
  const more = (await page.locator("#account .menu-item").allInnerTexts()).map((t) => t.trim());
  for (const w of ["Review", "Finish", "Goals for this book", "Writing partner", "Search", "Search by meaning", "Import into this book", "Webhooks"]) ok(more.includes(w), `${w} is in More: ${more.join(", ")}`);
  await page.keyboard.press("Escape");
  await page.goto(url(`/p/${slug}/review`), { waitUntil: "load" });
  await page.locator('.tabbar button[popovertarget="account"]').click();
  eq((await page.locator("#account .menu-list a.menu-item[aria-current=page]").first().innerText()).trim(), "Review", "Review is marked in More on its own page");
});

await kit.finish("e2e-bar");
