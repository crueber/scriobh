#!/usr/bin/env node
// Screenshots for Instrument I5's second half: Book details (F-023), a reader's suggestion on a share link (F-243) and its
// "(from a link)" mark in Review, and High contrast (F-291), light and dark at 1440 px and at 390 px. Each shot is also asked
// whether the page scrolls sideways.
//
//   node scripts/screens-i5-rest.mjs --out DIR
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { mkdirSync } from "node:fs";

const out = process.argv.includes("--out") ? process.argv[process.argv.indexOf("--out") + 1] : "";
if (!out) { console.error("usage: screens-i5-rest.mjs --out DIR"); process.exit(2); }
mkdirSync(out, { recursive: true });

const kit = await createKit("screens-i5-rest", { env: { SCRIOBH_SHARE_RATE_LIMIT: "0", SCRIOBH_SHARE_LINK_RATE: "0" } });
const { api } = kit;
const owner = await kit.signedIn({}, "writer@dev.scriobh");
const made = await api(owner.ctx, "POST", "/api/v1/projects", { title: "The Slow Tide", subtitle: "A novel of the estuary", kind: "novel", author_name: "Wren Writer" });
const pid = made.json.item.id, slug = made.json.item.slug;
const first = (await api(owner.ctx, "GET", `/api/v1/projects/${pid}/docs`)).json.order[0];
const g = (await api(owner.ctx, "GET", `/api/v1/docs/${first}`)).json.item;
const text = "He came up the quay road at noon with a canvas bag over one shoulder and the walk of someone who had been told the ground would be level and had not believed it.\n\nShe made tea. He drank it standing, with his coat on, looking out through the window over the sink as though the water might do something. It did not. It lay there being mud, and then being less mud, and a heron walked the edge of it with the patience of a clerk.\n\nThey did not embrace.\n";
await api(owner.ctx, "PATCH", `/api/v1/docs/${first}`, { base_revision: g.revision, title: "Isak", content: text });
const link = (await api(owner.ctx, "POST", `/api/v1/projects/${pid}/shares`, { label: "Ruth", scope: "comment" })).json.path;

const sizes = [[1440, 900, "1440"], [390, 844, "390"]];
const flat = async (page, name) => {
  await page.evaluate(async () => { await document.fonts.ready; await new Promise((r) => setTimeout(r, 120)); });
  eq(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true, `${name}: no sideways scroll`);
};
// Every size and both schemes of one page, by its own opening.
const shoot = async (page, name, open) => {
  for (const [w, h, tag] of sizes) {
    for (const scheme of tag === "390" ? ["light"] : ["light", "dark"]) {
      await page.setViewportSize({ width: w, height: h });
      await page.emulateMedia({ colorScheme: scheme });
      if (open) await open();
      await flat(page, `${name} ${tag} ${scheme}`);
      await page.screenshot({ path: `${out}/${name}-${tag}${scheme === "dark" ? "-dark" : ""}.png`, fullPage: tag === "390" });
    }
  }
};

await kit.test("Book details", async () => {
  const page = owner.page; kit.main = page;
  await shoot(page, "details", async () => { await page.goto(`${kit.base()}/p/${slug}/details`, { waitUntil: "load" }); });
  kit.main = null;
});

await kit.test("the reader's page: the pill, the composer, what was sent; and Review's mark", async () => {
  const vctx = await kit.newContext({ viewport: { width: 1440, height: 900 } });
  const v = await vctx.newPage(); kit.watch(v, "visitor"); kit.main = v;
  await v.goto(kit.base() + link, { waitUntil: "load" });
  await v.waitForSelector("#sh-name", { state: "visible" });
  await v.waitForSelector(".r-prose p");
  await v.fill("#sh-name", "Ruth");
  const select = () => v.evaluate(() => {
    const w = "a heron walked the edge of it with the patience of a clerk";
    const p = [...document.querySelectorAll(".r-prose p")].find((q) => q.textContent.includes(w)), walker = document.createTreeWalker(p, 4);
    let n; while ((n = walker.nextNode())) { const i = n.nodeValue.indexOf(w); if (i >= 0) { const r = document.createRange(); r.setStart(n, i); r.setEnd(n, i + w.length); getSelection().removeAllRanges(); getSelection().addRange(r); return; } }
  });
  for (const [w, h, tag] of sizes) {
    await v.setViewportSize({ width: w, height: h });
    for (const scheme of tag === "390" ? ["light"] : ["light", "dark"]) {
      await v.emulateMedia({ colorScheme: scheme });
      const suffix = `${tag}${scheme === "dark" ? "-dark" : ""}`;
      await select();
      await v.waitForSelector("#sh-pop-s", { state: "visible" });
      await flat(v, "reader pill " + suffix);
      await v.screenshot({ path: `${out}/reader-pill-${suffix}.png` });
      await v.click("#sh-pop-s");
      await v.waitForSelector("#sh-sw");
      await v.fill("#sh-st", "a heron stood at the edge of it with the patience of a clerk");
      await v.fill("#sh-sn", "Stood is quieter.");
      await flat(v, "reader composer " + suffix);
      await v.screenshot({ path: `${out}/reader-suggest-${suffix}.png` });
      await v.click("#sh-compose .form-actions .btn.quiet"); // Cancel
    }
  }
  // send one, as the reader sees it, then as the writer does
  await v.setViewportSize({ width: 1440, height: 900 }); await v.emulateMedia({ colorScheme: "light" });
  await select(); await v.waitForSelector("#sh-pop-s", { state: "visible" }); await v.click("#sh-pop-s"); await v.waitForSelector("#sh-sw");
  await v.fill("#sh-st", "a heron stood at the edge of it with the patience of a clerk"); await v.fill("#sh-sn", "Stood is quieter.");
  await v.keyboard.press("ControlOrMeta+Enter");
  await kit.waitFor(async () => (await v.locator("#sh-threads .sh-sent").count()) === 1, "the sent suggestion");
  await flat(v, "reader sent");
  await v.screenshot({ path: `${out}/reader-sent-1440.png` });
  await v.setViewportSize({ width: 390, height: 844 });
  await flat(v, "reader sent 390");
  await v.screenshot({ path: `${out}/reader-sent-390.png`, fullPage: true });
  await v.close(); kit.main = null;
  const page = owner.page; kit.main = page;
  await shoot(page, "review-from-a-link", async () => { await page.goto(`${kit.base()}/p/${slug}/review?view=suggestions`, { waitUntil: "load" }); ok((await page.locator("body").innerText()).includes("Ruth (from a link)"), "marked"); });
  kit.main = null;
});

await kit.test("High contrast, light and dark, in Appearance and on a page of the book", async () => {
  await api(owner.ctx, "PUT", "/api/v1/me/prefs", { items: { theme: "system", theme_light: "contrast", theme_dark: "contrast" } });
  const page = owner.page; kit.main = page;
  await shoot(page, "contrast-appearance", async () => { await page.goto(`${kit.base()}/settings/appearance`, { waitUntil: "load" }); });
  await shoot(page, "contrast-details", async () => { await page.goto(`${kit.base()}/p/${slug}/details`, { waitUntil: "load" }); });
  await shoot(page, "contrast-write", async () => { await page.goto(`${kit.base()}/p/${slug}/d/${first}`, { waitUntil: "load" }); });
  await api(owner.ctx, "PUT", "/api/v1/me/prefs", { items: { theme_light: "paper", theme_dark: "ink" } });
  kit.main = null;
});

await kit.finish("screens-i5-rest");
