/* Scríobh writing view, phone (under 1024 px): the sheet gives the caret back when it closes (Escape, its close button, or a tap on
   the text), and keeps the caret line above it and the keyboard. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, W = S && S.write;
  var box = doc.getElementById("inspector");
  if (!W || !W.editor || !box || !S.inspector) return;
  var view = W.editor.view, sheet = win.matchMedia("(max-width: 1023px)");
  var tapped = false, wasOpen = false, lastKey = false, byKey = false, isOpen = function () { return box.classList.contains("is-open"); };
  // The caret line stays above the sheet (its layout top: it may still be sliding in); nothing to keep once a lock took the page (js/gate.js).
  function keep() {
    var top = doc.querySelector(".topbar");
    if (!sheet.matches || !isOpen() || !top || !box.isConnected || !view.dom.isConnected) return;
    var c = view.coordsAtPos(view.state.selection.head), head = top.getBoundingClientRect().bottom + 8;
    var foot = win.innerHeight - parseFloat(getComputedStyle(box).bottom) - box.offsetHeight - 24;
    if (c.bottom > foot) win.scrollBy(0, c.bottom - foot);
    else if (c.top < head) win.scrollBy(0, c.top - head);
  }
  // Closed by other than a tap: the caret returns, unless focus went somewhere on purpose.
  function back() {
    var ae = doc.activeElement;
    if (!ae || ae === doc.body || box.contains(ae) || ae.classList.contains("insp-open") || ae.id === "save-state") { var y = win.scrollY; view.focus(); win.scrollTo(0, y); } // focus scrolls to the caret; the page stays put
  }
  new win.MutationObserver(function () {
    var open = isOpen();
    if (open === wasOpen) return;
    wasOpen = open;
    // The Comments tab lifts its own words and keeps the page to go back to (js/cwrite.js), so the caret is kept only for the other tabs.
    if (open) { byKey = lastKey; var cp = doc.getElementById("ipanel-comments"); if (cp && !cp.hidden) return; win.requestAnimationFrame(keep); } // a reader has no Comments tab
    else if (tapped) tapped = false;
    else if (sheet.matches && !byKey) back(); // opened by a finger: the caret comes back; opened by a key: inspector.js returns to where it was
  }).observe(box, { attributes: true, attributeFilter: ["class"] });
  if (win.visualViewport) win.visualViewport.addEventListener("resize", keep);
  doc.addEventListener("pointerdown", function () { lastKey = false; }, true);
  doc.addEventListener("keydown", function () { lastKey = true; }, true);
  // A click, not a touch: a finger that scrolls the text does not close it.
  doc.getElementById("editor").addEventListener("click", function () {
    if (sheet.matches && isOpen()) { tapped = true; S.inspector.close(false); }
  });
  // Escape closes it from anywhere, but not over a menu or a dialog.
  doc.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && !e.defaultPrevented && sheet.matches && isOpen() && !doc.querySelector(":popover-open, dialog[open]")) S.inspector.close(false);
  });
}());
