/* Scríobh: the Lab's two screens (Instrument I3). The checks of a chapter (/p/{slug}/d/{doc}/lab) and the wordings of one alternative
   side by side (…/lab/wordings/{alt}). A screen has no editor, so for the first this gives js/lab.js the little of the writing page it
   asks for (the chapter's revision, one write at a time through the same ops, a status line) and loads it into the page; the second
   takes its own buttons. Nothing is written without a press, and a write is the writing page's own: the revision last seen, and this
   tab's id, so a chapter held for writing in another tab says so instead of being overwritten. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, box = doc.getElementById("labscreen");
  if (!S || !box) return;
  var id = box.dataset.doc, say = doc.getElementById("lab-say"), tab = "", curRev = parseInt(box.dataset.rev, 10) || 0;
  try { tab = win.sessionStorage.getItem("scriobh:tab") || ""; } catch (e) { /* none */ }
  tab = tab || Math.random().toString(36).slice(2) + Date.now().toString(36);
  function api(method, path, body) {
    var o = { method: method, credentials: "same-origin", headers: { Accept: "application/json" } };
    if (body !== undefined) { o.headers["Content-Type"] = "application/json"; o.body = JSON.stringify(body); }
    return win.fetch(path, o).then(function (r) { return r.text().then(function (t) { var j = null; try { j = t ? JSON.parse(t) : null; } catch (e) { /* not JSON */ } return { ok: r.ok, status: r.status, json: j }; }); }, function () { return { ok: false, status: 0, json: null }; });
  }
  function why(r) { return (r && r.json && r.json.error && r.json.error.message) || (r && r.status === 0 ? "Could not reach the server." : "It could not be done."); }
  function tell(m) { say.textContent = ""; win.setTimeout(function () { say.textContent = m; }, 40); }
  function rev() { return api("GET", "/api/v1/docs/" + id).then(function (r) { var v = r.ok && r.json ? r.json.item.revision : 0; if (v) curRev = v; return v; }); }
  function getRev() { return curRev ? Promise.resolve(curRev) : rev(); }
  function takeRev(r) { var v = r && r.json && (r.json.revision || (r.json.item && r.json.item.revision)); if (v) curRev = v; }
  function root() { return doc.getElementById("lab-root"); }
  if (box.dataset.alt) { // the wordings side by side
    var base = "/api/v1/docs/" + id + "/alternatives", own = doc.getElementById("lab-own-text"), add = doc.getElementById("lab-add");
    var write = function (path, body, btn) {
      btn.disabled = true;
      getRev().then(function (r) { return api("POST", base + path, Object.assign({ alternative_id: box.dataset.alt, base_revision: r, tab_id: tab }, body)); }).then(function (r) {
        if (r.ok) { takeRev(r); win.location.reload(); return; }
        btn.disabled = false; tell(why(r) + (r.status === 409 ? " Reload the page for the latest." : ""));
      });
    };
    [].forEach.call(doc.querySelectorAll("[data-use]"), function (b) { b.addEventListener("click", function () { write("/choose", { variant_id: b.dataset.use }, b); }); });
    own.addEventListener("input", function () { add.disabled = !own.value.trim(); });
    add.addEventListener("click", function () { write("/variants", { text: own.value.trim() }, add); });
    return;
  }
  // The checks of the chapter: lab.js, over a page that has the chapter's id and no editor.
  S.write = {
    cfg: { project: box.dataset.project, id: id, slug: box.dataset.slug, canEdit: true }, get rev() { return curRev; }, set rev(v) { curRev = v; }, editor: null,
    api: api, unsaved: function () { return false; }, markdown: null,
    flushAll: function () { return getRev().then(function (v) { curRev = v; return !!v; }); }
  };
  S.alts = {
    say: tell, note: function (m) { tell(m); if (S.toast) S.toast(m); },
    run: function (call) { return getRev().then(function (v) { return call(v, tab); }).then(function (r) { if (r && r.ok) { takeRev(r); return { ok: true, res: r.json }; } return { ok: false, message: why(r) }; }); }
  };
  S.loadScript(box.dataset.labSrc).then(function () { S.lab.show(root()); }, function () { root().textContent = "The checks could not be loaded. Your text is unchanged."; });
})();
