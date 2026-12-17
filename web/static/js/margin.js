/* Scríobh writing view: the margin (Instrument I2; docs/plans/INSTRUMENT.md, "The margin"). One placer for the notes that belong to a
   line (a name's card, a link's card, the wording cycler), through one adopted sheet. js/alts.js fetches it once the page is up. Beside the
   line when there is room right of the column (64 px off it, 240 to 284 px wide, left of an open drawer); else an overlay under its
   paragraph, or above it, or under the line when the paragraph runs off the screen, always above a phone's bars and keyboard. Never in the flow, so no text moves. A note
   stacks under another note, or the pill, that it would meet. S.margin(node, a, max): `a` is the anchor's rect, `max` the note's
   width when it is not beside the line. The caller unhides the note first, in the same task, so it is never drawn unplaced. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, W = S && S.write;
  if (!W || !W.editor || S.margin) return;
  var sheet = null, rules = {};
  try { sheet = new win.CSSStyleSheet(); doc.adoptedStyleSheets = doc.adoptedStyleSheets.concat([sheet]); } catch (e) { return; }
  function sync() { sheet.replaceSync(Object.keys(rules).map(function (k) { return rules[k]; }).join("\n")); }
  S.margin = function (node, a, max) {
    var dom = W.editor.view.dom, col = dom.getBoundingClientRect(), dr = doc.querySelector("#inspector.is-open"), vv = win.visualViewport, foot = (vv ? vv.offsetTop + vv.height : win.innerHeight) - 8;
    [].forEach.call(doc.querySelectorAll(".fmtbar, .tabbar"), function (b) { var r = b.getBoundingClientRect(); if (r.height && r.bottom >= foot) foot = Math.min(foot, r.top - 8); }); // a bar at the foot of what shows (a phone's, over the keyboard)
    var room = (dr ? dr.getBoundingClientRect().left : win.innerWidth) - col.right - 72, beside = room >= 240, w = Math.round(beside ? Math.min(284, room) : Math.min(col.width, max || 340, win.innerWidth - 16));
    var set = function (l, t) { rules[node.id] = "#" + node.id + "{left:" + Math.round(l) + "px;top:" + Math.round(t) + "px;width:" + w + "px;max-width:none}"; sync(); };
    set(-9999, 0);
    var h = node.offsetHeight, left = beside ? col.right + 64 : Math.max(8, Math.min(col.left, win.innerWidth - w - 8)), top;
    if (beside) top = Math.max(8, Math.min(a.top, foot - h));
    else {
      var b = [].filter.call(dom.children, function (c) { var r = c.getBoundingClientRect(); return r.top <= a.top + 1 && r.bottom >= a.bottom - 1; })[0], p = b ? b.getBoundingClientRect() : a;
      top = p.bottom + 6 + h <= foot ? p.bottom + 6 : p.top - 6 - h >= 60 ? p.top - 6 - h : a.bottom + 6 + h <= foot ? a.bottom + 6 : a.top - 6 - h;
    }
    Object.keys(rules).concat("selbar").forEach(function (id) {
      var o = doc.getElementById(id), r = o && id !== node.id && !o.hidden && o.getBoundingClientRect();
      if (r && r.width && left < r.right && r.left < left + w && top < r.bottom && r.top < top + h) top = r.bottom + 8;
    });
    set(left, top);
  };
  S.margin.clear = function (p) {
    if (!p) rules = {};
    else if (p in rules) delete rules[p];
    else Object.keys(rules).forEach(function (k) { if (k.indexOf(p) === 0) delete rules[k]; });
    sync();
  };
})();
