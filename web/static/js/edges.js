/* Scríobh writing page: the edges (Instrument I2; DESIGN.md, "The writing page"). From 1024 px .edges on the body brings the bar and the
   formatting row in (write.css). The server draws it when a chapter opens, so they are in on arrival. The first key that types takes
   them away. A real pointer move (30 px or more, so a resting hand does nothing), the pointer entering the bar's band (at once), Esc,
   Tab and a tap on the dot bring them back, and they stay until the writer types again. Focus mode keeps its own rules: only the top
   edge brings the bar in, and the pointer going below it takes it away. Only opacity changes. Also the rail's keys and the count's menu. */
(function () {
  "use strict";
  var doc = document, win = window, body = doc.body, S = win.scriobh || (win.scriobh = {});
  var wide = win.matchMedia("(min-width: 1024px)");
  var bars = [doc.querySelector(".topbar"), doc.getElementById("fmtbar")].filter(Boolean);
  if (!body.classList.contains("write") || !bars.length) return;
  var by = body.classList.contains("edges") ? "arrival" : "";   // what brought them in: "arrival", "pointer", "key" or "focus"; "" while away
  var last = null, rest = null, inBand = false;   // the pointer's last place; its place when they went away; was it in the bar's band
  function inBars(n) { return !!n && bars.some(function (b) { return b.contains(n); }); }
  function open() { return !!doc.querySelector("dialog[open], :popover-open"); }
  function show(why) { if (!by || why === "key") by = why; body.classList.add("edges"); }
  function hide() { if (!by || inBars(doc.activeElement) || open()) return; away(); }
  function bottom() { var r = bars[bars.length - 1].getBoundingClientRect(); return r.bottom; }
  doc.addEventListener("pointermove", function (e) {
    if (!wide.matches || e.pointerType === "touch") return;
    var p = { x: e.clientX, y: e.clientY }, was = inBand;
    last = p;
    if (body.classList.contains("focus-mode")) { // its own rules: the top edge brings the bar, the page takes it away
      if (e.clientY <= 6) show("pointer");
      else if (by === "pointer" && e.clientY > bottom() + 24) hide();
      return;
    }
    inBand = p.y <= bars[0].getBoundingClientRect().bottom; // the bar's own height
    if (by) return;
    if (inBand && !was) return show("pointer"); // entering the band: at once
    if (!rest) rest = p; // no place known when they went away: this is where the pointer is
    if (Math.hypot(p.x - rest.x, p.y - rest.y) >= 30) show("pointer");
  }, { passive: true });
  doc.addEventListener("focusin", function (e) { if (e.target.id === "save-state") return; if (inBars(e.target)) show("focus"); else if (by === "focus") hide(); }); // the dot's own click decides
  // Esc on the page or in the bars, taken in the capture phase before the editor's own. Whatever is open keeps its Esc: a menu, a
  // dialog, the rail, the sidebar, and these over the text (the partner's proposal too: ai_reject outranks edges).
  var TAKEN = "#selbar:not([hidden]), .is-renaming, #wiki-list:not([hidden]), #wiki-card:not([hidden]), #men-card:not([hidden]), #alt-cyc:not([hidden]), #alt-pop, #alt-menu, #ai-pop";
  function mine(e) {
    var t = e.target, ed = S.write && S.write.editor;
    if (body.classList.contains("focus-mode")) return false; // focus mode's own Esc leaves it
    if (doc.querySelector("#paper.cmp")) return false; // a comparison is on the page: its own Esc (js/compare.js) gives the text back
    return (t === body || inBars(t) || !!(ed && ed.view.dom.contains(t))) && !open() && !doc.querySelector(TAKEN);
  }
  function away() { by = ""; rest = last; body.classList.remove("edges"); }
  doc.addEventListener("keydown", function (e) {
    if (e.key !== "Escape" || e.isComposing || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey || !mine(e)) return;
    e.preventDefault(); e.stopPropagation();
    if (!wide.matches) { if (ps) ps.showPopover(); return; } // a narrow window: the phone's strip
    if (!by) { show("key"); return; }
    var back = inBars(doc.activeElement);
    away();
    if (back && S.write && S.write.editor) S.write.editor.view.focus(); // focus inside would keep them in
  }, true);
  doc.addEventListener("keydown", function (e) {
    if (!by || inBars(e.target) || (e.target.closest && e.target.closest("dialog[open], #inspector"))) return;
    if (!e.ctrlKey && !e.metaKey && !e.altKey && (e.key.length === 1 || e.key === "Enter" || e.key === "Backspace" || e.isComposing || e.keyCode === 229)) away();
  });
  doc.addEventListener("compositionstart", function (e) {
    if (by && !inBars(e.target) && !(e.target.closest && e.target.closest("dialog[open], #inspector"))) away();
  });
  // The rail: Mod+\ opens it in the current row; it or Esc gives the text the keyboard back (the pointer and Tab need no script).
  var rail = doc.getElementById("rail");
  function railOff() { rail.classList.remove("rail-on"); if (S.write && S.write.editor) S.write.editor.view.focus(); }
  if (rail) {
    doc.addEventListener("keydown", function (e) {
      if (!((e.ctrlKey || e.metaKey) && !e.altKey && e.key === "\\") || !wide.matches) return;
      e.preventDefault();
      if (rail.classList.contains("rail-on")) return railOff();
      var r = rail.querySelector(".tree-row.is-current:not([hidden])") || rail.querySelector(".tree-row:not([hidden])");
      rail.classList.add("rail-on");
      if (r) r.focus();
    });
    rail.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && wide.matches && !e.target.closest(".is-renaming") && !open()) { e.preventDefault(); e.stopPropagation(); railOff(); }
    });
    rail.addEventListener("focusout", function (e) { if (!rail.contains(e.relatedTarget)) rail.classList.remove("rail-on"); });
  }
  // The one count's menu, filled as it opens.
  var cm = doc.getElementById("count-menu");
  function words() { var w = doc.getElementById("st-words"); return w && w.textContent.replace(/[^\d,]/g, "") || "0"; }
  if (cm) cm.addEventListener("beforetoggle", function (e) {
    if (e.newState !== "open") return;
    var t = doc.getElementById("tree-total");
    doc.getElementById("count-doc").textContent = words();
    if (t) doc.getElementById("count-book").textContent = t.textContent;
  });
  // The phone's strip (DESIGN.md "The phone"): the dot, or Esc in a narrow window, brings it up; its line is filled as it opens.
  var ps = doc.getElementById("pstrip");
  var acct = doc.getElementById("account");
  if (ps && acct) {
    acct.addEventListener("toggle", function (e) { if (e.newState === "closed" && ps.matches(":popover-open")) ps.hidePopover(); }); // More closed: the strip goes too
    acct.addEventListener("click", function (e) { if (e.target.closest(".insp-open")) acct.hidePopover(); }); // History opens the sheet, uncovered
  }
  if (ps) ps.addEventListener("click", function (e) { var b = e.target.closest(".ps-btn"); if (b && !b.hasAttribute("popovertarget")) ps.hidePopover(); }); // More keeps it: its menu is the strip's child
  if (ps) ps.addEventListener("beforetoggle", function (e) {
    if (e.newState !== "open") return;
    doc.getElementById("ps-words").textContent = words();
    doc.getElementById("ps-saved").textContent = (doc.getElementById("save-word").textContent + " " + doc.getElementById("save-time").textContent).trim();
  });
  // A touch has no pointer to bring the bar: a tap on the dot brings it in or out, and leaves focus mode. A mouse's click on the dot keeps it in.
  var dot = doc.getElementById("save-state");
  if (dot) dot.addEventListener("click", function (e) {
    if (body.classList.contains("focus-mode")) { var l = doc.getElementById("focus-leave"); if (l) l.click(); if (!wide.matches) return; }
    else if (!wide.matches) { if (ps) ps.togglePopover(); return; }
    if (by && e.pointerType !== "mouse") { away(); if (e.detail) dot.blur(); } else show("key"); // a tap's focus would keep the bar in; a mouse on the dot is in the bar's band, which has brought the bar: the click keeps it
  });
  S.edges = { show: show, hide: away, get on() { return !!by; } };
})();
