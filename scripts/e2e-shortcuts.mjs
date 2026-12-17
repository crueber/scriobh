#!/usr/bin/env node
// The keyboard shortcuts window (F-1250 to F-1252), in a real Chromium.
//
//   node scripts/e2e-shortcuts.mjs [--only substring] [--shots DIR]
//
// It opens from the header icon, from ? and from the palette; it does not open from a ? typed in the editor, the Markdown source or
// a text field; the focus stays inside it and goes back to where it came from; a phone reaches it through the account menu with the
// keyboard alone, in one column that scrolls inside the dialog; the caps are the Mac's signs or Ctrl, Shift and Alt by the page's own
// navigator.platform; both themes read well; and what the window says is what the page does: every Alt+Shift key in it is claimed in
// scriobh.chords and every claim is in it.
import { mkdirSync } from "node:fs";
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { desktopEnv, launchToken, startServer } from "./harness.mjs";
import { join } from "node:path";
import { startFake } from "./fake-ai.mjs";

const kit = await createKit("e2e-shortcuts", { env: { SCRIOBH_SECRET_KEY: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", SCRIOBH_AI_RATE_PER_MIN: "1000" } });
kit.deadline(8 * 60 * 1000);
const arg = (n) => (process.argv.includes(n) ? process.argv[process.argv.indexOf(n) + 1] : "");
kit.only = arg("--only");
const shots = arg("--shots");
if (shots) mkdirSync(shots, { recursive: true });
const { api, waitFor, sleep, MOD } = kit;
const base = () => kit.base();
const fake = await startFake();
const wren = await kit.signedIn();
const ada = await kit.signedIn({ viewport: { width: 1000, height: 800 } }, "admin@dev.scriobh");
const main = wren.ctx, pg = wren.page;
kit.main = pg;
let book, bookAI, doc, docAI;
const TEXT = "The harbour was very quiet. Mara counted the boats twice.\n\nThe tide turned.\n";

const dialog = (page) => page.locator("#dialog");
const opened = (page) => page.evaluate(() => !!document.querySelector("#dialog[open] .kb"));
const waitOpen = (page, what) => waitFor(() => opened(page), what);
const inDialog = (page) => page.evaluate(() => { const a = document.activeElement; return !!(a && a.closest && a.closest("#dialog[open]")); });
const activeDesc = (page) => page.evaluate(() => { const a = document.activeElement; return a ? (a.id ? "#" + a.id : "") + "|" + a.tagName + "|" + (a.className || "") + "|" + (a.getAttribute("aria-label") || a.dataset.cmd || a.textContent.slice(0, 30)) : "none"; });
const openWrite = async (page, p, d) => {
  await page.goto(`${base()}/p/${p.slug}/d/${d}`);
  await page.waitForSelector(".scriobh-prose");
  await waitFor(() => page.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.tools && window.scriobh.alts)), "the page's scripts to load", 10000);
  await sleep(150);
};
const noSideways = async (page, what) => eq(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth), false, `${what}: no sideways scroll`);
// A context for another platform, signed in as the same person; the page reads navigator.platform.
const platformContext = async (platform, opts = {}) => {
  const c = await kit.newContext({ viewport: { width: 1280, height: 800 }, ...opts });
  await c.addCookies(await main.cookies());
  await c.addInitScript((p) => { Object.defineProperty(navigator, "platform", { get: () => p }); }, platform);
  const page = await c.newPage();
  kit.watch(page, platform);
  return { c, page };
};
const caps = (page, row) => page.evaluate((r) => [...document.querySelectorAll(`#dialog .kb-row[data-row="${r}"] .kb-alt:not([hidden])`)].map((a) => [...a.querySelectorAll("kbd")].map((k) => (k.querySelector("[aria-hidden]") || k).textContent).join("|")), row);
// WCAG contrast of an element's text on what is behind it.
const contrast = (page, sel) => page.evaluate((s) => {
  const parse = (c) => { const m = c.match(/rgba?\(([^)]+)\)/); const v = m[1].split(/[ ,\/]+/).filter(Boolean).map(Number); return { r: v[0], g: v[1], b: v[2], a: v.length > 3 ? v[3] : 1 }; };
  const lum = (c) => { const f = (x) => { x /= 255; return x <= 0.03928 ? x / 12.92 : Math.pow((x + 0.055) / 1.055, 2.4); }; return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b); };
  const el = document.querySelector(s);
  if (!el) return -1;
  let bg = null;
  for (let e = el; e && !bg; e = e.parentElement) { const c = parse(getComputedStyle(e).backgroundColor); if (c.a > 0.99) bg = c; }
  const fg = parse(getComputedStyle(el).color);
  const a = lum(fg), b = lum(bg || { r: 255, g: 255, b: 255 });
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}, sel);

await kit.test("setup: a provider that stays local, a book with AI off and a book with AI on, and a chapter in each", async () => {
  const pv = await api(ada.ctx, "POST", "/api/v1/ai/providers", { kind: "openai_compatible", name: "Fake", base_url: fake.base, local: true, default_model: "fake-model", scope: "instance" });
  ok(pv.status < 300, "provider: " + JSON.stringify(pv.json));
  const mk = async (title) => {
    const p = (await api(main, "POST", "/api/v1/projects", { title, kind: "novel" })).json.item;
    const d = (await api(main, "GET", `/api/v1/projects/${p.id}/docs`)).json.order[0];
    const cur = (await api(main, "GET", `/api/v1/docs/${d}`)).json.item;
    const put = await api(main, "PATCH", `/api/v1/docs/${d}`, { base_revision: cur.revision, title: "Harbour", content: TEXT });
    ok(put.status === 200, "seed: " + put.status);
    return [p, d];
  };
  [book, doc] = await mk("Keys plain");
  ok((await api(main, "POST", `/api/v1/projects/${book.id}/docs`, { title: "Second", kind: "chapter", content: "More words.\n" })).status < 300, "a second chapter, so that there is a next one");
  [bookAI, docAI] = await mk("Keys with AI");
  const pol = await api(main, "PUT", `/api/v1/projects/${bookAI.id}/ai/policy`, { mode: "ask", providers: [pv.json.item.id], actions: ["selection", "alternatives", "chat", "critique", "summaries", "continuity", "extraction", "lab"] });
  ok(pol.status < 300, "policy: " + JSON.stringify(pol.json));
});

await kit.test("the header icon is there at 1280 px, named, and opens the window with the page's own sections first; Esc closes it and focus goes back to the icon", async () => {
  await pg.goto(`${base()}/`);
  await pg.waitForSelector("#palette", { state: "attached" });
  await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  const icon = pg.locator(".topbar .kb-open");
  eq(await icon.isVisible(), true, "the icon is visible");
  eq(await icon.getAttribute("aria-label"), "Keyboard shortcuts", "its name");
  eq(await icon.getAttribute("aria-keyshortcuts"), "Shift+/", "its key, in ARIA's words (a ? is Shift and the slash)");
  eq(await icon.evaluate((e) => e.nextElementSibling.matches("[data-palette-open]")), true, "it sits before the palette hint");
  eq(await pg.locator("#dialog").evaluate((d) => d.open), false, "closed to begin with");
  // nothing is fetched until it is asked for
  const asked = [];
  const code = [];
  pg.on("request", (r) => { if (r.url().includes("/ui/shortcuts")) asked.push(r.url()); else if (/shortcuts[^/]*\.js/.test(r.url())) code.push(r.url()); });
  eq(code.length, 0, "the window's script has not been fetched with the page");
  await icon.focus();
  await pg.keyboard.press("Enter");
  await waitOpen(pg, "the window to open from the icon");
  eq(asked.length, 1, "one request, made on first use");
  eq(code.length, 1, "and the window's script was fetched then, once");
  eq(await pg.locator("#dialog").getAttribute("aria-labelledby"), "dialog-title", "the dialog is named by its title");
  eq(await pg.locator("#dialog-title").innerText(), "Keyboard shortcuts", "its title");
  eq(await activeDesc(pg), "#kb-t-everywhere|BUTTON||Everywhere", "focus is on the active tab (the library's, Everywhere)");
  const heads = await pg.locator("#dialog [role=tabpanel]:not([hidden]) .kb-group h3").evaluateAll((h) => h.map((x) => x.textContent.replace(/\s+/g, " ").trim()));
  ok(/^Palette and help On this page$/.test(heads[0]), "the library's own section is first, marked: " + heads[0]);
  ok((await pg.locator("#dialog [role=tab]").count()) >= 5, "the window has its tabs");
  const marks = await pg.locator("#dialog .kb-group.is-here h3").evaluateAll((h) => h.map((x) => x.textContent.replace(/\s+/g, " ").trim()));
  ok(marks.length === 1 && /^Palette and help On this page$/.test(marks[0]), "the Everywhere tab is the one marked on the library, and only its section: " + marks.join(" / "));
  ok((await pg.locator("#dialog .kb-lede").innerText()).includes("Ctrl on Windows and Linux, Command on a Mac."), "the lede says which key is which");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "Esc to close it");
  eq(await activeDesc(pg), await icon.evaluate((e) => (e.id ? "#" + e.id : "") + "|" + e.tagName + "|" + e.className + "|" + e.getAttribute("aria-label")), "focus is back on the icon");
  // the second time it comes from the page's memory
  await icon.click();
  await waitOpen(pg, "the window again");
  eq(asked.length, 1, "the second opening asks for nothing");
  eq(code.length, 1, "nor for the script");
  await pg.keyboard.press("Escape");
});

await kit.test("? opens it from the library and from the outline (the outline's own keys first), and not while typing", async () => {
  await pg.goto(`${base()}/`);
  await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  await pg.locator("main").click({ position: { x: 5, y: 5 } });
  await pg.keyboard.press("Shift+Slash");
  await waitOpen(pg, "? to open it in the library");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "close");
  await pg.goto(`${base()}/p/${book.slug}/outline`);
  await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  await pg.keyboard.press("Shift+Slash");
  await waitOpen(pg, "? to open it in the outline");
  const first = await pg.locator("#dialog [role=tabpanel]:not([hidden]) .kb-group h3").first().innerText();
  ok(/^Outline/.test(first) && /On this page/.test(first), "the outline's keys come first: " + first);
  ok((await pg.locator("#dialog .kb-row").count()) > 40, "and the rest follow");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "close");
  // a text field: the search page's box takes the question mark
  await pg.goto(`${base()}/search`);
  await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  const box = pg.locator("main input[type=search], main input[name=q], main input[type=text]").first();
  await box.click();
  await pg.keyboard.type("why?");
  eq(await box.inputValue(), "why?", "the ? is typed into a text box");
  eq(await opened(pg), false, "and does not open the window");
  // the palette's own box
  await pg.keyboard.press(`${MOD}+k`);
  await pg.locator("#palette-input").waitFor();
  await pg.keyboard.type("?");
  eq(await pg.locator("#palette-input").inputValue(), "?", "the palette's box takes it too");
  eq(await opened(pg), false, "the window stays shut");
  await pg.keyboard.press("Escape");
});

await kit.test("in the editor and in the Markdown source a ? is a question mark; the palette and the icon are the way in", async () => {
  await openWrite(pg, book, doc);
  await pg.locator(".scriobh-prose").click();
  await pg.keyboard.press(`${MOD}+End`);
  await pg.keyboard.type(" Why?");
  await sleep(150);
  eq(await opened(pg), false, "the window did not open from the editor");
  eq(await pg.evaluate(() => window.scriobh.write.editor.getMarkdown().includes("Why?")), true, "the ? is in the text");
  await pg.evaluate(() => window.scriobh.write.editor.toggleSource());
  const src = pg.locator(".scriobh-source:not([hidden])");
  await src.waitFor();
  await src.click();
  await pg.keyboard.type("Really?");
  eq(await opened(pg), false, "nor from the Markdown source");
  eq(await src.inputValue().then((v) => v.includes("Really?")), true, "where it is typed");
  await pg.evaluate(() => window.scriobh.write.editor.toggleSource());
  await pg.locator(".scriobh-prose").click();
  // the palette: Mod+Shift+P inside the editor
  await pg.keyboard.press(`${MOD}+Shift+p`);
  await pg.locator("#palette-input").fill("keyboard");
  const row = pg.locator("#palette-list [role=option]").first();
  const t = await row.innerText();
  ok(t.includes("Keyboard shortcuts") && t.trim().endsWith("?"), "the palette lists it, with its key: " + t);
  await pg.keyboard.press("Enter");
  await waitOpen(pg, "the palette command to open it");
  const heads = await pg.locator("#dialog [role=tabpanel]:not([hidden]) .kb-group h3").evaluateAll((h) => h.map((x) => x.textContent.replace(/\s+/g, " ").trim()));
  ok(/^Writing and format On this page$/.test(heads[0]), "the writing view's keys come first: " + heads.join(" / "));
  ok(!heads.some((h) => /Writing partner/.test(h)), "no writing partner while AI is off");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "close");
  eq(await pg.evaluate(() => document.activeElement.classList.contains("scriobh-prose")), true, "focus is back in the text");
  // the icon, with the caret in the text
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "the icon to open it on the writing page");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "close");
  eq(await pg.evaluate(() => window.scriobh.write.editor.getMarkdown().includes("Why?")), true, "the text is as it was");
});

await kit.test("focus stays inside it, Tab and Shift+Tab wrap, and the background cannot be reached", async () => {
  await pg.goto(`${base()}/`);
  await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "open");
  for (let i = 0; i < 6; i++) { await pg.keyboard.press("Tab"); ok(await inDialog(pg), `Tab ${i + 1} left the dialog: ${await activeDesc(pg)}`); }
  for (let i = 0; i < 8; i++) { await pg.keyboard.press("Shift+Tab"); ok(await inDialog(pg), `Shift+Tab ${i + 1} left the dialog: ${await activeDesc(pg)}`); }
  eq(await pg.evaluate(() => { const b = document.querySelector("main"); return b.closest("[inert]") !== null || !!document.querySelector("dialog[open]:modal"); }), true, "the page behind is out of reach");
  eq(await pg.locator("#dialog .dialog-close").evaluate((b) => b.getAttribute("aria-label")), "Close", "the Close button is named");
  await pg.locator("#dialog .dialog-close").click();
  await waitFor(async () => !(await opened(pg)), "Close to close it");
  eq(await pg.evaluate(() => document.activeElement.classList.contains("kb-open")), true, "focus returns to the icon after a click on Close");
  // a click on the backdrop closes it too
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "open again");
  await pg.mouse.click(5, 400);
  await waitFor(async () => !(await opened(pg)), "a click outside to close it");
});

await kit.test("the words come from the catalogue: every row has its words, and no key appears that the registry does not have", async () => {
  await openWrite(pg, bookAI, docAI);
  await pg.keyboard.press("Escape");
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "open with AI on");
  const rows = await pg.locator("#dialog .kb-row").evaluateAll((r) => r.map((x) => ({ id: x.dataset.row, words: x.querySelector("dt").textContent.trim(), keys: x.querySelectorAll("kbd").length, tap: x.querySelector(".kb-or") && !x.querySelector("kbd") ? 1 : 0 })));
  ok(rows.length >= 55, "rows: " + rows.length);
  ok(rows.every((r) => r.words && !/^kb\./.test(r.words) && (r.keys > 0 || r.tap)), "a row has no words or no keys (the dot is a tap, and says Tap): " + JSON.stringify(rows.find((r) => !r.words || /^kb\./.test(r.words) || !(r.keys || r.tap))));
  await pg.locator('#dialog [role=tab][data-tab="revising"]').click(); // the writing partner's keys are on the Revising tab
  const heads = await pg.locator("#dialog [role=tabpanel]:not([hidden]) .kb-group h3").evaluateAll((h) => h.map((x) => x.textContent.replace(/\s+/g, " ").trim()));
  ok(heads.some((h) => /^Writing partner On this page$/.test(h)), "the writing partner's keys are there when AI is on: " + heads.join(" / "));
  ok(heads.indexOf("Palette and help") === -1, "the application's keys are on the Everywhere tab, not in the Revising panel");
  const none = await pg.evaluate(() => [...document.querySelectorAll("#dialog *")].filter((e) => e.hasAttribute("style")).length);
  eq(none, 0, "no style attribute in the dialog");
  // what it says is what the page does: every Alt+Shift key in it is claimed, and every claim is in it
  const said = await pg.evaluate(() => [...document.querySelectorAll("#dialog .kb-alt")].map((a) => [...a.querySelectorAll("kbd")]).filter((k) => k.length === 3 && k[0].dataset.k === "Alt" && k[1].dataset.k === "Shift").map((k) => "Key" + k[2].textContent));
  // the writing partner's second chord is claimed when its script arrives, on first use: use it, as a writer does
  await pg.keyboard.press("Escape");
  await pg.locator(".scriobh-prose").click();
  await pg.keyboard.press("Alt+Shift+KeyI");
  await pg.locator("dialog.ai-menu").waitFor();
  await waitFor(() => pg.evaluate(() => !!window.scriobh.chords.KeyJ), "ai.js to claim its chord");
  await pg.keyboard.press("Escape");
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "the window again");
  const claimed = await pg.evaluate(() => Object.keys(window.scriobh.chords).filter((k) => k !== "clash"));
  eq(await pg.evaluate(() => window.scriobh.chords.clash.length), 0, "no chord is claimed twice");
  // The link's Alt+Shift+K is the editor's own keymap (Editor in the registry), so it is in the window and not in scriobh.chords.
  eq(said.filter((c) => c !== "KeyK").sort().join(","), claimed.slice().sort().join(","), "the Alt+Shift keys of the window and the keys the page claims are the same set (AI on), the editor's link key aside");
  ok(said.includes("KeyK"), "the link's Alt+Shift+K is in the window (the editor's keymap takes it)");
  ok(said.length === 15, "fifteen of them (the Canon tab's and the Comments tab's are two, the link's is the editor's, focus mode's Alt+Shift+F is one, the view of the book's Alt+Shift+E is one, and a new chapter's Alt+Shift+D is one): " + said.join(","));
  await pg.keyboard.press("Escape");
  await openWrite(pg, book, doc);
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "open with AI off");
  const said0 = await pg.evaluate(() => [...document.querySelectorAll("#dialog .kb-alt")].map((a) => [...a.querySelectorAll("kbd")]).filter((k) => k.length === 3 && k[0].dataset.k === "Alt" && k[1].dataset.k === "Shift").map((k) => "Key" + k[2].textContent));
  const claimed0 = await pg.evaluate(() => Object.keys(window.scriobh.chords).filter((k) => k !== "clash"));
  eq(said0.filter((c) => c !== "KeyK").sort().join(","), claimed0.slice().sort().join(","), "and the same with AI off, where the writing partner has no claim and no row, the editor's link key aside");
  await pg.keyboard.press("Escape");
});

await kit.test("a Mac sees the command, shift and option signs; every other computer Ctrl, Shift and Alt; the palette and the bar follow", async () => {
  for (const [platform, mod, shift, alt] of [["MacIntel", "⌘", "⇧", "⌥"], ["Win32", "Ctrl", "Shift", "Alt"], ["Linux x86_64", "Ctrl", "Shift", "Alt"]]) {
    const { c, page } = await platformContext(platform);
    await openWrite(page, book, doc);
    await page.locator(".topbar .kb-open").click();
    await waitOpen(page, `the window on ${platform}`);
    const mac = platform === "MacIntel";
    eq((await caps(page, "bold")).join(","), `${mod}|B`, `${platform}: bold`);
    eq((await caps(page, "redo")).join(","), `${mod}|${shift}|Z,${mod}|Y`, `${platform}: redo has both of its keys`);
    eq((await caps(page, "split")).join(","), `${alt}|${shift}|B`, `${platform}: split chapter`);
    eq((await caps(page, "h2")).join(","), `${mod}|${alt}|2`, `${platform}: heading 2`);
    eq((await caps(page, "chapter_next")).join(","), `${mod}|${alt}|↓,${alt}|Page Down`, `${platform}: next chapter is ${mod}, ${alt} and the down arrow first, Alt and Page Down after (words, not a sign)`);
    eq((await caps(page, "chapter_prev")).join(","), `${mod}|${alt}|↑,${alt}|Page Up`, `${platform}: previous chapter is ${mod}, ${alt} and the up arrow first, Alt and Page Up after`);
    eq((await caps(page, "tree_move")).join(","), "↑,↓", `${platform}: arrows`);
    eq((await caps(page, "tree_trash")).join(","), mac ? "Delete,Backspace" : "Delete", `${platform}: the trash key, with Backspace on a Mac only`);
    eq((await caps(page, "palette")).join(","), `${mod}|${shift}|P,${mod}|/`, `${platform}: the palette's keys, which work in the editor too`);
    eq((await caps(page, "palette_k")).join(","), `${mod}|K`, `${platform}: Mod+K is the palette on every page, the editor too`);
    eq((await caps(page, "link")).join(","), `${alt}|${shift}|K`, `${platform}: the link has its own Alt+Shift chord`);
    eq((await caps(page, "help")).join(","), "?", `${platform}: the help key`);
    await page.keyboard.press("Escape");
    await waitFor(async () => !(await opened(page)), "close");
    // the tooltips and the palette
    const tip = (cmd) => page.locator(`#fmtbar [data-cmd="${cmd}"]`).getAttribute("title");
    eq(await tip("bold"), mac ? "Bold (⌘B)" : "Bold (Ctrl+B)", `${platform}: Bold's tooltip`);
    eq(await page.locator('#revise-menu [data-cmd="split"] .menu-keys').textContent(), mac ? "⌥⇧B" : "Alt+Shift+B", `${platform}: split's key in its menu item`);
    eq(await tip("redo"), mac ? "Redo (⌘⇧Z / ⌘Y)" : "Redo (Ctrl+Shift+Z / Ctrl+Y)", `${platform}: Redo's tooltip`);
    eq(await tip("source"), mac ? "Markdown source (⌘E)" : "Markdown source (Ctrl+E)", `${platform}: Source's tooltip`); // the status bar's Source button went with the status bar (Instrument I2)
    await page.locator(".scriobh-prose").click();
    await page.keyboard.press(`${MOD}+Shift+p`);
    await page.locator("#palette-input").fill("go to chapter");
    ok((await page.locator("#palette-list [role=option]").first().innerText()).trim().endsWith(mac ? "⌘O" : "Ctrl+O"), `${platform}: the palette's hint for the switcher`);
    await page.locator("#palette-input").fill("split");
    ok((await page.locator("#palette-list [role=option]").first().innerText()).trim().endsWith(mac ? "⌥⇧B" : "Alt+Shift+B"), `${platform}: the palette's hint for the split`);
    await page.keyboard.press("Escape");
    await c.close();
  }
});

await kit.test("F-1500: Mod+Alt+Down and Mod+Alt+Up open the next and previous chapter from the text, which is left as it was, and Alt+PageDown and Alt+PageUp still do", async () => {
  const p = (await api(main, "POST", "/api/v1/projects", { title: "Chapter keys", kind: "novel" })).json.item;
  const first = (await api(main, "GET", `/api/v1/projects/${p.id}/docs`)).json.order[0];
  const cur = (await api(main, "GET", `/api/v1/docs/${first}`)).json.item;
  ok((await api(main, "PATCH", `/api/v1/docs/${first}`, { base_revision: cur.revision, title: "One", content: "First words.\n" })).status === 200, "the first chapter");
  const ids = [first];
  for (const [title, content] of [["Two", "Second words.\n"], ["Three", "Third words.\n"]]) {
    const r = await api(main, "POST", `/api/v1/projects/${p.id}/docs`, { title, kind: "chapter", content });
    ok(r.status < 300, "chapter " + title);
    ids.push(r.json.item.id);
  }
  const text = async (id) => (await api(main, "GET", `/api/v1/docs/${id}`)).json.item.content;
  const before = await Promise.all(ids.map(text));
  const at = async (page, i, what) => { await page.waitForURL(new RegExp(`/d/${ids[i]}$`), { timeout: 8000 }); await page.waitForSelector(".scriobh-prose"); await page.locator(".scriobh-prose").click(); await sleep(150); ok(true, what); };
  // the links name the new keys (ARIA has no Mod: Control and Meta, one chord each) and the older ones
  await openWrite(pg, p, ids[1]);
  eq(await pg.locator("a.doc-nav-next").getAttribute("aria-keyshortcuts"), "Control+Alt+ArrowDown Meta+Alt+ArrowDown Alt+PageDown", "the Next link's keys");
  eq(await pg.locator('a.doc-nav-link[rel="prev"]').getAttribute("aria-keyshortcuts"), "Control+Alt+ArrowUp Meta+Alt+ArrowUp Alt+PageUp", "the Previous link's keys");
  await pg.locator(".scriobh-prose").click();
  const prose = () => pg.locator(".scriobh-prose").innerText();
  eq((await prose()).trim(), "Second words.", "the middle chapter's text");
  for (const [key, to] of [[`${MOD}+Alt+ArrowDown`, 2], [`${MOD}+Alt+ArrowUp`, 1], [`${MOD}+Alt+ArrowUp`, 0], [`${MOD}+Alt+ArrowDown`, 1], ["Alt+PageDown", 2], ["Alt+PageUp", 1]]) {
    await pg.keyboard.press(key);
    await at(pg, to, `${key} to chapter ${to + 1}`);
    eq((await prose()).trim(), before[to].trim(), `${key}: the chapter that opened has its own words`);
  }
  // the ends: there is no chapter before the first or after the last, so the key does nothing there
  await pg.keyboard.press(`${MOD}+Alt+ArrowUp`);
  await at(pg, 0, "the first chapter");
  await pg.keyboard.press(`${MOD}+Alt+ArrowUp`);
  await sleep(400);
  ok(pg.url().endsWith(`/d/${ids[0]}`), "no chapter before the first: the page stays");
  // a shifted chord is another one: it does not move
  await pg.keyboard.press(`${MOD}+Alt+Shift+ArrowDown`);
  await sleep(400);
  ok(pg.url().endsWith(`/d/${ids[0]}`), "Shift with the chord does not turn the chapter");
  const after = await Promise.all(ids.map(text));
  eq(JSON.stringify(after), JSON.stringify(before), "no chapter's text changed");
});

await kit.test("it is the window's job to say the same on every page family: every signed-in page has the icon and the account line, and the reading view puts its keys first", async () => {
  const seen = [];
  for (const [path, first] of [[`/`, "Palette and help"], [`/settings`, "Palette and help"], [`/studio`, "Palette and help"], [`/p/${book.slug}/read`, "Reading and review"], [`/p/${book.slug}/cards`, "Corkboard"], [`/p/${book.slug}/board`, "Status board"]]) {
    await pg.goto(base() + path);
    await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), `the palette script on ${path}`);
    ok((await pg.locator(".topbar .kb-open").count()) === 1 && (await pg.locator("#account [data-kb-open]").count()) === 1, `${path}: the icon and the account line`);
    if (path.endsWith("/read")) await pg.locator("body").click({ position: { x: 3, y: 300 } });
    await pg.keyboard.press("Shift+Slash");
    await waitOpen(pg, `? on ${path}`);
    const h = await pg.locator("#dialog [role=tabpanel]:not([hidden]) .kb-group h3").first().innerText();
    ok(h.startsWith(first) && /On this page/.test(h), `${path}: starts with ${first}, got ${h}`);
    seen.push(path);
    await pg.keyboard.press("Escape");
    await waitFor(async () => !(await opened(pg)), "close");
  }
  eq(seen.length, 6, "all of them");
});

await kit.test("the reading view's keys are all there (F-701) and the review keys match the handler's", async () => {
  await pg.goto(`${base()}/p/${book.slug}/read`);
  await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  await pg.keyboard.press("Shift+Slash");
  await waitOpen(pg, "open in the reading view");
  const rows = await pg.locator("#dialog [role=tabpanel]:not([hidden]) .kb-group.is-here .kb-row").evaluateAll((r) => r.map((x) => x.dataset.row));
  for (const want of ["read_next", "read_prev", "review_caret", "review_select", "review_comment", "review_suggest", "review_margin", "review_thread", "review_show", "review_reply", "review_resolve", "review_next", "review_leave"]) ok(rows.includes(want), `the reading section lacks ${want}: ${rows.join(",")}`);
  eq((await caps(pg, "review_caret")).join(","), "]," + "[", "the paragraph keys");
  eq((await caps(pg, "read_next")).join(","), "→,J", "the page-turning keys");
  await pg.keyboard.press("Escape");
});

await kit.test("when the window cannot be fetched a toast says so, nothing opens, and the page is left alone", async () => {
  const { c, page } = await platformContext("Win32");
  kit.allowed.push(/ERR_FAILED/); // the request this step cuts
  await page.route("**/ui/shortcuts*", (r) => r.abort());
  await openWrite(page, book, doc);
  await page.locator(".scriobh-prose").click();
  await page.keyboard.press(`${MOD}+End`);
  await page.keyboard.type(" Text kept.");
  await page.locator(".topbar .kb-open").click();
  await waitFor(async () => /could not be loaded/.test(await page.locator(".toast").last().innerText().catch(() => "")), "the toast");
  eq(await opened(page), false, "no window");
  eq(await page.url().includes("/d/"), true, "still on the chapter");
  eq(await page.evaluate(() => window.scriobh.write.editor.getMarkdown().includes("Text kept.")), true, "the text is there");
  await page.unroute("**/ui/shortcuts*");
  // a redirect to the sign-in page (an expired session) is not put into the dialog either
  await page.route("**/ui/shortcuts*", (r) => r.fulfill({ status: 303, headers: { Location: "/auth/login" } }));
  await page.locator(".topbar .kb-open").click();
  await sleep(600);
  eq(await opened(page), false, "a sign-in redirect opens nothing");
  eq(await page.locator("#dialog-body").innerHTML(), "", "and puts nothing in the dialog");
  eq(page.url().includes("/auth/login"), false, "and does not navigate away from the chapter");
  await c.close();
});

await kit.test("at 390 px on a phone: no icon, and with the keyboard alone the account menu leads to a one-column window that scrolls inside itself", async () => {
  const { c, page } = await platformContext("iPhone", { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await openWrite(page, book, doc);
  eq(await page.locator(".topbar .kb-open").isVisible(), false, "the icon is not shown");
  // Tab to the dot and bring up the strip with Enter (DESIGN.md "The phone"), Tab to its More and open the menu with Enter; the menu
  // focuses its first line; Tab to the shortcuts line
  await page.locator(".scriobh-prose").blur().catch(() => {});
  await page.evaluate(() => document.activeElement && document.activeElement.blur());
  for (let i = 0; i < 60 && (await page.evaluate(() => document.activeElement && document.activeElement.id)) !== "save-state"; i++) await page.keyboard.press("Tab");
  eq(await page.evaluate(() => document.activeElement.id), "save-state", "Tab reaches the dot");
  await page.keyboard.press("Enter");
  await waitFor(() => page.evaluate(() => document.querySelector("#pstrip:popover-open") !== null), "the strip");
  let at = "";
  for (let i = 0; i < 60 && !/popovertarget/.test(at); i++) { await page.keyboard.press("Tab"); at = await page.evaluate(() => { const a = document.activeElement; return a && a.hasAttribute("popovertarget") ? "popovertarget" + (a.offsetParent ? "" : "-hidden") : ""; }); }
  ok(/popovertarget/.test(at), "Tab reaches the strip's More");
  const opener = await activeDesc(page);
  await page.keyboard.press("Enter");
  await waitFor(() => page.evaluate(() => document.querySelector("#account:popover-open") !== null), "the menu");
  let item = "";
  const path = [];
  for (let i = 0; i < 40 && item !== "kb"; i++) { item = await page.evaluate(() => (document.activeElement && document.activeElement.hasAttribute("data-kb-open") ? "kb" : "")); if (item !== "kb") { path.push(await activeDesc(page)); await page.keyboard.press("Tab"); } }
  eq(item, "kb", "Tab reaches the Keyboard shortcuts line, through " + path.join(" > "));
  await page.keyboard.press("Enter");
  await waitOpen(page, "the window from the account menu");
  eq(await page.evaluate(() => document.querySelector("#account:popover-open") === null), true, "the menu closed");
  const lay = await page.evaluate(() => {
    const d = document.querySelector("#dialog"), g = [...d.querySelectorAll("[role=tabpanel]:not([hidden]) .kb-group")], r = d.getBoundingClientRect();
    const x = g.map((s) => Math.round(s.getBoundingClientRect().left));
    return { cols: new Set(x).size, left: x[0], dw: d.clientWidth, dsw: d.scrollWidth, dh: d.clientHeight, dsh: d.scrollHeight, w: Math.round(r.width), bodyW: document.documentElement.scrollWidth, vw: document.documentElement.clientWidth, closeW: document.querySelector("#dialog .dialog-close").getBoundingClientRect().width, closeH: document.querySelector("#dialog .dialog-close").getBoundingClientRect().height };
  });
  eq(lay.cols, 1, "one column");
  ok(lay.dsw <= lay.dw, `the dialog does not scroll sideways: ${lay.dsw} in ${lay.dw}`);
  ok(lay.dsh > lay.dh, `it scrolls inside itself: ${lay.dsh} in ${lay.dh}`);
  ok(lay.bodyW <= lay.vw, "the page does not scroll sideways");
  ok(lay.w <= 390 - 8, "and it fits the screen: " + lay.w);
  ok(lay.closeW >= 44 && lay.closeH >= 44, `the Close button is a 44 px target: ${lay.closeW} by ${lay.closeH}`);
  const rowBox = await page.evaluate(() => { const r = document.querySelector("#dialog .kb-row"); return { w: r.getBoundingClientRect().width, sw: r.scrollWidth }; });
  ok(rowBox.sw <= Math.ceil(rowBox.w), "a row does not overflow its box");
  // the keyboard scrolls it (End), and Esc closes it with focus back on the account button
  await page.keyboard.press("Tab");
  await page.evaluate(() => { document.querySelector("#dialog").scrollTop = 0; });
  await page.locator("#dialog [role=tabpanel]:not([hidden]) .kb-group").last().scrollIntoViewIfNeeded();
  ok(await page.evaluate(() => document.querySelector("#dialog").scrollTop > 0), "the dialog scrolled");
  if (shots) { await sleep(500); await page.screenshot({ path: `${shots}/phone-light-bottom.png` }); }
  await page.keyboard.press("Escape");
  await waitFor(async () => !(await opened(page)), "Esc to close it");
  // the dialog's close event comes after it has shut, and the window's own handler places focus there
  await waitFor(() => page.evaluate(() => document.activeElement.id === "save-state"), "focus on the dot", 2000).catch(() => {});
  eq(await page.evaluate(() => document.activeElement.id), "save-state", `focus is back on the dot: the strip that held More (${opener}) has closed`);
  await c.close();
});

await kit.test("both themes: the window reads well in Paper and Ink at 1280 and 390 px (contrast of its words, keys and marks; screenshots with --shots)", async () => {
  for (const scheme of ["light", "dark"]) {
    for (const vp of [{ width: 1280, height: 900 }, { width: 390, height: 844 }]) {
      const { c, page } = await platformContext("Win32", { viewport: vp, colorScheme: scheme, hasTouch: vp.width < 600, isMobile: vp.width < 600 });
      await openWrite(page, bookAI, docAI);
      await page.evaluate(() => document.activeElement && document.activeElement.blur());
      await page.keyboard.press("Shift+Slash");
      await waitOpen(page, `${scheme} ${vp.width}`);
      await sleep(450); // the dialog fades in: a colour read during it is a blend
      const theme = await page.evaluate(() => getComputedStyle(document.querySelector("#dialog")).backgroundColor);
      for (const [sel, min, what] of [[".kb-row dt", 4.5, "the words"], [".kb kbd", 4.5, "a key cap"], [".kb-lede", 4.5, "the lede"], [".kb-here", 4.5, "the mark of this page"], [".kb-or", 4.5, "the word or"], [".kb-group h3", 4.5, "a heading"]]) {
        const r = await contrast(page, sel);
        ok(r >= min, `${scheme} ${vp.width}: ${what} has contrast ${r.toFixed(2)} (want ${min}) on ${theme}`);
      }
      eq(await page.evaluate(() => /gradient/.test(getComputedStyle(document.querySelector("#dialog")).backgroundImage + getComputedStyle(document.querySelector(".kb kbd")).backgroundImage)), false, "no gradient");
      await noSideways(page, `${scheme} ${vp.width}`);
      if (vp.width > 1000) {
        const cols = await page.evaluate(() => new Set([...document.querySelectorAll("#dialog [role=tabpanel]:not([hidden]) .kb-group")].map((s) => Math.round(s.getBoundingClientRect().left))).size);
        eq(cols, 2, "two columns on a wide screen");
      }
      if (shots) { await sleep(500); await page.screenshot({ path: `${shots}/${scheme}-${vp.width}.png` }); } // after the dialog's fade
      await c.close();
    }
  }
});

await kit.test("another keyboard layout: the Alt+Shift keys are drawn with the letters under them, in the window, the tooltips and the palette; with no layout map the US letters", async () => {
  for (const platform of ["Win32", "MacIntel"]) {
    const c = await kit.newContext({ viewport: { width: 1280, height: 800 } });
    await c.addCookies(await main.cookies());
    // a layout on which the key that is B on a US keyboard makes X, and the A key makes Q
    await c.addInitScript((p) => {
      Object.defineProperty(navigator, "platform", { get: () => p });
      Object.defineProperty(navigator, "keyboard", { get: () => ({ getLayoutMap: () => Promise.resolve(new Map([["KeyB", "x"], ["KeyA", "q"]])) }) });
    }, platform);
    const page = await c.newPage();
    kit.watch(page, "layout " + platform);
    await openWrite(page, book, doc);
    await waitFor(() => page.evaluate(() => /X/.test(document.querySelector('#revise-menu [data-cmd="split"] .menu-keys').textContent)), "the key to follow the layout");
    const mac = platform === "MacIntel";
    eq(await page.locator('#revise-menu [data-cmd="split"] .menu-keys').textContent(), mac ? "⌥⇧X" : "Alt+Shift+X", `${platform}: the split key in its menu item`);
    eq(await page.locator('#revise-menu [data-cmd="alt"] .menu-keys').textContent(), mac ? "⌥⇧Q" : "Alt+Shift+Q", `${platform}: the alternative's key in its menu item`);
    eq(await page.locator('#revise-menu [data-cmd="ghost"] .menu-keys').textContent(), mac ? "⌥⇧G" : "Alt+Shift+G", `${platform}: a key the layout map does not change keeps its letter`);
    await page.locator(".topbar .kb-open").click();
    await waitOpen(page, "the window");
    eq((await caps(page, "split")).join(","), mac ? "⌥|⇧|X" : "Alt|Shift|X", `${platform}: split in the window`);
    eq((await caps(page, "alt_add")).join(","), mac ? "⌥|⇧|Q" : "Alt|Shift|Q", `${platform}: the alternative in the window`);
    eq((await caps(page, "stash")).join(","), mac ? "⌥|⇧|S" : "Alt|Shift|S", `${platform}: an unmapped letter stays`);
    await page.keyboard.press("Escape");
    await waitFor(async () => !(await opened(page)), "close");
    await page.locator(".scriobh-prose").click();
    await page.keyboard.press(`${MOD}+Shift+p`);
    await page.locator("#palette-input").fill("split");
    ok((await page.locator("#palette-list [role=option]").first().innerText()).trim().endsWith(mac ? "⌥⇧X" : "Alt+Shift+X"), `${platform}: the palette's hint`);
    await page.keyboard.press("Escape");
    await c.close();
  }
});

await kit.test("a Mac names its signs in a tooltip and keeps a sign apart from a word key", async () => {
  const { c, page } = await platformContext("MacIntel");
  await openWrite(page, book, doc);
  await page.locator(".topbar .kb-open").click();
  await waitOpen(page, "the window");
  eq(await page.locator('#dialog .kb-row[data-row="split"] kbd[data-k]').evaluateAll((k) => k.map((x) => x.title).join(",")), "Option,Shift", "the option and shift signs are named");
  eq(await page.locator('#dialog .kb-row[data-row="bold"] kbd[data-k]').first().getAttribute("title"), "Command", "the command sign is named");
  await page.keyboard.press("Escape");
  await waitFor(async () => !(await opened(page)), "close");
  await page.locator(".scriobh-prose").click();
  await page.keyboard.press(`${MOD}+Shift+p`);
  await page.locator("#palette-input").fill("next chapter");
  const t = (await page.locator("#palette-list [role=option]").first().innerText()).trim();
  ok(t.endsWith("⌥ Page Down"), "the option sign is apart from the word: " + t);
  await page.keyboard.press("Escape");
  await c.close();
});

await kit.test("? made with AltGr (Control and Alt together on Windows) opens it; Control and Alt without AltGr do not", async () => {
  await pg.goto(`${base()}/`);
  await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  await pg.locator("main").click({ position: { x: 5, y: 5 } });
  await pg.evaluate(() => document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "?", ctrlKey: true, altKey: true, bubbles: true, cancelable: true })));
  await sleep(300);
  eq(await opened(pg), false, "Control and Alt, with no AltGr, are a chord of someone else's");
  await pg.evaluate(() => document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "?", ctrlKey: true, altKey: true, modifierAltGraph: true, bubbles: true, cancelable: true })));
  await waitOpen(pg, "AltGr and ? to open it");
  await pg.keyboard.press("Escape");
});

await kit.test("a browser with no :popover-open selector still opens it", async () => {
  const c = await kit.newContext({ viewport: { width: 1280, height: 800 } });
  await c.addCookies(await main.cookies());
  await c.addInitScript(() => {
    const q = Document.prototype.querySelectorAll;
    Document.prototype.querySelectorAll = function (s) { if (/popover-open/.test(s)) throw new SyntaxError("not a selector"); return q.call(this, s); };
  });
  const page = await c.newPage();
  kit.watch(page, "no popover selector");
  await page.goto(`${base()}/`);
  await waitFor(() => page.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  await page.locator(".topbar .kb-open").click();
  await waitOpen(page, "the window with no :popover-open");
  await page.keyboard.press("Escape");
  await c.close();
});

await kit.test("the window and the script do not wake the editor: nothing moves while it opens over a chapter", async () => {
  await openWrite(pg, book, doc);
  await pg.locator(".scriobh-prose").click();
  const box = () => pg.evaluate(() => { const r = document.querySelector(".scriobh-prose").getBoundingClientRect(); return [r.x, r.y, r.width, r.height].map(Math.round).join(","); });
  const before = await box();
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "open");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "close");
  eq(await box(), before, "the paper did not move");
});

// Batch A, card 2: a dialog that focuses a text field on open shows no focus ring there (the caret is the sign that typing goes
// there), and a keyboard user who Tabs to a control still sees a ring (WCAG 2.4.7).
const fieldState = (page, sel) => page.evaluate((s) => {
  const el = document.querySelector(s);
  return { on: !!el && document.activeElement === el, ring: !!el && el.matches(":focus-visible"), outline: el ? getComputedStyle(el).outlineStyle : "" };
}, sel);
const calmOnOpen = async (page, sel, what) => {
  await waitFor(async () => (await fieldState(page, sel)).on, `${what}: the field takes focus on open`);
  const s = await fieldState(page, sel);
  eq(s.ring, false, `${what}: the field has no focus ring when the dialog opens`);
  eq(s.outline, "none", `${what}: the field has no outline when the dialog opens`);
};
const ringOnTab = async (page, shift, what) => {
  await page.keyboard.press(shift ? "Shift+Tab" : "Tab");
  await sleep(120);
  const r = await page.evaluate(() => !!document.activeElement && document.activeElement.matches(":focus-visible") && getComputedStyle(document.activeElement).outlineStyle !== "none");
  ok(r, `${what}: a keyboard move to a control shows its focus ring`);
};

await kit.test("batch A: the palette, New project, the switcher and the link box open calm, and Tab still shows a ring", async () => {
  await pg.goto(`${base()}/`);
  await waitFor(() => pg.evaluate(() => !!window.scriobh && !!window.scriobh.palette), "the palette script");
  await pg.keyboard.press(`${MOD}+k`);
  await pg.locator("dialog#palette[open]").waitFor();
  await calmOnOpen(pg, "#palette-input", "the palette");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await pg.locator("dialog#palette").evaluate((d) => d.open)), "the palette to close");
  // New project, from the palette: a dialog loaded into #dialog, which focuses its name field
  await pg.keyboard.press(`${MOD}+k`);
  await pg.locator("#palette-input").fill("New project");
  await pg.keyboard.press("Enter");
  await pg.locator("#np-title").waitFor();
  await calmOnOpen(pg, "#np-title", "New project");
  await ringOnTab(pg, false, "New project, Tab");
  await ringOnTab(pg, true, "New project, Shift+Tab back into the name");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await pg.locator("#dialog").evaluate((d) => d.open)), "New project to close");
  // the chapter switcher (Mod+O opens the palette in its switch mode), and the palette's Go to chapter, which opens it too
  // (the page's own Go to chapter dialog went in Instrument I2)
  await openWrite(pg, book, doc);
  await pg.keyboard.press(`${MOD}+o`);
  await pg.locator("dialog#palette[open]").waitFor();
  await calmOnOpen(pg, "#palette-input", "the chapter switcher (Mod+O)");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await pg.locator("dialog#palette").evaluate((d) => d.open)), "the switcher to close");
  await pg.keyboard.press(`${MOD}+k`);
  await pg.locator("dialog#palette[open]").waitFor();
  await pg.locator("#palette-input").fill("Go to chapter");
  await pg.keyboard.press("Enter");
  await waitFor(() => pg.evaluate(() => document.getElementById("palette").open && document.getElementById("palette-input").placeholder === "Go to a chapter or a book"), "Go to chapter to open the switcher");
  await calmOnOpen(pg, "#palette-input", "Go to chapter (the switcher)");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await pg.locator("dialog#palette").evaluate((d) => d.open)), "the switcher to close");
  // the link box (Alt+Shift+K, the editor's link command) on a selection
  // a chapter of its own: earlier steps left their leases on the shared one, and a tab that finds a chapter held reads it only
  const lk = (await api(main, "POST", "/api/v1/projects", { title: "Link box", kind: "novel" })).json.item;
  const lkDoc = (await api(main, "GET", `/api/v1/projects/${lk.id}/docs`)).json.order[0];
  const lkCur = (await api(main, "GET", `/api/v1/docs/${lkDoc}`)).json.item;
  await api(main, "PATCH", `/api/v1/docs/${lkDoc}`, { base_revision: lkCur.revision, title: "Harbour", content: TEXT });
  await openWrite(pg, lk, lkDoc);
  await waitFor(() => pg.evaluate(() => window.scriobh.write.editor.view.editable), "the chapter to be open for writing");
  await pg.locator(".scriobh-prose").click();
  await pg.evaluate(() => { const ed = window.scriobh.write.editor; let at = -1; ed.view.state.doc.descendants((node, pos) => { if (at < 0 && node.isText) { const i = node.text.indexOf("harbour"); if (i >= 0) at = pos + i; } }); ed.alts.select(at, at + 7); ed.view.focus(); });
  await sleep(150);
  await pg.keyboard.press("Alt+Shift+KeyK");
  await sleep(200);
  await pg.locator("#link-dialog[open]").waitFor();
  await calmOnOpen(pg, "#link-url", "the link box");
  await ringOnTab(pg, false, "the link box, Tab");
  await pg.keyboard.press("Escape");
});

// Batch A, card 3: the window is in tabs. The page's tab opens, the arrows, Home and End move between tabs, search finds a key from
// another tab and says which tab it is on, and every tab fits at 1280 x 800 without scrolling.
const tabsNow = (page) => page.evaluate(() => {
  const tabs = [...document.querySelectorAll("#dialog [role=tab]")];
  return { tabs: tabs.map((t) => ({ id: t.dataset.tab, sel: t.getAttribute("aria-selected") === "true", focus: document.activeElement === t })), shown: [...document.querySelectorAll("#dialog [role=tabpanel]")].filter((p) => !p.hidden).map((p) => p.dataset.tabPanel) };
});
const selectedTab = (st) => (st.tabs.find((t) => t.sel) || {}).id;

await kit.test("batch A: the window is in tabs: the page's tab opens, the arrows, Home and End move, search finds keys from every tab, each tab fits at 1280 x 800", async () => {
  await openWrite(pg, book, doc);
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "the window on the writing page");
  let st = await tabsNow(pg);
  eq(selectedTab(st), "writing", "the writing page opens on the Writing tab");
  ok((st.tabs.find((t) => t.id === "writing") || {}).focus, "focus starts on the active tab, not on a key");
  eq(st.shown.join(","), "writing", "only the selected tab's panel is shown");
  // Instrument I3 C: the six tabs are named for where the writer is, and the Writing tab holds the edges: Esc, the rail (Mod+\), focus
  // (which hides even the rail and the dot) and the dot, a tap with no key
  eq(await pg.locator("#dialog [role=tab]").allInnerTexts().then((t) => t.join(" | ")), "Everywhere | Writing | Revising | Arrange | Characters & places | Reading", "the tabs' names");
  const edges = await pg.evaluate(() => [...document.querySelectorAll('#dialog [data-tab-panel="writing"] section#kb-sec-edges .kb-row, #dialog [data-tab-panel="writing"] .kb-group[aria-labelledby="kb-g-edges"] .kb-row')].map((r) => ({ id: r.dataset.row, caps: r.querySelectorAll("kbd").length, tap: r.querySelector("kbd") ? "" : r.querySelector(".kb-or").textContent })));
  eq(edges.map((r) => r.id).join(","), "edges,manuscript,focus_mode,mode_edit,dot", "the Edges group: Esc, the rail, focus, the view of the book and the dot");
  eq(edges.filter((r) => r.caps === 0).map((r) => r.id + "=" + r.tap).join(","), "dot=Tap", "only the dot has no key, and it says Tap");
  eq(await pg.locator('#dialog [data-tab-panel="writing"] .kb-row[data-row="focus_mode"] dt').innerText(), "Hide even the rail and the dot, so only the text is left. The same key brings them back", "focus says it hides even the rail and the dot");
  await pg.keyboard.press("ArrowRight");
  st = await tabsNow(pg);
  eq(selectedTab(st), "revising", "ArrowRight moves to the next tab");
  ok((st.tabs.find((t) => t.id === "revising") || {}).focus, "and focus moves with it");
  await pg.keyboard.press("Home");
  eq(selectedTab(await tabsNow(pg)), "everywhere", "Home goes to the first tab");
  await pg.keyboard.press("End");
  eq(selectedTab(await tabsNow(pg)), "reading", "End goes to the last tab");
  await pg.keyboard.press("ArrowRight");
  eq(selectedTab(await tabsNow(pg)), "everywhere", "ArrowRight from the last tab wraps to the first");
  await pg.keyboard.press("Home");
  // every tab fits at 1280 x 800: the window's bottom edge is on the screen and its panel does not scroll
  for (let i = 0; i < 6; i++) {
    const fit = await pg.evaluate(() => {
      const d = document.querySelector("#dialog").getBoundingClientRect();
      const p = document.querySelector("#dialog [role=tabpanel]:not([hidden])");
      return { bottom: Math.round(d.bottom), vh: innerHeight, scroll: p.scrollHeight - p.clientHeight, tab: p.dataset.tabPanel };
    });
    ok(fit.bottom <= fit.vh && fit.scroll <= 1, `the ${fit.tab} tab fits at 1280 x 800 (window bottom ${fit.bottom} of ${fit.vh}, panel overflow ${fit.scroll})`);
    await pg.keyboard.press("ArrowRight");
  }
  // search: "ghost" is an alternatives key, from the Revising tab, while the window opened on Writing
  await pg.keyboard.press("Home");
  await pg.locator("#dialog #kb-q").fill("ghost");
  await waitFor(async () => (await pg.locator("#dialog .kb-results [data-row]").count()) > 0, "the search results");
  const hits = await pg.evaluate(() => [...document.querySelectorAll("#dialog .kb-results [data-row]")].map((r) => ({ row: r.dataset.row, from: (r.querySelector(".kb-from") || {}).textContent || "" })));
  ok(hits.some((h) => h.row === "ghost" && /Revising/i.test(h.from)), "search finds Ghost on the Revising tab, and says so: " + JSON.stringify(hits));
  await pg.locator("#dialog #kb-q").fill("");
  await waitFor(async () => (await pg.locator("#dialog .kb-results [data-row]").count()) === 0, "the results to clear");
  eq(selectedTab(await tabsNow(pg)), "everywhere", "clearing the search goes back to the tabs, on the one that was chosen (Home went to Everywhere)");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "close");
});

// ---- F-1501: a new chapter and the split on common keys --------------------------------------------------------------------------
// A browser keeps Ctrl or Cmd with N and with Shift and N, so a browser page has Alt+Shift+D and Alt+Shift+B; the desktop app's window passes
// the first two to the page, so its page has them first. The desktop app is imitated the way e2e-a11y does it: a second server in desktop
// mode (a launch token, the embedded issuer), whose writing view carries data-desktop, entered through the launch address and the local profile.
let dw = null;
const desktopPage = async () => {
  if (dw) return dw;
  const token = launchToken();
  const srv = await startServer(kit.bin, join(kit.tmp, "desktop-data"), { ...desktopEnv(token), SCRIOBH_SECRET_KEY: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" });
  kit.origins = [...(kit.origins || []), new URL(srv.base).origin];
  const ctx = await kit.newContext({ viewport: { width: 1280, height: 800 } });
  await ctx.addInitScript(() => { Object.defineProperty(navigator, "platform", { get: () => "Win32" }); }); // Ctrl, Shift and Alt as words
  const page = await ctx.newPage();
  kit.watch(page, "desktop");
  await page.goto(`${srv.base}/desktop/start?t=${token}`, { waitUntil: "load" });
  await page.fill("#dp-name", "Wren Writer");
  await page.click('button[type="submit"]');
  await page.locator("body.signed-in").waitFor({ timeout: 15000 });
  const dapi = async (method, path, data) => {
    const r = await ctx.request.fetch(srv.base + path, { method, data, headers: data ? { "Content-Type": "application/json" } : {} });
    let json = null;
    try { json = await r.json(); } catch { /* no body */ }
    return { status: r.status(), json };
  };
  dw = { srv, ctx, page, dapi, base: srv.base };
  return dw;
};
// A book with two chapters of two paragraphs each, as the API makes it; returns what the writing page and the order need.
const seedBook = async (call, title) => {
  const p = (await call("POST", "/api/v1/projects", { title, kind: "novel" })).json.item;
  const first = (await call("GET", `/api/v1/projects/${p.id}/docs`)).json.order[0];
  const cur = (await call("GET", `/api/v1/docs/${first}`)).json.item;
  ok((await call("PATCH", `/api/v1/docs/${first}`, { base_revision: cur.revision, title: "One", content: TEXT })).status === 200, "the first chapter");
  const second = await call("POST", `/api/v1/projects/${p.id}/docs`, { title: "Two", kind: "chapter", content: "Later words.\n" });
  ok(second.status < 300, "the second chapter");
  return { p, first, second: second.json.item.id };
};
const order = async (call, p) => (await call("GET", `/api/v1/projects/${p.id}/docs`)).json.order;
const docOf = (page) => (/\/d\/([^/?]+)/.exec(page.url()) || [])[1];
// The page of a chapter, with the caret at the start of the second paragraph.
const openAt = async (page, base0, p, d) => {
  await page.goto(`${base0}/p/${p.slug}/d/${d}`);
  await page.waitForSelector(".scriobh-prose");
  await waitFor(() => page.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.alts && window.scriobh.split && window.scriobh.treeApi && window.scriobh.palette)), "the page's scripts to load", 10000);
  await sleep(200);
  await page.locator(".scriobh-prose p").last().click();
  await page.keyboard.press("Home");
};
const newChapterFrom = async (page, call, p, d, key, what) => {
  const before = await order(call, p);
  await page.keyboard.press(key);
  await page.waitForURL((u) => !u.pathname.endsWith("/d/" + d) && /\/d\//.test(u.pathname), { timeout: 10000 });
  const now = await order(call, p), made = docOf(page);
  eq(now.length, before.length + 1, `${what}: one chapter more`);
  ok(!before.includes(made) && now.includes(made), `${what}: the chapter that opened is the new one`);
  eq(now.indexOf(made), before.indexOf(d) + 1, `${what}: it is placed right after the chapter it was made from, as the palette's Add chapter places it`);
  await page.waitForSelector(".scriobh-prose");
  return made;
};

await kit.test("F-1501 in a browser: Alt+Shift+D makes a new chapter that opens, Alt+Shift+B still splits, the window lists those and never the Mod keys, and Ctrl or Cmd with N does nothing", async () => {
  const b = await seedBook((m, u, d) => api(main, m, u, d), "Common keys, browser");
  const { c: wc, page: pg } = await platformContext("Win32"); // Ctrl, Shift and Alt as words, not a Mac's signs
  await openAt(pg, base(), b.p, b.first);
  // the window: the browser's keys only
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "the window");
  eq((await caps(pg, "chapter_new")).join(","), "Alt|Shift|D", "a new chapter: Alt+Shift+D only");
  eq((await caps(pg, "split")).join(","), "Alt|Shift|B", "split: Alt+Shift+B only");
  const every = await pg.evaluate(() => [...document.querySelectorAll("#dialog .kb-alt")].map((a) => [...a.querySelectorAll("kbd")].map((k) => k.textContent).join("+")));
  ok(!every.includes("Ctrl+N") && !every.includes("Ctrl+Shift+N"), "no Ctrl+N and no Ctrl+Shift+N anywhere in the window");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "close");
  // the palette shows the same
  await pg.locator(".scriobh-prose p").nth(1).click();
  await pg.keyboard.press("Home");
  await pg.keyboard.press(`${MOD}+Shift+p`);
  await pg.locator("#palette-input").fill("add chapter");
  ok((await pg.locator("#palette-list [role=option]").first().innerText()).trim().endsWith("Alt+Shift+D"), "the palette's hint for Add chapter is Alt+Shift+D");
  await pg.keyboard.press("Escape");
  // Ctrl or Cmd with N is the browser's: this page does not take it
  await pg.locator(".scriobh-prose p").nth(1).click();
  await pg.keyboard.press("Home");
  for (const k of [`${MOD}+n`, `${MOD}+Shift+n`]) {
    const url = pg.url();
    await pg.keyboard.press(k);
    await sleep(500);
    eq(pg.url(), url, `${k} does nothing on a browser's page`);
  }
  eq((await order((m, u, d) => api(main, m, u, d), b.p)).length, 2, "and made no chapter");
  // a dialog open: the key waits
  const dlg = (m, u, d) => api(main, m, u, d);
  await pg.locator(".topbar .kb-open").click();
  await waitOpen(pg, "the window, to hold the key off");
  await pg.keyboard.press("Alt+Shift+KeyD");
  await sleep(600);
  ok(pg.url().includes("/d/" + b.first) && (await order(dlg, b.p)).length === 2, "with the window open Alt+Shift+D makes nothing");
  await pg.keyboard.press("Escape");
  await waitFor(async () => !(await opened(pg)), "close");
  await pg.locator(".scriobh-prose p").nth(1).click();
  await pg.keyboard.press("Home");
  await newChapterFrom(pg, dlg, b.p, b.first, "Alt+Shift+KeyD", "Alt+Shift+D");
  await pg.waitForSelector(".scriobh-prose");
  // split still works: from the first chapter, with the caret at the second paragraph
  await openAt(pg, base(), b.p, b.first);
  await pg.keyboard.press("Alt+Shift+KeyB");
  await pg.waitForURL((u) => !u.pathname.endsWith("/d/" + b.first), { timeout: 10000 });
  eq((await dlg("GET", `/api/v1/docs/${b.first}`)).json.item.content.trim(), "The harbour was very quiet. Mara counted the boats twice.", "Alt+Shift+B split: the first chapter keeps the first paragraph");
  eq((await dlg("GET", `/api/v1/docs/${docOf(pg)}`)).json.item.content.trim(), "The tide turned.", "and the new chapter has the rest");
  await wc.close();
});

await kit.test("F-1501 in the desktop app: Mod+N makes a new chapter and Mod+Shift+N splits, the window, the palette and the Revise menu list them first, and a dialog open holds them off", async () => {
  const d = await desktopPage();
  const call = d.dapi, page = d.page;
  const b = await seedBook(call, "Common keys, desktop");
  await openAt(page, d.base, b.p, b.first);
  ok(await page.evaluate(() => document.getElementById("write").hasAttribute("data-desktop")), "the writing view says it is the desktop app's");
  // the window, the menu and the palette
  await page.locator(".topbar .kb-open").click();
  await waitOpen(page, "the desktop window");
  eq((await caps(page, "chapter_new")).join(","), "Ctrl|N,Alt|Shift|D", "a new chapter: Ctrl+N first, then Alt+Shift+D");
  eq((await caps(page, "split")).join(","), "Ctrl|Shift|N,Alt|Shift|B", "split: Ctrl+Shift+N first, then Alt+Shift+B");
  // with the window open the keys wait
  await page.keyboard.press(`${MOD}+n`);
  await page.keyboard.press(`${MOD}+Shift+n`);
  await sleep(600);
  ok(page.url().includes("/d/" + b.first), "a dialog open: neither key does anything");
  eq((await order(call, b.p)).length, 2, "and no chapter was made or split");
  await page.keyboard.press("Escape");
  await waitFor(async () => !(await opened(page)), "close");
  await page.locator(".scriobh-prose p").nth(1).click();
  await page.keyboard.press("Home");
  await page.keyboard.press(`${MOD}+Shift+p`);
  await page.locator("#palette-input").fill("add chapter");
  ok((await page.locator("#palette-list [role=option]").first().innerText()).trim().endsWith("Ctrl+N / Alt+Shift+D"), "the palette's hint for Add chapter");
  await page.locator("#palette-input").fill("split");
  ok((await page.locator("#palette-list [role=option]").first().innerText()).trim().endsWith("Ctrl+Shift+N / Alt+Shift+B"), "the palette's hint for the split");
  await page.keyboard.press("Escape");
  await page.locator('#revise-menu [data-cmd="split"]').evaluate((b0) => b0.parentElement.showPopover());
  eq(await page.locator('#revise-menu [data-cmd="split"] .menu-keys').textContent(), "Ctrl+Shift+N / Alt+Shift+B", "the Revise menu's split item");
  await page.keyboard.press("Escape");
  // Mod+N: the chapter after this one, opened, as the palette's Add chapter places it
  await page.locator(".scriobh-prose p").nth(1).click();
  await page.keyboard.press("Home");
  await newChapterFrom(page, call, b.p, b.first, `${MOD}+n`, "Mod+N");
  eq((await call("GET", `/api/v1/docs/${b.first}`)).json.item.content.trim(), TEXT.trim(), "the chapter it was made from is as it was");
  // the palette makes the same: the same place, and it opens
  await openAt(page, d.base, b.p, b.first);
  await page.keyboard.press(`${MOD}+Shift+p`);
  await page.locator("#palette-input").fill("add chapter");
  const before = await order(call, b.p);
  await page.keyboard.press("Enter");
  await page.waitForURL((u) => !u.pathname.endsWith("/d/" + b.first) && /\/d\//.test(u.pathname), { timeout: 10000 });
  const viaPalette = await order(call, b.p);
  eq(viaPalette.indexOf(docOf(page)) - viaPalette.indexOf(b.first), 1, "the palette's Add chapter puts its chapter right after this one too");
  eq(viaPalette.length, before.length + 1, "one more chapter from the palette");
  // Mod+Shift+N: the split, at the caret
  await openAt(page, d.base, b.p, b.first);
  await page.keyboard.press(`${MOD}+Shift+n`);
  await page.waitForURL((u) => !u.pathname.endsWith("/d/" + b.first), { timeout: 10000 });
  eq((await call("GET", `/api/v1/docs/${b.first}`)).json.item.content.trim(), "The harbour was very quiet. Mara counted the boats twice.", "Mod+Shift+N: the first chapter keeps the first paragraph");
  eq((await call("GET", `/api/v1/docs/${docOf(page)}`)).json.item.content.trim(), "The tide turned.", "and the new chapter has the rest");
  // Alt+Shift+B and Alt+Shift+D work in the desktop app too
  await openAt(page, d.base, b.p, b.second);
  await newChapterFrom(page, call, b.p, b.second, "Alt+Shift+KeyD", "Alt+Shift+D in the desktop app");
});

await kit.test("F-1501: an input method that is composing does not trigger the keys", async () => {
  const d = await desktopPage();
  const call = d.dapi, page = d.page;
  const b = await seedBook(call, "Common keys, composing");
  await openAt(page, d.base, b.p, b.first);
  const n = (await order(call, b.p)).length;
  // a composing keydown (an input method using the key): the page leaves it alone
  const took = await page.evaluate(() => {
    const out = [];
    for (const init of [{ key: "n", code: "KeyN", ctrlKey: true }, { key: "N", code: "KeyN", ctrlKey: true, shiftKey: true }, { key: "d", code: "KeyD", altKey: true, shiftKey: true }, { key: "b", code: "KeyB", altKey: true, shiftKey: true }]) {
      const e = new KeyboardEvent("keydown", { ...init, bubbles: true, cancelable: true, isComposing: true });
      document.activeElement.dispatchEvent(e);
      out.push(e.defaultPrevented);
    }
    return out;
  });
  eq(took.join(","), "false,false,false,false", "a composing key is not taken");
  await sleep(500);
  eq((await order(call, b.p)).length, n, "and nothing was made or split");
});

if (dw) { await dw.ctx.close(); await dw.srv.stop(); }
await kit.finish("e2e-shortcuts");
