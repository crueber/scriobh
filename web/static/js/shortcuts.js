/* Scríobh keyboard shortcuts window (F-1250), the part that is fetched when it is first asked for.
   js/palette.js has the keys' words and drawing (S.keys) and the ? key; this opens the page's own #dialog with the fragment from
   /ui/shortcuts, kept for the page. It is fetched here and not with htmx: a sign-in redirect must never replace the page or the text
   in it (the shell would navigate), so anything but a plain answer is a toast.
   The keys are in tabs by place (batch A, card 3): the page's tab opens, the arrows, Home and End move between tabs, and a search lists
   the matching keys from every tab with the tab each is on. The keys are the registry's, drawn by the server; this only moves between them. */
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, K = S && S.keys;
  if (!K) return;
  var $ = function (s, r) { return (r || doc).querySelector(s); };
  var mac = K.mac, KM = K.map, kh = K.hints, letter = K.letter, shut = K.shut, write = K.write;
  var kbc = {}, kbn = 0;
  // The caps of the window for this computer: the Alt+Shift letters of this layout, the Mac's signs (named in a tooltip) and its own keys.
  function skin(r) {
    Array.prototype.forEach.call(r.querySelectorAll("kbd[data-code]"), function (k) { k.textContent = letter(k.dataset.code, k.dataset.code.slice(3)); });
    if (!mac) return;
    Array.prototype.forEach.call(r.querySelectorAll("kbd[data-k]"), function (k) { k.textContent = KM[k.dataset.k]; k.title = (kh.m || {})[k.dataset.k] || ""; });
    Array.prototype.forEach.call(r.querySelectorAll("[data-os=mac]"), function (a) { a.hidden = false; });
  }
  var all = function (r, s) { return Array.prototype.slice.call(r.querySelectorAll(s)); };
  // One tab is selected: its panel is the one shown. focus moves to it when the key came from the tabs.
  function pick(body, tab, focus) {
    all(body, '[role="tab"]').forEach(function (t) { var on = t === tab; t.setAttribute("aria-selected", on); t.tabIndex = on ? 0 : -1; });
    all(body, '[role="tabpanel"]').forEach(function (p) { p.hidden = p.dataset.tabPanel !== tab.dataset.tab; });
    if (focus) tab.focus();
  }
  // The search: while it has words, the tabs go and the matching keys of every tab are listed, each with its tab's name.
  function search(body) {
    var q = $("#kb-q", body), res = $(".kb-results", body), none = $(".kb-none", body), tl = $('[role="tablist"]', body);
    var words = q.value.trim().toLowerCase().split(/\s+/).filter(Boolean), found = 0;
    res.replaceChildren();
    res.hidden = none.hidden = tl.hidden = !words.length;
    if (!words.length) { pick(body, $('[aria-selected="true"]', body), false); return; }
    all(body, ".kb-panel .kb-row").forEach(function (r) {
      var text = r.textContent.toLowerCase();
      if (!words.every(function (w) { return text.indexOf(w) >= 0; })) return;
      var c = r.cloneNode(true), from = doc.createElement("span");
      from.className = "kb-from";
      from.textContent = r.closest(".kb-panel").dataset.tabName;
      c.querySelector("dt").appendChild(from);
      res.appendChild(c);
      found++;
    });
    none.hidden = found > 0;
    all(body, '[role="tabpanel"]').forEach(function (p) { p.hidden = true; });
  }
  function open() {
    var dlg = $("#dialog"), body = $("#dialog-body"), here = $("[data-scope]");
    if (!dlg || !body || !here || $("dialog[open]")) return;
    shut();
    // From the account menu the popover has just closed and focus is back on its button (or nowhere, where it is found by hand).
    var back = doc.activeElement, mine = ++kbn;
    if (!back || back === doc.body) back = Array.prototype.filter.call(doc.querySelectorAll('[popovertarget="account"]'), function (b) { return b.offsetParent; })[0] || back;
    // Whether the person can edit comes from the page: the writing view, the outline, the boards and the timeline each say so.
    var ce = $("[data-can-edit],[data-movable]");
    var q = "scope=" + here.dataset.scope + (write ? "&ai=" + (write.dataset.ai === "on" ? 1 : 0) : "") + (ce ? "&edit=" + ((ce.dataset.canEdit || ce.dataset.movable) === "true" ? 1 : 0) : "");
    function show(html) {
      if (mine !== kbn || $("dialog[open]")) return;
      body.replaceChildren.apply(body, new win.DOMParser().parseFromString(html, "text/html").body.childNodes);
      skin(body);
      dlg.setAttribute("aria-labelledby", "dialog-title");
      dlg.showModal();
      // Tab goes round inside the window in every browser, not only where a modal dialog keeps it.
      function trap(e) {
        if (e.key !== "Tab") return;
        var f = all(dlg, "button, input, a[href]").filter(function (x) { return !x.disabled && x.offsetParent && x.tabIndex >= 0; }), a = doc.activeElement;
        if (f.length && (e.shiftKey ? a === f[0] : a === f[f.length - 1])) { e.preventDefault(); f[e.shiftKey ? f.length - 1 : 0].focus(); }
      }
      dlg.addEventListener("keydown", trap);
      var tl = $('[role="tablist"]', body), tabs = all(body, '[role="tab"]');
      tl.addEventListener("click", function (e) { var t = e.target.closest('[role="tab"]'); if (t) pick(body, t, true); });
      tl.addEventListener("keydown", function (e) {
        var i = tabs.indexOf(doc.activeElement), n = tabs.length, rtl = doc.documentElement.dir === "rtl", j = -1;
        if (i < 0) return;
        if (e.key === (rtl ? "ArrowLeft" : "ArrowRight")) j = (i + 1) % n;
        else if (e.key === (rtl ? "ArrowRight" : "ArrowLeft")) j = (i - 1 + n) % n;
        else if (e.key === "Home") j = 0;
        else if (e.key === "End") j = n - 1;
        if (j < 0) return;
        e.preventDefault();
        pick(body, tabs[j], true);
      });
      $("#kb-q", body).addEventListener("input", function () { search(body); });
      var sel = $('[aria-selected="true"]', body) || tabs[0];
      if (sel) sel.focus();
      dlg.addEventListener("close", function () { dlg.removeEventListener("keydown", trap); if (back && !back.offsetParent) back = $("#save-state") || back; // More's strip has closed since
        var a = doc.activeElement; // nowhere, or on #main, where shell.js puts it when the window was not its own
        if (back && back.isConnected && (!a || a === doc.body || a.id === "main")) back.focus({ preventScroll: true }); }, { once: true });
    }
    if (kbc[q]) { show(kbc[q]); return; }
    win.fetch("/ui/shortcuts?" + q, { credentials: "same-origin", headers: { "X-Scriobh-Fetch": "1" } })
      .then(function (r) { return r.ok && !r.redirected ? r.text() : Promise.reject(); })
      .then(function (h) { show(kbc[q] = h); }, function () { if (S.toast) S.toast(here.dataset.none); });
  }
  S.kbskin = skin;
  S.kbwin = open;
})();
