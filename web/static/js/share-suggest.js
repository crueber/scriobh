/* Scríobh: the share page's suggest composer (F-243). Loaded before share.js, on the share page only, and kept out of it for its size. It is handed share.js's own helpers and sends one request:
   POST /s/{token}/api/suggestions. Everything a person wrote is set as text. */
(function () {
  "use strict";
  function $(s) { return document.querySelector(s); }
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function sent(H) { try { return JSON.parse(H.mem(H.SK) || "[]"); } catch (e) { return []; } }
  function suggest(H, cap) {
    var T = H.T, api = H.api, msg = H.msg, nameOK = H.nameOK, say = H.say, popHide = H.popHide, win = window, man = H.man;
    var add = function (g) { var a = sent(H); a.push(g); H.mem(H.SK, JSON.stringify(a.slice(-50))); H.redraw(); };
    var box = $("#sh-compose"); box.hidden = false; box.textContent = "";
    H.switcher(box, cap, 1);
    box.appendChild(el("p", "sh-quote", "“" + cap.quote + "”"));
    var f = el("form", "rv-form"), what = el("select"), wl = el("label", null, T("what", "What to suggest")), nl = el("label", null, T("new_text", "New words")), ta = el("textarea"), nt = el("input"), tl = el("label", null, T("why", "Why (optional)"));
    wl.htmlFor = what.id = "sh-sw"; nl.htmlFor = ta.id = "sh-st"; tl.htmlFor = nt.id = "sh-sn"; nt.type = "text"; nt.maxLength = 2000; ta.maxLength = 2000; ta.rows = 3; ta.value = cap.quote;
    [["replace", T("a_replace", "Replace these words")], ["delete", T("a_delete", "Delete these words")], ["before", T("a_before", "Insert before them")], ["after", T("a_after", "Insert after them")]].forEach(function (o) { var op = el("option", null, o[1]); op.value = o[0]; what.appendChild(op); });
    var err = el("p", "field-error"), row = el("div", "form-actions"), go = el("button", "btn solid small", T("send_sug", "Send suggestion")), no = el("button", "btn quiet small", T("cancel", "Cancel"));
    err.hidden = true; err.setAttribute("role", "alert"); go.type = "submit"; no.type = "button"; row.appendChild(no); row.appendChild(go);
    [wl, what, nl, ta, el("p", "fine", T("md_hint", "The new words are Markdown: *italics* and **bold** work as they do in the chapter.")), tl, nt, err, row].forEach(function (n) { f.appendChild(n); });
    function close() { box.hidden = true; box.textContent = ""; popHide(); }
    what.addEventListener("change", function () { ta.hidden = nl.hidden = what.value === "delete"; what.focus(); if (what.value === "before" || what.value === "after") { if (ta.value === cap.quote) ta.value = ""; } else if (what.value === "replace" && !ta.value) ta.value = cap.quote; });
    no.addEventListener("click", close);
    f.addEventListener("keydown", function (e) { if (e.key === "Escape") { e.preventDefault(); close(); } else if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && !e.altKey && !e.isComposing && e.keyCode !== 229) { e.preventDefault(); f.requestSubmit(); } });
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      var kind = what.value, text = kind === "delete" ? "" : ta.value;
      if (kind !== "delete" && !text.trim()) { err.textContent = T("need_text", "Write the new words, or choose Delete."); err.hidden = false; ta.focus(); return; }
      if (kind === "replace" && text === cap.quote) { err.textContent = T("same", "That is the same as the words already there."); err.hidden = false; return; }
      var nm = nameOK(); if (!nm) return;
      go.disabled = true;
      api("POST", "/suggestions", { document_id: cap.doc, selection: cap.quote, before: cap.before || "", after: cap.after || "", where: kind, text: text, note: nt.value.trim(), name: nm }).then(function (r) {
        go.disabled = false;
        if (r.status === 429) { err.textContent = T("wait", "Too many tries from here. Wait {n} seconds and try again.", { n: r.wait || 30 }); err.hidden = false; return; }
        if (!r.ok || !r.json) { err.textContent = msg(r); err.hidden = false; return; }
        var g = r.json.suggestion, d = man.documents.filter(function (x) { return x.id === g.document_id; })[0];
        close(); win.getSelection().removeAllRanges(); if (!r.json.duplicate) add({ id: g.id, where: g.where, sel: g.selection, text: g.text || "", note: g.note || "", title: d ? d.title : "" }); say(T("sug_sent", "Your suggestion was sent."));
        var lis = document.querySelectorAll("#sh-threads li"), li = lis[lis.length - 1]; if (li) { li.tabIndex = -1; li.scrollIntoView({ block: "nearest" }); li.focus(); }
      });
    });
    box.appendChild(f); $("#sh-comments").scrollIntoView({ block: "nearest" }); ta.focus(); ta.select();
  }
  function draw(H, ol) {
    ol.querySelectorAll(".sh-sent").forEach(function (n) { n.parentNode.removeChild(n); }); // a redraw that came while this file was loading
    sent(H).forEach(function (g) {
      var li = el("li", "sh-thread sh-sent"), w = g.where, q = g.sel, p = el("p", "sh-quote"), ni = g.text ? el("ins", "rv-ins", g.text) : null;
      li.appendChild(el("p", "sh-where", H.T("your_sug", "Your suggestion") + (g.title ? " · " + g.title : "")));
      if (w === "replace" || w === "delete") p.appendChild(el("del", "rv-del", q));
      else if (w === "before") { if (ni) p.appendChild(ni); p.appendChild(document.createTextNode(" " + q)); }
      else { p.appendChild(document.createTextNode(q + " ")); if (ni) p.appendChild(ni); }
      if (w === "replace" && ni) p.appendChild(ni);
      p.dir = "auto"; li.appendChild(p);
      if (g.note) li.appendChild(el("p", "sh-c", g.note));
      li.appendChild(el("p", "sh-where", H.T("waiting", "Waiting for the writer.")));
      ol.appendChild(li);
    });
  }
  window.ScShareSuggest = { open: suggest, draw: draw };
})();
