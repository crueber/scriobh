/* Scríobh writing view: the locked page (another tab holds the chapter's lease). doc.js fetches this when the page locks and
   keeps the state; this file draws the banner, takes the lease on request, and asks again while the page is in front. */
(function () {
  "use strict";
  var win = window, doc = document, S = (win.scriobh = win.scriobh || {});
  if (S.lock) return; // fetched twice before it ran
  var M = {};
  try { M = JSON.parse(doc.getElementById("write").dataset.lockMsgs || "{}"); } catch (e) { M = {}; }
  function T(k, d) { return M[k] || d; }
  var on = false, timer = 0, busy = false;

  // The new text is a new document, and a new document has its caret at the start. The writer put one in the read-only text, so
  // it is carried across: left alone before the first change, moved by the size of the change after the last one, and at the
  // start of the change when it was inside it. Words typed right after Take over land where they were reading.
  function adoptKeepingCaret(cur) {
    var v = S.write.editor.view, was = v.state.selection, old = v.state.doc.content;
    S.write.adopt(cur, 1);
    var d = v.state.doc, nu = d.content, s = old.findDiffStart(nu), e = old.findDiffEnd(nu);
    function at(p) {
      var q = s === null || p <= s ? p : e && p >= e.a ? p + e.b - e.a : s;
      return d.resolve(Math.max(0, Math.min(q, nu.size)));
    }
    var C = was.constructor; // a text selection keeps its range; any other kind (all, a node) comes back as a caret
    v.dispatch(v.state.tr.setSelection(C.between ? C.between(at(was.anchor), at(was.head)) : C.near(at(was.head))));
  }
  // A locked page has nothing typed, so the server's copy is taken as it is when it moved on.
  function reconcile(cur) {
    var h = S.lockHost, W = S.write;
    W.editor.flush();
    if ((cur.revision !== W.rev || !h.sameText(cur.content, W.serverMd)) && !h.needs()) adoptKeepingCaret(cur);
    else { W.rev = cur.revision; W.editor.alts.setComment(h.altLine(cur.content)); }
  }
  // Only Take over moves the caret: a page that gets its lease back alone never takes focus.
  function unlock(focus) {
    var h = S.lockHost, ed = S.write.editor;
    stop();
    h.setLocked(false);
    h.unbar("lock");
    var stale = doc.getElementById("nb-live"); if (stale) stale.remove(); // "changed somewhere else" (livewrite.js): the text is the server's now
    doc.getElementById("doc-title").readOnly = false;
    ed.setReadOnly(false);
    h.setState("saved", T("again", "You can write here again"));
    if (S.tools) S.tools.update();
    if (focus) ed.focus();
    h.startRenewal();
    doc.dispatchEvent(new win.CustomEvent("scriobh:lease")); // held.js sends again the fields the lease kept
    h.offerDraft();
  }
  function takeOver() {
    var h = S.lockHost;
    h.takeLease(true).then(function (held) {
      if (!held) return h.toast(T("took_fail", "Could not take over. Try again."));
      return h.fetchDoc().then(function (cur) { reconcile(cur); unlock(true); });
    }, function () { h.toast(T("no_reach", "Could not reach the server. Try again.")); });
  }
  // take is false, so a lease a live tab holds is never taken; the request is upkeep, not use. Any failure leaves the page locked.
  function check() {
    if (busy) return;
    busy = true;
    S.lockHost.takeLease(false, true).then(function (held) {
      if (held) return S.lockHost.fetchDoc().then(function (cur) { reconcile(cur); unlock(false); });
    }).catch(function () { /* still locked */ }).then(function () { busy = false; });
  }
  // Only a page in front asks: a hidden tab that took the lease would hold it from the tab being looked at.
  function tick() { if (on && doc.visibilityState === "visible") check(); }
  function start() {
    if (on) return;
    on = true;
    timer = win.setInterval(tick, 10000);
    doc.addEventListener("visibilitychange", tick);
    win.addEventListener("focus", tick);
  }
  function stop() {
    on = false;
    win.clearInterval(timer);
    doc.removeEventListener("visibilitychange", tick);
    win.removeEventListener("focus", tick);
  }

  S.lock = {
    show: function () {
      S.lockHost.bar("lock", "warn", T("bar", "Open in another tab. This tab can read, but not edit. Take over to write here."), [{ label: T("take", "Take over"), fn: takeOver }]);
      if (S.tools) S.tools.update();
      start();
    }
  };
}());
