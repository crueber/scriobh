// What the long-form videos (scripts/videos.mjs) are filmed with: a drawn cursor and captions, a recorder that takes
// the page's own frames at full 1920x1080 through the DevTools screencast, an actor that moves, clicks and types at a
// human pace, and the encoder. Build-time only; nothing here ships.
//
// Why not Playwright's recordVideo: it encodes at a low, fixed bitrate and scales the frames, which blurs small text at
// 1080p. The screencast hands over each frame as a PNG when the page changes; the encoder holds each one until the next.
import { spawnSync } from "node:child_process";
import { mkdirSync, writeFileSync, copyFileSync, statSync, rmSync } from "node:fs";
import { join } from "node:path";

export const W = 1920, H = 1080;
export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// The cursor, the caption and the title card, drawn into every page. Flat fills, no gradients.
export const overlay = () => {
  const set = (el, o) => { for (const k of Object.keys(o)) el.style.setProperty(k, o[k]); };
  const mount = () => {
    if (document.getElementById("vk-cursor")) return;
    const c = document.createElement("div"); c.id = "vk-cursor";
    set(c, { position: "fixed", left: "-40px", top: "-40px", width: "26px", height: "26px", "margin-left": "-13px", "margin-top": "-13px", "border-radius": "50%", background: "rgba(20,20,20,0.5)", border: "2px solid #fff", "box-shadow": "0 0 0 1px rgba(0,0,0,0.35)", "pointer-events": "none", "z-index": "2147483647", transition: "transform 90ms ease-out" });
    const cap = document.createElement("div"); cap.id = "vk-caption";
    set(cap, { position: "fixed", left: "50%", bottom: "44px", transform: "translateX(-50%)", padding: "14px 30px", "border-radius": "999px", background: "rgba(24,24,22,0.9)", color: "#fff", font: "500 26px/1.25 system-ui, sans-serif", "pointer-events": "none", "z-index": "2147483646", opacity: "0", transition: "opacity 300ms ease", "white-space": "nowrap" });
    const card = document.createElement("div"); card.id = "vk-card";
    set(card, { position: "fixed", inset: "0", display: "flex", "flex-direction": "column", "align-items": "center", "justify-content": "center", gap: "18px", background: "#1F1D2B", color: "#F4F1EA", "pointer-events": "none", "z-index": "2147483645", opacity: "0", transition: "opacity 450ms ease", "text-align": "center" });
    card.innerHTML = '<div id="vk-card-title" style="font:400 64px/1.15 Georgia, serif"></div><div id="vk-card-sub" style="font:400 26px/1.4 system-ui, sans-serif;opacity:.75;max-width:1100px"></div>';
    document.body.append(c, cap, card);
    // Spelling marks depend on the dictionaries of the machine that records; the video shows the text without them.
    const nospell = () => document.querySelectorAll("[contenteditable], textarea, input[type=text]").forEach((e) => { if (e.spellcheck) e.spellcheck = false; });
    nospell();
    new MutationObserver(nospell).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["spellcheck", "contenteditable"] });
    addEventListener("mousemove", (e) => set(c, { left: e.clientX + "px", top: e.clientY + "px" }), true);
    addEventListener("mousedown", () => set(c, { transform: "scale(0.7)" }), true);
    addEventListener("mouseup", () => set(c, { transform: "scale(1)" }), true);
    // A new page starts with the cursor where the last one left it.
    try { const p = JSON.parse(sessionStorage.getItem("vk-cursor") || "null"); if (p) set(c, { left: p[0] + "px", top: p[1] + "px" }); } catch { /* none */ }
    addEventListener("pagehide", () => { try { sessionStorage.setItem("vk-cursor", JSON.stringify([parseFloat(c.style.left), parseFloat(c.style.top)])); } catch { /* none */ } });
  };
  if (document.body) mount(); else document.addEventListener("DOMContentLoaded", mount);
  window.__caption = (t) => { const e = document.getElementById("vk-caption"); if (!e) return; if (t) { e.textContent = t; e.style.setProperty("opacity", "1"); } else e.style.setProperty("opacity", "0"); };
  window.__card = (title, sub) => {
    const e = document.getElementById("vk-card"); if (!e) return;
    const cur = document.getElementById("vk-cursor");
    if (title) { document.getElementById("vk-card-title").textContent = title; document.getElementById("vk-card-sub").textContent = sub || ""; e.style.setProperty("opacity", "1"); if (cur) cur.style.setProperty("opacity", "0"); }
    else { e.style.setProperty("opacity", "0"); if (cur) cur.style.setProperty("opacity", "1"); }
  };
};

// The recorder. Frames go to disk as they arrive, each with the time it arrived. While paused (off-camera work between
// shots) frames are dropped, and the frame before the pause is held only until the pause began: a clean cut.
export async function recorder(ctx, page, dir) {
  mkdirSync(dir, { recursive: true });
  const cdp = await ctx.newCDPSession(page);
  const frames = []; // { file, t } and, for a cut, { cut: t }
  const marks = {};
  let paused = true, n = 0;
  cdp.on("Page.screencastFrame", async (f) => {
    const t = Date.now();
    cdp.send("Page.screencastFrameAck", { sessionId: f.sessionId }).catch(() => {});
    if (paused) return;
    const file = join(dir, `f${String(++n).padStart(6, "0")}.png`);
    writeFileSync(file, Buffer.from(f.data, "base64"));
    frames.push({ file, t });
  });
  await cdp.send("Page.startScreencast", { format: "png", maxWidth: W, maxHeight: H, everyNthFrame: 1 });
  // A frame arrives only when something changes; a one-pixel nudge of the drawn cursor makes one now.
  const nudge = async () => { const b = await page.evaluate(() => { const c = document.getElementById("vk-cursor"); return c ? [parseFloat(c.style.left) || 0, parseFloat(c.style.top) || 0] : [0, 0]; }).catch(() => [0, 0]); await page.mouse.move(b[0] + 1, b[1]); await sleep(60); await page.mouse.move(b[0], b[1]); };
  return {
    async start() { paused = false; await nudge(); await sleep(150); },
    async pause() { frames.push({ cut: Date.now() }); paused = true; },
    async resume() { paused = false; await nudge(); await sleep(150); },
    mark(name) { marks[name] = frames.filter((f) => f.file).at(-1)?.file; },
    async stop() { frames.push({ cut: Date.now() }); paused = true; await cdp.send("Page.stopScreencast").catch(() => {}); return { frames, marks }; },
  };
}

const ff = (args) => { const r = spawnSync("ffmpeg", ["-v", "error", "-y", ...args], { encoding: "utf8", maxBuffer: 1 << 26 }); if (r.status !== 0) throw new Error("ffmpeg failed\n" + r.stderr); };

// Encodes the recorded frames to an H.264 MP4 at a constant 30 frames a second, at a quality meant for uploading (the
// site it goes to encodes it again), and writes the marked frames as posters.
export function encode({ frames, marks }, out, posters = {}) { // posters: { markName: file }
  const list = [];
  for (let i = 0; i < frames.length; i++) {
    const f = frames[i];
    if (!f.file) continue;
    const next = frames[i + 1];
    const end = next ? (next.cut ?? next.t) : f.t + 1000;
    list.push(`file '${f.file}'`, `duration ${Math.max(0.001, (end - f.t) / 1000).toFixed(3)}`);
  }
  const last = frames.filter((f) => f.file).at(-1);
  if (!last) throw new Error("encode: no frames were recorded");
  list.push(`file '${last.file}'`); // the concat demuxer drops the last duration unless the last file is repeated
  const txt = out + ".frames.txt"; // removed once the encode is done
  writeFileSync(txt, list.join("\n") + "\n");
  ff(["-f", "concat", "-safe", "0", "-i", txt, "-vf", `fps=30,scale=${W}:${H}:flags=lanczos,format=yuv420p`, "-c:v", "libx264", "-preset", "slow", "-crf", "14", "-profile:v", "high", "-tune", "stillimage", "-movflags", "+faststart", "-map_metadata", "-1", out]);
  rmSync(txt, { force: true });
  for (const [name, file] of Object.entries(posters)) {
    const src = marks[name];
    if (src) copyFileSync(src, file);
  }
  return statSync(out).size;
}

// The actor: an eased cursor, clicks with a visible press, typing at a varied human pace, captions and title cards.
export function actor(page) {
  let mx = W / 2, my = H / 2;
  const a = {
    page,
    async caption(t) { await page.evaluate((x) => window.__caption && window.__caption(x), t || "").catch(() => {}); },
    async cardOn(title, sub) { await page.evaluate(([t, s]) => { const e = document.getElementById("vk-card"); if (e) e.style.transition = "none"; window.__card && window.__card(t, s); }, [title, sub]); await sleep(60); await page.evaluate(() => { const e = document.getElementById("vk-card"); if (e) e.style.transition = ""; }); },
    async cardOff(hold = 2400) { await sleep(hold); await page.evaluate(() => window.__card && window.__card("")); await sleep(500); },
    async card(title, sub, hold = 2600) { await page.evaluate(([t, s]) => window.__card && window.__card(t, s), [title, sub]); await sleep(hold); await page.evaluate(() => window.__card && window.__card("")); await sleep(500); },
    async moveTo(loc, o = {}) {
      await loc.waitFor({ state: "visible", timeout: o.timeout ?? 15000 });
      await loc.scrollIntoViewIfNeeded();
      const b = await loc.boundingBox();
      if (!b) throw new Error("moveTo: no box for " + loc);
      const x = b.x + (o.dx ?? b.width / 2), y = b.y + (o.dy ?? b.height / 2);
      const steps = Math.max(14, Math.min(48, Math.round(Math.hypot(x - mx, y - my) / 22)));
      await page.mouse.move(x, y, { steps }); mx = x; my = y;
      await sleep(o.pause ?? 260);
    },
    async moveXY(x, y, pause = 200) { const steps = Math.max(14, Math.min(48, Math.round(Math.hypot(x - mx, y - my) / 22))); await page.mouse.move(x, y, { steps }); mx = x; my = y; await sleep(pause); },
    async click(loc, o = {}) { await a.moveTo(loc, o); await page.mouse.down(); await sleep(80); await page.mouse.up(); await sleep(o.after ?? 450); },
    // Types like a person: quicker inside words, a beat after punctuation, now and then a longer pause.
    async type(text, o = {}) {
      const base = o.wpm ? 60000 / (o.wpm * 5) : 55;
      let seed = text.length * 7919;
      const rnd = () => (seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648;
      for (const ch of text) {
        await page.keyboard.type(ch);
        let d = base * (0.55 + rnd() * 0.9);
        if (ch === " ") d += base * 0.4;
        if (",;:".includes(ch)) d += base * 3;
        if (".?!”".includes(ch)) d += base * 6;
        if (rnd() < 0.02) d += base * 8;
        await sleep(d);
      }
      await sleep(o.after ?? 300);
    },
    async press(key, after = 250) { await page.keyboard.press(key); await sleep(after); },
    async scroll(dy, ms = 2400) { const n = Math.max(1, Math.round(ms / 40)); for (let i = 0; i < n; i++) { await page.mouse.wheel(0, dy / n); await sleep(40); } },
    async hold(ms) { await sleep(ms); },
  };
  return a;
}
