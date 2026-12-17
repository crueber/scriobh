/* Scríobh writing view: the Versions tab of the inspector. Days with versions, the versions of a day,
   Compare (the page itself shows the version or its changes, read only: js/compare.js; this panel holds the
   controls), naming a version, deleting a named one, and restoring (three clicks: Versions, a day, Restore).

   Restoring saves what is in the editor first, locks the editor for the length of the request, and keeps
   the text it replaces in history, so nothing typed is ever lost. History is append-only. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, W = S && S.write;
  if (!W) return;
  var el = function (tag, cls, text) { var e = doc.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };
  var api = W.api, id = W.cfg.id, canEdit = W.cfg.canEdit, base = "/api/v1/docs/" + id;
  var root = null, state = { day: "", sub: null, days: null, items: null, head: null, cadence: null, howOpen: false }, busy = false, refreshTimer = 0, tickTimer = 0;
  var M = {}; // the words of the list, from the catalogue (data-versions-msgs on the writing view)
  try { M = JSON.parse(doc.getElementById("write").dataset.versionsMsgs); } catch (e) { M = {}; }
  var offset = -new Date().getTimezoneOffset(), writable = canEdit && !W.cfg.readonly;
  function toast(m, undo) { if (S.toast) S.toast(m, undo ? { undo: undo } : undefined); }
  function fmt(n) { return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ","); }
  function words(n) { return fmt(n) + (n === 1 ? " word" : " words"); }
  function time(iso) { return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }); }
  function ymd(iso) { var d = new Date(iso), p = function (n) { return (n < 10 ? "0" : "") + n; }; return d.getFullYear() + "-" + p(d.getMonth() + 1) + "-" + p(d.getDate()); }
  function dayName(d) {
    var p = d.split("-"), dt = new Date(+p[0], +p[1] - 1, +p[2]), t = new Date(); t.setHours(0, 0, 0, 0);
    var n = Math.round((t - dt) / 864e5);
    return n === 0 ? "Today" : n === 1 ? "Yesterday" : dt.toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" });
  }
  function button(label, fn, cls, aria) {
    var b = el("button", cls || "btn quiet small", label);
    b.type = "button";
    if (aria) b.setAttribute("aria-label", aria);
    b.addEventListener("click", fn);
    return b;
  }
  function failure(r) {
    var e = (r && r.json && r.json.error) || {};
    return r && r.status === 409 ? "This chapter changed somewhere else. Reload the page, then try again." : e.message || "That did not work. Nothing was changed.";
  }

  // ---- the list ---------------------------------------------------------------------------------------------
  function load() {
    return api("GET", base + "/revisions/days?utc_offset=" + offset + "&limit=60").then(function (r) {
      if (!r.ok || !r.json) throw r;
      state.days = r.json.days || [];
      if (!state.day && state.days.length) state.day = state.days[0].day;
      return loadDay();
    });
  }
  function loadDay() {
    if (!state.day) { state.items = []; return api("GET", base + "/revisions?limit=1").then(function (r) { state.head = r.json && r.json.head; state.cadence = r.json && r.json.cadence; draw(); }); }
    var p = state.day.split("-"), from = new Date(+p[0], +p[1] - 1, +p[2]), to = new Date(+p[0], +p[1] - 1, +p[2] + 1);
    return api("GET", base + "/revisions?limit=100&from=" + encodeURIComponent(from.toISOString()) + "&to=" + encodeURIComponent(to.toISOString())).then(function (r) {
      if (!r.ok || !r.json) throw r;
      state.items = r.json.items || [];
      state.head = r.json.head;
      state.cadence = r.json.cadence;
      draw();
    });
  }
  function refresh() { if (state.sub) return; clearTimeout(refreshTimer); refreshTimer = setTimeout(function () { load().catch(function () {}); }, 600); }
  function problem(msg) {
    var p = el("p", "field-error", msg);
    p.setAttribute("role", "alert");
    root.replaceChildren(p, button("Try again", function () { show(root); }));
  }

  function draw() {
    if (state.sub) return;
    var kids = [], h = el("h2", "ver-h", "Versions");
    h.id = "ver-h"; h.tabIndex = -1;
    kids.push(h);
    kids.push(cadenceBox());
    if (canEdit) kids.push(nameBox());
    kids.push(how());
    var days = el("ul", "ver-days");
    days.setAttribute("aria-label", "Days with versions");
    (state.days || []).forEach(function (d) {
      var li = el("li"), b = button(dayName(d.day) + ", " + d.count + (d.count === 1 ? " version" : " versions"), function () { state.day = d.day; loadDay().then(function () { var n = root.querySelector('[data-day="' + d.day + '"]'); if (n) n.focus(); }); }, "ver-day");
    b.dataset.day = d.day;
      b.setAttribute("aria-pressed", String(d.day === state.day));
      b.append(el("span", "ver-day-w", words(d.word_count)));
      li.append(b);
      days.append(li);
    });
    if (!(state.days || []).length) kids.push(el("p", "fine", "No versions yet. One is kept automatically as you write, at most every five minutes."));
    else kids.push(days);
    if (state.head && state.head.saved === false) kids.push(el("p", "fine", "What is on the page now is newer than the last version."));
    var list = el("ol", "ver-list");
    list.setAttribute("aria-label", state.day ? "Versions on " + dayName(state.day) : "Versions");
    (state.items || []).forEach(function (v) { list.append(row(v)); });
    if (state.day) kids.push(list);
    root.replaceChildren.apply(root, kids);
    tick();
  }
  function row(v) {
    var li = el("li", "ver-item"), top = el("div", "ver-top"), t = time(v.created_at);
    top.append(el("span", "ver-time", t), el("span", "ver-reason", v.label || M["reason_" + v.reason] || v.reason));
    if (v.current) top.append(el("span", "insp-tag", "Current"));
    if (v.pinned && !v.label) top.append(el("span", "insp-tag", "Kept"));
    var meta = el("p", "ver-meta", words(v.word_count) + (v.delta ? " (" + (v.delta > 0 ? "+" : "−") + fmt(Math.abs(v.delta)) + ")" : ""));
    li.append(top, meta);
    var acts = el("div", "ver-acts");
    if (canEdit && !v.current) acts.append(button("Restore", function () { restore(v); }, "btn small", "Restore the version from " + t));
    if (!v.current) acts.append(button("Compare", function () { compare(v, "word"); }, "btn quiet small", "Compare the version from " + t + " with the text now"));
    if (canEdit) acts.append(button(v.label ? "Rename" : "Name", function () { rename(v, li); }, "btn quiet small", (v.label ? "Rename" : "Name") + " the version from " + t));
    if (canEdit && v.reason === "manual") acts.append(del(v, t));
    li.append(acts);
    return li;
  }
  // Delete is armed by one press and done by a second after half a second and a key let go: a double-click or a held Enter deletes nothing.
  function del(v, t) {
    var armed = false, settling = false, released = false, fresh = false, t1 = 0, t2 = 0;
    function up(e) { if (e.key === "Enter" || e.key === " ") released = true; }
    function down(e) { if (released && !e.repeat && (e.key === "Enter" || e.key === " ")) fresh = true; }
    function disarm() { armed = settling = false; clearTimeout(t1); clearTimeout(t2); doc.removeEventListener("keyup", up, true); doc.removeEventListener("keydown", down, true); b.disabled = false; b.textContent = "Delete"; b.setAttribute("aria-label", "Delete the named version from " + t); }
    var b = button("Delete", function (e) {
      if (!armed) {
        armed = settling = true; released = e.detail !== 0; fresh = false; doc.addEventListener("keyup", up, true); doc.addEventListener("keydown", down, true);
        b.textContent = "Confirm delete"; b.setAttribute("aria-label", "Confirm deleting the named version from " + t); b.disabled = true;
        t1 = setTimeout(function () { settling = false; b.disabled = false; var a = doc.activeElement; if (!a || a === doc.body || a === b || a.contains(b)) b.focus(); else disarm(); }, 500);
        t2 = setTimeout(disarm, 4000);
        return;
      }
      if (settling || !released || (e.detail === 0 && !fresh)) return;
      disarm();
      api("DELETE", base + "/revision?revision_id=" + encodeURIComponent(v.id)).then(function (r) { if (r.ok) { toast("Deleted the named version."); load(); } else toast(failure(r)); });
    }, "btn quiet small", "Delete the named version from " + t);
    b.addEventListener("blur", function () { if (armed && !settling) disarm(); });
    return b;
  }

  // ---- when versions are kept --------------------------------------------------------------------------------
  // The server gives the newest version, the earliest time the next automatic one can be kept, and the rules'
  // numbers (state.cadence, from revision.list); the page only words them.
  function fill(s, o) { return String(s || "").replace(/\{(\w+)\}/g, function (m, k) { return o[k] != null ? o[k] : m; }); }
  function cadenceBox() {
    var c = state.cadence || {}, n = c.newest, box = el("div", "ver-now");
    if (!n) box.append(el("p", "fine", M.none));
    else {
      box.append(el("p", "ver-last", fill(M.kept, { time: time(n.kept_at), reason: n.label || M["reason_" + n.reason] || n.reason })));
      box.append(el("p", "fine", Date.now() < Date.parse(c.next_at) ? fill(M.next, { time: time(c.next_at) }) : M.next_passed));
    }
    return box;
  }
  // The line changes by itself when the window ends, while the panel is open: only that line is replaced.
  function tick() {
    clearTimeout(tickTimer);
    var left = state.cadence && state.cadence.next_at ? Date.parse(state.cadence.next_at) - Date.now() : -1;
    if (left >= 0) tickTimer = setTimeout(function () { var b = root && root.querySelector(".ver-now"); if (b) b.replaceWith(cadenceBox()); tick(); }, left + 500);
  }
  function how() {
    var c = state.cadence || {}, p = c.policy || {}, d = el("details", "ver-how"), ul = el("ul", "ver-how-list"), li = function (t) { ul.append(el("li", "", t)); };
    d.open = state.howOpen;
    d.addEventListener("toggle", function () { state.howOpen = d.open; });
    d.append(el("summary", "", M.how));
    li(M.how_save);
    li(fill(M.how_auto, { minutes: Math.round((c.autosave_interval_seconds || 300) / 60) }));
    li(fill(M.how_cut, { words: c.cut_words, one_in: c.cut_one_in }));
    li(M.how_named);
    li(fill(p.autosave_days === 1 ? (p.keep_daily ? M.how_days_one : M.how_drop_one) : (p.keep_daily ? M.how_days : M.how_drop), { days: p.autosave_days }));
    li(M.how_restore);
    d.append(ul);
    return d;
  }

  // ---- naming ------------------------------------------------------------------------------------------------
  function nameBox() {
    var f = el("form", "ver-name"), i = el("input"), l = el("label", "sr-only", M.name_label), b = el("button", "btn small", M.keep_now);
    i.type = "text"; i.maxLength = 100; i.placeholder = M.name_ph; i.autocomplete = "off"; i.id = "ver-name-in"; l.htmlFor = i.id;
    b.type = "submit";
    f.append(l, i, b);
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      if (busy) return;
      busy = true;
      var stop = function () { busy = false; toast("Could not reach the server. No version was kept."); };
      W.flushAll().then(function (ok) {
        if (!ok) { busy = false; return toast("Your text is not saved yet, so no version was kept."); }
        return api("POST", base + "/revisions", { label: i.value.trim() }).then(function (r) {
          busy = false;
          if (r.ok) { i.value = ""; toast("Version kept. It stays until you delete it."); state.day = ""; load().then(function () { var n = root.querySelector("#ver-name-in"); if (n) n.focus(); }); } else toast(failure(r));
        }, stop);
      }, stop);
    });
    return f;
  }
  function rename(v, li) {
    var f = el("form", "ver-name"), i = el("input"), l = el("label", "sr-only", "Name"), ok = el("button", "btn small", "Save name"), no = button("Cancel", function () { draw(); });
    i.type = "text"; i.maxLength = 100; i.value = v.label || ""; i.id = "ver-rn"; l.htmlFor = i.id;
    ok.type = "submit";
    f.append(l, i, ok, no);
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      api("PATCH", base + "/revision", { revision_id: v.id, label: i.value.trim() }).then(function (r) { if (r.ok) load(); else toast(failure(r)); });
    });
    var old = li.querySelector(".ver-acts");
    li.replaceChild(f, old);
    i.focus();
    i.select();
  }

  // ---- compare ----------------------------------------------------------------------------------------------------
  // The drawer cannot hold a chapter, so the page shows the comparison (js/compare.js: read only, the editor hidden and held,
  // a notice with Back to my text) and this panel holds what goes with it: Read it, Changes by word, By paragraph, Go back.
  // What is in the editor is saved first, so the text compared is the text on the page, and it is never touched.
  var cmp = null, cbusy = false;
  function when(v) { return dayName(ymd(v.created_at)) + ", " + time(v.created_at); }
  function assets() {
    var href = root.dataset.css, css = new Promise(function (ok, no) {
      if (!href || doc.querySelector('link[href="' + href + '"]')) return ok();
      var l = el("link"); l.rel = "stylesheet"; l.href = href; l.onload = ok; l.onerror = no; doc.head.appendChild(l);
    });
    return Promise.all([S.compare ? 0 : S.loadScript(doc.getElementById("write").dataset.compareSrc), css]);
  }
  function compare(v, mode) {
    if (cbusy) return;
    cbusy = true;
    var stop = function (m) { cbusy = false; toast(m || "Could not load the comparison. Your text is unchanged."); };
    W.flushAll().then(function (ok) {
      if (!ok) return stop("Your text is not saved yet, so nothing was compared. It is safe in the editor.");
      assets().then(function () { cmp = { v: v }; return go(mode); }).then(function (ok) { cbusy = false; if (!ok) cmp = null; }, function () { cmp = null; stop(); });
    }, function () { stop("Could not reach the server. Nothing was changed."); });
  }
  // Fetch one way of seeing the version and put it on the page; true when it is there.
  function go(mode) {
    var c = cmp, v = c.v, q = base + (mode === "read" ? "/revision?revision_id=" + encodeURIComponent(v.id) : "/revisions/diff?from=" + encodeURIComponent(v.id) + "&to=current&unit=" + mode);
    return api("GET", q).then(function (r) {
      if (!r.ok || !r.json) { toast(failure(r)); return false; }
      var w = when(v), read = mode === "read";
      var first = !c.mode;
      c.mode = mode; c.r = r.json;
      state.sub = { v: v };
      S.compare.show({
        segments: read ? [{ op: "equal", text: r.json.content }] : r.json.segments || [],
        name: (read ? "The version from " : "Comparison with the version from ") + w + ", read only",
        notice: (read ? "Reading the version from " : "Comparing with ") + w + ". The page is read only until you go back to your text."
      }, back);
      drawCmp();
      if (first) { var sheet = root.closest(".inspector"); if (sheet) sheet.scrollTop = 0; }
      return true;
    });
  }
  function back() { cmp = null; state.sub = null; if (root) load().catch(function () {}); }
  function drawCmp() {
    var c = cmp, v = c.v, r = c.r, s = r.stats || {}, read = c.mode === "read", h = el("h2", "ver-h cmp-hd"), seg = el("div", "cmp-seg"), kids = [];
    h.tabIndex = -1;
    h.append(el("span", "", read ? "Reading" : "Comparing with"), " ", el("span", "cmp-when", when(v)));
    seg.setAttribute("role", "group");
    seg.setAttribute("aria-label", "How to show it");
    [["read", "Read it"], ["word", "Changes by word"], ["paragraph", "By paragraph"]].forEach(function (m) {
      var b = button(m[1], function () { if (c.mode !== m[0]) go(m[0]).then(function () { var n = root.querySelector('.cmp-seg [aria-pressed="true"]'); if (n) n.focus(); }); }, "btn small");
      b.setAttribute("aria-pressed", String(c.mode === m[0]));
      seg.append(b);
    });
    kids.push(button("\u2039 All versions", function () { S.compare.leave(true); }, "btn quiet small"), h, el("p", "ver-meta", words((read ? r.item : v).word_count)), seg);
    var t = el("p", "fine cmp-key");
    if (read) t.textContent = "This is the text of that version, on the page. The page is read only while you read it.";
    else if (!r.changed) t.textContent = "No difference from the text now.";
    else t.append(words(s.added_words || 0) + " added, " + fmt(s.removed_words || 0) + " taken out. ", el("ins", "", "Added"), " text is underlined; ", el("del", "", "taken-out"), " text is struck through. The page is read only while you compare.");
    kids.push(t);
    if (r.coarse) kids.push(el("p", "fine", "This comparison is approximate: a long passage changed too much to compare word by word, so it is shown as one taking out and one adding."));
    var acts = el("div", "ver-acts");
    if (canEdit && !v.current) acts.append(button("Go back to this version", function () { goBack(v); }, "btn solid"));
    acts.append(button("Back to my text", function () { S.compare.leave(true); }, "btn"));
    kids.push(acts);
    if (canEdit && !v.current) kids.push(el("p", "fine", "Going back keeps what you have now as a version, and you can undo it."));
    kids.push(el("p", "fine", "Esc goes back to your text."));
    root.replaceChildren.apply(root, kids);
    if (!root.contains(doc.activeElement) && !seg.contains(doc.activeElement)) h.focus({ preventScroll: true });
  }
  function goBack(v) { restore(v).then(function (ok) { if (ok) S.compare.leave(true); }); }

  // ---- restore --------------------------------------------------------------------------------------------------
  function restore(v) {
    if (busy) return Promise.resolve(false);
    busy = true;
    var ed = W.editor, bar = doc.getElementById("save-state");
    function done() { busy = false; ed.setReadOnly(!writable); }
    return W.flushAll().then(function (ok) {
      if (!ok) { busy = false; toast("Your text is not saved yet, so nothing was restored. It is safe in the editor."); return false; }
      // Only a chapter this tab may write, with nothing waiting or in conflict, is replaced.
      if (bar && bar.dataset.state !== "saved") { busy = false; toast("This chapter is locked, offline or in conflict, so nothing was restored. Sort that out first."); return false; }
      ed.setReadOnly(true); // nothing is typed into the page while the old text is on its way
      return api("POST", base + "/revisions/restore", { revision_id: v.id, base_revision: W.rev, tab_id: W.tab }).then(function (r) {
        done();
        if (!r.ok || !r.json) { toast(failure(r)); return false; }
        if (r.json.unchanged) { toast("That is already the text on the page."); return false; }
        W.adopt(r.json.item);
        state.sub = null;
        toast("Restored the version from " + dayName(ymd(v.created_at)).toLowerCase() + " " + time(v.created_at) + ". The text it replaced is kept in the history.", undo);
        state.day = ""; load().then(function () { var n = root && root.querySelector("#ver-h"); if (n) n.focus(); });
        ed.focus();
        return true;
      }, function () { done(); toast("Could not reach the server. Nothing was changed."); return false; });
    }, function () { done(); toast("Could not reach the server. Nothing was changed."); return false; });
  }
  // Undo of a restore: the text that stood before it is the version just below the one the restore wrote.
  function undo() {
    api("GET", base + "/revisions?limit=5").then(function (r) {
      var items = (r.json && r.json.items) || [], i;
      for (i = 0; i < items.length; i++) if (items[i].reason === "restore") break;
      var prev = items[i + 1];
      if (!prev) return toast("The earlier text is in the Versions tab.");
      restore(prev);
    });
  }

  S.versions = {
    show: function (panel) { root = panel; if (cmp && cmp.r) { drawCmp(); return; } state.sub = null; load().catch(function (r) { problem(r && r.status === 404 ? "This chapter is not here any more." : "Versions could not be loaded."); }); },
    refresh: refresh
  };
  doc.addEventListener("scriobh:saved", function () { if (root && !root.hidden && S.inspector && S.inspector.current === "versions") refresh(); });
  var panel = doc.getElementById("ipanel-versions");
  if (panel && S.inspector && S.inspector.current === "versions") S.versions.show(panel);
})();
