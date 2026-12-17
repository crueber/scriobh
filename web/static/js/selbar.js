/* Scríobh writing view: the pill (Instrument I2), grown from the selection bar. Over a finished selection: Bold, Italic, Link,
   Look up, Comment, Grey out, Another wording, Put aside, Revising… and, with the partner on, Ask…; a reader or
   reviewer gets Look up. Each runs its chord's path (S.tools.run, js/inspector.js); Revising… opens the Revising sheet (js/revising.js). It shows when a pointer or a Shift+arrow has finished a selection and hides on a key, a press, a scroll, the
   editor's blur or a collapsed selection. It never takes focus and moves nothing: one adopted sheet places it, not animated. On a
   coarse pointer it is docked: the formatting bar's place, Undo and Redo first, shown while a selection lasts (DESIGN.md "The phone").
   js/alts.js fetches it; its right-click menu calls S.selbar.run. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, W = S && S.write;
  if (!W || !W.editor || S.selbar) return;
  var view = W.editor.view, M = {}, bar = null, sheet = null, arrow = false, box = doc.getElementById("write");
  try { M = JSON.parse(box.dataset.selbarMsgs || "{}"); } catch (e) { M = {}; }
  var dock = win.matchMedia("(pointer: coarse)").matches, edit = !!W.cfg.canEdit;
  var ITEMS = !edit ? ["look"] : dock ? ["undo", "redo", "|bold", "italic", "|alt", "ghost", "stash", "|comment", "look", "revise"] : ["bold", "italic", "link", "|look", "comment", "|ghost", "alt", "stash", "revise"]; // the writing page has no Comments tab for others: a reviewer comments from the review page
  if (edit && box.dataset.ai === "on") ITEMS.push("|ask");
  var CMD = { alt: "alt", ghost: "ghost", stash: "stash" }; // their keys are on the Revise menu's items; the rest on the format bar's buttons
  function eligible() {
    var s = win.getSelection();
    return !!s && !s.isCollapsed && W.editor.mode() === "rich" && view.dom.contains(s.anchorNode) && view.dom.contains(s.focusNode);
  }
  function hide() { if (bar) bar.hidden = true; }
  function keep(e) { e.preventDefault(); } // a press keeps the editor's focus and its selection
  function build() {
    bar = doc.createElement("div");
    bar.id = "selbar"; if (dock) bar.className = "dock"; bar.setAttribute("role", "group"); bar.setAttribute("aria-label", M.group || ""); bar.hidden = true;
    ITEMS.forEach(function (x) {
      var k = x.replace("|", ""), b = doc.createElement("button"), src = doc.querySelector((CMD[k] ? "#revise-menu" : "#fmtbar") + ' [data-cmd="' + (k === "ask" ? "ai" : k) + '"]');
      var keys = src && src.dataset.keys && S.keys ? S.keys.text(src.dataset.keys) : "";
      b.type = "button"; b.tabIndex = -1; b.dataset.k = k;
      b.textContent = k === "bold" ? "B" : k === "italic" ? "I" : M[k] || "";
      if (k === "bold" || k === "italic") b.setAttribute("aria-label", M[k] || "");
      if (!M[k] && src) { b.innerHTML = src.innerHTML; b.setAttribute("aria-label", src.getAttribute("aria-label")); } // Undo and Redo: the bar's own
      b.title = (M[k] || "") + (keys ? " (" + keys + ")" : "");
      if (x[0] === "|") b.className = "sep";
      b.addEventListener("pointerdown", keep); b.addEventListener("mousedown", keep);
      b.addEventListener("click", function () { run(k); });
      bar.append(b);
    });
    doc.body.append(bar);
    sheet = new win.CSSStyleSheet(); doc.adoptedStyleSheets = doc.adoptedStyleSheets.concat([sheet]);
  }
  // Look up and Comment are the chords' paths (Alt+Shift+C, Alt+Shift+M); "add" is the right-click menu's Add to Canon.
  function run(k) {
    var I = S.inspector;
    hide();
    if (k === "revise") { if (S.revising) S.revising.open(); return; }
    if (k === "add") I.canon("new"); else if (k === "look") I.canon(1); else if (k === "comment") I.want("comments");
    else if (S.tools) S.tools.run(k === "ask" ? "ai" : k);
  }
  function place() {
    if (dock) return; // the dock's place is the stylesheet's
    var r = win.getSelection().getRangeAt(0).getBoundingClientRect(), w = bar.offsetWidth, h = bar.offsetHeight;
    var left = Math.max(8, Math.min((r.left + r.right) / 2 - w / 2, win.innerWidth - w - 8)), top = r.top - h - 8;
    if (top < 8) top = r.bottom + 8;
    sheet.replaceSync("#selbar{left:" + Math.round(left) + "px;top:" + Math.round(top) + "px}");
  }
  function finish() {
    if (!eligible()) return hide();
    if (!bar) build();
    var dead = W.locked || W.cfg.readonly === "length"; // a chapter held in another tab, or too long to edit: only Look up and Comment
    [].forEach.call(bar.children, function (b) { b.disabled = dead && b.dataset.k !== "look" && b.dataset.k !== "comment"; });
    bar.hidden = false; // measured and placed before the frame is drawn
    place();
  }
  doc.addEventListener("pointerdown", function (e) { if (!bar || !bar.contains(e.target)) hide(); }, true);
  doc.addEventListener("pointerup", function (e) { if (view.dom.contains(e.target)) win.setTimeout(finish, 0); }, true);
  doc.addEventListener("keydown", function (e) {
    if (e.key === "Escape" || /^Arrow/.test(e.key) || (e.key.length === 1 && !e.ctrlKey && !e.metaKey)) hide(); // a key that types, Escape, an arrow: the selection is about to move (beforeinput covers the rest)
    arrow = e.shiftKey && /^Arrow/.test(e.key);
  }, true);
  doc.addEventListener("keyup", function (e) {
    if (arrow && (e.key === "Shift" || /^Arrow/.test(e.key))) { arrow = false; win.setTimeout(finish, 0); }
  }, true);
  doc.addEventListener("beforeinput", hide, true);
  doc.addEventListener("scroll", function () { if (!dock) hide(); }, true);
  doc.addEventListener("selectionchange", function () { if (dock && eligible()) finish(); else if (bar && !bar.hidden && !eligible()) hide(); });
  view.dom.addEventListener("blur", hide);
  win.addEventListener("resize", function () { if (!dock) hide(); }); // the keyboard coming up resizes a phone's window
  S.selbar = { show: finish, run: run, hide: hide };
})();
