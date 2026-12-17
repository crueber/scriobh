/* Scríobh: comparisons. Fetched the first time one is wanted.
   S.compare: the conflict comparison (doc.js), a word-level diff of the saved text against yours.
   S.compare.show / S.compare.leave: History's Compare, drawn on the page itself, read only (js/versions.js).
   No library, and no markup built from text (everything goes in as text nodes). */
(function () {
  "use strict";
  var doc = document, win = window;
  var S = (window.scriobh = window.scriobh || {});
  function el(tag, cls, text) { var e = doc.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function diff(a, b, coarse) {
    var p = 0, n = a.length, m = b.length;
    while (p < n && p < m && a[p] === b[p]) p++;
    while (n > p && m > p && a[n - 1] === b[m - 1]) { n--; m--; }
    var A = a.slice(p, n), B = b.slice(p, m), out = [];
    var head = a.slice(0, p).join(""), tail = a.slice(n).join("");
    if (head) out.push([0, head]);
    if (A.length * B.length > 4e6) {
      if (!coarse) {
        var para = function (t) { return t.join("").split(/(\n\s*\n)/); };
        return head ? [[0, head]].concat(diff(para(A), para(B), true), tail ? [[0, tail]] : []) : diff(para(A), para(B), true).concat(tail ? [[0, tail]] : []);
      }
      if (A.length) out.push([-1, A.join("")]);
      if (B.length) out.push([1, B.join("")]);
    } else {
      var w = B.length + 1, t = new Uint16Array((A.length + 1) * w), i, j;
      for (i = A.length - 1; i >= 0; i--) for (j = B.length - 1; j >= 0; j--) t[i * w + j] = A[i] === B[j] ? t[(i + 1) * w + j + 1] + 1 : Math.max(t[(i + 1) * w + j], t[i * w + j + 1]);
      i = 0; j = 0;
      while (i < A.length || j < B.length) {
        if (i < A.length && j < B.length && A[i] === B[j]) { push(out, 0, A[i]); i++; j++; }
        else if (j < B.length && (i === A.length || t[i * w + j + 1] >= t[(i + 1) * w + j])) { push(out, 1, B[j]); j++; }
        else { push(out, -1, A[i]); i++; }
      }
    }
    if (tail) out.push([0, tail]);
    return out;
  }
  function push(out, op, text) {
    var l = out[out.length - 1];
    if (l && l[0] === op) l[1] += text; else out.push([op, text]);
  }
  // theirs: the saved text; mine: the text in the editor; host: the notices container.
  S.compare = function (theirs, mine, host) {
    var tok = function (s) { return s.split(/(\s+)/).filter(Boolean); };
    var ops = diff(tok(theirs), tok(mine));
    var box = el("div", "compare");
    box.id = "nb-compare";
    box.setAttribute("role", "region");
    box.setAttribute("aria-label", "Comparison of your text with the saved text");
    box.tabIndex = 0;
    box.appendChild(el("p", "compare-key", "Green is only in your text. Struck through is only in the saved text."));
    ops.forEach(function (o) {
      if (o[0] === 0) box.appendChild(doc.createTextNode(o[1]));
      else box.appendChild(el(o[0] > 0 ? "ins" : "del", "", o[1]));
    });
    host.insertBefore(box, host.firstChild);
    if (!ops.some(function (o) { return o[0] !== 0; })) box.appendChild(el("p", "compare-key", "The two texts are the same."));
  };

  // ---- History's Compare: the chapter on the page, read only ------------------------------------------------------
  // The editor is not touched: it is hidden (css/compare.css) and held, so nothing is typed into it and its text, caret and undo
  // history are exactly as they were when the page comes back. The comparison is a sibling of it, built from the segments of
  // the diff (Markdown source: equal, taken out, added). `on` holds what is put back.
  var on = null, ALT = "<!-- scriobh:alts ";
  function sr(n, t) { var s = el("span", "sr-only", t); n.appendChild(s); return s; }
  function paras(segs) {
    var out = [], p = null, nl = 0; // nl: the newlines seen since the last word, across the edges of segments
    segs.forEach(function (g) {
      g.text.split(/(\n+)/).forEach(function (part) {
        if (!part) return;
        if (part.charAt(0) === "\n") { nl += part.length; return; }
        if (nl > 1) p = null; // a blank line ends a paragraph, even when its two newlines belong to different segments
        if (!p) { p = el("p"); out.push(p); } else if (nl) p.appendChild(doc.createTextNode("\n"));
        nl = 0;
        if (g.op === "equal") { p.appendChild(doc.createTextNode(part)); return; }
        var m = el(g.op === "insert" ? "ins" : "del");
        sr(m, g.op === "insert" ? "[added: " : "[taken out: ");
        m.appendChild(doc.createTextNode(part));
        sr(m, "]");
        p.appendChild(m);
        p.className = "chg";
      });
    });
    return out.filter(function (p) {
      var t = p.textContent.replace(/\[(added|taken out): |\]/g, "").trim();
      if (!t || t.indexOf(ALT) === 0) return false;
      if (t.charAt(0) === "#") p.classList.add("cmp-h");
      return true;
    });
  }
  // m: {segments, notice (the line above the page), name (the region's name)}. back: called once the page is the writer's again.
  S.compare.show = function (m, back) {
    var W = S.write, H = S.lockHost, paper = doc.getElementById("paper"), host = doc.getElementById("editor"), box = el("div", "cmp-page");
    if (!on) {
      var fmt = doc.getElementById("fmtbar"), ti = doc.getElementById("doc-title");
      on = { x: win.scrollX, y: win.scrollY, paper: paper, fmt: fmt, ti: ti, tro: ti && ti.readOnly,
        key: function (e) {
          if (e.key !== "Escape" || e.defaultPrevented || e.isComposing || doc.querySelector("dialog[open]")) return;
          try { if (doc.querySelector(":popover-open")) return; } catch (x) { /* no such selector here */ }
          e.preventDefault(); e.stopPropagation();
          S.compare.leave(true);
        } };
      W.editor.alts.lock(true); // no edit of the text goes through while the page is read only, from any route
      if (fmt) fmt.inert = true;
      if (ti) ti.readOnly = true;
      paper.classList.add("cmp");
      doc.addEventListener("keydown", on.key, true);
    }
    on.back = back;
    box.id = "cmp-page";
    box.setAttribute("role", "region");
    box.setAttribute("aria-label", m.name);
    box.tabIndex = -1;
    var list = paras(m.segments);
    list.forEach(function (p) { box.appendChild(p); });
    if (!list.length) box.appendChild(el("p", "cmp-none", "Nothing on the page."));
    if (on.box) on.box.replaceWith(box); else host.after(box);
    on.box = box;
    H.bar("cmp", "info", m.notice, [{ label: "Back to my text", fn: function () { S.compare.leave(true); } }]);
    var first = box.querySelector(".chg");
    if (first) first.scrollIntoView({ block: "center" });
    else win.scrollTo(on.x, 0);
  };
  // The page is the writer's again, as it was: the same caret, the same scroll. `focus` puts the caret back in the text.
  S.compare.leave = function (focus) {
    if (!on) return false;
    var o = on, W = S.write;
    on = null;
    doc.removeEventListener("keydown", o.key, true);
    o.box.remove();
    o.paper.classList.remove("cmp");
    if (o.fmt) o.fmt.inert = false;
    if (o.ti) o.ti.readOnly = o.tro;
    W.editor.alts.lock(false);
    S.lockHost.unbar("cmp");
    if (focus) W.editor.focus();
    win.scrollTo(o.x, o.y);
    if (o.back) o.back(focus);
    return true;
  };
  S.compare.active = function () { return !!on; };
})();
