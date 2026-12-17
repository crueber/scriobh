#!/usr/bin/env node
// Edit mode, the margin of every mark (Instrument I6, part B; docs/plans/INSTRUMENT.md, "I6, editor mode"). Every kind of mark with its key and its note, one note open
// at a time, "Show in the margin" hiding a kind without moving a word (measured), suggestions as tracked changes with Accept and Dismiss, a version and an edition compared on
// the page, the notes under their paragraph at 1152 and at 390 px with no sideways scroll, and Write as it was after Edit is left.
//
//   node scripts/e2e-editmarks.mjs [--only substring] [--shots dir]
import { mkdirSync } from "node:fs";
import { join, resolve } from "node:path";
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { makeEpub } from "./fixtures/books.mjs";
import { readFileSync } from "node:fs";

const kit = await createKit("e2e-editmarks");
kit.deadline(8 * 60 * 1000);
kit.atRest = true;
const argv = process.argv.slice(2);
kit.only = argv.includes("--only") ? argv[argv.indexOf("--only") + 1] : "";
const shots = argv.includes("--shots") ? resolve(argv[argv.indexOf("--shots") + 1]) : "";
if (shots) mkdirSync(shots, { recursive: true });
const { api, waitFor, sleep } = kit;
const { ctx: main } = await kit.signedIn({}, "writer@dev.scriobh");

// Edit is turned on and off by the real switch, Alt+Shift+E (the buttons and the menu are covered by e2e-editmode.mjs). On waits for the class, for Edit's own files and
// for the margin's script to be up; Off waits for the class to go. Both do nothing when the page is already in the mode asked for.
const isEdit = (pg) => pg.evaluate(() => document.body.classList.contains("mode-edit"));
async function editOn(pg) {
  if (!(await isEdit(pg))) await pg.keyboard.press("Alt+Shift+E");
  await waitFor(() => pg.evaluate(() => document.body.classList.contains("mode-edit") && !!window.scriobh.editm && [...document.styleSheets].some((s) => /edit-marks[^/]*\.css/.test(s.href || ""))), "Edit on with the margin's script and sheet", 30000);
}
async function editOff(pg) {
  if (await isEdit(pg)) await pg.keyboard.press("Alt+Shift+E");
  await waitFor(async () => !(await isEdit(pg)), "Edit off", 10000);
}

const paras = [
  "He came up the quay road at noon with a canvas bag over one shoulder and the walk of someone who had been told the ground would be level and had not believed it. Eleven years had made him thinner and, somehow, taller. He stopped at the gate and looked at the gatehouse, at the gauge, and finally at her, in that order, as if he were checking a list.",
  "“You still cross your sevens,” he said.",
  "“Dad did,” said Wenna. “Somebody had to.”",
  "They did not embrace. They stood on either side of the gate while the gulls went over, complaining, and the tide made its small noises against the stones. Then Isak lifted the latch himself, which was a thing a guest would not have done and a stranger would not have known how to do, and came in.",
  "He had practised the first sentence for most of the estuary road. In the end he said something about sevens, and the practised sentence went back into his coat with the rest.",
  "She made tea. He drank it standing, with his coat on, looking out through the window over the sink as though the water might do something. It did not. It lay there being mud, and then being less mud, and a heron walked the edge of it with the patience of a clerk.",
  "“I came by the road,” he said at last, “because I wanted to see how long it was.”",
  "“Eleven years,” said Wenna, “and a bit.”",
  "Wenna put the cups in the basin and ran the tap. Behind her she heard him set the bag down on the flags, carefully, the way you put down something that might still be needed. Neither of them spoke.",
];
let book, doc, canon;
const revOf = async () => (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item.revision;
const text = async () => (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item.content;

await kit.test("setup: a chapter with names, a wording, a comment, greyed-out words and the Lab's checks", async () => {
  book = (await api(main, "POST", "/api/v1/projects", { title: "Marks", kind: "novel" })).json.item;
  doc = (await api(main, "GET", `/api/v1/projects/${book.id}/docs`)).json.order[0];
  let rev = (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item.revision;
  rev = (await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: rev, title: "Isak", content: paras.join("\n\n") + "\n" })).json.item.revision;
  canon = (await api(main, "POST", "/api/v1/canons", { name: "Marks Canon", project_id: book.id })).json.item;
  for (const [name, summary] of [["Wenna", "Keeper of the tide book at Skerrow Quay. Precise, wry, slow to forgive."], ["Isak", "Her younger brother. Went out in a green dinghy eleven years ago and did not write."]]) {
    ok((await api(main, "POST", `/api/v1/canons/${canon.id}/entities`, { kind: "character", name, summary })).status < 300, "entity " + name);
  }
  const a = await api(main, "POST", `/api/v1/docs/${doc}/alternatives`, { base_revision: rev, scope: "word", quote: "somehow", before: "thinner and, ", after: ", taller", variants: ["oddly", "strangely"] });
  ok(a.status < 300, "the wording: " + JSON.stringify(a.json).slice(0, 200));
  rev = await revOf();
  const g = await api(main, "POST", `/api/v1/docs/${doc}/ghosts`, { base_revision: rev, ranges: [{ quote: "He had practised the first sentence for most of the estuary road. In the end he said something about sevens, and the practised sentence went back into his coat with the rest.", before: "", after: "" }] });
  ok(g.status < 300, "the ghost: " + JSON.stringify(g.json).slice(0, 200));
  rev = await revOf();
  const c = await api(main, "POST", `/api/v1/projects/${book.id}/comments`, { document_id: doc, body: "He checks the gauge before he looks at her. Keep that, and let her notice it on the page.", base_revision: rev, quote: "at the gauge, and finally at her", before: "gatehouse, ", after: ", in that order" });
  ok(c.status < 300, "the comment: " + JSON.stringify(c.json).slice(0, 200));
  // Suggestions: three on the text as it is, then the text moves on under one of them (its words are gone), then a fourth that puts words in.
  const sug = async (changes, note) => { const r = await api(main, "POST", `/api/v1/projects/${book.id}/suggestions`, { document_id: doc, base_revision: await revOf(), changes, note }); ok(r.status < 300, "suggestion: " + JSON.stringify(r.json).slice(0, 200)); return r.json.item || r.json; };
  await sug([{ quote: ", which was a thing a guest would not have done and a stranger would not have known how to do,", before: "himself", after: " and came in", text: "" }], "A stranger would not know the latch, so the reader already knows he is not one.");
  await sug([{ quote: "complaining", text: "grumbling" }], "Grumbling is what gulls do.");
  await sug([{ quote: "stones", text: "rocks" }]);
  const cur = (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item;
  ok((await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: cur.revision, content: cur.content.replace("small noises against the stones", "small noises against the shingle") })).status < 300, "the text moves on");
  await sug([{ quote: "clerk", where: "before", text: "harbour " }], "It sets up the harbour clerk.");
  const lab = await api(main, "POST", `/api/v1/projects/${book.id}/ai/lab/analyse`, { document_id: doc });
  ok(lab.status < 300, "the Lab: " + JSON.stringify(lab.json).slice(0, 200));
});

const open = async (w, h = 900) => {
  await api(main, "PUT", "/api/v1/me/prefs", { items: { [`view.mode.${book.id}`]: "write" } }); // every page starts in Write: the mode is kept per book
  const ctx = await kit.newContext({ viewport: { width: w, height: h } });
  await ctx.addCookies(await main.cookies());
  const pg = await ctx.newPage();
  kit.watch(pg, "edit " + w);
  await pg.goto(`${kit.base()}/p/${book.slug}/d/${doc}`, { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  await pg.evaluate(() => document.fonts.ready);
  await waitFor(() => pg.evaluate(() => document.querySelectorAll(".scriobh-prose .mention").length >= 2 && document.querySelectorAll(".scriobh-prose .scriobh-alt").length >= 1), "the names and the wording drawn by Write", 60000);
  return { ctx, pg };
};
// The text blocks as the page has them: where every one stands, and how every line breaks.
const rects = (pg) => pg.evaluate(() => { const bs = [...document.querySelectorAll(".scriobh-prose > :not(.mn)")].filter((e) => e.getClientRects().length), t0 = bs[0].getBoundingClientRect().top; return bs.map((e) => { const r = e.getBoundingClientRect(); return [Math.round(r.left * 10) / 10, Math.round((r.top - t0) * 10) / 10, Math.round(r.width * 10) / 10, Math.round(r.height * 10) / 10].join(","); }); }); // the top of each block from the first, so a scroll is not a move
const notesOf = (pg) => pg.evaluate(() => [...document.querySelectorAll(".scriobh-prose .mn")].map((n) => ({ key: n.dataset.key, kind: n.dataset.k, label: n.querySelector(".kl").textContent, line: n.querySelector(".ks").textContent, open: n.open, shown: n.getClientRects().length > 0 })));
const keyOf = (pg, key) => pg.evaluate((k) => { const e = document.querySelector(`.scriobh-prose [data-key="${k}"]:not(.mn)`); return e ? getComputedStyle(e, "::after").content : null; }, key);
const refreshEdit = (pg) => pg.evaluate(() => { document.dispatchEvent(new CustomEvent("scriobh:saved", { detail: {} })); });
const same = (a, b, m) => { const i = a.findIndex((x, k) => x !== b[k]); if (i >= 0 || a.length !== b.length) throw new Error(`${m}: block ${i} is ${a[i]}, was ${b[i]}`); };
const ready = (pg, n) => waitFor(async () => (await notesOf(pg)).length >= n, `${n} notes drawn`, 30000);

let wide, before;
await kit.test("Write is untouched until Edit is on: no notes, no keys, no sheet", async () => {
  wide = await open(1440);
  const pg = wide.pg;
  eq(await pg.evaluate(() => document.querySelectorAll(".mn, .em-top, [data-key]").length), 0, "something of Edit is on the page in Write");
  before = { html: await pg.evaluate(() => document.querySelector(".scriobh-prose").innerHTML), rects: await rects(pg) };
});

await kit.test("Edit on: every kind drawn with its key, and a one-line note beside it with the same key", async () => {
  const pg = wide.pg;
  await editOn(pg);
  await ready(pg, 7);
  const ns = await notesOf(pg);
  const by = (k) => ns.filter((n) => n.kind === k).length;
  ok(by("E") >= 2 && by("W") === 1 && by("C") === 1 && by("G") === 1 && by("L") >= 1, "the kinds: " + JSON.stringify(ns.map((n) => n.key)));
  for (const n of ns) {
    eq(await keyOf(pg, n.key), `"${n.key}"`, "the key drawn on the text for " + n.key);
    ok(n.shown, "note " + n.key + " is not drawn");
  }
  const e1 = ns.find((n) => n.key === "E1");
  ok(/Wenna|Isak/.test(e1.line), "the name's note says its name: " + e1.line);
  ok(ns.find((n) => n.kind === "W").line.includes("oddly"), "the wording's note lists the others");
  ok(/gauge/.test(ns.find((n) => n.kind === "C").line), "the comment's note starts its text");
  eq(ns.find((n) => n.kind === "G").label, "Greyed out", "the greyed-out note");
});

await kit.test("beside each line at 1440, in order and clear of each other; the key takes no width", async () => {
  const pg = wide.pg;
  await sleep(400);
  const g = await pg.evaluate(() => {
    const col = document.querySelector(".scriobh-prose").getBoundingClientRect(), out = [];
    for (const n of document.querySelectorAll(".scriobh-prose .mn")) {
      if (!n.getClientRects().length) continue;
      const r = n.getBoundingClientRect(), a = document.querySelector(`.scriobh-prose [data-key="${n.dataset.key}"]:not(.mn)`), ar = a.getClientRects()[0];
      out.push({ key: n.dataset.key, left: r.left, top: r.top, bottom: r.bottom, ay: ar.top + ar.height / 2, colRight: col.right });
    }
    return out;
  });
  ok(g.length >= 7, "notes laid out: " + g.length);
  for (const n of g) ok(n.left >= n.colRight + 40, `${n.key} is beside the column: left ${n.left}, column ends ${n.colRight}`);
  const s = [...g].sort((a, b) => a.top - b.top);
  for (let i = 1; i < s.length; i++) ok(s[i].top >= s[i - 1].bottom - 0.5, `${s[i].key} overlaps ${s[i - 1].key}`);
  const byLine = [...g].sort((a, b) => a.ay - b.ay || a.top - b.top).map((n) => n.key).join(), byNote = s.map((n) => n.key).join();
  eq(byNote, byLine, "the notes are not in the order of their lines");
  same(await rects(pg), before.rects, "a block of the text moved or broke its lines differently in Edit");
  if (shots) await pg.screenshot({ path: join(shots, "marks-1440.png") });
  if (shots) { await pg.emulateMedia({ colorScheme: "dark" }); await pg.screenshot({ path: join(shots, "marks-1440-dark.png") }); await pg.emulateMedia({ colorScheme: "light" }); }
});

await kit.test("each key stands in the line gap above the first letter of its word and clear of it (1440 and 1152)", async () => {
  for (const w of [1440, 1152]) {
    const { ctx, pg } = await open(w);
    await editOn(pg);
    await ready(pg, 5);
    await sleep(600);
    // The key's box is its pseudo-element's (width and height as the browser lays them out, its offset in the widget's own box); the letter's box is the first character's: its
    // Range rect across, and the ink of the letter (the font's ascent for that letter above the baseline) down, since the Range rect is the whole line's content area.
    const r = await pg.evaluate(() => {
      const out = [], cv = document.createElement("canvas").getContext("2d");
      for (const k of document.querySelectorAll(".scriobh-prose .em-key")) {
        if (!k.getClientRects().length) continue;
        const cs = getComputedStyle(k, "::after"), kb = k.getBoundingClientRect(), tw = document.createTreeWalker(document.querySelector(".scriobh-prose"), NodeFilter.SHOW_TEXT);
        tw.currentNode = k;
        let t = tw.nextNode();
        while (t && !/\S/.test(t.data)) t = tw.nextNode();
        if (!t) continue;
        const i = t.data.search(/\S/), g = document.createRange();
        g.setStart(t, i); g.setEnd(t, i + 1);
        const gr = g.getBoundingClientRect(), fc = getComputedStyle(t.parentElement);
        cv.font = `${fc.fontStyle} ${fc.fontWeight} ${fc.fontSize} ${fc.fontFamily}`;
        const m = cv.measureText(t.data[i]), base = gr.bottom - m.fontBoundingBoxDescent, ink = { top: base - m.actualBoundingBoxAscent, bottom: base + m.actualBoundingBoxDescent, left: gr.left, right: gr.right };
        const left = kb.left + (parseFloat(cs.left) || 0), bottom = kb.bottom - (parseFloat(cs.bottom) || 0), kw = parseFloat(cs.width) || 0, kh = parseFloat(cs.height) || 0;
        const box = { left, right: left + kw, top: bottom - kh, bottom };
        out.push({ key: k.dataset.key, kw, kh, k2: k.classList.contains("k2"), clear: box.bottom <= ink.top + 0.5 || box.top >= ink.bottom || box.right <= ink.left || box.left >= ink.right, box, ink, ch: t.data[i] });
      }
      return out;
    });
    ok(r.length >= 6, `${w}: keys measured: ${r.length}`);
    for (const k of r) { ok(k.kw > 4 && k.kh > 4, `${w}: ${k.key} has no box (${k.kw}x${k.kh})`); ok(k.clear, `${w}: ${k.key} sits on the letter "${k.ch}": ${JSON.stringify(k.box)} against ${JSON.stringify(k.ink)}`); }
    await ctx.close();
  }
});

await kit.test("one note is open at a time, in the accent, and a click on a mark opens its note", async () => {
  const pg = wide.pg;
  await pg.locator(".scriobh-prose .mention").first().click();
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.open).map((n) => n.key).join() === "E1", "E1 open", 4000);
  await pg.locator('#em-nW1 > summary').click();
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.open).map((n) => n.key).join() === "W1", "only W1 open", 4000);
  const c = await pg.evaluate(() => { const n = document.getElementById("em-nW1"); return { border: getComputedStyle(n).borderTopColor, accent: getComputedStyle(document.documentElement).getPropertyValue("--accent").trim() || null }; });
  ok(c.border !== "rgba(0, 0, 0, 0)", "the open note has a border: " + c.border);
  ok(await pg.locator("#em-nW1 button", { hasText: "Use this" }).count() >= 1, "the wording's note holds Use this");
});

await kit.test("Show in the margin: a kind off leaves the margin and the text's marks, says 2 · hidden, and not a word moves", async () => {
  const pg = wide.pg;
  await pg.locator("#em-top summary").click();
  const row = pg.locator("#em-top li", { hasText: "Names" });
  await row.waitFor();
  const m0 = await rects(pg);
  const nE = (await notesOf(pg)).filter((n) => n.kind === "E").length;
  ok(/\b\d+\b/.test(await row.locator(".c").textContent()), "the count");
  await row.locator("input").uncheck();
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.kind === "E" && n.shown).length === 0, "the names' notes gone", 4000);
  eq((await row.locator(".c").textContent()).trim(), `${nE} · hidden`, "the hidden count");
  eq((await pg.evaluate(() => getComputedStyle(document.querySelector(".scriobh-prose .mention")).textDecorationLine)), "none", "the names' line under the words");
  ok(await pg.evaluate(() => !document.querySelector('.scriobh-prose .em-key[data-key="E1"]').getClientRects().length), "the names' key is still drawn");
  await sleep(300);
  eq((await rects(pg)).join("|"), m0.join("|"), "text moved when a kind was hidden");
  await row.locator("input").check();
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.kind === "E" && n.shown).length === nE, "the names' notes back", 4000);
  eq((await rects(pg)).join("|"), m0.join("|"), "text moved when a kind came back");
});

await kit.test("suggestions as tracked changes: words that go are struck, words that come in are marked by a point and sit in the note, nothing moves, a head card counts them", async () => {
  const pg = wide.pg;
  await refreshEdit(pg);
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.kind === "S").length === 3, "three suggestions that fit", 30000);
  const head = await pg.locator("#em-sug").innerText();
  ok(/4 waiting/.test(head) && /1 no longer fits/.test(head) && /Accept all/.test(head), "the head card: " + head);
  const f = await pg.evaluate(() => ({
    struck: [...document.querySelectorAll(".scriobh-prose .em-sd")].map((e) => getComputedStyle(e).textDecorationLine + "|" + e.textContent.slice(0, 12)),
    marks: [...document.querySelectorAll(".scriobh-prose .em-si")].map((e) => e.getBoundingClientRect().width),
  }));
  ok(f.struck.length === 2 && f.struck.every((x) => x.startsWith("line-through")), "the struck words: " + JSON.stringify(f.struck));
  eq(f.marks.length, 2, "the points where words come in");
  ok(f.marks.every((w) => w === 0), "a point takes room: " + f.marks);
  const sn = (await notesOf(pg)).filter((n) => n.kind === "S");
  ok(sn.some((n) => /grumbling/.test(n.line)) && sn.some((n) => /harbour/.test(n.line)), "the notes say what they do: " + JSON.stringify(sn.map((n) => n.line)));
  await sleep(400);
  same(await rects(pg), before.rects, "a line moved when suggestions were drawn");
  if (shots) await pg.screenshot({ path: join(shots, "suggestions-1440.png") });
  if (shots) { await pg.emulateMedia({ colorScheme: "dark" }); await pg.screenshot({ path: join(shots, "suggestions-1440-dark.png") }); await pg.emulateMedia({ colorScheme: "light" }); }
});

await kit.test("Dismiss turns a suggestion down and the text stays; Accept changes it as one step; Accept all… asks first", async () => {
  const pg = wide.pg, texts = async () => (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item.content;
  const was = await texts();
  const sw = (await notesOf(pg)).find((n) => n.kind === "S" && /grumbling/.test(n.line));
  await pg.locator(`#em-n${sw.key} > summary`).click();
  await pg.locator(`#em-n${sw.key} button`, { hasText: "Dismiss" }).click();
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.kind === "S").length === 2, "the dismissed one gone", 8000);
  eq(await texts(), was, "Dismiss changed the text");
  eq((await api(main, "GET", `/api/v1/projects/${book.id}/suggestions?document_id=${doc}&status=rejected`)).json.items.length, 1, "the dismissed one is kept as rejected");
  const cut = (await notesOf(pg)).find((n) => n.kind === "S" && /cut/.test(n.line));
  await pg.locator(`#em-n${cut.key} > summary`).click();
  await pg.locator(`#em-n${cut.key} button`, { hasText: "Accept" }).click();
  await waitFor(async () => !(await texts()).includes("which was a thing a guest"), "the clause cut", 10000);
  await waitFor(async () => !(await pg.evaluate(() => document.querySelector(".scriobh-prose").textContent)).includes("which was a thing a guest"), "the editor holds the new text", 10000);
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.kind === "S").length === 1, "the accepted one gone", 10000);
  await pg.locator("#em-sug button", { hasText: "Accept all…" }).click();
  ok(/as one change/.test(await pg.locator("#em-sug").innerText()), "Accept all… asks first");
  eq((await texts()).includes("harbour clerk"), false, "asking changed the text");
  await pg.locator("#em-sug button", { hasText: /^Accept all$/ }).click();
  await waitFor(async () => (await texts()).includes("harbour clerk"), "the last one in", 10000);
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.kind === "S").length === 0, "no suggestion left on the page", 10000);
});

await kit.test("under 1280 px nothing is in the text's flow: the notes are closed to the eye, one opens as an overlay by its mark or by Tab, the head card is a control at the foot of the window (1152 and 390)", async () => {
  for (const [w, h] of [[1152, 900], [390, 800]]) {
    const { ctx, pg } = await open(w, h);
    const was = await rects(pg);
    await editOn(pg);
    await ready(pg, 5);
    await sleep(700);
    same(await rects(pg), was, `${w}: Edit moved the text`);
    const g = await pg.evaluate(() => {
      const t = document.getElementById("em-top"), c = getComputedStyle(t), tr = t.getBoundingClientRect();
      return { beside: document.querySelector(".paper").classList.contains("em-beside"), sw: document.documentElement.scrollWidth, iw: innerWidth, fixed: c.position, inWin: tr.bottom <= innerHeight && tr.top >= 0 && tr.right <= innerWidth,
        drawn: [...document.querySelectorAll(".scriobh-prose .mn")].filter((n) => { const r = n.getBoundingClientRect(); return r.width > 2 || r.height > 2; }).length };
    });
    ok(!g.beside, w + ": notes beside the line");
    ok(g.sw <= g.iw, `${w}: sideways scroll (${g.sw} > ${g.iw})`);
    eq(g.fixed, "fixed", w + ": the head card is not in the flow");
    ok(g.inWin, w + ": the head card is inside the window");
    eq(g.drawn, 0, w + ": closed notes are drawn");
    // By Tab: a note's summary takes the focus and opens as an overlay under its paragraph (or above it), one at a time, clear of the window's edges.
    const keys = (await notesOf(pg)).map((n) => n.key);
    for (const key of [keys[0], keys[2], keys[keys.length - 1]]) {
      await pg.locator(`#em-n${key} > summary`).focus();
      await waitFor(() => pg.evaluate((k) => document.getElementById("em-n" + k).open, key), `${key} opened by the focus`, 5000);
      const o = await pg.evaluate((k) => {
        const n = document.getElementById("em-n" + k), r = n.getBoundingClientRect(), b = n.closest(".scriobh-prose > *"), p = b.getBoundingClientRect(), a = document.querySelector(`.scriobh-prose [data-key="${k}"]:not(.mn)`).getBoundingClientRect();
        return { open: document.querySelectorAll(".scriobh-prose .mn[open]").length, pos: getComputedStyle(n).position, inWin: r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight, clear: r.top >= p.bottom - 1 || r.bottom <= p.top + 1 || r.top >= a.bottom - 1 || r.bottom <= a.top + 1 };
      }, key);
      eq(o.open, 1, `${w}: ${key}: notes open at once`);
      eq(o.pos, "fixed", `${w}: ${key} is an overlay`);
      ok(o.inWin, `${w}: ${key} runs off the window`);
      ok(o.clear, `${w}: ${key} covers its own words`);
      same(await rects(pg), was, `${w}: opening ${key} moved the text`);
    }
    // Escape closes it, and the text keeps the keyboard.
    await pg.keyboard.press("Escape");
    await waitFor(() => pg.evaluate(() => !document.querySelector(".scriobh-prose .mn[open]")), "Escape closed the note", 5000);
    // A click on a mark opens its note too, and a click on the text elsewhere puts it away.
    await pg.locator(".scriobh-prose .mention").first().click();
    await waitFor(() => pg.evaluate(() => !!document.querySelector(".scriobh-prose .mn[open]")), "a click on a name opened its note", 5000);
    same(await rects(pg), was, `${w}: the click moved the text`);
    await pg.locator(".scriobh-prose > p").nth(3).click({ position: { x: 40, y: 8 } });
    await waitFor(() => pg.evaluate(() => !document.querySelector(".scriobh-prose .mn[open]")), "a click elsewhere put the note away", 5000);
    // Show in the margin: a control, open over the text.
    await pg.locator("#em-top .showm > summary").click();
    const sm = await pg.evaluate(() => { const r = document.getElementById("em-top").getBoundingClientRect(); return { open: document.querySelector("#em-top .showm").open, top: r.top, bottom: r.bottom, h: innerHeight }; });
    ok(sm.open && sm.top >= 0 && sm.bottom <= sm.h, `${w}: Show in the margin opens inside the window ${JSON.stringify(sm)}`);
    same(await rects(pg), was, `${w}: Show in the margin moved the text`);
    if (shots) await pg.screenshot({ path: join(shots, `marks-${w}.png`) });
    await ctx.close();
  }
});

await kit.test("Dismiss on a check, and Dealt with on a comment, go through their ops", async () => {
  const pg = wide.pg;
  const ns = await notesOf(pg), lab = ns.find((n) => n.kind === "L"), nl = ns.filter((n) => n.kind === "L").length;
  await pg.locator(`#em-n${lab.key} > summary`).click();
  await pg.locator(`#em-n${lab.key} button`, { hasText: "Dismiss" }).click();
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.kind === "L").length === nl - 1, "the check gone", 8000);
  const c = ns.find((n) => n.kind === "C");
  await pg.locator(`#em-n${c.key} > summary`).click();
  await pg.locator(`#em-n${c.key} button`, { hasText: "Dealt with" }).click();
  await waitFor(async () => (await notesOf(pg)).filter((n) => n.kind === "C").length === 0, "the comment gone", 10000);
  await wide.ctx.close(); // the page that held the chapter for writing is done: a later one may take it
});

await kit.test("leaving Edit puts the page back as it was: the same HTML, the same lines, no key or note left", async () => {
  const { ctx, pg } = await open(1440);
  await sleep(2500);
  const html0 = await pg.evaluate(() => document.querySelector(".scriobh-prose").innerHTML), r0 = await rects(pg);
  await editOn(pg);
  await ready(pg, 5);
  await editOff(pg);
  await waitFor(async () => (await pg.evaluate(() => document.querySelectorAll(".mn, .em-top, .em-key, .em-bar").length)) === 0, "the notes gone", 5000);
  await sleep(500);
  same(await rects(pg), r0, "Write's lines after Edit");
  eq(await pg.evaluate(() => document.querySelector(".scriobh-prose").innerHTML), html0, "Write's text HTML after Edit");
  eq(await pg.evaluate(() => document.querySelector(".paper").className.includes("em-")), false, "a class of Edit is left on the page");
  await editOn(pg);
  await ready(pg, 5);
  await ctx.close();
});

await kit.test("a version on the page: change bars with V keys and notes, the head card reads it three ways and steps back, and Go back to this version restores it as one step", async () => {
  const cur = (await api(main, "GET", `/api/v1/docs/${doc}`)).json.item;
  ok((await api(main, "PATCH", `/api/v1/docs/${doc}`, { base_revision: cur.revision, content: cur.content.replace("She made tea.", "She made tea, strong and black.") })).status < 300, "the change since");
  const { ctx, pg } = await open(1440);
  await editOn(pg); await ready(pg, 3);
  await pg.locator("#em-top .em-enter button", { hasText: "Compare with a version" }).click();
  await pg.locator("#em-cmp").waitFor({ timeout: 15000 });
  await pg.locator("#cmp-page p.chg.em-v").first().waitFor();
  const f = await pg.evaluate(() => ({
    cmp: document.querySelector("#paper").classList.contains("cmp"),
    editor: getComputedStyle(document.querySelector("#editor")).display,
    bars: [...document.querySelectorAll("#cmp-page p.chg.em-bar.em-v")].map((p) => p.dataset.key + ":" + getComputedStyle(p, "::after").content),
    notes: [...document.querySelectorAll("#cmp-page .mn")].map((n) => n.dataset.key + "|" + n.querySelector(".ks").textContent),
    notice: (document.querySelector('[data-bar="cmp"], #bar-cmp, .lockbar') || document.body).textContent.includes("read only"),
  }));
  eq(f.cmp, true, "Compare is not on the page"); eq(f.editor, "none", "the editor is not held away");
  ok(f.bars.length >= 1 && f.bars[0].startsWith('V1:"V1"'), "the V keys: " + JSON.stringify(f.bars));
  ok(f.notes.length === f.bars.length && /words? added|taken out/.test(f.notes[0]), "the notes: " + JSON.stringify(f.notes));
  eq(f.notice, true, "the read only line");
  const hd = await pg.locator("#em-cmp").evaluate((e) => e.textContent);
  for (const w of [/Comparing with/, /By word/, /By paragraph/, /Read it/, /words added/, /Earlier/, /Later/, /Go back to this version/, /Back to my text/]) ok(w.test(hd), `the head card lacks ${w}: ${hd}`);
  const g = await pg.evaluate(() => { const c = document.querySelector("#cmp-page").getBoundingClientRect(), n = document.querySelector("#cmp-page .mn").getBoundingClientRect(); return { col: c.right, left: n.left, abs: getComputedStyle(document.querySelector("#cmp-page .mn")).position }; });
  ok(g.abs === "absolute" && g.left > g.col + 40, "the note is not beside the line: " + JSON.stringify(g));
  await pg.locator("#em-cmp button", { hasText: "By paragraph" }).click();
  await waitFor(() => pg.evaluate(() => [...document.querySelectorAll("#em-cmp button[aria-pressed=true]")].some((b) => b.textContent === "By paragraph")), "by paragraph", 8000);
  await pg.locator("#em-cmp button", { hasText: "Read it" }).click();
  await waitFor(() => pg.evaluate(() => /^Reading/.test(document.querySelector("#em-cmp .eyebrow").textContent) && !document.querySelector("#cmp-page p.chg")), "read it", 8000);
  await pg.locator("#em-cmp button", { hasText: "By word" }).click();
  await pg.locator("#cmp-page p.chg.em-v").first().waitFor();
  if (shots) await pg.screenshot({ path: join(shots, "version-1440.png") });
  if (shots) { await pg.emulateMedia({ colorScheme: "dark" }); await pg.screenshot({ path: join(shots, "version-1440-dark.png") }); await pg.emulateMedia({ colorScheme: "light" }); }
  // Go back to this version
  const was = await text();
  await pg.locator("#em-cmp button", { hasText: "Go back to this version" }).click();
  await waitFor(async () => (await text()) !== was, "the text restored", 15000);
  ok(!(await text()).includes("strong and black"), "the restore did not take the change out");
  await waitFor(() => pg.evaluate(() => !document.querySelector("#cmp-page") && !document.querySelector("#em-cmp")), "the page is the writer's again", 8000);
  await waitFor(() => pg.evaluate(() => !document.querySelector(".scriobh-prose").textContent.includes("strong and black")), "the editor holds the restored text", 8000);
  await ctx.close();
});

await kit.test("an edition on the page: a double bar and D keys, Suggest this change makes a suggestion and no text moves, Put this chapter back… asks and puts it back", async () => {
  const epub = readFileSync(makeEpub(join(kit.tmp, "marks.epub"), "ok", kit.tmp)).toString("base64");
  const pv = await api(main, "POST", "/api/v1/imports/preview", { name: "marsh", epub });
  ok(pv.status === 200, "preview " + JSON.stringify(pv.json).slice(0, 200));
  const ap = await api(main, "POST", "/api/v1/imports", { name: "marsh", epub, token: pv.json.token, title: "The Marsh Almanac", kind: "nonfiction", edition_label: "First printing", edits: [] });
  ok(ap.status === 201, "apply " + JSON.stringify(ap.json).slice(0, 200));
  const docs = (await api(main, "GET", `/api/v1/projects/${ap.json.project_id}/docs`)).json.items, road = docs.find((d) => d.title === "The Road");
  const r0 = (await api(main, "GET", `/api/v1/docs/${road.id}`)).json.item;
  // three kinds of difference in one chapter: a paragraph reworded, one the edition has and the book lacks, one the book has and the edition lacks
  const pa = r0.content.split("\n\n");
  ok(pa.length >= 5, "the chapter has paragraphs: " + pa.length);
  pa[0] = pa[0].replace(" marsh ", " marsh EDITED words here ");
  const cutP = pa.splice(2, 1)[0];
  pa.splice(3, 0, "A paragraph only the book has, put in by the writer after the edition came out.");
  ok((await api(main, "PATCH", `/api/v1/docs/${road.id}`, { base_revision: r0.revision, content: pa.join("\n\n") })).status < 300, "the book edited");
  const dBase = `/api/v1/projects/${ap.json.project_id}/editions/${ap.json.edition_id}/diff`;
  const key = (await api(main, "GET", dBase)).json.steps.find((x) => (x.head || []).some((h) => h.document_id === road.id)).key;
  const hunks = (await api(main, "GET", `${dBase}?chapter=${encodeURIComponent(key)}`)).json.steps.find((x) => x.key === key).hunks;
  ok(hunks.length >= 3 && ["replace", "added", "removed"].every((k) => hunks.some((h) => h.kind === k)), "the server's differences: " + JSON.stringify(hunks.map((h) => h.kind)));
  const offered = hunks.filter((h) => !h.offer_refused).length;
  const ctx = await kit.newContext({ viewport: { width: 1440, height: 900 } });
  await ctx.addCookies(await main.cookies());
  const pg = await ctx.newPage();
  kit.watch(pg, "edit edition");
  await pg.goto(`${kit.base()}/p/${ap.json.slug}/d/${road.id}`, { waitUntil: "load" });
  await pg.waitForSelector(".scriobh-prose");
  await editOn(pg);
  await pg.locator("#em-top").waitFor();
  await pg.locator("#em-top .em-enter button", { hasText: "Compare with an edition" }).click();
  await pg.locator("#em-cmp").waitFor({ timeout: 20000 });
  await pg.locator("#cmp-page p.chg.em-d").first().waitFor();
  const f = await pg.evaluate(() => ({
    bars: [...document.querySelectorAll("#cmp-page p.chg.em-d")].map((p) => p.dataset.key + ":" + getComputedStyle(p, "::after").content),
    before: getComputedStyle(document.querySelector("#cmp-page p.chg.em-d"), "::before").borderLeftStyle + "|" + getComputedStyle(document.querySelector("#cmp-page p.chg.em-d"), "::before").borderRightStyle,
    notes: [...document.querySelectorAll("#cmp-page .mn")].map((n) => n.textContent),
  }));
  ok(f.bars.length >= 1 && f.bars[0].startsWith('D1:"D1"'), "the D keys: " + JSON.stringify(f.bars));
  eq(f.before, "solid|solid", "the double bar");
  eq(f.notes.length, hunks.length, "a note for every difference the server counts");
  const mine = await pg.evaluate(() => [...document.querySelectorAll("#cmp-page .mn")].map((n) => { const p = n.previousElementSibling; return { sum: n.querySelector(".ks").textContent, para: p.textContent, quotes: [...n.querySelectorAll(".mbody p")].map((q) => q.textContent), key: n.dataset.key }; }));
  for (const [i, m] of mine.entries()) {
    const q = m.quotes.find((t) => /^In the (book|edition): /.test(t));
    const want = q.replace(/^In the (book|edition): “/, "").replace(/…?”$/, "").slice(0, 16);
    ok(m.para.replace(/\[(added|taken out): |\]/g, "").includes(want), `note ${m.key} (${m.sum}) sits by the wrong paragraph: wants "${want}" in "${m.para.slice(0, 80)}"`);
  }
  for (const [k, w] of [["replace", /reworded/], ["added", /only in the book/], ["removed", /only in the edition/]]) ok(mine.some((m) => w.test(m.sum)), `no note says ${k}: ` + JSON.stringify(mine.map((m) => m.sum)));
  const hd = await pg.locator("#em-cmp").evaluate((e) => e.textContent);
  ok(new RegExp(offered === 1 ? "Suggest the change" : `Suggest the ${offered} changes`).test(hd) && /Put this chapter back/.test(hd) && /Back to my text/.test(hd), "the head card: " + hd);
  ok(new RegExp(`${hunks.length} differences`).test(hd), "the count: " + hd);
  if (shots) await pg.screenshot({ path: join(shots, "edition-1440.png") });
  const before = (await api(main, "GET", `/api/v1/docs/${road.id}`)).json.item;
  const sugs = async () => (await api(main, "GET", `/api/v1/projects/${ap.json.project_id}/suggestions?document_id=${road.id}&status=open`)).json.items.length;
  const rw = pg.locator("#cmp-page .mn", { hasText: "reworded" });
  await rw.locator("> summary").click();
  await rw.locator("button", { hasText: "Suggest this change" }).click();
  await waitFor(async () => (await sugs()) === 1, "a suggestion made", 15000);
  eq((await api(main, "GET", `/api/v1/docs/${road.id}`)).json.item.content, before.content, "Suggest this change changed the text");
  if (offered > 1) {
    await pg.locator("#em-cmp button", { hasText: /^Suggest the/ }).click();
    await waitFor(async () => (await sugs()) === offered, `${offered} suggestions in all`, 15000);
  }
  await pg.locator("#em-cmp button", { hasText: "Put this chapter back as the edition had it" }).click();
  ok(/Put this chapter back as the edition had it\?/.test(await pg.locator("#em-cmp").evaluate((e) => e.textContent)), "it did not ask");
  eq((await api(main, "GET", `/api/v1/docs/${road.id}`)).json.item.content, before.content, "asking changed the text");
  await pg.locator("#em-cmp button", { hasText: "Put it back" }).click();
  await waitFor(async () => !(await api(main, "GET", `/api/v1/docs/${road.id}`)).json.item.content.includes("EDITED words here"), "the chapter put back", 15000);
  await waitFor(() => pg.evaluate(() => !document.querySelector("#cmp-page")), "the page is the writer's again", 8000);
  await waitFor(() => pg.evaluate(() => !document.querySelector(".scriobh-prose").textContent.includes("EDITED words here")), "the editor holds the put-back text", 8000);
  await ctx.close();
});

await kit.test("History's own compare taking the page over: Edit's head card goes away, the keys follow, and leaving puts every key away so Compare can be opened again", async () => {
  const { ctx, pg } = await open(1440);
  await editOn(pg); await ready(pg, 3);
  await pg.locator("#em-top .em-enter button", { hasText: "Compare with a version" }).click();
  await pg.locator("#em-cmp").waitFor({ timeout: 15000 });
  await pg.evaluate(() => window.scriobh.compare.show({ segments: [{ op: "equal", text: "Same words, " }, { op: "insert", text: "and some new ones" }, { op: "equal", text: ".\n\nA second paragraph." }, { op: "delete", text: "\n\nGone." }], name: "History", notice: "Comparing, from History." }, null));
  await waitFor(() => pg.evaluate(() => !document.querySelector("#em-cmp") && !document.querySelector("#em-top").classList.contains("em-cmpon") && document.querySelectorAll("#cmp-page p.chg[data-key]").length === 2), "Edit's card gone and the keys on the other compare", 8000);
  const m = await pg.evaluate(() => [...document.querySelectorAll("#cmp-page .mn")].map((n) => n.textContent));
  ok(m.length === 2 && !m.some((t) => /since/.test(t)), "the notes of another script's compare: " + JSON.stringify(m));
  await pg.evaluate(() => window.scriobh.compare.leave(true));
  await waitFor(() => pg.evaluate(() => !document.querySelector("#cmp-page")), "left", 5000);
  await pg.locator("#em-top .showm").waitFor({ state: "visible" });
  await pg.locator("#em-top .em-enter button", { hasText: "Compare with a version" }).click();
  await pg.locator("#em-cmp").waitFor({ timeout: 15000 });
  // switching Edit off while a compare is up puts the page back
  await editOff(pg);
  await waitFor(() => pg.evaluate(() => !document.querySelector("#cmp-page") && !document.querySelector(".mn, #em-cmp, #em-top")), "Write again", 8000);
  await ctx.close();
});

await kit.test("with the keyboard alone: a note opens with Enter, its buttons are reached with Tab and show a focus ring, Space turns a kind off in Show in the margin", async () => {
  const { ctx, pg } = await open(1440);
  await editOn(pg); await ready(pg, 3);
  const n = (await notesOf(pg)).find((x) => x.kind === "W");
  await pg.locator(`#em-n${n.key} > summary`).focus();
  await pg.keyboard.press("Enter");
  eq(await pg.evaluate((k) => document.getElementById("em-n" + k).open, n.key), true, "Enter did not open the note");
  await pg.keyboard.press("Tab");
  const f = await pg.evaluate((k) => { const a = document.activeElement, o = getComputedStyle(a); return { inside: !!a.closest("#em-n" + k), tag: a.tagName, ring: o.outlineStyle !== "none" && parseFloat(o.outlineWidth) > 0 }; }, n.key);
  ok(f.inside && /BUTTON|A/.test(f.tag), "Tab did not reach a button in the note: " + JSON.stringify(f));
  ok(f.ring, "no focus ring on the note's button");
  await pg.keyboard.press("Shift+Tab");
  await pg.keyboard.press("Space");
  eq(await pg.evaluate((k) => document.getElementById("em-n" + k).open, n.key), false, "Space did not close the note");
  await pg.locator('#em-top .showm > summary').focus();
  await pg.keyboard.press("Enter");
  await pg.locator('#em-top input[data-k="E"]').focus();
  await pg.keyboard.press("Space");
  await waitFor(() => pg.evaluate(() => document.querySelector(".paper").classList.contains("em-hide-E")), "Names off from the keyboard", 5000);
  await pg.keyboard.press("Space");
  await waitFor(() => pg.evaluate(() => !document.querySelector(".paper").classList.contains("em-hide-E")), "Names back", 5000);
  await ctx.close();
});

await kit.test("Open in the panel on a name's note shows the entry in Edit's cast column, and the drawer stays shut", async () => {
  const { ctx, pg } = await open(1440);
  await editOn(pg);
  await ready(pg, 4);
  await waitFor(() => pg.evaluate(() => !!(window.scriobh.edit && window.scriobh.edit.wide)), "the cast column", 20000);
  const n = pg.locator('.mn[data-k="E"]').first();
  await n.locator("summary").click();
  await n.getByText("Open in the panel").click();
  await waitFor(() => pg.evaluate(() => !!document.querySelector("#edit-cast #lk-main") && /Primary Canon/.test(document.querySelector("#edit-cast").innerText)), "the entry in the column", 20000);
  ok(await pg.evaluate(() => !document.querySelector("#inspector.is-open")), "the drawer opened: the entry should be in the column");
  await ctx.close();
});

await kit.test("a comment and a suggestion arriving by a live update while the caret is in the text at 1152 move nothing: not a line, not the scroll, not the caret", async () => {
  // The page's comment marks are loaded when it opens with a comment on it (as in Write), so one is there before it opens; the second arrives live.
  ok((await api(main, "POST", `/api/v1/projects/${book.id}/comments`, { document_id: doc, body: "Canvas again, and the bag.", base_revision: await revOf(), quote: "canvas bag" })).status < 300, "the first comment");
  const { ctx, pg } = await open(1152, 900);
  await editOn(pg);
  await ready(pg, 5);
  await pg.locator(".scriobh-prose > p").nth(5).click({ position: { x: 90, y: 8 } });
  await pg.evaluate(() => scrollTo(0, 240));
  await sleep(1500);
  const state = () => pg.evaluate(() => { const v = window.scriobh.write.editor.view; return { head: v.state.selection.head, y: Math.round(scrollY), focus: document.querySelector(".scriobh-prose").contains(document.activeElement), caretAt: Math.round(v.coordsAtPos(v.state.selection.head).top) }; });
  const was = await rects(pg), st = await state(), n0 = (await notesOf(pg)).length;
  ok(st.focus && st.y > 100, "the caret is in the text and the page is scrolled: " + JSON.stringify(st));
  const c = await api(main, "POST", `/api/v1/projects/${book.id}/comments`, { document_id: doc, body: "Small noises is the second time the tide is heard. Keep one.", base_revision: await revOf(), quote: "tide made its small noises" });
  ok(c.status < 300, "the comment: " + JSON.stringify(c.json).slice(0, 160));
  const g = await api(main, "POST", `/api/v1/projects/${book.id}/suggestions`, { document_id: doc, base_revision: await revOf(), changes: [{ quote: "heron", text: "egret" }], note: "Silt is the word on this coast." });
  ok(g.status < 300, "the suggestion: " + JSON.stringify(g.json).slice(0, 160));
  await pg.evaluate(() => { for (const t of ["comment.created", "suggestion.created"]) document.dispatchEvent(new CustomEvent("scriobh:event", { detail: { type: t } })); });
  await waitFor(async () => (await notesOf(pg)).length >= n0 + 2, "the two new notes", 30000);
  await sleep(600);
  same(await rects(pg), was, "a live update moved the text");
  const after = await state();
  eq(JSON.stringify(after), JSON.stringify(st), "the caret, the scroll and the focus after the update");
  // They are reached like the others: the new notes are there to open (a card at the foot counts the suggestion).
  ok((await notesOf(pg)).some((n) => n.kind === "C" && /Small noises/.test(n.line)), "the comment's note is drawn");
  await ctx.close();
});

await kit.finish("e2e-editmarks");
