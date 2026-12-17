/* Scríobh cards and board: picking a card up and putting it down, by pointer and by keyboard (F-091, F-1405, F-1406).
   Loaded on /p/{slug}/cards and /p/{slug}/board for people who can edit, after js/boards.js, whose small API it uses.

   Nothing changes order until the card is put down. A card in the hand leaves its empty place behind and a landing line
   shows where it will go, in a gap the cards on either side stand back from. On Cards the put-down is doc.move, as the
   Earlier and Later buttons are; on the board it is the same status change as the arrow keys (doc.update). A part can be
   squared into a pile and spread again, and a card turns over to its first line. Esc puts the card back where it was. */
(function () {
  "use strict";
  var doc = document, win = window, B = win.scriobhBoards;
  if (!B) return;
  var root = B.root, body = B.body, cardsView = root.dataset.view === "cards", el = B.el, project = root.dataset.project;
  var CARD = cardsView ? ".ccard" : ".bcard";
  var $ = function (s, r) { return (r || doc).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || doc).querySelectorAll(s)); };
  var hold = null, pending = null, lastDrag = 0, flipped = {}, firsts = {}, NS = "http://www.w3.org/2000/svg";
  var filtered = function () { return !!root.dataset.filter; };
  var title = B.title;

  // ---- where a card can go ----------------------------------------------------------------------------------
  function lanes() { return $$(".lane", body); }
  function laneName(l) { return l.dataset.title || (($(".lane-head", l) || {}).textContent || "").replace(/\s+/g, " ").trim() || "the book"; }
  function topAfter(l) { var p = l.previousElementSibling; return p && p.classList.contains("lane") && p.dataset.part ? p.dataset.part : ""; }
  function lastLevel(cs, part, dflt) { for (var i = cs.length - 1; i >= 0; i--) if (cs[i].dataset.parent === part) return cs[i].dataset.id; return dflt; }
  // The card and the cards inside it (a chapter takes its scenes along).
  function inside(c) {
    var set = {}, all = $$(CARD, body), i = all.indexOf(c);
    set[c.dataset.id] = c;
    for (i++; i < all.length && set[all[i].dataset.parent]; i++) set[all[i].dataset.id] = all[i];
    return set;
  }
  // Every place the held card may be put down: where it would sit among the other cards of a lane, and what doc.move says for it.
  function placesOnCards(c, set) {
    var out = [], scene = c.dataset.kind === "scene";
    lanes().forEach(function (l) {
      var part = l.dataset.part || "", list = $(".cards-list", l), cs = $$(".ccard", l).filter(function (x) { return !set[x.dataset.id]; });
      if (l.classList.contains("is-pile")) { out.push({ lane: l, list: $(".pile", l), cs: cs, p: cs.length, parent: part, after: part ? undefined : lastLevel(cs, "", topAfter(l)), pile: true }); return; }
      var dflt = part ? "" : topAfter(l);
      for (var p = 0; p <= cs.length; p++) {
        var prev = cs[p - 1], next = cs[p], spec;
        if (scene) {
          if (!prev || (prev.dataset.kind !== "chapter" && prev.dataset.kind !== "scene")) continue;
          spec = prev.dataset.kind === "chapter" ? { parent: prev.dataset.id, after: "" } : { parent: prev.dataset.parent, after: prev.dataset.id };
        } else {
          if (next && next.dataset.parent !== part) continue;
          spec = { parent: part, after: lastLevel(cs.slice(0, p), part, dflt) };
        }
        out.push({ lane: l, list: list, cs: cs, p: p, parent: spec.parent, after: spec.after });
      }
    });
    var home = c.closest(".lane"), before = 0;
    $$(".ccard", home).forEach(function (x) { if (!set[x.dataset.id] && (c.compareDocumentPosition(x) & 2)) before++; });
    out.home = 0;
    out.forEach(function (o, i) { if (o.lane === home && o.p === before && !o.pile) out.home = i; });
    return out;
  }
  function placesOnBoard(c) {
    var ids = B.STATUS.map(function (s) { return s[0]; }), out = ids.map(function (s) { return { status: s, col: $('.bcol[data-status="' + s + '"]', body) }; });
    out.home = ids.indexOf(c.dataset.status);
    return out;
  }
  // The line's place on the screen, one or two for a place (the end of a row and the start of the next are the same place).
  function marks(o) {
    var cs = o.cs, prev = cs[o.p - 1], next = cs[o.p], pr = prev && prev.getBoundingClientRect(), nr = next && next.getBoundingClientRect(), out = [], r;
    if (o.pile) { r = o.list.getBoundingClientRect(); return [{ v: true, x: r.right + 8, y: r.top, n: r.height }]; }
    if (!cs.length) { r = o.list.getBoundingClientRect(); return [{ v: false, x: r.left, y: r.top + 12, n: r.width }]; }
    var first = cs[0].getBoundingClientRect(), one = o.list.getBoundingClientRect().width < first.width * 1.6;
    if (one) { var ref = pr || nr; return [{ v: false, x: ref.left, y: pr && nr ? (pr.bottom + nr.top) / 2 : pr ? pr.bottom + 11 : nr.top - 11, n: ref.width }]; }
    if (nr && (!pr || Math.abs(pr.top - nr.top) < 4)) return [{ v: true, x: pr ? (pr.right + nr.left) / 2 : nr.left - 11, y: nr.top, n: nr.height }];
    if (nr) out.push({ v: true, x: nr.left - 11, y: nr.top, n: nr.height });
    if (pr) out.push({ v: true, x: pr.right + 11, y: pr.top, n: pr.height });
    return out;
  }
  function away(m, px, py) {
    var a = m.v ? Math.abs(px - m.x) : Math.abs(py - m.y), t = m.v ? m.y : m.x, e = t + m.n, p = m.v ? py : px, b = p < t ? t - p : p > e ? p - e : 0;
    return Math.sqrt(a * a + b * b);
  }
  // The nearest place to the pointer, within the lane or column it is over.
  function nearest(px, py) {
    var places = hold.places, best = -1, bd = 1e9, bm = null, i;
    if (!cardsView) {
      places.forEach(function (o, k) { var r = o.col.getBoundingClientRect(), d = px < r.left ? r.left - px : px > r.right ? px - r.right : 0; if (d < bd) { bd = d; best = k; } });
      return { i: best };
    }
    var over = null, od = 1e9;
    lanes().forEach(function (l) { var r = l.getBoundingClientRect(), d = py < r.top ? r.top - py : py > r.bottom ? py - r.bottom : 0; if (d < od) { od = d; over = l; } });
    for (i = 0; i < places.length; i++) {
      if (places[i].lane !== over) continue;
      marks(places[i]).forEach(function (m) { var d = away(m, px, py); if (d < bd) { bd = d; best = i; bm = m; } });
    }
    return { i: best, m: bm };
  }

  // ---- drawing the hand -------------------------------------------------------------------------------------
  function clearLine() {
    if (!hold) return;
    if (hold.line) hold.line.remove();
    hold.line = null;
    $$(".is-apart-l, .is-apart-r", body).forEach(function (x) { x.classList.remove("is-apart-l", "is-apart-r"); });
    $$(".bcol.into", body).forEach(function (x) { x.classList.remove("into"); });
  }
  function drawLine(i, m) {
    clearLine();
    hold.cur = i;
    if (i < 0) return;
    var o = hold.places[i], line, r, host;
    if (!cardsView) {
      if (i === hold.places.home) return;
      var col = o.col, list = $(".bcards", col), cs = $$(".bcard", list).filter(function (x) { return x !== hold.card; }), ord = +hold.card.dataset.ord, p = 0, prev, next;
      col.classList.add("into");
      cs.forEach(function (x) { if (+x.dataset.ord < ord) p++; });
      prev = cs[p - 1]; next = cs[p];
      line = el("div", "hland"); host = list; r = list.getBoundingClientRect();
      var pr = prev && prev.getBoundingClientRect(), nr = next && next.getBoundingClientRect();
      line.style.left = "0px"; line.style.width = r.width + "px";
      line.style.top = ((pr && nr ? (pr.bottom + nr.top) / 2 : pr ? pr.bottom + 6 : nr ? nr.top - 6 : r.top + 6) - r.top) + "px";
      line.setAttribute("aria-hidden", "true");
      host.appendChild(line); hold.line = line;
      return;
    }
    m = m || marks(o)[0];
    host = o.list; r = host.getBoundingClientRect();
    line = el("div", m.v ? "vland" : "hland"); line.setAttribute("aria-hidden", "true");
    line.style.left = (m.x - r.left) + "px"; line.style.top = (m.y - r.top) + "px";
    line.style[m.v ? "height" : "width"] = m.n + "px";
    host.appendChild(line); hold.line = line;
    if (m.v && !o.pile) {
      var a = o.cs[o.p - 1], b = o.cs[o.p];
      if (a && Math.abs(m.x - a.getBoundingClientRect().right) < 30) a.classList.add("is-apart-l");
      if (b && Math.abs(m.x - b.getBoundingClientRect().left) < 30) b.classList.add("is-apart-r");
    }
  }
  function where(o, landing) {
    if (!cardsView) return (landing ? "in the " : "to the ") + B.statusName(o.status) + " column";
    var prev = o.cs[o.p - 1];
    return (prev ? "after “" + title(prev) + "”" : "first in " + laneName(o.lane)) + ", " + (o.p + 1) + " of " + (o.cs.length + 1) + (prev ? " in " + laneName(o.lane) : "");
  }
  function pickUp(c, how, ev) {
    if (hold || filtered() && cardsView) return false;
    var set = cardsView ? inside(c) : (function () { var s = {}; s[c.dataset.id] = c; return s; })();
    hold = { card: c, id: c.dataset.id, name: title(c), how: how, set: set, places: cardsView ? placesOnCards(c, set) : placesOnBoard(c), cur: -1, line: null, x: 0, y: 0 };
    hold.home = hold.places.home;
    win.__arrHeld = true;
    root.classList.add("is-holding");
    Object.keys(set).forEach(function (k) { set[k].classList.add(k === hold.id ? "is-slot" : "is-ghost"); });
    var r = c.getBoundingClientRect(), g = c.cloneNode(true);
    g.removeAttribute("id"); g.removeAttribute("tabindex"); g.setAttribute("aria-hidden", "true");
    $$("[id], .ctools, form, .cgrip, .cflip, .pick", g).forEach(function (x) { if (x.id) x.removeAttribute("id"); else x.remove(); });
    g.classList.remove("is-active", "is-slot", "is-chosen");
    g.classList.add("held");
    g.style.width = r.width + "px"; g.style.left = r.left + "px"; g.style.top = r.top + "px";
    doc.body.appendChild(g);
    hold.ghost = g;
    if (ev) { hold.dx = ev.clientX - r.left; hold.dy = ev.clientY - r.top; hold.x = ev.clientX; hold.y = ev.clientY; }
    if (how === "key") {
      B.say("Picked up " + hold.name + ", " + (cardsView ? "in " + laneName(c.closest(".lane")) : B.statusName(c.dataset.status)) + ". " + (cardsView ? "Left and right move it, up and down change part," : "Left and right change its status,") + " Space puts it down, Escape puts it back.");
      keyTo(hold.home, true);
    } else {
      hold.timer = win.setInterval(function () { // scroll while the pointer rests near an edge
        if (!hold) return;
        var dy = hold.y < 80 ? -16 : hold.y > win.innerHeight - 80 ? 16 : 0;
        if (dy) { win.scrollBy(0, dy); over(hold.x, hold.y); }
      }, 40);
      B.say("Holding " + hold.name + ". Put it down on the line. Escape puts it back.");
    }
    return true;
  }
  function over(px, py) {
    if (!hold) return;
    var g = hold.ghost;
    g.style.left = (px - (hold.dx || 0)) + "px"; g.style.top = (py - (hold.dy || 0)) + "px";
    var n = nearest(px, py), key = n.i + ":" + (n.m ? Math.round(n.m.x) + ":" + Math.round(n.m.y) : "");
    if (key !== hold.key) { hold.key = key; drawLine(n.i, n.m); }
  }
  function keyTo(i, quiet) {
    var o = hold.places[i];
    drawLine(i, null);
    var at = hold.line || hold.card;
    at.scrollIntoView({ block: "nearest" });
    var r = at.getBoundingClientRect(), g = hold.ghost, gr = g.getBoundingClientRect();
    g.style.left = Math.max(8, Math.min(win.innerWidth - gr.width - 8, r.left - gr.width / 2)) + "px";
    g.style.top = Math.max(60, r.top - gr.height * .55) + "px";
    if (!quiet) B.say((i === hold.home ? "Back where it started: " : "Landing ") + where(o, true) + ".");
  }
  function end() {
    var h = hold;
    if (!h) return;
    win.clearInterval(h.timer);
    clearLine();
    h.ghost.remove();
    Object.keys(h.set).forEach(function (k) { h.set[k].classList.remove("is-slot", "is-ghost"); });
    root.classList.remove("is-holding");
    doc.removeEventListener("pointermove", onMove);
    doc.removeEventListener("pointerup", onUp);
    doc.removeEventListener("pointercancel", onCancel);
    hold = null;
    win.__arrHeld = false;
    lastDrag = Date.now();
  }
  function cancel(say) { var c = hold && hold.card; end(); if (c) c.focus(); B.say(say || "Put back where it was."); }
  function put() {
    var h = hold, o = h && h.places[h.cur];
    if (!o || h.cur === h.home) { cancel("Put back where it was. Nothing moved."); return; }
    var id = h.id, name = h.name, say = "Put down. Moved " + name + " " + where(o) + ".";
    end();
    if (cardsView) B.enqueue(function () { return B.post(id, o.parent, o.after, function () { B.settle(id, null); B.say(say); }); });
    else {
      var c = B.byId(id), to = o.status;
      B.enqueue(function () { return B.attempt(id, c.dataset.status, to, parseInt(c.dataset.rev, 10), name, false); });
    }
  }

  // ---- by pointer ------------------------------------------------------------------------------------------------
  function onMove(e) { if (hold) { hold.x = e.clientX; hold.y = e.clientY; over(e.clientX, e.clientY); } }
  function onUp() { if (hold) put(); }
  function onCancel() { if (hold) cancel(); }
  function drop() { doc.removeEventListener("pointermove", trial); doc.removeEventListener("pointerup", drop); doc.removeEventListener("pointercancel", drop); pending = null; }
  function trial(e) {
    if (!pending || (Math.abs(e.clientX - pending.x) < 6 && Math.abs(e.clientY - pending.y) < 6)) return;
    var c = pending.c, ev = { clientX: e.clientX, clientY: e.clientY };
    drop();
    if (pickUp(c, "pointer", ev)) {
      doc.addEventListener("pointermove", onMove);
      doc.addEventListener("pointerup", onUp);
      doc.addEventListener("pointercancel", onCancel);
      over(ev.clientX, ev.clientY);
    }
  }
  doc.addEventListener("pointerdown", function (e) {
    var c = e.target.closest && e.target.closest(CARD);
    if (!c || !body.contains(c) || hold || (e.pointerType === "mouse" && e.button !== 0)) return;
    var grip = e.target.closest(".cgrip");
    if (!grip && (e.pointerType !== "mouse" || e.target.closest("button, input, select, textarea, form, summary"))) return;
    pending = { c: c, x: e.clientX, y: e.clientY };
    doc.addEventListener("pointermove", trial);
    doc.addEventListener("pointerup", drop);
    doc.addEventListener("pointercancel", drop);
    if (grip) { e.preventDefault(); trial({ clientX: e.clientX + 6, clientY: e.clientY }); }
  });
  doc.addEventListener("dragstart", function (e) { if (e.target.closest && e.target.closest(CARD) && body.contains(e.target)) e.preventDefault(); });
  doc.addEventListener("click", function (e) { if (Date.now() - lastDrag < 400 && e.target.closest && e.target.closest(CARD)) { e.preventDefault(); e.stopPropagation(); } }, true);

  // ---- by keyboard -------------------------------------------------------------------------------------------------
  doc.addEventListener("keydown", function (e) {
    var k = e.key;
    if (hold) {
      if (hold.how === "pointer") { if (k === "Escape") { e.preventDefault(); e.stopImmediatePropagation(); cancel(); } return; }
      var n = hold.places.length, i = hold.cur, o = hold.places[i], j = i;
      if (k === "ArrowLeft" || (k === "ArrowUp" && !cardsView)) j = Math.max(0, i - 1);
      else if (k === "ArrowRight" || (k === "ArrowDown" && !cardsView)) j = Math.min(n - 1, i + 1);
      else if (k === "Home" || k === "End") { var same = hold.places.map(function (x, m) { return m; }).filter(function (m) { return cardsView ? hold.places[m].lane === o.lane : true; }); j = k === "Home" ? same[0] : same[same.length - 1]; }
      else if ((k === "ArrowUp" || k === "ArrowDown") && cardsView) {
        var ls = lanes(), li = ls.indexOf(o.lane), to = ls[li + (k === "ArrowUp" ? -1 : 1)];
        if (to) { var inTo = hold.places.map(function (x, m) { return m; }).filter(function (m) { return hold.places[m].lane === to; }); if (inTo.length) j = k === "ArrowUp" ? inTo[inTo.length - 1] : inTo[0]; }
      }
      else if (k === " " || k === "Enter") { e.preventDefault(); e.stopImmediatePropagation(); put(); return; }
      else if (k === "Escape") { e.preventDefault(); e.stopImmediatePropagation(); cancel(); return; }
      else if (k === "Tab") { cancel("Put back where it was."); return; }
      else return;
      e.preventDefault(); e.stopImmediatePropagation();
      if (j !== i) keyTo(j); else B.say(k === "ArrowLeft" || k === "Home" || k === "ArrowUp" ? "Already at the start." : "Already at the end.");
      return;
    }
    var c = e.target.closest && e.target.closest(CARD);
    if (!c || e.target !== c || !body.contains(c) || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    if (k === " ") { e.preventDefault(); if (filtered() && cardsView) B.say("Clear the filter to move cards."); else pickUp(c, "key", null); }
    else if ((e.key === "f" || e.key === "F") && cardsView) { e.preventDefault(); flip(c); }
  }, true);

  // ---- turning a card over to its first line (Cards) ---------------------------------------------------------------
  function svg(c) {
    var s = doc.createElementNS(NS, "svg"), p = doc.createElementNS(NS, "path");
    s.setAttribute("class", "icon"); s.setAttribute("viewBox", "0 0 16 16"); s.setAttribute("aria-hidden", "true"); s.setAttribute("focusable", "false");
    p.setAttribute("d", "M3 8a5 5 0 0 1 9-3M13 8a5 5 0 0 1-9 3M12 2v3h-3M4 14v-3h3"); s.appendChild(p);
    return s;
  }
  function turn(c, on, text) {
    var b = $(".cflip", c), t = $(".ccard-first", c);
    c.classList.toggle("is-flipped", on);
    if (b) { b.setAttribute("aria-pressed", on ? "true" : "false"); b.setAttribute("aria-label", (on ? "Turn back " : "Turn over ") + title(c)); }
    if (on && !t) { t = el("p", "ccard-first"); c.insertBefore(t, $(".ccard-syn", c).nextSibling); }
    if (t && text != null) t.textContent = text;
  }
  // Show the first line, from what was read for this revision or from the server (a stranger gets the same refusal as for any document).
  function show(c, loud) {
    var id = c.dataset.id, key = id + ":" + c.dataset.rev;
    if (firsts[key] != null) { turn(c, true, firsts[key]); if (loud) B.say(title(c) + ", first line: " + firsts[key]); return; }
    turn(c, true, "Turning over…");
    win.fetch("/ui/projects/" + project + "/cards/" + id + "/first", { credentials: "same-origin", headers: { "X-Scriobh-Fetch": "1" } }).then(function (r) {
      if (!r.ok) throw r;
      return r.text();
    }).then(function (t) {
      firsts[key] = t.trim() || "Nothing written yet.";
      var now = B.byId(id);
      if (now && now.classList.contains("is-flipped")) { turn(now, true, firsts[key]); if (loud) B.say(title(now) + ", first line: " + firsts[key]); }
    }, function () { flipped[id] = false; var now = B.byId(id); if (now) turn(now, false); B.fail("Could not read the first line. Try again."); });
  }
  function flip(c) {
    var on = !c.classList.contains("is-flipped");
    flipped[c.dataset.id] = on;
    if (on) show(c, true); else { turn(c, false); B.say("Turned back to the synopsis."); }
  }

  // ---- a part squared into a pile (Cards) -----------------------------------------------------------------------
  var PK = "scriobh:piles:" + project, piles = {};
  try { piles = JSON.parse(win.localStorage.getItem(PK) || "{}") || {}; } catch (e) { piles = {}; }
  function keepPiles() { try { win.localStorage.setItem(PK, JSON.stringify(piles)); } catch (e) { /* this page only */ } }
  function square(l, on) {
    var id = l.dataset.part, old = $(".pile", l), b = $(".lpile", l);
    if (old) old.remove();
    l.classList.toggle("is-pile", on);
    if (b) { b.textContent = on ? "Spread" : "Square up"; b.setAttribute("aria-pressed", on ? "true" : "false"); b.setAttribute("aria-label", (on ? "Spread " : "Square up ") + l.dataset.title); }
    if (!on) return;
    var cs = $$(".ccard", l), nums = cs.map(function (c) { return (/^Chapter (\d+)/.exec(($(".ccard-kind", c) || {}).textContent || "") || [])[1]; }).filter(Boolean);
    var p = el("div", "pile"), t = el("button", "pile-top"), kind = el("span", "ccard-kind", nums.length > 1 ? "Chapters " + nums[0] + " to " + nums[nums.length - 1] : nums.length ? "Chapter " + nums[0] : "Squared up");
    t.type = "button"; t.setAttribute("aria-label", "Spread " + l.dataset.title + ": " + cs.length + (cs.length === 1 ? " card" : " cards"));
    t.appendChild(kind); t.appendChild(el("span", "ccard-title", l.dataset.title)); t.appendChild(el("span", "pile-n", cs.length + (cs.length === 1 ? " card" : " cards") + " squared up"));
    t.addEventListener("click", function () { piles[id] = false; keepPiles(); square(l, false); B.roveAll(); B.say(l.dataset.title + " spread."); });
    p.appendChild(t);
    p.appendChild(el("p", "pile-cap", cs.map(title).slice(0, 8).join(", ") + (cs.length > 8 ? "…" : "") + ". Open the pile to spread them."));
    l.appendChild(p);
  }
  function decorate() {
    $$(".ccard, .bcard", body).forEach(function (c) {
      c.insertBefore(el("span", "cgrip"), c.firstChild);
      c.firstChild.setAttribute("aria-hidden", "true");
      if (!cardsView) return;
      var b = el("button", "cflip"); b.type = "button"; b.tabIndex = -1; b.setAttribute("aria-pressed", "false"); b.appendChild(svg()); c.appendChild(b); turn(c, false);
      if (flipped[c.dataset.id]) show(c, false);
    });
    lanes().forEach(function (l) {
      var tools = $(".lane-tools", l);
      if (!l.dataset.part || !tools) return;
      var b = el("button", "btn small lpile", "Square up"); b.type = "button";
      b.addEventListener("click", function (e) { e.stopPropagation(); var on = !l.classList.contains("is-pile"); piles[l.dataset.part] = on; keepPiles(); square(l, on); B.roveAll(); B.say(l.dataset.title + (on ? " squared up." : " spread.")); });
      tools.insertBefore(b, tools.firstChild);
      square(l, !!piles[l.dataset.part]);
    });
  }
  body.addEventListener("click", function (e) {
    var f = e.target.closest && e.target.closest(".cflip");
    if (f) flip(f.closest(".ccard"));
  });
  body.addEventListener("mousedown", function (e) { if (e.target.closest && e.target.closest(".cflip")) e.preventDefault(); }); // no focus: the card's tools would open and move it
  function all(on) {
    lanes().forEach(function (l) { if (l.dataset.part) { piles[l.dataset.part] = on; square(l, on); } });
    keepPiles(); B.roveAll(); B.say(on ? "Every part squared up." : "Every part spread.");
  }
  if (cardsView && !filtered()) {
    var ends = $("#b-ends");
    if (ends && lanes().some(function (l) { return l.dataset.part; })) {
      var sq = el("button", "btn quiet small", "Square up every part"), sp = el("button", "btn quiet small", "Spread every part");
      sq.type = sp.type = "button";
      sq.addEventListener("click", function () { all(true); }); sp.addEventListener("click", function () { all(false); });
      ends.appendChild(sq); ends.appendChild(sp);
    }
  }

  // ---- Move to... for a card on the board (the sheet a phone uses, as the cards' Move to) ------------------------------
  doc.addEventListener("scriobh:tools", function (e) {
    var c = e.target;
    if (cardsView || !c.matches || !c.matches(".bcard")) return;
    var t = $(".ctools", c), b = el("button", "btn small", "Move to…");
    if (!t || $('[data-act="bto"]', t)) return;
    b.type = "button"; b.dataset.act = "bto"; b.setAttribute("aria-label", "Move to another status: " + title(c));
    t.appendChild(b);
  });
  body.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest('[data-act="bto"]');
    if (!b) return;
    var c = b.closest(".bcard");
    if ($(".cmove", body)) { B.fail("Finish or cancel what is open first."); return; }
    var f = el("form", "cmove"), s = el("select"), lab = el("label", "", "Move " + title(c) + " to"), row = el("div", "row"), go = el("button", "btn solid small", "Move"), no = el("button", "btn small", "Cancel");
    s.id = "mv-" + c.dataset.id; lab.htmlFor = s.id; go.type = "submit"; no.type = "button";
    B.STATUS.forEach(function (x) { var o = el("option", "", x[1] + (x[0] === c.dataset.status ? " (now)" : "")); o.value = x[0]; s.appendChild(o); });
    s.value = c.dataset.status;
    row.appendChild(go); row.appendChild(no); f.appendChild(lab); f.appendChild(s); f.appendChild(row);
    c.insertBefore(f, $(".ctools", c));
    s.focus();
    function close() { f.remove(); b.focus(); }
    no.addEventListener("click", close);
    f.addEventListener("keydown", function (ev) { if (ev.key === "Escape") { ev.stopPropagation(); close(); } });
    f.addEventListener("submit", function (ev) {
      ev.preventDefault();
      var to = s.value, id = c.dataset.id;
      f.remove();
      if (to === c.dataset.status) { B.say("Nothing changed."); return; }
      B.enqueue(function () { return B.attempt(id, c.dataset.status, to, parseInt(c.dataset.rev, 10), title(c), false); });
    });
  });

  doc.addEventListener("scriobh:boards-swapped", function () {
    if (hold) cancel("Put back: the page changed while the card was held.");
    decorate();
  });
  decorate();
})();
