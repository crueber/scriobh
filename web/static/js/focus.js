/* Scríobh writing view: focus mode (UX-FIXES batch B, card 2). Only the text and the formatting bar: the header keeps "Saved" and
   Leave focus, and the tree, the sidebar, the status bar and a phone's bottom bar are hidden (write.css). The class is drawn before the
   first paint from the scriobh_focus cookie, which lasts the session, so a chapter opened from it stays in it; a reload starts out of it.
   The caret or the Source view's place stays on the screen, and the text keeps the keyboard. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, W = S && S.write;
  var body = doc.body, on = body.classList.contains("focus-mode"), ed = W && W.editor;
  if (!W || !ed) return;
  function srcView() { return doc.querySelector(".scriobh-source:not([hidden])"); }
  // Where the text is on the screen: the caret's line in the rich view, the Source box's top in the other.
  function where() {
    var src = srcView();
    if (src) return src.getBoundingClientRect().top;
    var v = ed.view;
    return v.coordsAtPos(v.state.selection.head).top;
  }
  function setOn(v) {
    if (v === on) return;
    var was = where();
    on = v;
    if (v && S.edges) S.edges.hide(); // the bar that arrived with the chapter goes: this mode has its own way to bring it in
    body.classList.toggle("focus-mode", v);
    doc.cookie = v ? "scriobh_focus=1; path=/; samesite=lax" : "scriobh_focus=; path=/; max-age=0; samesite=lax";
    win.scrollBy(0, where() - was); // the header is gone or back: the text stays where it was on the screen
    var src = srcView();
    if (src) src.focus({ preventScroll: true }); else ed.view.focus();
  }
  var open = doc.getElementById("focus-open"), leave = doc.getElementById("focus-leave");
  if (open) { open.hidden = false; open.addEventListener("click", function () { setOn(true); }); }
  if (leave) leave.addEventListener("click", function () { setOn(false); });
  // The account menu's item: the phone's way in. It closes its menu.
  var more = doc.getElementById("focus-more");
  if (more) { more.hidden = false; more.addEventListener("click", function () { var p = more.closest("[popover]"); if (p && p.matches(":popover-open")) p.hidePopover(); setOn(true); }); }
  // Alt+Shift+F turns it on and off; the capture phase takes it before the editor does.
  var chords = (S.chords = S.chords || { clash: [] }), who = "focus mode: js/focus.js";
  if (chords.KeyF && chords.KeyF !== who) chords.clash.push("KeyF: " + chords.KeyF + " and " + who);
  chords.KeyF = who;
  doc.addEventListener("keydown", function (e) {
    if (e.code !== "KeyF" || !e.altKey || !e.shiftKey || e.ctrlKey || e.metaKey || e.isComposing || e.keyCode === 229) return;
    e.preventDefault(); e.stopPropagation();
    if (!e.repeat) setOn(!on);
  }, true);
  // Escape leaves it when no dialog or menu is open; the editor prevents every Escape, so this looks at what is open.
  doc.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && on && !doc.querySelector("dialog[open], :popover-open")) setOn(false);
  });
  // A reload starts out of focus mode (the cookie is for going to another chapter).
  var nav = win.performance && win.performance.getEntriesByType ? win.performance.getEntriesByType("navigation")[0] : null;
  if (on && nav && nav.type === "reload") setOn(false);
  S.focus = { toggle: function () { setOn(!on); }, get on() { return on; } };
})();
