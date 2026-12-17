#!/usr/bin/env node
// Records the two long-form videos of Scríobh at 1920x1080 from a throwaway instance, in real Chromium against the
// development build on an ephemeral loopback port with the stub issuer and no network:
//
//   node scripts/videos.mjs [--book] [--edit] [--out build/videos]
//
//   --book   "A book from scratch": an empty library to a compiled EPUB and a paperback preview, about four minutes.
//   --edit   "Revising a draft": the same book with Part One drafted; a kept version, a comment, a cut, a ghost,
//            alternative wordings, the comparison, the reading view, search and a manuscript, about two and a half.
//
// With neither flag it makes both. Each run writes <name>.mp4 (H.264, for uploading) and <name>-poster.png into --out,
// which defaults to build/videos (ignored by git), and the landing page's copy of the poster (landing/media/film-*.png). The book is A Tithe of Light (scripts/videos/tithe/), invented
// for these videos. What is too slow to film (the other chapters, the other Canon entries, the rest of a chapter)
// is added through the REST ops between shots, and the video cuts there with a card that says so; nothing is shown
// being typed that was not typed.
//
// Every step waits for what it expects and stops the run when it does not appear, so a change to the app stops the
// recording instead of filming the wrong screen. Needs ffmpeg with libx264. Build-time only; nothing here ships.
import { spawnSync } from "node:child_process";
import { mkdirSync, rmSync } from "node:fs";
import { join, resolve } from "node:path";
import { createKit } from "./e2e-kit.mjs";
import { repo } from "./harness.mjs";
import { W, H, sleep, overlay, recorder, encode, actor } from "./video-kit.mjs";
import * as B from "./videos/tithe/book.mjs";

const argv = process.argv.slice(2);
const arg = (n, d = "") => (argv.includes(n) ? argv[argv.indexOf(n) + 1] : d);
const OUT = resolve(repo, arg("--out", "build/videos"));
const wantBook = argv.includes("--book") || !argv.includes("--edit");
const wantEdit = argv.includes("--edit") || !argv.includes("--book");
mkdirSync(OUT, { recursive: true });

// ------------------------------------------------------------------------------------------------ shared
async function setup(name) {
  const kit = await createKit("video-" + name);
  kit.deadline(40 * 60 * 1000);
  const fail = async (e) => {
    console.error(`\nvideo ${name}: stopped at step "${kit.step}"\n`, e);
    try { if (kit.debugPage) await kit.debugPage.screenshot({ path: join(OUT, `${name}-failed.png`) }); console.error(`the screen at that moment: ${join(OUT, name + "-failed.png")}`); } catch { /* gone */ }
    try { await kit.browser.close(); } catch { /* gone */ }
    try { await kit.srv.stop(); } catch { /* gone */ }
    process.exit(1);
  };
  process.on("uncaughtException", fail);
  process.on("unhandledRejection", fail);
  // A neutral time zone and locale, whatever the recording machine's: the app shows the zone (the Goals page) and
  // takes it from the browser at sign-in.
  const place = { timezoneId: "UTC", locale: "en-GB" };
  const { ctx: boot, page: bp } = await kit.signedIn(place);
  const ok = (r, what) => { if (r.status >= 300) throw new Error(`${what}: ${r.status} ${JSON.stringify(r.json)}`); return r.json; };
  const A = async (m, path, data) => ok(await kit.api(boot, m, path, data), `${m} ${path}`);
  const cookies = await boot.cookies();
  await bp.close();
  const ctx = await kit.newContext({ viewport: { width: W, height: H }, deviceScaleFactor: 1, colorScheme: "light", acceptDownloads: true, ...place });
  await ctx.addCookies(cookies);
  await ctx.addInitScript(overlay);
  const page = await ctx.newPage();
  kit.watch(page, name);
  kit.debugPage = page;
  const rec = await recorder(ctx, page, join(kit.tmp, "frames-" + name));
  const act = actor(page);
  const t0 = Date.now();
  const step = (s) => { kit.step = s; console.log(((Date.now() - t0) / 1000).toFixed(1).padStart(6) + "s", s); };
  const go = async (path, waitFor) => {
    await page.goto(kit.base() + path, { waitUntil: "load" });
    await page.evaluate(() => document.fonts.ready);
    if (waitFor) await page.locator(waitFor).first().waitFor({ timeout: 20000 });
    await sleep(500);
  };
  // Off camera: pause the recording, do the work, come back on a page that has settled, and cut in with a card.
  const offCamera = async (title, sub, work) => {
    await rec.pause();
    // The writer wrote this text; the browser's own safety copies of the page before it are not part of the story.
    await page.goto(kit.base() + "/", { waitUntil: "load" }).catch(() => {});
    await page.evaluate(() => { for (const k of Object.keys(localStorage)) if (/^scriobh:(draft|held):/.test(k)) localStorage.removeItem(k); }).catch(() => {});
    await work();
    // The card is up before the recording comes back, so the cut goes straight to it and then fades into the new page.
    if (title) await act.cardOn(title, sub);
    await rec.resume();
    if (title) await act.cardOff(2400);
  };
  // The poster: the frame as it is, without the caption or the drawn cursor, taken while the recording is paused (the
  // screen is the same either side, so the cut does not show).
  const poster = async (name) => {
    await rec.pause();
    await page.evaluate(() => { for (const id of ["vk-cursor", "vk-caption"]) { const e = document.getElementById(id); if (e) { e.dataset.was = e.style.opacity; e.style.transition = "none"; e.style.opacity = "0"; } } });
    await page.screenshot({ path: join(OUT, `${name}-poster.png`) });
    landingPoster(name);
    await page.evaluate(() => { for (const id of ["vk-cursor", "vk-caption"]) { const e = document.getElementById(id); if (e) { e.style.opacity = e.dataset.was || ""; e.style.transition = ""; } } });
    await rec.resume();
  };
  return { kit, A, ctx, page, rec, act, step, go, offCamera, boot, poster };
}

// The landing page shows each video as a poster that loads the player only when pressed (landing/films.js). Its copy
// of the poster is made here, 1280 wide and reduced to 256 colours, so remaking a video remakes its poster there too.
// After uploading a new cut, the video's id in landing/index.html (data-yt and the link) is the one thing to change.
const LANDING = { "book-from-scratch": "film-book.png", "revising-a-draft": "film-edit.png" };
function landingPoster(name) {
  if (!LANDING[name]) return;
  const r = spawnSync("ffmpeg", ["-v", "error", "-y", "-i", join(OUT, `${name}-poster.png`), "-vf", "scale=1280:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=256:stats_mode=single[p];[b][p]paletteuse=dither=none", join(repo, "landing/media", LANDING[name])], { encoding: "utf8" });
  if (r.status !== 0) throw new Error("the landing poster for " + name + ": " + r.stderr);
}

// Selects text in the editor with the mouse, from the first character of `from` to the last of `to` (default: from),
// the way a person drags across it. Returns the end point.
async function dragSelect(page, act, from, to = from) {
  const pts = await page.evaluate(([a, b]) => {
    const root = document.querySelector(".scriobh-prose");
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    const find = (s, last) => {
      for (let n = walk.firstChild() && walk.currentNode; n; n = walk.nextNode()) {
        const i = n.data.indexOf(s);
        if (i >= 0) { const r = document.createRange(); r.setStart(n, last ? i + s.length - 1 : i); r.setEnd(n, last ? i + s.length : i + 1); return r; }
      }
      return null;
    };
    walk.currentNode = root; const r1 = find(a, false);
    walk.currentNode = root; const r2 = find(b, true);
    if (!r1 || !r2) return null;
    r1.startContainer.parentElement.scrollIntoView({ block: "center" });
    const q1 = r1.getBoundingClientRect(), q2 = r2.getBoundingClientRect();
    return [q1.left + 1, q1.top + q1.height / 2, q2.right - 1, q2.top + q2.height / 2];
  }, [from, to]);
  if (!pts) throw new Error(`dragSelect: "${from}" is not in the editor`);
  await sleep(400); // the scroll above settles
  await act.moveXY(pts[0], pts[1], 250);
  await page.mouse.down();
  await act.moveXY(pts[2], pts[3], 120);
  await page.mouse.up();
  await sleep(500);
  return pts;
}

// Clicks in the middle of a phrase in the editor, which puts the caret there.
async function clickIn(page, act, phrase) {
  const pt = await page.evaluate((s) => {
    const root = document.querySelector(".scriobh-prose");
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      const i = n.data.indexOf(s);
      if (i < 0) continue;
      const r = document.createRange(); const mid = i + Math.floor(s.length / 2);
      r.setStart(n, mid); r.setEnd(n, mid + 1);
      const q = r.getBoundingClientRect();
      return [q.left + 1, q.top + q.height / 2];
    }
    return null;
  }, phrase);
  if (!pt) throw new Error(`clickIn: "${phrase}" is not in the editor`);
  await act.moveXY(pt[0], pt[1], 250);
  await page.mouse.down(); await sleep(70); await page.mouse.up();
  await sleep(350);
}

// Puts the caret at the very end of a paragraph that contains `text`, with a click there.
async function clickEndOf(page, act, text) {
  const p = page.locator(".scriobh-prose p", { hasText: text }).last();
  await p.scrollIntoViewIfNeeded();
  const box = await p.boundingBox();
  await act.moveXY(box.x + box.width - 4, box.y + box.height - 12, 250);
  await page.mouse.down(); await sleep(70); await page.mouse.up();
  await page.keyboard.press("End");
  await sleep(300);
}

const finish = async (kit, rec, name) => {
  const data = await rec.stop();
  const out = join(OUT, `${name}.mp4`);
  console.log(`video ${name}: encoding ${data.frames.filter((f) => f.file).length} frames`);
  const size = encode(data, out);
  const secs = (data.frames.at(-1).cut - data.frames.find((f) => f.file).t) / 1000;
  console.log(`video ${name}: ${out}  ${(size / 1e6).toFixed(1)} MB, about ${Math.round(secs)} s of recording before cuts`);
  rmSync(join(kit.tmp, "frames-" + name), { recursive: true, force: true });
};

// The book's structure and Canon, made through the REST ops (off camera).
async function seedStructure(A, project, { firstChapterId, partId }) {
  const ids = {};
  const mk = async (title, kind, parent, synopsis, target) => {
    const d = (await A("POST", `/api/v1/projects/${project.id}/docs`, { title, kind, parent_id: parent || undefined, synopsis_short: synopsis || undefined })).item;
    if (target) { const cur = (await A("GET", `/api/v1/docs/${d.id}`)).item; await A("PATCH", `/api/v1/docs/${d.id}`, { base_revision: cur.revision, target_words: target }); }
    return d.id;
  };
  for (const [pi, part] of B.PARTS.entries()) {
    const pid = pi === 0 && partId ? partId : await mk(part.title, "part", "", part.synopsis, part.target);
    ids[part.title] = pid;
    if (pi === 0 && partId) { const cur = (await A("GET", `/api/v1/docs/${pid}`)).item; await A("PATCH", `/api/v1/docs/${pid}`, { base_revision: cur.revision, synopsis_short: part.synopsis, target_words: part.target }); }
    for (const [ci, ch] of part.chapters.entries()) {
      ids[ch.title] = pi === 0 && ci === 0 && firstChapterId ? firstChapterId : await mk(ch.title, "chapter", pid, ch.synopsis, ch.target);
    }
  }
  return ids;
}
async function setText(A, id, content) {
  const cur = (await A("GET", `/api/v1/docs/${id}`)).item;
  await A("PATCH", `/api/v1/docs/${id}`, { base_revision: cur.revision, content });
}
async function seedEntities(A, canonId, skip = []) {
  for (const e of B.ENTITIES) {
    if (skip.includes(e.name)) continue;
    const { kind, name, ...rest } = e;
    await A("POST", `/api/v1/canons/${canonId}/entities`, { kind, name, ...rest });
  }
}
// Only what has been drafted goes into the compiled book.
async function compileOnlyDrafted(A, ids) {
  for (const part of B.PARTS.slice(1)) for (const ch of part.chapters) {
    const cur = (await A("GET", `/api/v1/docs/${ids[ch.title]}`)).item;
    await A("PATCH", `/api/v1/docs/${ids[ch.title]}`, { base_revision: cur.revision, include_in_compile: false });
  }
  for (const part of B.PARTS.slice(1)) {
    const cur = (await A("GET", `/api/v1/docs/${ids[part.title]}`)).item;
    await A("PATCH", `/api/v1/docs/${ids[part.title]}`, { base_revision: cur.revision, include_in_compile: false });
  }
}

// ------------------------------------------------------------------------------------------------ video 1
async function bookVideo() {
  const { kit, A, page, rec, act, step, go, offCamera, poster } = await setup("book");

  step("library");
  await go("/", "a[href='/ui/projects/new']");
  await act.moveXY(W / 2, H / 2, 100);
  await rec.start();
  await act.card(B.TITLE, "Writing a book from scratch in Scríobh", 3200);
  await act.caption("An empty library. Start a new book.");
  await act.hold(1800);

  step("new project");
  await act.click(page.locator("a[href='/ui/projects/new']").first(), { after: 900 });
  await page.locator("#np-title").waitFor();
  await act.click(page.locator("#np-title"));
  await act.type(B.TITLE);
  await act.click(page.locator("#np-author"));
  await act.type(B.AUTHOR);
  await page.selectOption("#np-kind", "novel");
  await act.hold(400);
  await act.click(page.locator("#np-language"));
  await page.keyboard.press(`${kit.MOD}+a`);
  await act.type("en-GB");
  const swatch = page.locator(`input[name=cover_color][value="${B.COLOR}" i]`);
  if (await swatch.count()) await act.click(swatch.locator("xpath=.."));
  await act.caption("");
  await act.click(page.getByRole("button", { name: "Create book" }), { after: 300 });
  await page.waitForURL(/\/p\/[^/]+$/, { timeout: 20000 });
  await page.locator(".scriobh-prose").waitFor();
  await page.evaluate(() => document.fonts.ready);
  const slug = new URL(page.url()).pathname.split("/")[2];
  const project = (await A("GET", "/api/v1/projects")).items.find((x) => x.slug === slug);
  if (!project) throw new Error("the new project is not in the list");
  const firstChapterId = (await A("GET", `/api/v1/projects/${project.id}/docs`)).order[0];
  await act.caption("A new book starts with one empty chapter");
  await act.hold(1800);

  step("name the first chapter");
  await act.click(page.locator("#doc-title"), { after: 300 });
  await page.locator("#doc-title").waitFor({ state: "visible" });
  await page.keyboard.press(`${kit.MOD}+a`);
  await act.type("Thaw");
  await act.press("Enter", 600);
  await act.caption("");

  step("outline: add a part");
  await act.click(page.getByRole("link", { name: "Arrange", exact: true }).first(), { after: 300 });
  await page.locator(".orow").first().waitFor();
  await sleep(500);
  await act.caption("Plan it: parts, chapters, a line for each");
  await page.selectOption("#o-add-kind", "part");
  await act.click(page.locator("#o-add-title"));
  await act.type(B.PARTS[0].title);
  await act.click(page.getByRole("button", { name: "Add to the end" }), { after: 300 });
  await kit.waitFor(async () => (await page.locator(".orow").count()) === 2, "the part to be added", 10000);
  const partId = await page.locator(".orow").nth(1).getAttribute("data-id");
  await sleep(700);
  step("outline: move the chapter into the part");
  await page.locator(`#o-${partId}`).focus();
  await act.moveTo(page.locator(`#o-${partId} .orow-title`), { pause: 300 });
  await act.press("Alt+ArrowUp", 1100);
  await kit.waitFor(async () => (await page.locator(".orow").first().getAttribute("data-id")) === partId, "the part to move up", 10000);
  await page.locator(`#o-${firstChapterId}`).focus();
  await act.moveTo(page.locator(`#o-${firstChapterId} .orow-title`), { pause: 300 });
  await act.press("Alt+ArrowRight", 1100);
  await kit.waitFor(async () => (await page.locator(`#o-${firstChapterId}`).getAttribute("data-parent")) === partId, "the chapter to go into the part", 10000);
  await sleep(600);

  step("outline: synopsis and target");
  const ch = B.PARTS[0].chapters[0];
  await act.click(page.locator(`#o-${firstChapterId} .orow-syn`), { after: 300 });
  await act.click(page.getByRole("button", { name: "Edit Thaw" }), { after: 400 });
  await act.click(page.getByLabel("Synopsis"));
  await act.type(ch.synopsis, { wpm: 95 });
  await act.click(page.getByLabel("Target words"));
  await act.type(String(ch.target));
  await act.click(page.getByRole("button", { name: "Save", exact: true }), { after: 300 });
  await kit.waitFor(async () => (await page.locator(`#o-${firstChapterId}`).innerText()).includes("of 1,300"), "the target to show", 10000);
  await act.hold(1500);
  await act.caption("");

  let ids;
  await offCamera("The rest of the outline", "Three parts and twelve chapters, each with a line and a target", async () => {
    ids = await seedStructure(A, project, { firstChapterId, partId });
    await go(`/p/${slug}/outline`, ".orow");
  });
  step("outline: the whole plan");
  await act.caption("The whole book, planned before a word of it is written");
  await act.moveXY(W * 0.62, H * 0.5, 600);
  await act.scroll(900, 4200);
  await act.hold(1200);
  await act.scroll(-900, 2400);
  await act.caption("");

  step("cards");
  await act.click(page.getByRole("link", { name: "Cards", exact: true }).first(), { after: 300 });
  await page.locator(".ccard").first().waitFor({ timeout: 15000 });
  await act.caption("Or as index cards, to move around");
  await act.hold(3200);
  await act.caption("");

  step("canon: make one");
  await act.click(page.getByRole("link", { name: "Characters & places", exact: true }).first(), { after: 600 });
  await act.caption("Keep the book's Canon beside it");
  const make = page.locator("summary", { hasText: "Make a new Canon for this project" });
  await act.click(make, { after: 500 });
  await page.locator("#pn-name").waitFor({ state: "visible" });
  await page.locator("#pn-name").fill("");
  await act.click(page.locator("#pn-name"));
  await act.type(B.CANON.name);
  await act.click(page.getByRole("button", { name: "Create it" }), { after: 600 });
  await page.locator("#primary .bigline a").waitFor({ timeout: 15000 });
  await act.hold(900);
  const canonHref = await page.locator("#primary .bigline a").first().getAttribute("href");
  const cslug = canonHref.split("/")[2];
  const canon = (await A("GET", "/api/v1/canons")).items.find((x) => x.name === B.CANON.name);
  if (!canon) throw new Error("the new Canon is not in the list");

  step("canon: the first entry");
  await go(`/c/${cslug}/entities`, "#ea-name");
  const ilse = B.ENTITIES[0];
  await act.click(page.locator("#ea-name"));
  await act.type(ilse.name);
  await act.press("Enter", 300);
  await page.getByText("The entity is added.").waitFor({ timeout: 15000 });
  await page.locator("#es-summary").waitFor();
  await act.click(page.locator("#es-summary"));
  await act.type(ilse.summary, { wpm: 110 });
  await act.click(page.getByRole("button", { name: "Save", exact: true }).first(), { after: 300 });
  await page.getByText("Saved.", { exact: true }).waitFor({ timeout: 10000 });
  await act.hold(1400);
  await act.caption("");

  await offCamera("The rest of the Canon", "Characters, places, factions and the machines", async () => {
    await seedEntities(A, canon.id, [ilse.name]);
    await go(`/c/${cslug}/entities`, "#ent-list");
  });
  step("canon: the list");
  await act.caption("People, places, factions and things, each a page");
  await act.moveXY(W * 0.5, H * 0.55, 500);
  await act.scroll(600, 3000);
  await act.hold(800);
  await act.click(page.locator("#ent-list a", { hasText: "The Sieve" }).first(), { after: 900 });
  await act.hold(2600);
  await act.caption("");

  step("goal");
  await go(`/p/${slug}/goals`, "#g-daily");
  await act.caption("Set a daily goal");
  await act.click(page.locator("#g-daily"));
  await page.keyboard.press(`${kit.MOD}+a`);
  await act.type(String(B.DAILY_GOAL));
  await act.press("Enter", 300);
  await page.getByText("Daily target saved.").waitFor({ timeout: 10000 });
  await act.hold(1500);
  await act.caption("");

  step("write: the first sentence");
  await go(`/p/${slug}/d/${firstChapterId}`, ".scriobh-prose");
  await page.waitForFunction(() => window.scriobh && window.scriobh.inspector);
  await page.evaluate(() => window.scriobh.inspector.close());
  await sleep(400);
  await act.caption("Write. Nothing moves while you type.");
  await act.click(page.locator(".scriobh-prose"), { after: 300 });
  await act.type(B.TYPED_OPENING, { wpm: 70 });
  await act.press("Enter", 400);
  await act.caption("");
  await kit.waitFor(async () => (await page.locator("#save-state").getAttribute("data-state")) === "saved", "the chapter to be saved", 15000);

  const full = B.chapterText(B.PARTS[0].chapters[0]);
  const cutAt = full.indexOf(B.TYPED_CONTINUATION);
  if (cutAt < 0) throw new Error("the typed continuation is not in 01-thaw.md");
  await offCamera("A few pages later", "", async () => {
    await setText(A, firstChapterId, full.slice(0, cutAt).trimEnd() + "\n");
    await go(`/p/${slug}/d/${firstChapterId}`, ".scriobh-prose");
    await page.evaluate(() => window.scriobh.inspector.close());
    // Names from the Canon are marked a little after the entries exist.
    await page.locator(".scriobh-prose .mention").first().waitFor({ timeout: 45000 });
    await page.locator(".scriobh-prose p").last().scrollIntoViewIfNeeded();
    await sleep(600);
  });

  step("write: the continuation");
  await clickEndOf(page, act, "had not been rehearsed.");
  await act.press("Enter", 300);
  await act.caption("Every word counts towards today's goal");
  await act.type(B.TYPED_CONTINUATION, { wpm: 75 });
  await act.caption("");
  await kit.waitFor(async () => /Today [\d,]+ of/.test(await page.locator("#st-today").innerText()), "today's count to show", 15000);
  await poster("book-from-scratch");
  await act.moveTo(page.locator("#st-today"), { pause: 1600 });

  step("write: a name from the Canon");
  const mention = page.locator(".scriobh-prose .mention", { hasText: "Kessandry" }).first();
  await act.caption("Names from the Canon are marked as you write");
  await act.moveTo(mention, { pause: 300 });
  await page.locator("#men-card").waitFor({ state: "visible", timeout: 8000 });
  await act.hold(3000);
  await act.press("Escape", 300);
  await act.caption("");

  await offCamera("Part One, drafted", "Four chapters, about five thousand words", async () => {
    await setText(A, firstChapterId, full);
    for (const c of B.PARTS[0].chapters.slice(1)) await setText(A, ids[c.title], B.chapterText(c));
    await compileOnlyDrafted(A, ids);
    await go(`/p/${slug}/outline`, ".orow");
  });
  step("outline: progress");
  await act.caption("The outline shows how far each chapter has come");
  await act.moveXY(W * 0.6, H * 0.45, 600);
  await act.hold(3600);
  await act.caption("");

  step("compile: EPUB");
  await act.click(page.getByRole("link", { name: "Finish", exact: true }).first(), { after: 300 });
  await page.locator("#cmp-preset option").first().waitFor({ state: "attached" });
  await sleep(500);
  await act.caption("Make the book");
  await act.moveTo(page.locator("#cmp-preset"), { pause: 300 });
  await page.selectOption("#cmp-preset", "epub3");
  await sleep(600);
  await act.click(page.getByRole("button", { name: "Preview", exact: true }), { after: 300 });
  await page.locator("#cmp-status").filter({ hasText: /The preview is ready/ }).waitFor({ timeout: 60000 });
  await sleep(800);
  await act.hold(1800);
  for (let i = 0; i < 3; i++) { if (await page.locator("#cmp-next").isEnabled()) await act.click(page.locator("#cmp-next"), { after: 1300 }); }
  await act.caption("An EPUB, ready for a reader");
  const [dl] = await Promise.all([page.waitForEvent("download", { timeout: 60000 }), act.click(page.locator("#cmp-download"), { after: 200 })]);
  void dl;
  await page.locator("#cmp-manifest:not([hidden])").waitFor({ timeout: 30000 });
  await act.hold(2600);

  step("compile: paperback");
  await act.caption("Or a paperback PDF, with notes for the printer");
  await act.moveTo(page.locator("#cmp-preset"), { pause: 300 });
  await page.selectOption("#cmp-preset", "print-6x9");
  await sleep(600);
  // Enough pages to reach the first chapter: the title, the copyright page, the contents, the part, the chapter.
  const most = await page.locator("#cmp-show option").evaluateAll((os) => os.map((o) => o.value).filter((v) => /^\d+$/.test(v)).sort((x, y) => y - x)[0]);
  if (most) { await act.moveTo(page.locator("#cmp-show"), { pause: 200 }); await page.selectOption("#cmp-show", most); }
  await act.click(page.getByRole("button", { name: "Preview", exact: true }), { after: 300 });
  await page.locator("#cmp-status").filter({ hasText: /The preview is ready/ }).waitFor({ timeout: 90000 });
  await sleep(800);
  // Page on until the first page of Chapter 1 (page 3 of the body: the part's page and its blank back come first).
  for (let i = 0; i < 12 && !/numbered 3,/.test(await page.locator("#cmp-pos").innerText()); i++) {
    const was = await page.locator("#cmp-pos").innerText();
    await act.click(page.locator("#cmp-next"), { after: 200 });
    await kit.waitFor(async () => (await page.locator("#cmp-pos").innerText()) !== was, "the next page", 10000);
    await act.hold(900);
  }
  if (!/numbered 3,/.test(await page.locator("#cmp-pos").innerText())) throw new Error("the paperback preview did not reach Chapter 1: " + (await page.locator("#cmp-pos").innerText()));
  await act.hold(1200);
  await act.hold(1500);
  await act.caption("");

  step("end");
  await act.card("Scríobh", "From the first chapter to the finished book. Free and open source, on your own computer.", 4200);
  await finish(kit, rec, "book-from-scratch");
  return kit;
}

// ------------------------------------------------------------------------------------------------ video 2
async function editVideo() {
  const { kit, A, page, rec, act, step, go, poster } = await setup("edit");

  // Off camera, before the recording starts: the book as the first video left it, with Part One drafted.
  step("seed the book");
  const project = (await A("POST", "/api/v1/projects", { title: B.TITLE, kind: "novel", language: "en-GB", author_name: B.AUTHOR, subtitle: B.SUBTITLE, cover_color: B.COLOR, word_goal: 90000 })).item;
  const firstChapterId = (await A("GET", `/api/v1/projects/${project.id}/docs`)).order[0];
  const ids = await seedStructure(A, project, {});
  await A("POST", `/api/v1/docs/${firstChapterId}/trash`); // the empty chapter every new project starts with
  for (const part of B.PARTS) for (const c of part.chapters) if (c.file) await setText(A, ids[c.title], B.chapterText(c));
  await compileOnlyDrafted(A, ids);
  const canonRec = (await A("POST", "/api/v1/canons", { name: B.CANON.name, kind: "fiction", description: B.CANON.description })).item;
  await seedEntities(A, canonRec.id);
  await A("PUT", `/api/v1/projects/${project.id}/canon`, { canon_id: canonRec.id });
  await A("PUT", `/api/v1/projects/${project.id}/goals`, { kind: "daily", target_words: B.DAILY_GOAL });
  const slug = project.slug;
  const figure = ids["The Figure"];

  // Part One went in through the ops a minute ago, so the status bar would count it all as today's writing. That count
  // belongs to the seeding, not to anything the video shows, so this video leaves it out.
  // (Through the element's style: the page's policy refuses an added <style> element.)
  await page.context().addInitScript(() => addEventListener("DOMContentLoaded", () => {
    const hide = () => { const e = document.getElementById("st-today"); if (e && e.style.visibility !== "hidden") e.style.visibility = "hidden"; };
    hide();
    new MutationObserver(hide).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["hidden", "style"] });
  }));

  step("library");
  await go("/", `a[href="/p/${slug}"]`);
  await act.moveXY(W / 2, H * 0.7, 100);
  await rec.start();
  await act.card("Revising a draft", `${B.TITLE}, Part One: four chapters, about five thousand words`, 3400);
  await act.click(page.locator(`a[href="/p/${slug}"]`).first(), { after: 600 });
  await page.locator(".scriobh-prose").waitFor();
  await page.waitForFunction(() => window.scriobh && window.scriobh.inspector);

  step("open chapter 2");
  await act.caption("Part One is drafted. Time to revise.");
  await act.click(page.locator(`#tree a.tree-link[href="/p/${slug}/d/${figure}"]`), { after: 400 });
  await page.waitForURL(new RegExp(`/d/${figure}$`));
  await page.locator(".scriobh-prose p", { hasText: "The procedure for taking the Measure" }).waitFor();
  await page.waitForFunction(() => window.scriobh && window.scriobh.inspector);
  await act.hold(1800);

  step("keep a version");
  await act.caption("Keep a version before you start cutting");
  if (!(await page.locator("#inspector.is-open").count())) await act.click(page.locator("#insp-open"));
  await act.click(page.locator("#itab-versions"), { after: 500 });
  await page.locator("#ipanel-versions .ver-now").waitFor({ timeout: 10000 });
  await act.click(page.getByLabel("Name for this version"));
  await act.type("First draft");
  await act.click(page.getByRole("button", { name: "Keep a version now" }), { after: 600 });
  await page.locator("#ipanel-versions .ver-item", { hasText: "First draft" }).first().waitFor({ timeout: 10000 });
  await act.hold(1600);
  await act.caption("");

  step("comment");
  await act.caption("Leave yourself notes as you read");
  await dragSelect(page, act, "known to drift after long storage");
  await act.press("Alt+Shift+KeyM", 500);
  await page.locator("#cw-sel").waitFor({ timeout: 8000 });
  await act.type("Plant this earlier. Corrie should mention the drift in chapter 1, so it lands here.", { wpm: 90 });
  await act.press(`${kit.MOD}+Enter`, 600);
  await page.locator(".rv-card", { hasText: "Plant this earlier" }).first().waitFor({ timeout: 10000 });
  await act.hold(2200);
  await act.caption("");

  step("cut a sentence");
  await act.caption("Cut what doesn't earn its place");
  const flab = page.locator(".scriobh-prose p", { hasText: "deep and profound sense of unease" }).first();
  await flab.scrollIntoViewIfNeeded();
  await sleep(400);
  await dragSelect(page, act, "She felt a deep and profound", "you know that it is not right.");
  await act.hold(900);
  await act.press("Backspace", 300);
  await act.press("Backspace", 700);
  await kit.waitFor(async () => !(await page.locator(".scriobh-prose").innerText()).includes("deep and profound"), "the sentence to be cut", 5000);
  await act.hold(1200);
  await act.caption("");

  step("ghost a paragraph");
  await act.caption("Not sure about a passage? Ghost it: dimmed, never deleted");
  await dragSelect(page, act, "The grain ration had been tied", "slept through the consequences.");
  await act.hold(700);
  await act.press("Alt+Shift+KeyG", 600);
  await page.locator(".scriobh-prose .scriobh-ghost").first().waitFor({ timeout: 8000 });
  await act.press("ArrowRight", 300); // the selection goes and the ghost shows
  await act.hold(2600);
  await act.caption("");

  step("alternatives");
  const sentence = "It was, in a sense, the only thing on Kessandry that remembered what the sun used to be.";
  await act.caption("Try other wordings in place");
  await dragSelect(page, act, "It was, in a sense, the only thing", "what the sun used to be.");
  await act.press("Alt+Shift+KeyA", 500);
  await page.locator("#alt-pop").waitFor({ timeout: 8000 });
  const scope = page.locator('#alt-pop input[value="sentence"]');
  if (await scope.count()) await act.click(scope, { after: 300 });
  await act.click(page.locator("#alt-pop textarea"));
  await act.type("It was the only thing on Kessandry that still knew how bright the sun had been.", { wpm: 85 });
  await act.press("Enter", 600);
  await page.locator("#alt-pop").waitFor({ state: "detached", timeout: 8000 });
  await page.locator(".scriobh-prose .scriobh-alt").first().waitFor({ timeout: 8000 });
  await page.evaluate(() => window.scriobh.revising.open("alts")); // the Revising sheet: Other wordings
  await page.locator("#revising[open] #ipanel-alts .ap-card").first().waitFor({ timeout: 8000 });
  await act.hold(600);
  const add = page.locator("#ipanel-alts .ap-card .ap-add input").first();
  await act.click(add);
  await act.type("Of everything on Kessandry, only the Standard remembered the old sun.", { wpm: 85 });
  await act.press("Enter", 800);
  await act.click(page.locator("#rev-close"), { after: 400 });
  await act.caption("Cycle through them; the first wording is never lost");
  await clickIn(page, act, "the only thing on");
  const ks = ["Alt+Shift+KeyN", "Alt+Shift+KeyN", "Alt+Shift+KeyN"];
  for (const [i, k] of ks.entries()) {
    const before = await page.locator(".scriobh-prose .scriobh-alt").first().innerText();
    await act.press(k, 300);
    await kit.waitFor(async () => (await page.locator(".scriobh-prose .scriobh-alt").first().innerText()) !== before, "the next wording to show", 5000);
    await act.hold(1500);
    if (i === 1) await poster("revising-a-draft"); // the second wording showing, the panel beside it
  }
  await act.hold(800);
  await act.caption("");
  void sentence;

  step("rewrite a line");
  await act.caption("Or just rewrite it");
  await dragSelect(page, act, "Numbers didn’t.");
  await act.hold(500);
  await act.type("Numbers never did.", { wpm: 70 });
  await act.hold(1200);
  await act.caption("");

  step("the Canon beside the page");
  await act.caption("Check the Canon without leaving the page");
  const standard = page.locator(".scriobh-prose .mention", { hasText: "Standard" }).first();
  await standard.waitFor({ timeout: 45000 });
  await act.moveTo(standard, { pause: 300 });
  await page.keyboard.down("ControlOrMeta");
  await page.mouse.down(); await sleep(80); await page.mouse.up();
  await page.keyboard.up("ControlOrMeta");
  await page.locator("#lk-entry").waitFor({ timeout: 10000 });
  await act.hold(3000);
  await act.caption("");

  step("compare");
  await act.caption("See exactly what changed since the first draft");
  await kit.waitFor(async () => (await page.locator("#save-state").getAttribute("data-state")) === "saved", "the chapter to be saved", 15000);
  await act.click(page.locator("#itab-versions"), { after: 600 });
  const kept = page.locator("#ipanel-versions .ver-item", { hasText: "First draft" }).first();
  await kept.waitFor({ timeout: 10000 });
  await act.click(kept.getByRole("button", { name: /^Compare the version/ }), { after: 600 });
  await page.locator("#cmp-page").waitFor({ timeout: 10000 });
  await act.hold(1200);
  const firstDel = page.locator("#cmp-page del").first();
  if (await firstDel.count()) await act.moveTo(firstDel, { pause: 1800 });
  await act.moveXY(W - 160, H * 0.55, 300);
  await act.scroll(500, 2600);
  await act.hold(2000);
  await act.press("Escape", 400); // back to the text: the page was read only
  await act.caption("");

  step("reading view");
  await go(`/p/${slug}/read/${figure}`, "#read-stream");
  await act.caption("Read it the way a reader will, notes in the margin");
  await act.moveXY(W * 0.45, H * 0.5, 400);
  await act.scroll(1400, 4200);
  await act.hold(1500);
  await act.caption("");

  step("search the book");
  await go(`/p/${slug}/search`, "#search-q");
  await act.caption("Find every place a thing is mentioned");
  await act.click(page.locator("#search-q"));
  await act.type("Standard");
  await act.press("Enter", 300);
  await page.locator(".result").first().waitFor({ timeout: 15000 });
  await act.moveXY(W * 0.45, H * 0.55, 400);
  await act.hold(1200);
  await act.scroll(500, 2400);
  await act.hold(1500);
  await act.caption("");

  step("manuscript for an editor");
  await go(`/p/${slug}/compile`, "#cmp-preset");
  await page.locator("#cmp-preset option").first().waitFor({ state: "attached" });
  await act.caption("Send it to an editor as a standard manuscript");
  await act.moveTo(page.locator("#cmp-preset"), { pause: 300 });
  await page.selectOption("#cmp-preset", "shunn-us");
  await sleep(600);
  await act.click(page.getByRole("button", { name: "Preview", exact: true }), { after: 300 });
  await page.locator("#cmp-status").filter({ hasText: /The preview is ready/ }).waitFor({ timeout: 60000 });
  await sleep(800);
  for (let i = 0; i < 2; i++) { if (await page.locator("#cmp-next").isEnabled()) await act.click(page.locator("#cmp-next"), { after: 1500 }); }
  const [dl] = await Promise.all([page.waitForEvent("download", { timeout: 60000 }), act.click(page.locator("#cmp-download"), { after: 200 })]);
  void dl;
  await page.locator("#cmp-manifest:not([hidden])").waitFor({ timeout: 30000 });
  await act.hold(2400);
  await act.caption("");

  step("end");
  await act.card("Scríobh", "From the first chapter to the finished book. Free and open source, on your own computer.", 4200);
  await finish(kit, rec, "revising-a-draft");
  return kit;
}

const kits = [];
if (wantBook) kits.push(await bookVideo());
if (wantEdit) kits.push(await editVideo());
for (const k of kits) { try { await k.browser.close(); } catch { /* gone */ } try { await k.srv.stop(); } catch { /* gone */ } rmSync(k.tmp, { recursive: true, force: true }); }
console.log(`videos: done, in ${OUT}`);
process.exit(0);
