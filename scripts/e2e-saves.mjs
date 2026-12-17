#!/usr/bin/env node
// The writing page's save states, one step each, in a real Chromium against the real binary.
//
//   node scripts/e2e-saves.mjs [--only substring]
//
// docs/DESIGN.md lists nine save states and the lock. Each step brings one about the way a writer meets it
// (a cut network, an expired session, a slow or refusing server, a second tab, a reader's role) and checks
// what the writer is told: the state's word, the notice's words, and the line read out to a screen reader.
// Every failure step then puts things right and checks the text reached the server, so a state never
// hides lost words. The steps read words and roles, not the page's layout, so they hold when the page
// around them is redrawn (Instrument, phase I2): only the three finders below know where the words live.
import { createKit, eq, ok } from "./e2e-kit.mjs";

const args = process.argv.slice(2);
const kit = await createKit("e2e-saves");
kit.atRest = true; // this script tests the page at rest: no pinned bar (e2e-kit's pinEdges)
kit.deadline(6 * 60 * 1000);
kit.only = args.includes("--only") ? args[args.indexOf("--only") + 1] : "";
const { api, waitFor, sleep } = kit;

// ---- where the words live: the only three places that know the page's markup
const word = (page) => page.locator("#save-word").innerText();             // the state's word
const state = (page) => page.locator("#save-state").getAttribute("data-state");
const notices = (page) => page.getByRole("group", { name: "Notice" }).allInnerTexts().then((a) => a.join("\n"));
const spoken = (page) => page.getByRole("status").filter({ hasText: /\S/ }).allInnerTexts().then((a) => a.join("\n"));

const { ctx: main, page: pg } = await kit.signedIn();
const seed = async (title) => {
  const made = (await api(main, "POST", "/api/v1/projects", { title, kind: "novel" })).json.item;
  const doc = (await api(main, "GET", `/api/v1/projects/${made.id}/docs`)).json.order[0];
  return { id: made.id, slug: made.slug, doc };
};
const body = async (id) => (await api(main, "GET", `/api/v1/docs/${id}`)).json.item;
const open = async (page, p) => {
  await page.goto(`${kit.base()}/p/${p.slug}/d/${p.doc}`, { waitUntil: "load" });
  await page.waitForSelector(".scriobh-prose");
  await waitFor(() => page.evaluate(() => !!(window.scriobh && window.scriobh.write && window.scriobh.write.editor)), "the writing view", 10000);
  await page.locator(".scriobh-prose").click();
  await page.keyboard.press("ControlOrMeta+End");
};
const waitWord = (page, w, ms = 10000) => waitFor(async () => (await word(page)) === w, `the word ${w}`, ms);
const waitBody = (id, want, ms = 10000) => waitFor(async () => (await body(id)).content.trim() === want, `the server to hold "${want}"`, ms);
const saved = async (page, id, want) => { await waitWord(page, "Saved", 15000); await waitBody(id, want); };
// The dot's form for each state, as DESIGN.md's table draws it ("The save states"): solid, ring or dashed, and its colour's token.
const DOT = { saved: "solid accent", saving: "ring accent", offline: "dashed fg-2", signedout: "dashed danger", paused: "ring warn", error: "solid danger", toolarge: "solid danger", conflict: "solid danger", locked: "solid fg-2" };
const form = (page) => page.evaluate(() => {
  const d = document.querySelector("#save-state .savestate-dot"), cs = getComputedStyle(d);
  const tok = (c) => ["accent", "danger", "warn", "fg-2"].find((t) => { const i = document.createElement("i"); i.style.color = `var(--${t})`; document.body.append(i); const v = getComputedStyle(i).color; i.remove(); return v === c; }) || c;
  return `${cs.borderTopStyle === "dashed" ? "dashed" : cs.backgroundColor !== "rgba(0, 0, 0, 0)" ? "solid" : "ring"} ${tok(cs.borderTopColor)}`;
});
const drawn = async (page) => { const s = await state(page); eq(await form(page), DOT[s], `the dot's form for ${s}`); };
// A notice is above the page, never on it: no notice box crosses the title or a line of the text.
const clear = (page) => page.evaluate(() => {
  const hit = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
  const text = [...document.querySelectorAll("#doc-title, .scriobh-prose > *")].map((e) => e.getBoundingClientRect()).filter((r) => r.height);
  return [...document.querySelectorAll(".notice-bar")].every((n) => { const r = n.getBoundingClientRect(); return !text.some((t) => hit(r, t)); });
});
const told = async (page, wantWord, wantNotice) => {
  await waitWord(page, wantWord);
  await drawn(page);
  if (wantNotice) {
    await waitFor(async () => (await notices(page)).includes(wantNotice), `a notice saying "${wantNotice}"`, 8000);
    ok(await clear(page), `the notice "${wantNotice}" covers the text`);
  }
};
const PATCH = "**/api/v1/docs/*";
const refuse = (status, code, extra = {}) => async (route) => {
  if (route.request().method() !== "PATCH") return route.continue();
  return route.fulfill({ status, headers: { "Content-Type": "application/json", ...extra }, body: JSON.stringify({ error: { code, message: code } }) });
};

await kit.test("Saved: typing saves, the word says Saved and the server has the text", async () => {
  const p = await seed("Saves: saved");
  await open(pg, p);
  await pg.keyboard.type("The tide went out.");
  await saved(pg, p.doc, "The tide went out.");
  eq(await state(pg), "saved", "the dot's state");
  await drawn(pg);
  ok(/^\d{1,2}:\d{2}/.test(await pg.locator("#save-time").textContent()), `the time after Saved: "${await pg.locator("#save-time").textContent()}"`);
  eq(await notices(pg), "", "a notice on a page that saved");
});

await kit.test("Saving: a slow save shows Saving…, then Saved", async () => {
  const p = await seed("Saves: saving");
  await open(pg, p);
  let release; const gate = new Promise((r) => { release = r; });
  await pg.route(PATCH, async (route) => { if (route.request().method() === "PATCH") await gate; return route.continue(); });
  await pg.keyboard.type("Slow.");
  await waitWord(pg, "Saving…");
  eq(await state(pg), "saving", "the dot's state while a save is out");
  await drawn(pg);
  eq(await pg.locator("#save-time").textContent(), "", "a time beside Saving…");
  release();
  await saved(pg, p.doc, "Slow.");
  await pg.unroute(PATCH);
});

await kit.test("Offline: a cut network says so, keeps the text, and saves it when the network returns", async () => {
  kit.allowed = [/ERR_INTERNET_DISCONNECTED/, /Failed to load resource/, /ERR_/];
  const p = await seed("Saves: offline");
  await open(pg, p);
  await main.setOffline(true);
  await pg.keyboard.type("Typed with no network.");
  await told(pg, "Offline", "Your text is kept here");
  ok((await notices(pg)).includes("Retry now"), "no way to try again on the offline notice");
  await waitFor(async () => /Offline/.test(await spoken(pg)), "Offline read out", 5000);
  await main.setOffline(false);
  await pg.evaluate(() => window.dispatchEvent(new Event("online")));
  await saved(pg, p.doc, "Typed with no network.");
  await waitFor(async () => !(await notices(pg)).includes("Offline"), "the offline notice to leave", 5000);
});

await kit.test("Offline on a phone (390 px, touch): the notice sits on the formatting bar, keyboard down or up, and the dot and the marks stay; nothing in the text moves", async () => {
  kit.allowed = [/ERR_INTERNET_DISCONNECTED/, /Failed to load resource/, /ERR_/];
  const p = await seed("Saves: offline on a phone");
  const ph = await kit.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await ph.addCookies(await main.cookies());
  const pp = await ph.newPage();
  await open(pp, p);
  const textTop = () => pp.evaluate(() => document.querySelector(".scriobh-prose").getBoundingClientRect().top);
  const before = await textTop();
  await ph.setOffline(true);
  await pp.locator(".scriobh-prose").tap();
  await pp.keyboard.type(" Typed on a phone with no network.");
  await told(pp, "Offline", "Your text is kept here");
  const g = await pp.evaluate(() => { const n = document.querySelector(".notices").getBoundingClientRect(), d = document.getElementById("save-state").getBoundingClientRect(), f = document.getElementById("fmtbar").getBoundingClientRect(); return { bottom: n.bottom, fmt: f.top, dotShown: d.width > 0, marks: document.getElementById("rail").checkVisibility() }; });
  ok(Math.abs(g.bottom - g.fmt) < 1, `the notice sits on the formatting bar (${JSON.stringify(g)}); at the top a notice with buttons would cover the title`);
  ok(g.dotShown, "the dot still shows its state");
  eq(g.marks, true, "the marks stay");
  eq(await textTop(), before, "the text did not move when the notice came (it is not in the flow)");
  await pp.evaluate(() => { document.documentElement.classList.add("kb"); document.documentElement.style.setProperty("--kb", "300px"); });
  const up = await pp.evaluate(() => ({ n: document.querySelector(".notices").getBoundingClientRect().bottom, f: document.getElementById("fmtbar").getBoundingClientRect().top }));
  ok(Math.abs(up.n - up.f) < 1, `with the keyboard up it sits just above the dock (notice ${up.n}, dock ${up.f})`);
  await pp.evaluate(() => { document.documentElement.classList.remove("kb"); document.documentElement.style.removeProperty("--kb"); });
  await ph.setOffline(false);
  await pp.evaluate(() => window.dispatchEvent(new Event("online")));
  await waitFor(async () => !(await notices(pp)).includes("Offline"), "the offline notice to leave", 15000);
  await ph.close();
});

await kit.test("Signed out: an expired session says so, keeps the text, and saves after signing in again", async () => {
  kit.allowed = [/status of 401/, /ERR_/];
  const p = await seed("Saves: signed out");
  await open(pg, p);
  const cookies = await main.cookies();
  await main.clearCookies();
  await pg.keyboard.type("Typed after the session ended.");
  await told(pg, "Signed out", "Sign in");
  eq(await state(pg), "signedout", "the dot's state");
  await main.addCookies(cookies);
  await pg.evaluate(() => window.dispatchEvent(new Event("focus")));
  await saved(pg, p.doc, "Typed after the session ended.");
});

await kit.test("Paused: too many saves at once pauses, says when it will try again, then saves", async () => {
  kit.allowed = [/status of 429/];
  const p = await seed("Saves: paused");
  await open(pg, p);
  let n = 0;
  await pg.route(PATCH, async (route) => (route.request().method() === "PATCH" && n++ === 0 ? refuse(429, "rate_limited", { "Retry-After": "2" })(route) : route.continue()));
  await pg.keyboard.type("Paused a moment.");
  await told(pg, "Paused", "Too many saves at once");
  eq(await state(pg), "paused", "the dot's state");
  await saved(pg, p.doc, "Paused a moment.");
  await pg.unroute(PATCH);
});

await kit.test("Not saved: a server error says the text was not saved, keeps it, and tries again", async () => {
  kit.allowed = [/status of 503/];
  const p = await seed("Saves: not saved");
  await open(pg, p);
  let n = 0;
  await pg.route(PATCH, async (route) => (route.request().method() === "PATCH" && n++ === 0 ? refuse(503, "internal")(route) : route.continue()));
  await pg.keyboard.type("A server that fell over.");
  await told(pg, "Not saved", "Your text is still here");
  eq(await state(pg), "error", "the dot's state");
  await pg.getByRole("group", { name: "Notice" }).getByRole("button", { name: "Retry now" }).click();
  await saved(pg, p.doc, "A server that fell over.");
});

await kit.test("Too large: a chapter over the limit says so and keeps the text", async () => {
  kit.allowed = [/status of 413/];
  const p = await seed("Saves: too large");
  await open(pg, p);
  await pg.route(PATCH, refuse(413, "too_large"));
  await pg.keyboard.type("Pretend this is over two megabytes.");
  await told(pg, "Too large", "Split the chapter in two");
  eq(await state(pg), "toolarge", "the dot's state");
  ok(/kept in this browser/.test(await notices(pg)), "the too-large notice does not say the text is kept");
  await pg.unroute(PATCH);
});

await kit.test("Conflict: a change made elsewhere stops the save and offers the ways out", async () => {
  kit.allowed = [/status of 409/];
  const p = await seed("Saves: conflict");
  await open(pg, p);
  await pg.keyboard.type("Mine.");
  await saved(pg, p.doc, "Mine.");
  const cur = await body(p.doc);
  eq((await api(main, "PATCH", `/api/v1/docs/${p.doc}`, { base_revision: cur.revision, content: "Theirs." })).status, 200, "the change made elsewhere");
  await pg.keyboard.type(" More of mine.");
  await told(pg, "Conflict", "Keep mine");
  eq(await state(pg), "conflict", "the dot's state");
  await pg.getByRole("group", { name: "Notice" }).getByRole("button", { name: "Keep mine" }).click();
  await saved(pg, p.doc, "Mine. More of mine.");
});

await kit.test("The lock: a chapter open in another tab reads but cannot be changed, and says so", async () => {
  const p = await seed("Saves: lock");
  await open(pg, p);
  await pg.keyboard.type("Held here.");
  await saved(pg, p.doc, "Held here.");
  const b = await main.newPage();
  await b.goto(`${kit.base()}/p/${p.slug}/d/${p.doc}`, { waitUntil: "load" });
  await b.waitForSelector(".scriobh-prose");
  await told(b, "Locked", "Open in another tab");
  eq(await state(b), "locked", "the dot's state in the second tab");
  await b.close();
  await sleep(300);
});

await kit.test("Read only: a reader's page says it can be read but not changed", async () => {
  const { ctx: rc, page: rp } = await kit.signedIn({}, "reader@dev.scriobh");
  const p = await seed("Saves: read only");
  eq((await api(main, "POST", `/api/v1/projects/${p.id}/members`, { email: "reader@dev.scriobh", role: "reader" })).status, 201, "adding the reader");
  await rp.goto(`${kit.base()}/p/${p.slug}/d/${p.doc}`, { waitUntil: "load" });
  await rp.waitForSelector(".scriobh-prose");
  await told(rp, "Locked", "You can read this project but not change it");
  eq(await state(rp), "locked", "the dot's state for a reader");
  await rc.close();
});

// Focus mode hides the dot from 1024 px with a mouse (DESIGN.md "The writing page"), so trouble must reach the writer some other
// way: the notice. Each trouble state is brought about again in focus mode and its notice must be drawn, readable, and off the text.
for (const [name, status, code, want] of [["offline", 0, "", "Your text is kept here"], ["a server error", 503, "internal", "Your text is still here"], ["too large", 413, "too_large", "Split the chapter in two"], ["a change made elsewhere", 409, "", "Keep mine"]]) {
  await kit.test(`Focus mode: with the dot hidden, ${name} still shows its notice`, async () => {
    kit.allowed = [/ERR_/, /Failed to load resource/, /status of \d+/];
    const p = await seed(`Saves: focus, ${name}`);
    await open(pg, p);
    if (code === "" && status === 409) { await pg.keyboard.type("Mine."); await saved(pg, p.doc, "Mine."); }
    await pg.keyboard.press("Alt+Shift+KeyF");
    await waitFor(() => pg.evaluate(() => document.body.classList.contains("focus-mode")), "focus mode", 3000);
    ok(!(await pg.locator("#save-state .savestate-dot").isVisible()), "the dot is hidden in focus mode (this step is about its absence)");
    if (status === 0) await main.setOffline(true);
    else if (status === 409) { const cur = await body(p.doc); await api(main, "PATCH", `/api/v1/docs/${p.doc}`, { base_revision: cur.revision, content: "Theirs." }); }
    else await pg.route(PATCH, refuse(status, code));
    await pg.keyboard.type(" Typed in focus mode.");
    await waitFor(async () => (await notices(pg)).includes(want), `a notice saying "${want}" in focus mode`, 10000);
    ok(await pg.getByRole("group", { name: "Notice" }).first().isVisible(), "the notice is drawn");
    ok(await clear(pg), "the notice keeps off the text");
    if (status === 0) await main.setOffline(false);
    await pg.unroute(PATCH);
    await pg.keyboard.press("Alt+Shift+KeyF");
  });
}

await kit.finish("e2e-saves");
