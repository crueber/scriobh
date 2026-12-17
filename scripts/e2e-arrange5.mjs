#!/usr/bin/env node
// End-to-end test of Instrument I5 on the corkboard, the status board and the outline in a real Chromium: a card picked up and put
// down by pointer and by keyboard (Esc puts it back), a part squared into a pile, a card turned over, several chosen and changed at
// once, a card dragged to another status on the board, and labels (set, shown as chips, filtering).
//
//   node scripts/e2e-arrange5.mjs [--only substring]
import { createKit, eq, ok } from "./e2e-kit.mjs";

const kit = await createKit("e2e-arrange5");
kit.only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : "";
const { api, waitFor } = kit;
const base = () => kit.base();
const { ctx: main, page: pg } = await kit.signedIn();
kit.main = pg;

const text = (n, w = "word") => Array(n).fill(w).join(" ");
const create = async (pid, body) => {
  const r = await api(main, "POST", `/api/v1/projects/${pid}/docs`, body);
  if (!r.json || !r.json.item) throw new Error(`creating ${JSON.stringify(body.title)} answered ${r.status} ${JSON.stringify(r.json)}`);
  return r.json.item.id;
};
// Part One (Low Water, High Water, Slack Water), Part Two (Ebb, Flood), and a back matter card.
async function book(title) {
  const made = await api(main, "POST", "/api/v1/projects", { title, kind: "novel" });
  const p = made.json.item, ids = {};
  const seeded = (await api(main, "GET", `/api/v1/projects/${p.id}/docs`)).json.order[0];
  await create(p.id, { title: "placeholder", kind: "note" });
  await api(main, "POST", `/api/v1/docs/${seeded}/trash`);
  ids.p1 = await create(p.id, { title: "Part One", kind: "part" });
  ids.low = await create(p.id, { title: "Low Water", kind: "chapter", parent_id: ids.p1, content: "The river had gone down in the night.\n\n" + text(100) });
  ids.high = await create(p.id, { title: "High Water", kind: "chapter", parent_id: ids.p1, content: text(100) });
  ids.slack = await create(p.id, { title: "Slack Water", kind: "chapter", parent_id: ids.p1, content: text(100) });
  ids.p2 = await create(p.id, { title: "Part Two", kind: "part" });
  ids.ebb = await create(p.id, { title: "Ebb", kind: "chapter", parent_id: ids.p2, content: text(100) });
  ids.flood = await create(p.id, { title: "Flood", kind: "chapter", parent_id: ids.p2, content: text(100) });
  ids.back = await create(p.id, { title: "Thanks", kind: "back_matter", content: text(20) });
  const list = (await api(main, "GET", `/api/v1/projects/${p.id}/docs`)).json;
  for (const m of list.items) if (m.title === "placeholder") await api(main, "POST", `/api/v1/docs/${m.id}/trash`);
  return { ...p, ids };
}
const outline = async (pid) => (await api(main, "GET", `/api/v1/projects/${pid}/outline`)).json;
const order = async (pid) => (await outline(pid)).items.map((i) => i.title);
const getDoc = async (id) => (await api(main, "GET", `/api/v1/docs/${id}`)).json.item;
const patch = async (id, fields) => api(main, "PATCH", `/api/v1/docs/${id}`, { base_revision: (await getDoc(id)).revision, ...fields });
const card = (page, id) => page.locator(`#c-${id}`);
const live = (page) => page.locator("#b-live");
const ready = (page) => page.waitForFunction(() => window.__boardsReady === true);
const openCards = async (page, p, q = "") => { await page.goto(`${base()}/p/${p.slug}/cards${q}`); await page.waitForSelector(".ccard"); await ready(page); };
const openBoard = async (page, p) => { await page.goto(`${base()}/p/${p.slug}/board`); await page.waitForSelector(".bcard"); await ready(page); };
const centre = async (loc) => { const b = await loc.boundingBox(); return { x: b.x + b.width / 2, y: b.y + b.height / 2, b }; };
const noSideways = (page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1);

let B;
const ensure = async () => { if (!B) B = await book("Tidewater"); return B; };

await kit.test("labels: set through the API, shown on the card, as chips, and filtering the cards", async () => {
  await ensure();
  eq((await patch(B.ids.low, { label: "flashback" })).status, 200, "label set");
  eq((await patch(B.ids.ebb, { label: "flashback" })).status, 200, "label set on another");
  eq((await patch(B.ids.flood, { label: "ask Maeve" })).status, 200, "a second label");
  eq((await patch(B.ids.high, { label: "x".repeat(41) })).status, 422, "a label over 40 characters is refused");
  await openCards(pg, B);
  eq(await card(pg, B.ids.low).locator(".lbl").innerText().then((t) => t.replace(/^Label:\s*/, "")), "flashback", "the card shows its label");
  const chips = (await pg.locator("nav.chips a.tag").allInnerTexts()).map((t) => t.replace(/\s+/g, " ").trim());
  ok(chips.some((c) => c.startsWith("flashback")) && chips.some((c) => c.startsWith("ask Maeve")), "chips for the labels in use: " + chips.join("|"));
  await pg.locator("nav.chips a.tag", { hasText: "flashback" }).click();
  await pg.waitForSelector(".ccard");
  eq(await pg.locator(".ccard").count(), 2, "only the cards with the label show");
  ok((await pg.locator("#b-count").innerText()).includes("flashback"), "the count line says what is shown: " + (await pg.locator("#b-count").innerText()));
  eq(await pg.locator("nav.chips a.tag.on").count(), 1, "the chip is marked on");
  // the outline filters the same way, and a label is carried to the list
  await pg.goto(`${base()}/p/${B.slug}/outline?label=flashback`);
  await pg.waitForSelector(".orow");
  eq(await pg.locator(".orow").count(), 2, "the list shows the two labelled chapters");
  eq((await patch(B.ids.low, { label: "" })).status, 200, "an empty label clears it");
  eq((await getDoc(B.ids.low)).label || "", "", "cleared");
  await patch(B.ids.low, { label: "flashback" });
});

await kit.test("labels: the writing drawer's Details sets one, and its spaces are tidied", async () => {
  await ensure();
  await pg.goto(`${base()}/p/${B.slug}/d/${B.ids.flood}`);
  await pg.waitForFunction(() => window.scriobh && window.scriobh.inspector);
  await kit.tab(pg, "details");
  await pg.waitForSelector("#in-label", { state: "visible" });
  await pg.fill("#in-label", "  second  draft ");
  await pg.locator("#in-label").blur();
  await waitFor(async () => (await getDoc(B.ids.flood)).label === "second draft", "the label to be saved with its spaces tidied: " + JSON.stringify((await getDoc(B.ids.flood)).label));
});

await kit.test("cards: pick up and put down by keyboard, Esc puts it back, no other card moves", async () => {
  await ensure();
  await openCards(pg, B);
  const before = (await order(B.id)).join();
  await card(pg, B.ids.high).focus();
  await pg.keyboard.press("Space");
  ok(await pg.evaluate(() => !!document.querySelector(".held")), "a held card is drawn");
  ok(await card(pg, B.ids.high).evaluate((c) => c.classList.contains("is-slot")), "an empty place is left behind");
  ok(await pg.evaluate(() => !!document.querySelector(".vland, .hland")), "a landing line shows");
  await pg.keyboard.press("Escape");
  ok(await pg.evaluate(() => !document.querySelector(".held, .vland, .hland, .is-slot")), "Esc puts everything back");
  eq((await order(B.id)).join(), before, "nothing moved");
  // Space, right, Space: High Water goes after Slack Water.
  await card(pg, B.ids.high).focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowRight");
  await waitFor(async () => /Landing/.test(await live(pg).innerText()), "the landing is said: " + (await live(pg).innerText()));
  await pg.keyboard.press("Space");
  await waitFor(async () => (await order(B.id)).slice(0, 4).join() === "Part One,Low Water,Slack Water,High Water", "High Water to land after Slack Water: " + (await order(B.id)).join());
  await waitFor(async () => /Put down/.test(await live(pg).innerText()), "the put-down is said");
  eq(await pg.evaluate(() => document.activeElement.id), `c-${B.ids.high}`, "focus is on the card that was moved");
  // Down goes to the next part; it lands first or in the order of the places.
  await card(pg, B.ids.high).focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowDown");
  await pg.keyboard.press("Enter");
  await waitFor(async () => (await outline(B.id)).items.find((i) => i.id === B.ids.high).parent_id === B.ids.p2, "High Water into Part Two");
  await pg.waitForSelector(`.lane[data-part="${B.ids.p2}"] #c-${B.ids.high}`); // the page has redrawn
  // and back, so later steps have the book as it was
  await card(pg, B.ids.high).focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowUp");
  await pg.keyboard.press("End");
  await pg.keyboard.press("Space");
  await waitFor(async () => (await outline(B.id)).items.find((i) => i.id === B.ids.high).parent_id === B.ids.p1, "High Water back in Part One: " + (await order(B.id)).join() + " / " + (await live(pg).innerText()));
  await pg.waitForSelector(`.lane[data-part="${B.ids.p1}"] #c-${B.ids.high}`);
});

await kit.test("cards: pick up and put down by pointer", async () => {
  await ensure();
  await openCards(pg, B);
  const lane = pg.locator(".lane", { hasText: "Part Two" });
  const from = await centre(card(pg, B.ids.low));
  const to = await centre(card(pg, B.ids.flood));
  await pg.mouse.move(from.x, from.y);
  await pg.mouse.down();
  await pg.mouse.move(from.x + 12, from.y + 12, { steps: 3 });
  await pg.mouse.move(to.x + to.b.width / 2 - 4, to.y, { steps: 12 });
  ok(await pg.evaluate(() => !!document.querySelector(".held")), "the card is in the hand");
  ok(await pg.evaluate(() => !!document.querySelector(".vland")), "a landing line shows");
  await pg.mouse.up();
  await waitFor(async () => (await outline(B.id)).items.find((i) => i.id === B.ids.low).parent_id === B.ids.p2, "Low Water to move into Part Two: " + (await order(B.id)).join());
  ok(await pg.evaluate(() => !document.querySelector(".held, .vland")), "the hand is empty again");
  void lane;
  // put it back by keyboard
  await pg.waitForSelector(`.lane[data-part="${B.ids.p2}"] #c-${B.ids.low}`); // the page has redrawn
  await card(pg, B.ids.low).focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowUp");
  await pg.keyboard.press("Home");
  await pg.keyboard.press("Space");
  await waitFor(async () => (await order(B.id)).slice(0, 2).join() === "Part One,Low Water", "Low Water first in Part One again: " + (await order(B.id)).join());
  await pg.waitForSelector(`.lane[data-part="${B.ids.p1}"] #c-${B.ids.low}`);
});

await kit.test("cards: a part squares up into a pile and spreads; a card turns over to its first line", async () => {
  await ensure();
  await openCards(pg, B);
  await pg.getByRole("button", { name: /^Square up Part One/ }).click();
  ok(await pg.locator(".lane", { hasText: "Part One" }).evaluate((l) => l.classList.contains("is-pile")), "the part is a pile");
  ok(await pg.locator(".pile").first().isVisible(), "a pile is drawn");
  ok((await pg.locator(".pile").first().innerText()).includes("3 cards"), "the pile says how many cards: " + (await pg.locator(".pile").first().innerText()));
  await pg.reload();
  await ready(pg);
  ok(await pg.locator(".lane", { hasText: "Part One" }).evaluate((l) => l.classList.contains("is-pile")), "the pile is kept over a reload");
  await pg.locator(".pile-top").first().click();
  ok(await pg.locator(".lane", { hasText: "Part One" }).evaluate((l) => !l.classList.contains("is-pile")), "spread again");
  await card(pg, B.ids.low).focus();
  await pg.keyboard.press("f");
  await waitFor(async () => /river had gone down/.test(await card(pg, B.ids.low).innerText()), "the card to turn to its first line");
  await pg.keyboard.press("f");
  await waitFor(async () => !(await card(pg, B.ids.low).evaluate((c) => c.classList.contains("is-flipped"))), "and back");
});

await kit.test("board: drag a card to another column, by pointer and by keyboard, and Move to", async () => {
  await ensure();
  await openBoard(pg, B);
  const was = (await getDoc(B.ids.ebb)).status;
  const src = await centre(pg.locator(`#c-${B.ids.ebb}`));
  const target = pg.locator('.bcol[data-status="revise"]');
  const t = await centre(target);
  await pg.mouse.move(src.x, src.y);
  await pg.mouse.down();
  await pg.mouse.move(src.x + 10, src.y + 10, { steps: 3 });
  await pg.mouse.move(t.x, t.y, { steps: 12 });
  ok(await pg.evaluate(() => !!document.querySelector(".held")), "the card is held over the board");
  ok(await pg.evaluate(() => !!document.querySelector(".hland")), "a landing line in the column");
  await pg.mouse.up();
  await waitFor(async () => (await getDoc(B.ids.ebb)).status === "revise", "Ebb to become revise (was " + was + ")");
  await waitFor(async () => /Ebb/.test(await live(pg).innerText()), "the change is said");
  // by keyboard: Space, right, Space
  await pg.waitForSelector(`.bcol[data-status="revise"] #c-${B.ids.ebb}`); // the page has redrawn
  await pg.locator(`#c-${B.ids.ebb}`).focus();
  await pg.keyboard.press("Space");
  await pg.keyboard.press("ArrowRight");
  await pg.keyboard.press("Space");
  await waitFor(async () => (await getDoc(B.ids.ebb)).status !== "revise", "Ebb to move on by keyboard");
  // Move to, from the card's tools
  await pg.waitForSelector(`.bcol[data-status="done"] #c-${B.ids.ebb}`);
  await kit.sleep(700); // the second redraw (the live event for the same change) has landed
  await pg.locator(`#c-${B.ids.ebb}`).locator(".ccard-kind").click();
  await pg.getByRole("button", { name: /^Move to another status: Ebb/ }).click();
  await pg.getByLabel("Move Ebb to").selectOption("idea");
  await pg.getByRole("button", { name: "Move", exact: true }).click();
  await waitFor(async () => (await getDoc(B.ids.ebb)).status === "idea", "Ebb to be an idea by Move to");
});

await kit.test("cards: several chosen, by the boxes and by keyboard; status, part and label set for all, one call each", async () => {
  await ensure();
  await openCards(pg, B);
  await pg.getByRole("button", { name: "Choose several" }).click();
  ok(await pg.locator(".selbar").isVisible(), "the bar shows");
  await pg.getByRole("checkbox", { name: "Choose Low Water" }).click();
  await pg.getByRole("checkbox", { name: "Choose Slack Water" }).click();
  eq((await pg.locator(".selbar .n").innerText()).trim(), "2 cards chosen", "the count is said");
  ok(await card(pg, B.ids.low).evaluate((c) => c.classList.contains("is-chosen")), "a chosen card is marked");
  // Set status
  await pg.getByRole("button", { name: /^Set status/ }).click();
  await pg.locator(".smenu:not([hidden])").getByRole("button", { name: "Outline", exact: true }).click();
  await waitFor(async () => (await getDoc(B.ids.low)).status === "outline" && (await getDoc(B.ids.slack)).status === "outline", "both cards to be Outline");
  await waitFor(async () => /Set 2 cards to Outline/.test(await live(pg).innerText()), "said in words: " + (await live(pg).innerText()));
  eq((await getDoc(B.ids.high)).status !== "outline", true, "an unchosen card is left alone");
  ok(await card(pg, B.ids.low).evaluate((c) => c.classList.contains("is-chosen")), "the choice survives the redraw");
  // Add a label
  await pg.getByRole("button", { name: /^Add a label/ }).click();
  await pg.getByLabel(/^Label \(40/).fill("night");
  await pg.getByRole("button", { name: "Add the label" }).click();
  await waitFor(async () => (await getDoc(B.ids.low)).label === "night" && (await getDoc(B.ids.slack)).label === "night", "both cards labelled");
  await waitFor(async () => (await pg.locator("nav.chips a.tag", { hasText: "night" }).count()) === 1, "the chip for the new label");
  // Move to part: both into Part Two, in reading order, at the end
  await pg.getByRole("button", { name: /^Move to part/ }).click();
  await pg.locator(".smenu:not([hidden])").getByRole("button", { name: "Part Two" }).click();
  await waitFor(async () => { const o = await order(B.id), it = (await outline(B.id)).items; return it.find((i) => i.id === B.ids.low).parent_id === B.ids.p2 && it.find((i) => i.id === B.ids.slack).parent_id === B.ids.p2 && o.indexOf("Low Water") < o.indexOf("Slack Water") && o.indexOf("Slack Water") < o.indexOf("Thanks"); }, "both moved to the end of Part Two, in order: " + (await order(B.id)).join());
  // Esc clears
  await pg.keyboard.press("Escape");
  await waitFor(async () => (await pg.locator(".is-chosen").count()) === 0, "Esc clears the choice");
  // by keyboard: Shift+Space on a card, then the same on another
  await pg.waitForSelector(".ccard");
  await card(pg, B.ids.ebb).focus();
  await pg.keyboard.press("Shift+Space");
  await card(pg, B.ids.flood).focus();
  await pg.keyboard.press("Shift+Space");
  eq((await pg.locator(".selbar .n").innerText()).trim(), "2 cards chosen", "chosen by key");
  await pg.keyboard.press("Escape");
  await waitFor(async () => (await pg.locator(".is-chosen").count()) === 0, "cleared again");
  ok(!(await pg.locator(".selbar").isVisible()), "the bar goes away when nothing is chosen");
});

await kit.test("list: row actions are words with their keys beside them; a landing line while dragging; a label filters and turns moving off", async () => {
  await ensure();
  await pg.goto(`${base()}/p/${B.slug}/outline`);
  await pg.waitForSelector(".orow");
  await pg.waitForFunction(() => document.querySelector(".orow[tabindex='0']"));
  await pg.locator(`#o-${B.ids.ebb}`).focus();
  const tools = pg.locator(`#o-${B.ids.ebb} .orow-tools`);
  const words = (await tools.locator("button.btn").allInnerTexts()).map((t) => t.trim());
  eq(words.slice(0, 3).join("|"), "Edit|Earlier|Later", "the words: " + words.join("|"));
  ok(words.includes("Outdent") && words.includes("Indent"), "Outdent and Indent are words too");
  ok(/Alt/.test(await tools.locator(".orow-keys").innerText()) && /Enter/.test(await tools.locator(".orow-keys").innerText()), "the keys are listed on the row");
  eq(await pg.getByRole("button", { name: "Move earlier: Ebb" }).count(), 1, "the name says what it moves");
  // a drag shows one line across the list where the row will land, and Esc puts nothing down
  const before = (await order(B.id)).join();
  const g = await centre(tools.locator(".orow-grip"));
  const to = await centre(pg.locator(`#o-${B.ids.low}`));
  await pg.mouse.move(g.x, g.y);
  await pg.mouse.down();
  await pg.mouse.move(to.x, to.y - 20, { steps: 10 });
  await waitFor(async () => (await pg.locator("li.hland").count()) === 1, "one landing line");
  await pg.keyboard.press("Escape");
  await waitFor(async () => (await pg.locator("li.hland").count()) === 0, "the line goes with Esc");
  await pg.mouse.up();
  eq((await order(B.id)).join(), before, "nothing moved");
  // the label chip filters the list, and the rows have no moving tools
  await pg.goto(`${base()}/p/${B.slug}/outline`);
  await pg.waitForSelector(".orow");
  await pg.locator("nav.chips a.tag", { hasText: "flashback" }).click();
  await pg.waitForSelector(".orow");
  const shown = (await pg.locator(".orow-title").allInnerTexts()).map((t) => t.trim());
  eq(shown.join("|"), "Ebb", "only the labelled chapter shows");
  await pg.locator(`#o-${B.ids.ebb}`).focus();
  eq(await pg.locator(`#o-${B.ids.ebb} .orow-grip`).count(), 0, "no moving while a label is chosen");
  ok(/labelled flashback/.test(await pg.locator(".o-note").innerText()), "the page says why");
});

await kit.finish("e2e-arrange5");
