/* Scríobh Edit mode, the left side (Instrument I6 part A, F-1369). Fetched by js/mode.js only when the book is in Edit. From 1280 px, when the page
   leaves room, the rail is held open as one column of at most 396 px (css/edit.css): the binder over the chapter's cast, which is the Characters & places
   panel (js/lookup.js, one view that moves between hosts) asked for its scene view. Where the page leaves less than 264 px, or the window is narrower,
   the rail and the drawer are the sheets they always were, with the binder's rows in the rail and the cast as the Characters & places word. The page column never moves: the column is fixed at the left. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, W = S && S.write, H = win.htmx, wr = doc.getElementById("write"), rail = doc.getElementById("rail");
  if (!W || !wr || !rail || !wr.dataset.edit) return;
  var body = doc.body, MIN = 264, MAX = 396, GAP = 16, M = {}, host = null, wide = false, tm = 0, tk = 0, ix = 0, wait = 0, labels = {};
  try { M = JSON.parse(wr.dataset.editMsg || "{}"); } catch (e) { M = {}; }
  var bar = doc.createElement("button");
  bar.type = "button"; bar.className = "edit-back"; bar.hidden = true;
  bar.addEventListener("click", function () { if (wide && host && !host.contains($("#lk-main"))) mount(); else ask(); });
  rail.append(bar);
  var base = "/ui/projects/" + W.cfg.project + "/lookup";
  function $(s, r) { return (r || doc).querySelector(s); }
  function $$(s, r) { return Array.prototype.slice.call((r || doc).querySelectorAll(s)); }

  // ---- the room: the column's width is what the page leaves, at most 396 px ----
  function left() {
    var v = W.editor && W.editor.view, e = v && v.dom.isConnected ? v.dom : $(".doc-title");
    return e ? Math.min(MAX, Math.floor(e.getBoundingClientRect().left - GAP)) : 0;
  }
  function apply() {
    var w = body.classList.contains("mode-edit") && win.innerWidth >= 1280 ? left() : 0, on = w >= MIN;
    if (on) body.style.setProperty("--edit-left", w + "px");
    if (on !== wide) {
      wide = on;
      body.classList.toggle("edit-wide", on);
      if (on) { rail.classList.add("rail-on"); mount(); } else { rail.classList.remove("rail-on"); if (!body.classList.contains("mode-edit")) body.style.removeProperty("--edit-left"); }
    }
    if (!inEdit() && $("#cast-body")) { bar.hidden = true; ask(); }
    hook();
  }
  // The rail is held open while the column is on: Esc and a click away give the keyboard back to the text, and the rows stay.
  new win.MutationObserver(function () { if (wide && !rail.classList.contains("rail-on")) rail.classList.add("rail-on"); }).observe(rail, { attributes: true, attributeFilter: ["class"] });
  new win.MutationObserver(apply).observe(body, { attributes: true, attributeFilter: ["class"] });
  win.addEventListener("resize", apply);
  win.addEventListener("load", apply);
  doc.addEventListener("scriobh:mode", apply);

  // ---- the binder: each row's status in words, kept as the status changes ----
  function words() {
    $$("#in-status option").forEach(function (o) { labels[o.value] = o.textContent; });
    $$(".tree-row[data-status]", rail).forEach(function (r) { var c = $(".tree-count[data-st]", r), s = r.dataset.status; if (c && s && !labels[s]) labels[s] = c.dataset.st; });
  }
  function status() {
    words();
    $$(".tree-row[data-status]", rail).forEach(function (r) {
      var c = $(".tree-count:not(.tree-goal)", r), t = labels[r.dataset.status] || "";
      if (c && c.dataset.st !== t) c.dataset.st = t;
    });
  }
  var tree = $(".tree-slot", rail) || rail;
  new win.MutationObserver(status).observe(tree, { childList: true, subtree: true, attributes: true, attributeFilter: ["data-status"] });
  status();

  // ---- the cast ----
  function say(k, d) { return M[k] || d; }
  function mount() {
    if (!host) {
      host = doc.createElement("section"); host.id = "edit-cast"; host.tabIndex = -1; host.className = "edit-cast"; host.setAttribute("aria-label", say("cast", "In this chapter"));
      rail.append(host);
    }
    if (!S.lookupWant) { if (win.navigator.onLine === false) owed = true; else S.lookupWant = { scene: 1 }; } // the scene is asked for again when the window is back online
    var go = function () { if (S.lookup) { S.lookup.show(host, "canon"); win.setTimeout(place, 600); } else host.textContent = say("fail", "The cast could not be loaded."); };
    if (S.lookup) go(); else S.loadScript(wr.dataset.canonSrc).then(go, function () { host.textContent = say("fail", "The cast could not be loaded."); });
  }
  // The head's Change words: When is the drawer's Details, with the story date in hand; the other two are the panel's own pick sheet, and the focus comes back
  // to the word that opened it when the cast has been drawn again.
  var back = "";
  doc.addEventListener("click", function (e) {
    var t = e.target.closest && e.target.closest(".ecast [data-when], .ecast .scene [data-sc=pick]");
    if (!t) return;
    if (t.hasAttribute("data-when")) { if (S.inspector) S.inspector.open("details", false); var f = $("#in-sd"); if (f) f.focus({ preventScroll: true }); }
    else { back = t.dataset.field; win.setTimeout(function () { back = ""; }, 5000); }
  });
  // The cast is what the panel's own address answers inside this column: its way back from an entry, its first view, and a refresh.
  function inEdit() { return body.classList.contains("mode-edit"); }
  doc.addEventListener("htmx:configRequest", function (e) {
    var d = e.detail, el = d.elt;
    if (!el || !inEdit() || !/\/lookup$/.test(d.path) || !(el.closest && el.closest("#edit-cast, #ipanel-canon"))) return;
    d.parameters.view = "cast"; d.parameters.doc = W.cfg.id;
  });
  // With the network cut there is nothing to ask: the cast stays as it is, and the question is asked once the window is back online.
  var owed = false;
  win.addEventListener("online", function () { if (owed) { owed = false; ask(); } });
  function ask() {
    var m = $("#lk-main");
    if (win.navigator.onLine === false) { owed = true; return; }
    if (m && H) H.ajax("GET", base, { target: m, source: m.parentNode, swap: "innerHTML", headers: { "X-Scriobh-Fetch": "1" } }).catch(function () {});
  }
  // The way back: one button, before the view wherever it is (the column, or the drawer's word), and in the column when the view has gone to the drawer.
  function place() {
    var m = $("#lk-main");
    if (!bar) return;
    if (wide && host && !host.contains(m)) { bar.textContent = say("here", "Show the cast here"); bar.hidden = false; host.replaceChildren(bar); return; }
    if (m && inEdit() && !$("#cast-body", m)) { bar.textContent = say("back", "Back to the cast"); bar.hidden = false; m.parentNode.insertBefore(bar, m); }
    else { bar.hidden = true; if (bar.parentNode !== rail) rail.append(bar); }
  }
  doc.addEventListener("htmx:afterSwap", function (e) {
    if (e.target.id !== "lk-main") return;
    place();
    ticks();
    if (back && (!doc.activeElement || doc.activeElement === body)) { var b = $('.ecast .scene [data-field="' + back + '"]'); if (b) { b.focus({ preventScroll: true }); back = ""; } }
    // The names are still being found: ask again in a moment, a few times.
    win.clearTimeout(ix);
    if ($("#cast-body[data-indexing]") && wait++ < 6) ix = win.setTimeout(ask, 3000); else if (!$("#cast-body[data-indexing]")) wait = 0;
  });
  // Where each name is: a tick on a line as long as the chapter, from the text as it is now.
  function esc(s) { return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); }
  function ticks() {
    var v = W.editor && W.editor.view;
    if (!v) return;
    var t = v.state.doc.textBetween(0, v.state.doc.content.size, "\n"), n = t.length || 1;
    $$(".ce[data-names]").forEach(function (c) {
      var m = $(".map", c), names = c.dataset.names.split("|").filter(Boolean), re, x, i = 0;
      if (!m || !names.length) return;
      m.replaceChildren();
      re = new RegExp("(^|[^\\p{L}\\p{N}])(" + names.map(esc).join("|") + ")(?![\\p{L}\\p{N}])", "gu");
      while ((x = re.exec(t)) && i++ < 60) { var k = doc.createElement("i"); k.style.left = ((x.index + x[1].length) / n * 100).toFixed(1) + "%"; m.append(k); }
    });
  }
  // What was written since: the cast asks again when the writing has been still for a while, and never while an entry is open in it.
  doc.addEventListener("scriobh:saved", function () {
    if (!inEdit()) return;
    win.clearTimeout(tm);
    tm = win.setTimeout(function () { var c = $("#cast-body"); if (c && !c.contains(doc.activeElement)) ask(); }, 4000);
    win.clearTimeout(tk);
    tk = win.setTimeout(ticks, 1500);
  });
  doc.addEventListener("scriobh:scene", function () { if (inEdit() && $("#cast-body")) ask(); });

  // The drawer's Characters & places word is this column while it is on: the tab, the opener, the Cast button and Alt+Shift+C are caught on the way
  // down, before the drawer's own listeners, and take the view to the column (the drawer would move it out from under it).
  function toColumn(e, how) {
    if (!wide) return;
    e.preventDefault(); e.stopImmediatePropagation();
    S.lookupWant = { sel: how && S.inspector ? (S.inspector.selected() || "").slice(0, 200) : "", isNew: false };
    if (!S.lookupWant.sel) S.lookupWant = { scene: 1 };
    mount();
    if (host) host.focus({ preventScroll: true });
  }
  win.addEventListener("click", function (e) {
    var t = e.target.closest && e.target.closest("#itab-canon, .insp-open");
    if (!t || !wide) return;
    var name = t.dataset.panel || (t.id === "itab-canon" ? "canon" : "");
    if (!name) { try { name = win.localStorage.getItem("scriobh:insp-tab") || "canon"; } catch (x) { name = "canon"; } }
    if (/^(canon|scene|compendium)$/.test(name) && !(t.classList.contains("insp-open") && !t.dataset.panel && $("#inspector.is-open"))) toColumn(e, 0);
  }, true);
  win.addEventListener("keydown", function (e) {
    if (wide && e.code === "KeyC" && e.altKey && e.shiftKey && !e.ctrlKey && !e.metaKey && !e.isComposing && e.keyCode !== 229) { if (!e.repeat) toColumn(e, 1); else e.preventDefault(); }
  }, true);
  // The drawer's Characters & places word is this column while it is on.
  var hooked = false, tries = 0;
  function hook() {
    if (hooked) return;
    if (!S.inspector) { if (tries++ < 40) win.setTimeout(hook, 500); return; } // the drawer's script comes after the page does
    hooked = true;
    var open = S.inspector.open;
    S.inspector.open = function (name, focus) {
      if (wide && /^(canon|scene|compendium)$/.test(name)) {
        if (name === "scene" && !S.lookupWant) S.lookupWant = { scene: 1 };
        mount();
        if (focus && host) host.focus({ preventScroll: true });
        return;
      }
      return open.apply(this, arguments);
    };
  }
  apply();
  S.edit = { ready: true, get wide() { return wide; }, get hooked() { return hooked; }, apply: apply };
})();
