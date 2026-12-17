/* Scríobh braid: a book's two orders drawn as two lines (F-093, F-1407). Loaded on the drawn timeline /p/{slug}/timeline only.

   The page reads without it: every mark is a link, the two orders are lists, and the table is one word away. This adds what
   a drawing needs: a mark opens as a glance, an event's form opens as a sheet, and a mark can be picked up and put down on
   either line, by pointer or by keyboard (Space picks up, arrows move, Space or Enter puts down, Escape puts it back), as a
   card is on the table. Nothing changes until it is put down. On the lived line that sets a story date (doc.update for a
   scene, timeline.event.update for an event); on the told line a scene moves with doc.move and an event takes another
   event's place in the book's order (timeline.order.set). Each answer redraws the page from the server. */
(function () {
  "use strict";
  var doc = document, win = window, svg = doc.getElementById("braid");
  if (!svg) return;
  var wrap = svg.parentNode, root = doc.getElementById("tl"), project = root.dataset.project, live = doc.getElementById("b-live");
  var moves = svg.dataset.moves === "true", LY = +svg.dataset.ly, TY = +svg.dataset.ty, csrf = root.dataset.csrf || "";
  var $ = function (s, r) { return (r || doc).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || doc).querySelectorAll(s)); };
  var hold = null, pending = null, pop = null, lastDrag = 0, queue = Promise.resolve();
  function el(tag, cls, text) { var e = doc.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function say(m) { if (!live) return; live.textContent = ""; win.setTimeout(function () { live.textContent = m; }, 40); }
  function fail(m) { say(m); if (win.scriobh && win.scriobh.toast) win.scriobh.toast(m); }
  var line = function (n) { return $$('a.bm[data-line="' + n + '"]', svg); };
  var gaps = function (n) { return $$('circle.bgap[data-line="' + n + '"]', svg); };
  // The whole title is in the lists beneath.
  var title = function (m) {
    var t = $('.blists li[data-key="' + m.dataset.key + '"] .bl-t');
    return t ? t.textContent : (($$("text", m)[0] || {}).textContent || m.getAttribute("aria-label"));
  };
  var scale = function () { return svg.getBoundingClientRect().width / svg.viewBox.baseVal.width || 1; };
  function mark(key, ln) { return $('a.bm[data-line="' + ln + '"][data-key="' + key + '"]', svg); }

  // ---- one tab stop on a line, arrows between its marks
  function rove(ln, to) {
    var ms = line(ln);
    ms.forEach(function (m, i) { m.tabIndex = (to ? m === to : i === 0) ? 0 : -1; });
  }
  rove("lived"); rove("told");

  // ---- the glance
  function closePop(back) {
    if (!pop) return;
    var m = pop.from;
    pop.node.remove(); pop = null;
    if (back && m) m.focus();
  }
  function glance(m) {
    closePop(false);
    var src = $('.blists li[data-key="' + m.dataset.key + '"] .bgl');
    if (!src) return;
    var n = el("div", "bpop"), h = el("p", "bpop-t", title(m)), s = scale(), x = +m.dataset.x * s, y = (m.dataset.line === "lived" ? LY : TY) * s;
    n.setAttribute("role", "dialog"); n.setAttribute("aria-label", title(m));
    n.appendChild(h); n.appendChild(src.cloneNode(true));
    wrap.appendChild(n);
    var w = n.offsetWidth, left = Math.max(8, Math.min(x + 26, wrap.scrollWidth - w - 8));
    n.style.left = left + "px";
    n.style.top = (m.dataset.line === "lived" ? y + 34 : Math.max(8, y - n.offsetHeight - 34)) + "px";
    pop = { node: n, from: m };
    var f = $("a, button", n);
    if (f) f.focus();
  }
  doc.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && pop && !hold) { e.preventDefault(); e.stopPropagation(); closePop(true); }
  }, true);
  doc.addEventListener("click", function (e) {
    var t = e.target;
    if (Date.now() - lastDrag < 400 && t.closest && t.closest("a.bm")) { e.preventDefault(); e.stopPropagation(); return; }
    var m = t.closest && t.closest("a.bm");
    if (m && svg.contains(m)) { e.preventDefault(); if (m.dataset.line && pop && pop.from === m) closePop(true); else glance(m); return; }
    var sh = t.closest && t.closest("a[data-sheet]");
    if (sh) { e.preventDefault(); openSheet(sh.dataset.sheet, pop ? pop.from : sh); return; }
    if (pop && !pop.node.contains(t)) closePop(false);
  }, true);

  // ---- the sheet: an event's form, over the drawing
  var changed = false;
  function openSheet(url, back) {
    closePop(false);
    win.fetch(url, { credentials: "same-origin", headers: { "X-Scriobh-Fetch": "1" } }).then(function (r) {
      if (!r.ok) throw r;
      return r.text();
    }).then(function (html) {
      var d = el("dialog", "bsheet");
      d.setAttribute("aria-labelledby", "tl-sh-h");
      d.innerHTML = html;
      doc.body.appendChild(d);
      changed = false;
      function drawn(h) { d.innerHTML = h; win.scriobhTimeline && win.scriobhTimeline.wire(d); var t = $("h2", d); if (t) t.focus(); }
      function submit(f, get) {
        var q = new win.URLSearchParams(new win.FormData(f));
        var p = get ? win.fetch(f.action + "?" + q.toString(), { credentials: "same-origin", headers: { "X-Scriobh-Fetch": "1" } })
          : win.fetch(f.action, { method: "POST", credentials: "same-origin", headers: { "X-Scriobh-Fetch": "1" }, body: q });
        p.then(function (r) {
          if (r.status === 204) { changed = true; d.close(); return; }
          return r.text().then(function (h) {
            if (r.headers.get("X-Braid") === "changed") changed = true;
            if (r.status >= 500 || (r.status >= 400 && r.status !== 422 && h.indexOf("<") !== 0)) throw r;
            drawn(h);
          });
        }).catch(function () { fail("Could not reach the server. Nothing was changed."); });
      }
      d.addEventListener("submit", function (e) { e.preventDefault(); submit(e.target, e.target.method === "get"); });
      d.addEventListener("click", function (e) { if (e.target.closest && e.target.closest("[data-close]")) d.close(); });
      d.addEventListener("close", function () {
        d.remove();
        if (changed) refresh((back && back.dataset && back.dataset.key) || "", (back && back.dataset && back.dataset.line) || "");
        else if (back && back.focus) back.focus();
      });
      drawn(html);
      d.showModal();
    }, function () { fail("Could not open that. Try again in a moment."); });
  }

  // ---- redrawing from the server
  function refresh(key, ln) {
    return win.fetch(win.location.href, { credentials: "same-origin", headers: { "X-Scriobh-Fetch": "1" } }).then(function (r) {
      if (!r.ok) throw r;
      return r.text();
    }).then(function (t) {
      if (hold) { end(); say("The drawing changed while it was held, so it was put back."); }
      var n = new win.DOMParser().parseFromString(t, "text/html");
      ["#bwrap", ".blists", "#b-hint", "#tl-check", ".b-legend"].forEach(function (s) {
        var a = $(s), b = n.querySelector(s);
        if (a && b) a.replaceWith(b); else if (a && !b && s === "#tl-check") a.remove();
      });
      svg = doc.getElementById("braid"); wrap = svg ? svg.parentNode : wrap;
      if (!svg) { win.location.reload(); return; }
      moves = svg.dataset.moves === "true";
      rove("lived"); rove("told");
      var m = key && (mark(key, ln) || mark(key, ln === "lived" ? "told" : "lived"));
      if (m) { rove(m.dataset.line, m); m.focus(); }
    }).catch(function () { win.location.reload(); });
  }

  // ---- where a held mark can go
  // A scene an event tells is moved on the told line only.
  function allowed(m) {
    var k = m.dataset, both = k.kind === "event" || !k.covered;
    return k.line === "lived" ? (both ? ["lived", "told"] : ["lived"]) : (both ? ["told", "lived"] : ["told"]);
  }
  function placesOn(ln, m) {
    var k = m.dataset, out = [];
    if (ln === "lived") {
      gaps("lived").forEach(function (g) {
        var d = g.dataset;
        out.push({ g: g, x: +g.getAttribute("cx"), line: "lived", text: d.t, home: d.prev === k.key || d.next === k.key });
      });
    } else if (k.kind === "event") {
      line("told").filter(function (x) { return x.dataset.kind === "event"; }).forEach(function (x) {
        out.push({ x: +x.dataset.x, line: "told", ev: x.dataset.id, text: "in the place of " + title(x), home: x.dataset.id === k.id });
      });
    } else {
      gaps("told").forEach(function (g) {
        var d = g.dataset, dk = k.dk || "scene", spec = dk === "scene" ? d.s : d.c;
        if (!spec) return;
        out.push({ g: g, x: +g.getAttribute("cx"), line: "told", spec: spec, text: d.t, home: d.prev === k.id || d.next === k.id });
      });
    }
    return out;
  }
  function pickUp(m, how, ev) {
    if (hold || !moves || m.dataset.can !== "true") return false;
    var lines = allowed(m), ln = m.dataset.line;
    hold = { m: m, how: how, line: ln, lines: lines, places: placesOn(ln, m), cur: -1, name: title(m) };
    if (!hold.places.length) { hold = null; say("There is nowhere to put this one on that line."); return false; }
    win.__arrHeld = true;
    var r = m.getBoundingClientRect(), g = el("div", "held bheld");
    g.setAttribute("aria-hidden", "true");
    g.appendChild(el("b", "", hold.name));
    g.appendChild(el("span", "", m.dataset.kind === "event" ? "Event" : "Scene"));
    doc.body.appendChild(g);
    hold.ghost = g; hold.dx = 14; hold.dy = 10;
    g.style.left = r.left + "px"; g.style.top = (r.top - 10) + "px";
    m.classList.add("is-held");
    wrap.classList.add("is-holding");
    if (ev) { hold.x = ev.clientX; hold.y = ev.clientY; }
    if (how === "key") {
      var i = hold.places.findIndex(function (p) { return p.home; });
      toPlace(i < 0 ? 0 : i, true);
      say("Picked up " + hold.name + ". Left and right move it along the " + ln + " line" + (lines.length > 1 ? ", up and down change line" : "") + ". Space puts it down, Escape puts it back.");
    } else say("Holding " + hold.name + ". Put it down on the line. Escape puts it back.");
    return true;
  }
  function lineAt(ln, p) {
    var s = scale(), v = hold.land;
    if (v) v.remove();
    hold.land = null;
    if (!p) return;
    v = el("div", "vland"); v.setAttribute("aria-hidden", "true");
    v.style.left = p.x * s + "px"; v.style.top = ((ln === "lived" ? LY : TY) * s - 34) + "px"; v.style.height = "68px";
    v.appendChild(el("span", "bland", p.home ? "where it was" : p.text));
    wrap.appendChild(v);
    hold.land = v;
  }
  function toPlace(i, quiet) {
    var p = hold.places[i];
    hold.cur = i;
    lineAt(hold.line, p);
    if (p && !quiet) say((p.home ? "Back where it started: " : "Landing ") + p.text + ".");
    if (hold.how === "key" && p) {
      var s = scale(), y = (hold.line === "lived" ? LY : TY) * s, r = svg.getBoundingClientRect();
      var left = r.left + p.x * s - 60;
      if (left < 0 || left > win.innerWidth - 80) wrap.scrollLeft += left - win.innerWidth / 2;
      r = svg.getBoundingClientRect();
      hold.ghost.style.left = Math.max(8, r.left + p.x * s - 50) + "px";
      hold.ghost.style.top = (r.top + y - 70) + "px";
    }
  }
  function nearest(px, py) {
    var r = svg.getBoundingClientRect(), s = scale(), ly = r.top + LY * s, ty = r.top + TY * s;
    var want = Math.abs(py - ly) < Math.abs(py - ty) ? "lived" : "told";
    if (hold.lines.indexOf(want) < 0) want = hold.lines[0];
    if (want !== hold.line) { hold.line = want; hold.places = placesOn(want, hold.m); hold.cur = -1; }
    var best = -1, bd = 1e9, x = (px - r.left) / s;
    hold.places.forEach(function (p, i) { var d = Math.abs(p.x - x); if (d < bd) { bd = d; best = i; } });
    return best;
  }
  // Near an edge, the line scrolls under a held mark.
  var scrolling = 0;
  function edge() {
    if (!hold || hold.how !== "pointer") { scrolling = 0; return; }
    var r = wrap.getBoundingClientRect(), d = hold.x < r.left + 56 ? -16 : hold.x > r.right - 56 ? 16 : 0;
    if (d) { wrap.scrollLeft += d; over(hold.x, hold.y); }
    scrolling = win.requestAnimationFrame(edge);
  }
  function over(px, py) {
    if (!hold) return;
    hold.ghost.style.left = (px - hold.dx) + "px"; hold.ghost.style.top = (py - hold.dy) + "px";
    var i = nearest(px, py);
    if (i !== hold.cur) toPlace(i, true);
  }
  function end() {
    var h = hold;
    if (!h) return;
    if (h.land) h.land.remove();
    h.ghost.remove();
    h.m.classList.remove("is-held");
    wrap.classList.remove("is-holding");
    doc.removeEventListener("pointermove", onMove); doc.removeEventListener("pointerup", onUp); doc.removeEventListener("pointercancel", onCancel);
    doc.removeEventListener("touchmove", stop);
    if (scrolling) win.cancelAnimationFrame(scrolling);
    scrolling = 0; hold = null; win.__arrHeld = false; lastDrag = Date.now();
  }
  function cancel(msg) { var m = hold && hold.m; end(); if (m) m.focus(); say(msg || "Put back where it was."); }
  function api(method, path, data) {
    return win.fetch(path, { method: method, credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json" }, body: JSON.stringify(data) }).then(function (r) {
      return r.text().then(function (t) { var j = null; try { j = t ? JSON.parse(t) : null; } catch (e) { /* not JSON */ } return { ok: r.ok, status: r.status, err: (j && j.error) || {} }; });
    });
  }
  // An event takes another's place (timeline.order.set).
  function order(id, to) {
    var f = new win.URLSearchParams({ _csrf: csrf, event: id, to: to });
    return win.fetch("/ui/projects/" + project + "/timeline/order", { method: "POST", credentials: "same-origin", headers: { "X-Scriobh-Fetch": "1" }, body: f }).then(function (r) {
      return r.ok ? true : r.text().then(function (t) { var j = null; try { j = JSON.parse(t); } catch (e) { /* not JSON */ } return { ok: false, err: (j && j.error) || {} }; });
    });
  }
  function put() {
    var h = hold, p = h && h.places[h.cur];
    if (!p || p.home) { cancel("Put back where it was. Nothing moved."); return; }
    var m = h.m, k = m.dataset, name = h.name, key = k.key, ln = h.line, rev = parseInt(k.rev, 10), id = k.id;
    end();
    var job;
    if (ln === "lived") {
      var path = k.kind === "event" ? "/api/v1/timeline/events/" + id : "/api/v1/docs/" + id;
      job = api("PATCH", path, { base_revision: rev, story_date: p.g.dataset.d, story_date_end: "" }).then(function (r) {
        return r.ok ? "Put down. " + name + " is now on " + p.text + (p.g.dataset.tie ? " They are shown in title order." : ".") : r;
      });
    } else if (k.kind === "event") {
      job = order(id, p.ev).then(function (r) { return r === true ? "Put down. " + name + " is now told " + p.text + "." : r; });
    } else {
      var s = p.spec.split("|");
      job = api("POST", "/api/v1/docs/" + id + "/move", { parent_id: s[0], after: s[1] }).then(function (r) { return r.ok ? "Put down. Moved " + name + " " + p.text + "." : r; });
    }
    queue = queue.then(function () { return job; }).then(function (r) {
      if (typeof r === "string") { say(r); return refresh(key, ln); }
      fail((r.err && r.err.message) || "Could not move that. Nothing was changed.");
      return refresh(key, ln);
    }, function () { fail("Could not reach the server. Nothing was changed."); });
  }

  // ---- by pointer
  function onMove(e) { if (hold) { hold.x = e.clientX; hold.y = e.clientY; over(e.clientX, e.clientY); } }
  function onUp() { if (hold) put(); }
  function onCancel() { if (hold) cancel(); }
  function stop(e) { if (hold) e.preventDefault(); }
  function drop() { win.clearTimeout(pending && pending.t); doc.removeEventListener("pointermove", trial); doc.removeEventListener("pointerup", drop); doc.removeEventListener("pointercancel", drop); pending = null; }
  function trial(e) {
    if (!pending || (Math.abs(e.clientX - pending.x) < 6 && Math.abs(e.clientY - pending.y) < 6)) return;
    if (pending.touch && !pending.ready) { drop(); return; }
    var m = pending.m, ev = { clientX: e.clientX, clientY: e.clientY };
    drop();
    if (pickUp(m, "pointer", ev)) {
      doc.addEventListener("pointermove", onMove); doc.addEventListener("pointerup", onUp); doc.addEventListener("pointercancel", onCancel);
      doc.addEventListener("touchmove", stop, { passive: false });
      over(ev.clientX, ev.clientY);
      scrolling = win.requestAnimationFrame(edge);
    }
  }
  // On the section: a redraw replaces the drawing.
  root.addEventListener("pointerdown", function (e) {
    var m = e.target.closest && e.target.closest("a.bm");
    if (!m || !svg.contains(m) || hold || !moves || (e.pointerType === "mouse" && e.button !== 0)) return;
    var touch = e.pointerType !== "mouse";
    pending = { m: m, x: e.clientX, y: e.clientY, touch: touch, ready: !touch };
    if (touch) pending.t = win.setTimeout(function () { if (pending) pending.ready = true; }, 350);
    doc.addEventListener("pointermove", trial); doc.addEventListener("pointerup", drop); doc.addEventListener("pointercancel", drop);
  });
  root.addEventListener("dragstart", function (e) { if (e.target.closest && e.target.closest("a.bm")) e.preventDefault(); });

  // ---- by keyboard
  doc.addEventListener("keydown", function (e) {
    var k = e.key;
    if (hold) {
      if (hold.how === "pointer") { if (k === "Escape") { e.preventDefault(); e.stopImmediatePropagation(); cancel(); } return; }
      var n = hold.places.length, i = hold.cur, j = i;
      if (k === "ArrowLeft") j = Math.max(0, i - 1);
      else if (k === "ArrowRight") j = Math.min(n - 1, i + 1);
      else if (k === "Home") j = 0;
      else if (k === "End") j = n - 1;
      else if (k === "ArrowUp" || k === "ArrowDown") {
        var want = k === "ArrowUp" ? "lived" : "told";
        e.preventDefault(); e.stopImmediatePropagation();
        if (want === hold.line) return;
        if (hold.lines.indexOf(want) < 0) { say(want === "lived" ? "This one has its day from its event, so it stays off the lived line." : "It cannot go on the told line."); return; }
        var x = hold.places[i].x;
        hold.line = want; hold.places = placesOn(want, hold.m);
        var b = 0; hold.places.forEach(function (p, q) { if (Math.abs(p.x - x) < Math.abs(hold.places[b].x - x)) b = q; });
        toPlace(b, false);
        return;
      }
      else if (k === " " || k === "Enter") { e.preventDefault(); e.stopImmediatePropagation(); put(); return; }
      else if (k === "Escape") { e.preventDefault(); e.stopImmediatePropagation(); cancel(); return; }
      else if (k === "Tab") { cancel(); return; }
      else return;
      e.preventDefault(); e.stopImmediatePropagation();
      if (j !== i) toPlace(j, false); else say(k === "ArrowLeft" || k === "Home" ? "Already at the start." : "Already at the end.");
      return;
    }
    var m = e.target.closest && e.target.closest("a.bm");
    if (!m || !svg.contains(m) || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    if (k === " ") { e.preventDefault(); if (!moves) say(svg.dataset.why || "Moving is off."); else pickUp(m, "key", null); }
    else if (k === "ArrowLeft" || k === "ArrowRight" || k === "Home" || k === "End") {
      var ms = line(m.dataset.line), at = ms.indexOf(m), to = ms[k === "Home" ? 0 : k === "End" ? ms.length - 1 : at + (k === "ArrowLeft" ? -1 : 1)];
      e.preventDefault();
      if (to && to !== m) { rove(m.dataset.line, to); to.focus(); }
    }
  }, true);
  root.addEventListener("focusin", function (e) { var m = e.target.closest && e.target.closest("a.bm"); if (m && svg.contains(m) && !hold) rove(m.dataset.line, m); });

  // A change made elsewhere redraws once quiet (nothing held or open), a burst as one redraw.
  var stale = false, later = 0;
  function quiet() { return !hold && !pop && !$("dialog[open]"); }
  function settle() {
    win.clearTimeout(later);
    later = win.setTimeout(function () { if (!stale) return; if (quiet()) { var f = doc.activeElement, k = f && f.closest && f.closest("a.bm"); stale = false; refresh(k && k.dataset.key, k && k.dataset.line); } else settle(); }, 400);
  }
  doc.addEventListener("scriobh:event", function (e) {
    var t = (e.detail && e.detail.type) || "";
    if (e.detail && e.detail.by_you) return;
    if (t.indexOf("doc.") === 0 || t.indexOf("timeline.") === 0 || t === "reset") { stale = true; settle(); }
  });
})();
