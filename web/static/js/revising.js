/* Scríobh writing view: the Revising sheet (Instrument I3). One dialog with three words, Other wordings · Put aside · Checks, that
   hold the panels js/altpanel.js, js/stash.js and js/lab.js fill, as they filled the drawer's. It opens from the pill's Revising…,
   the Revise menu, the palette, a wording's margin note and the drawer's own calls for its words (S.inspector.open("alts" | "stash" |
   "lab")). Its styles and the panel's script come when it is first opened, never with the page. It is modal, so anything that
   lands in the text (Show in the text, Add a wording for the selection) closes it first; the toasts and the status line, which
   a modal makes silent, are carried inside it while it is open. It also takes a mark's address (?lab=) from the Lab's screen. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, W = S && S.write, box = doc.getElementById("write"), dlg = doc.getElementById("revising");
  if (!W || !box || !dlg || S.revising) return;
  var PANEL = { alts: ["altpanel", "altsSrc"], stash: ["stash", "stashSrc"], lab: ["lab", "labSrc"] };
  var tabs = [].slice.call(dlg.querySelectorAll('[role="tab"]')), css = null, cur = "", held = [];
  function panel(w) { return doc.getElementById("ipanel-" + w); }
  function show(w) {
    var m = PANEL[w], p = panel(w);
    cur = w;
    tabs.forEach(function (t) { var on = t.dataset.w === w; t.setAttribute("aria-selected", String(on)); t.tabIndex = on ? 0 : -1; });
    tabs.forEach(function (t) { panel(t.dataset.w).hidden = t.dataset.w !== w; });
    try { win.localStorage.setItem("scriobh:rev", w); } catch (e) { /* not kept */ }
    function draw() { S[m[0]].show(p); }
    if (S[m[0]]) return draw();
    S.loadScript(box.dataset[m[1]]).then(draw, function () {
      var b = S.el("button", "btn small", "Try again"); b.type = "button"; b.addEventListener("click", function () { show(w); });
      p.replaceChildren(S.el("p", "", "That could not be loaded. Your text is unchanged."), b);
    });
  }
  function release() { if (dlg.open) return; /* a close event that comes after a quick reopen is the old one */ held.splice(0).reverse().forEach(function (h) { h[1].insertBefore(h[0], h[2]); }); }
  function open(w, focus) {
    if (!w) { try { w = win.localStorage.getItem("scriobh:rev"); } catch (e) { /* none */ } }
    w = PANEL[w] && panel(w) ? w : "alts";
    if (S.alts) S.alts.sync(); // the writer's selection, as the page holds it, for what is done "for the selection"
    css = css || new Promise(function (res) { var l = doc.createElement("link"); l.rel = "stylesheet"; l.href = dlg.dataset.css; l.onload = res; l.onerror = function () { css = null; l.remove(); res(); }; doc.head.appendChild(l); });
    return css.then(function () {
      if (!dlg.open) {
        dlg.showModal();
        ["toasts", "live"].forEach(function (id) { var e = doc.getElementById(id); if (e) { held.push([e, e.parentNode, e.nextSibling]); dlg.appendChild(e); } });
      }
      show(w);
      if (focus !== false) doc.getElementById("rtab-" + w).focus();
    });
  }
  function close() { if (dlg.open) dlg.close(); }
  dlg.addEventListener("close", release);
  dlg.addEventListener("click", function (e) { if (e.target === dlg || e.target.id === "rev-close") close(); });
  dlg.addEventListener("keydown", function (e) {
    var t = e.target.closest && e.target.closest('[role="tab"]'), i = tabs.indexOf(t), n = e.key === "ArrowRight" ? i + 1 : e.key === "ArrowLeft" ? i - 1 : e.key === "Home" ? 0 : e.key === "End" ? tabs.length - 1 : -1;
    if (!t || n < 0) return;
    e.preventDefault(); tabs[(n + tabs.length) % tabs.length].click();
  });
  tabs.forEach(function (t) { t.addEventListener("click", function () { show(t.dataset.w); t.focus(); }); });
  S.revising = {
    open: open, close: close, get current() { return dlg.open ? cur : ""; },
    // A screen of its own (the Lab, the wordings side by side): the text is saved first, then the page changes.
    go: function (href) { return W.flushAll(true).then(function (ok) { if (ok) win.location.assign(href); else if (S.toast) S.toast("Your text is not saved yet. Try again in a moment."); }); }
  };
  var mark = /[?&]lab=(\w+)/.exec(win.location.search);
  if (mark && box.dataset.labSrc) {
    win.history.replaceState(null, "", win.location.pathname + win.location.hash);
    S.loadScript(box.dataset.labSrc).then(function () { S.lab.go(mark[1]); }).catch(function () { if (S.toast) S.toast("That could not be loaded. Your text is unchanged."); });
  }
})();
