/* Scríobh writing page: Write · Edit (Instrument I6, F-1369). */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh || (win.scriobh = {}), body = doc.body, wr = doc.getElementById("write");
  if (!wr || !wr.dataset.edit || !body.classList.contains("write")) return;
  var pid = wr.dataset.project, files = wr.dataset.edit.split(" "), loaded = {}, owed = null;
  function on() { return body.classList.contains("mode-edit"); }
  function paint() {
    var edit = on();
    [].forEach.call(doc.querySelectorAll("[data-mode]"), function (b) {
      var m = b.dataset.mode;
      if (m === "toggle") b.lastElementChild.textContent = edit ? b.dataset.toWrite : b.dataset.toEdit;
      else b.setAttribute("aria-pressed", String(m === "edit" === edit));
    });
  }
  function load() {
    files.forEach(function (f) {
      if (!f || loaded[f]) return;
      loaded[f] = 1;
      var e;
      if (/\.css$/.test(f)) { e = doc.createElement("link"); e.rel = "stylesheet"; e.href = f; }
      else { e = doc.createElement("script"); e.src = f; e.async = false; }
      e.onload = function () { loaded[f] = 2; };
      e.onerror = function () { delete loaded[f]; e.remove(); };
      doc.head.appendChild(e);
    });
  }
  function send(v) {
    var k = "view.mode." + pid, items = {};
    items[k] = v;
    owed = v;
    return win.fetch("/api/v1/me/prefs", { method: "PUT", credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json" }, body: JSON.stringify({ items: items }) })
      .then(function (r) { if (r.ok && owed === v) owed = null; }, function () { /* offline: sent again when the window is back */ });
  }
  win.addEventListener("online", function () { if (owed) send(owed); });
  function set(edit) {
    if (edit === on()) return;
    body.classList.toggle("mode-edit", edit);
    paint();
    if (edit) load();
    doc.dispatchEvent(new win.CustomEvent("scriobh:mode", { detail: { edit: edit } }));
    send(edit ? "edit" : "write");
  }
  paint();
  if (on()) load();
  // A press on the buttons keeps the caret where it is: the text keeps the keyboard, as it does for the formatting row.
  doc.addEventListener("mousedown", function (e) { if (e.target.closest && e.target.closest("[data-mode]")) e.preventDefault(); });
  doc.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-mode]");
    if (!b) return;
    var m = b.dataset.mode, menu = b.closest("[popover]");
    if (menu && menu.matches(":popover-open")) menu.hidePopover();
    set(m === "toggle" ? !on() : m === "edit");
  });
  // Alt+Shift+E goes both ways. The capture phase takes it before the editor does.
  var chords = (S.chords = S.chords || { clash: [] }), who = "Write · Edit: js/mode.js";
  if (chords.KeyE && chords.KeyE !== who) chords.clash.push("KeyE: " + chords.KeyE + " and " + who);
  chords.KeyE = who;
  doc.addEventListener("keydown", function (e) {
    if (e.code !== "KeyE" || !e.altKey || !e.shiftKey || e.ctrlKey || e.metaKey || e.isComposing || e.keyCode === 229) return;
    e.preventDefault(); e.stopPropagation();
    if (!e.repeat) set(!on());
  }, true);
  S.mode = { set: function (edit) { set(!!edit); }, toggle: function () { set(!on()); }, get edit() { return on(); } };
})();
