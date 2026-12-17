/* Scríobh cards: choosing several at once (F-1366).
   Loaded on /p/{slug}/cards for people who can edit, after js/boards.js. A box at the foot of each card (or Shift+Space on a
   card) chooses it; a bar at the top edge then offers Set status, Move to part, Add a label and Clear. Nothing new is written:
   each chosen card gets the same doc.update or doc.move call a single card would, one at a time through the page's queue, on the
   revision the page last drew it at (once more on a conflict), and one redraw at the end. Esc clears the choice. */
(function () {
  "use strict";
  var doc = document, win = window, B = win.scriobhBoards;
  if (!B || B.root.dataset.view !== "cards") return;
  var root = B.root, body = B.body, el = B.el, title = B.title;
  var $ = function (s, r) { return (r || doc).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || doc).querySelectorAll(s)); };
  var chosen = {}, on = false, bar, menus = {}, count, acts, note, toggle, last = null;
  var ids = function () { return Object.keys(chosen).filter(function (id) { return B.byId(id); }); };
  var plural = function (n, w) { return n + " " + w + (n === 1 ? "" : "s"); };

  // ---- the choice ------------------------------------------------------------------------------------------------
  function paint() {
    var n = ids().length;
    $$(".ccard", body).forEach(function (c) {
      var is = !!chosen[c.dataset.id], p = $(".pick", c);
      c.classList.toggle("is-chosen", is);
      if (p) { p.setAttribute("aria-checked", is ? "true" : "false"); p.setAttribute("aria-label", "Choose " + title(c)); }
    });
    root.classList.toggle("is-choosing", on);
    bar.hidden = !on;
    toggle.setAttribute("aria-pressed", on ? "true" : "false");
    count.textContent = n ? plural(n, "card") + " chosen" : "Nothing chosen yet";
    note.textContent = n ? "" : "Use the box at the foot of a card, or Shift+Space on one.";
    $$("button", acts).forEach(function (b) { if (!b.dataset.free) b.disabled = !n; });
  }
  function pick(c, v, loud) {
    var id = c.dataset.id, was = !!chosen[id];
    if (v === undefined) v = !was;
    if (v) { chosen[id] = true; on = true; last = id; } else delete chosen[id];
    paint();
    if (loud !== false) B.say(title(c) + (v ? " chosen. " : " not chosen. ") + plural(ids().length, "card") + " chosen.");
  }
  function clear(say) {
    chosen = {}; closeMenus(); on = false; paint();
    if (say !== false) B.say("Choice cleared.");
  }
  function decorate() {
    $$(".ccard", body).forEach(function (c) {
      var p = el("button", "pick"); p.type = "button"; p.tabIndex = -1; p.setAttribute("role", "checkbox");
      c.appendChild(p);
    });
    Object.keys(chosen).forEach(function (id) { if (!B.byId(id)) delete chosen[id]; });
    paint();
  }

  // ---- what the chosen cards can do -----------------------------------------------------------------------------------
  function kindsOf() { var k = {}; ids().forEach(function (id) { var d = B.byId(id).dataset.kind; k[d === "scene" ? "scene" : d === "part" ? "part" : "other"] = true; }); return k; }
  // Where the chosen cards may be moved: parts (and the top level) for chapters and notes, chapters for scenes; none for a mix or a part.
  function targets() {
    var k = kindsOf(), all = [];
    try { all = JSON.parse(root.dataset.targets || "[]"); } catch (e) { /* none */ }
    if (k.part) return { ok: false, why: "A part stays at the top level." };
    if (k.scene && k.other) return { ok: false, why: "Scenes and chapters move to different places. Choose one kind." };
    var want = k.scene ? "chapter" : "part", skip = {}, list = [];
    ids().forEach(function (id) { skip[id] = true; });
    all.forEach(function (t) { if (t.kind === want && !skip[t.id]) list.push(t); });
    return { ok: true, list: list, top: !k.scene };
  }

  // ---- the bar and its menus ---------------------------------------------------------------------------------------------
  function closeMenus(except) { Object.keys(menus).forEach(function (k) { if (menus[k] !== except) { menus[k].hidden = true; menus[k].btn.setAttribute("aria-expanded", "false"); } }); }
  function menu(key, label) {
    var w = el("span", "sbtn"), b = el("button", "btn small", label + " ▾"), m = el("div", "smenu");
    b.type = "button"; b.dataset.menu = key; b.setAttribute("aria-haspopup", "true"); b.setAttribute("aria-expanded", "false"); b.setAttribute("aria-controls", "sm-" + key);
    m.id = "sm-" + key; m.hidden = true; m.btn = b; m.setAttribute("role", "group"); m.setAttribute("aria-label", label);
    m.appendChild(el("span", "caps", label));
    b.addEventListener("click", function (e) {
      e.stopPropagation();
      var open = m.hidden;
      closeMenus();
      if (!open) return;
      fill(key, m);
      m.hidden = false; b.setAttribute("aria-expanded", "true");
      var f = $("button, input, select", m); if (f) f.focus();
    });
    m.addEventListener("click", function (e) { e.stopPropagation(); });
    m.addEventListener("keydown", function (e) { if (e.key === "Escape") { e.stopPropagation(); e.preventDefault(); closeMenus(); b.focus(); } });
    w.appendChild(b); w.appendChild(m); menus[key] = m;
    return w;
  }
  function fill(key, m) {
    $$("button, form, .f, p", m).forEach(function (x) { x.remove(); });
    if (key === "status") {
      B.STATUS.forEach(function (s) {
        var b = el("button", "btn small", s[1]); b.type = "button";
        b.addEventListener("click", function () { closeMenus(); run("status", s[0], s[1]); });
        m.appendChild(b);
      });
    } else if (key === "part") {
      var t = targets();
      if (!t.ok) { m.appendChild(el("p", "f", t.why)); return; }
      if (t.top) { var top = el("button", "btn small", "The top level, outside the parts"); top.type = "button"; top.addEventListener("click", function () { closeMenus(); run("part", "", "the top level"); }); m.appendChild(top); }
      t.list.forEach(function (x) { var b = el("button", "btn small", x.label); b.type = "button"; b.addEventListener("click", function () { closeMenus(); run("part", x.id, x.label); }); m.appendChild(b); });
      if (!t.list.length && !t.top) m.appendChild(el("p", "f", "There is no chapter to move them into."));
    } else {
      var f = el("form"), lab = el("label", "f", "Label (40 characters at most; empty takes it off)"), i = el("input"), dl = el("datalist"), row = el("div", "row"), go = el("button", "btn solid small", "Add the label");
      i.type = "text"; i.maxLength = 40; i.id = "sm-label-in"; i.setAttribute("list", "sm-labels"); i.autocomplete = "off"; lab.htmlFor = i.id; dl.id = "sm-labels";
      var seen = [];
      try { seen = JSON.parse(root.dataset.labels || "[]"); } catch (e) { /* none */ }
      seen.forEach(function (s) { var o = el("option"); o.value = s; dl.appendChild(o); });
      go.type = "submit"; row.appendChild(go);
      f.appendChild(lab); f.appendChild(i); f.appendChild(dl); f.appendChild(row);
      f.addEventListener("submit", function (e) { e.preventDefault(); var v = i.value.replace(/\s+/g, " ").trim(); closeMenus(); run("label", v, v || "no label"); });
      m.appendChild(f);
    }
  }

  // One call per chosen card, in the order of the page, through the page's queue; a refused card does not stop the others.
  function run(kind, value, name) {
    var list = ids().map(function (id) { return B.byId(id); }).filter(Boolean), done = 0, bad = [];
    if (!list.length) return;
    B.enqueue(function () {
      var p = Promise.resolve();
      list.forEach(function (c) {
        p = p.then(function () { return one(kind, c, value).then(function (ok) { if (ok === true) done++; else bad.push(title(c) + (ok ? " (" + ok + ")" : "")); }); });
      });
      return p.then(function () { return B.refresh(); }).then(function () {
        var what = kind === "status" ? "Set " + plural(done, "card") + " to " + name : kind === "part" ? "Moved " + plural(done, "card") + " to " + name : plural(done, "card") + (value ? " labelled " + name : " unlabelled");
        B.say(what + (list.length - done ? ". " + plural(list.length - done, "card") + " could not be changed: " + bad.join("; ") + "." : "."));
        if (bad.length) B.fail(plural(bad.length, "card") + " could not be changed: " + bad.join("; ") + ".");
        if (kind === "label") return news();
      });
    });
  }
  function one(kind, c, value) {
    var id = c.dataset.id, rev = parseInt(c.dataset.rev, 10);
    function send(r, again) {
      var path = "/api/v1/docs/" + id, req = kind === "part" ? B.api("POST", path + "/move", { parent_id: value }) : B.api("PATCH", path, kind === "status" ? { status: value, base_revision: r } : { label: value, base_revision: r });
      return req.then(function (x) {
        if (x.ok) return true;
        if (x.status !== 409 || again || kind === "part") return x.err.message || "refused";
        return B.api("GET", path).then(function (g) { var cur = g.ok && g.json && g.json.item; return cur && !cur.trashed ? send(cur.revision, true) : "no longer here"; });
      }, function () { return "could not reach the server"; });
    }
    return send(rev, false);
  }
  // The chips of labels in use are outside the part of the page that is redrawn, so they are read again after a label changes.
  function news() {
    return win.fetch(win.location.href, { credentials: "same-origin" }).then(function (r) { return r.text(); }).then(function (t) {
      var d = new win.DOMParser().parseFromString(t, "text/html"), a = $("#b-chips"), n = d.getElementById("b-chips"), s = d.getElementById("cards");
      if (a && n) a.replaceWith(doc.importNode(n, true));
      if (s) root.dataset.labels = s.dataset.labels || "[]";
    }, function () { /* the chips catch up on the next load */ });
  }

  // ---- building the bar ----------------------------------------------------------------------------------------------------
  bar = el("div", "selbar"); bar.hidden = true; bar.setAttribute("role", "region"); bar.setAttribute("aria-label", "Chosen cards");
  count = el("span", "n"); note = el("span", "f");
  acts = el("div", "acts");
  var all = el("button", "btn small", "Choose all shown"), none = el("button", "btn small", "Clear");
  all.type = none.type = "button"; all.dataset.free = "1";
  all.addEventListener("click", function () { B.cards().forEach(function (c) { pick(c, true, false); }); B.say(plural(ids().length, "card") + " chosen."); });
  none.addEventListener("click", function () { clear(); toggle.focus(); });
  acts.appendChild(menu("status", "Set status")); acts.appendChild(menu("part", "Move to part")); acts.appendChild(menu("label", "Add a label"));
  acts.appendChild(all); acts.appendChild(none);
  bar.appendChild(count); bar.appendChild(note); bar.appendChild(acts);
  root.insertBefore(bar, root.firstChild);
  toggle = el("button", "btn quiet small", "Choose several"); toggle.type = "button"; toggle.setAttribute("aria-pressed", "false");
  toggle.addEventListener("click", function () { if (on) clear(); else { on = true; paint(); B.say("Choosing. Use the box at the foot of a card."); } });
  var ends = $("#b-ends"); if (ends) ends.insertBefore(toggle, ends.firstChild);

  body.addEventListener("click", function (e) {
    var p = e.target.closest && e.target.closest(".pick");
    if (p) { e.stopPropagation(); pick(p.closest(".ccard")); }
  });
  // The box does not take focus: a card that took it would open its tools, and the boxes below would move under the pointer.
  body.addEventListener("mousedown", function (e) { if (e.target.closest && e.target.closest(".pick")) e.preventDefault(); });
  // Shift+click chooses the run between this card and the last one chosen.
  doc.addEventListener("click", function (e) {
    var c = e.target.closest && e.target.closest(".ccard");
    if (!e.shiftKey || !c || !body.contains(c) || e.target.closest("a, button, input, select, textarea")) { if (!e.target.closest || !e.target.closest(".selbar")) closeMenus(); return; }
    e.preventDefault();
    var v = B.cards(), a = last ? v.indexOf(B.byId(last)) : -1, z = v.indexOf(c);
    if (a < 0 || z < 0) { pick(c, true); return; }
    v.slice(Math.min(a, z), Math.max(a, z) + 1).forEach(function (x) { pick(x, true, false); });
    B.say(plural(ids().length, "card") + " chosen.");
  });
  doc.addEventListener("keydown", function (e) {
    var c = e.target.closest && e.target.closest(".ccard"), inField = e.target.closest && e.target.closest("input, textarea, select, form");
    if (inField || win.__arrHeld) return;
    if (c && body.contains(c) && e.target === c && e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey && e.key === " ") { e.preventDefault(); e.stopImmediatePropagation(); pick(c); return; }
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "a" && ((c && body.contains(c)) || on)) {
      e.preventDefault();
      B.cards().forEach(function (x) { pick(x, true, false); });
      B.say(plural(ids().length, "card") + " chosen.");
      return;
    }
    if (e.key === "Escape" && on && !(e.target.closest && e.target.closest(".smenu"))) { e.preventDefault(); var f = last && B.byId(last); clear(); if (f) f.focus(); }
  }, true);

  doc.addEventListener("scriobh:boards-swapped", decorate);
  decorate();
})();
