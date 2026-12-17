/* Scríobh command palette (Mod+K) and quick switcher (Mod+O).
   Loaded on every signed-in page, with its own size budget. It builds its commands from
   the page: the same everywhere (library, settings, sign out), plus the chapters of the
   open project and the writing view's actions when there is one. */
(function () {
  "use strict";
  var doc = document, win = window;
  var $ = function (s, r) { return (r || doc).querySelector(s); };
  var pal = $("#palette"), input = $("#palette-input"), list = $("#palette-list"), empty = $("#palette-empty");
  if (!pal || !input || !list) return;
  var S = (win.scriobh = win.scriobh || {});
  var mac = /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);
  // Keys come from the registry (internal/shortcuts): the page puts its tokens on the dialog (data-keys), and this draws them for
  // this computer, ⌘⇧Z on a Mac and Ctrl+Shift+Z elsewhere. Nothing here spells a key.
  var kh = {}, KM = { Mod: "⌘", Shift: "⇧", Alt: "⌥", Ctrl: "⌃" }, layout = null;
  try { kh = JSON.parse(pal.dataset.keys); } catch (e) { /* a command then shows no key */ }
  // The words of the commands that the catalogue holds (internal/i18n, palette.js.*), and the words a command is also found by.
  var M = {};
  try { M = JSON.parse(pal.dataset.msg || "{}"); } catch (e) { /* the commands then have no words */ }
  // The Alt+Shift chords are by position (the A, N, P, O, G, S, I, J and B keys of a US keyboard), so on another layout they sit under
  // other letters. Where the browser can say which (Chromium), that letter is shown; elsewhere the US letter is, as js/alts.js does.
  function letter(code, us) { var l = layout && layout.get(code); return String(l || us).toUpperCase(); }
  function keyText(t) {
    return String(t || "").split(" ").map(function (c) {
      var al = /^Alt\+Shift\+([A-Z])$/.exec(c), prev = "";
      return c.split("+").map(function (x, i, a) {
        if (al && i === 2) x = letter("Key" + x, x);
        var sign = mac && KM[x], out = (mac ? (prev && !sign && x.length > 1 ? " " : "") : "") + (sign || (kh.n || {})[x] || x);
        prev = sign;
        return out;
      }).join(mac ? "" : "+");
    }).filter(Boolean).join(" / ");
  }
  function K(id) { return keyText((kh.k || {})[id]); }
  var write = $("#write[data-doc]"), canEdit = write && write.dataset.canEdit === "true";

  // ---- the commands ------------------------------------------------------------
  var items = [], shown = [], active = -1, returnTo = null, caret = null, mode = "", uid = 0, fetched = 0;
  function go(href) { if (S.write && S.write.go) S.write.go(href); else win.location.assign(href); }
  function click(sel) { var e = $(sel); if (e) e.click(); }
  // Every command is in one group: the palette shows them under Chapters, Write, Revise, Look up, the writing partner (only when it is on for
  // the project) and Elsewhere, in that order. G is the group of whatever is added next.
  var G = "else";
  function add(o) { o.id = "cmd-" + uid++; o.cg = o.cg || G; items.push(o); } // ids never repeat, however often the list is rebuilt
  add({ label: "Go to library", run: function () { go("/"); } });
  // A dialog is loaded with htmx on pages without a manuscript. On a writing page the same forms open as pages through
  // go(), which saves first and stays put if it cannot: htmx would follow a sign-in redirect and drop the buffer.
  function dialog(href) { if (write) go(href); else if (win.htmx) win.htmx.ajax("GET", href, { target: "#dialog-body", swap: "innerHTML" }); }
  if (pal.dataset.writer === "true") add({ label: "New project", run: function () { dialog("/ui/projects/new"); } });
  if (write) {
    G = "chapters";
    add({ label: "Go to a chapter or book\u2026", kid: "switcher", run: function () { setTimeout(function () { open("switch"); }); } }); // the switcher, after this palette has closed
    G = "write";
    if (canEdit) {
      add({ label: "Add chapter", kid: "chapter_new", run: function () { click('[data-add="chapter"]'); } });
      add({ label: "Add scene", run: function () { click('[data-add="scene"]'); } });
      add({ label: "Add part", run: function () { click('[data-add="part"]'); } });
    }
    if (canEdit) {
      // js/split.js, from the page: the words are the toolbar button's own, from the catalogue.
      var sb = $('#fmtbar [data-cmd="split"]');
      add({ label: (sb && sb.dataset.tip) || "Split chapter here", kid: "split", run: function () { if (S.split) S.split(); else if (S.toast && sb) S.toast(sb.dataset.wait); } });
      add({ label: M.export, run: function () { dialog("/ui/projects/" + write.dataset.project + "/export"); } });
    }
    G = "revise";
    // The Comments tab (js/inspector.js, js/cwrite.js): a comment on the selected words, or on the chapter; "Only me" unless chosen otherwise.
    if (canEdit) {
      add({ label: "Comment on the selected words", kid: "comments_panel", run: function () { S.inspector.want("comments"); } });
      add({ label: "Comment on this chapter", run: function () { S.inspector.want("comments", "chapter"); } });
      add({ label: "Show the comments of this chapter", run: function () { S.inspector.open("comments", true); } });
    }
    G = "look";
    add({ label: "Show or hide the details", run: function () { click("#insp-open"); } });
    G = "write";
    // Focus mode: only the text and the formatting bar, the same as its key (js/focus.js).
    add({ label: "Focus mode: only the text and the formatting bar", kid: "focus_mode", run: function () { if (S.focus) S.focus.toggle(); } });
    // Write · Edit (js/mode.js): the label says where the key would go.
    add({ get label() { return S.mode && S.mode.edit ? "Switch to Write view" : "Switch to Edit view"; }, kid: "mode_edit", run: function () { if (S.mode) S.mode.toggle(); } });
    G = "look";
    add({ label: "Show or hide the versions", run: function () { click('.insp-open[data-panel="versions"]'); } });
    add({ label: "Show or hide the underlined names from the Canon", run: function () { if (S.mentions) S.mentions.toggle(); } });
    add({ label: "Show the entry for the name under the cursor", run: function () { if (S.mentions) S.mentions.open(); } });
    // The Canon tab of the inspector: its search, the selected words, or a new entry made from them (js/inspector.js).
    add({ label: "Look up in the Canon", kid: "canon_panel", run: function () { S.inspector.canon(0); } });
    add({ label: "Use the selected words in the Canon", run: function () { S.inspector.canon(1); } });
    add({ label: "New entry from the selected words", run: function () { S.inspector.canon("new"); } });
    G = "revise";
    // Alternatives, ghosts and the stash: each is the same command as its key (js/alts.js).
    [["Add an alternative to the selection", "alt", "alt_add"], ["Next wording of the alternative here", "next"], ["Previous wording of the alternative here", "previous"], ["Show the original wording", "original"],
     ["Ghost the selection", "ghost", "ghost"], ["Revive the ghosted text here", "revive"], ["Send the selection to the stash", "stash", "stash"], ["Play a sound when wordings change, on or off", "sound"]].forEach(function (c) {
      add({ label: c[0], kid: c[2], run: function () { if (S.alts) S.alts.cmd(c[1]); } });
    });
    // The Lab's local checks work with AI off; the writing partner's commands exist only when AI is on for the project.
    if (canEdit) {
      add({ label: "Lab: check this chapter (no AI needed)", run: function () { S.labWant = "check"; if (S.inspector) S.inspector.open("lab", true); } });
      add({ label: "Show the Lab", run: function () { if (S.inspector) S.inspector.open("lab", true); } });
      add({ label: "Lab: next mark", run: function () { if (S.lab) S.lab.step(1); else if (S.inspector) S.inspector.open("lab", true); } });
      add({ label: "Lab: previous mark", run: function () { if (S.lab) S.lab.step(-1); else if (S.inspector) S.inspector.open("lab", true); } });
    }
    G = "partner";
    if (canEdit && write.dataset.ai === "on") {
      [["Ask the writing partner about the selection\u2026", "menu", "ai_menu"], ["Go to the proposal that is waiting", "proposal", "ai_proposal"], ["Rewrite the selection\u2026", "rewrite"], ["Tighten the selection", "tighten"], ["Expand the selection", "expand"], ["Change the tone of the selection\u2026", "tone"],
       ["Give me alternatives for the selection", "alternatives"], ["Chat about this chapter\u2026", "chat"], ["Critique this chapter", "critique"], ["Summarise this chapter into its synopsis", "summary"],
       ["Check this chapter for continuity", "continuity"], ["Look for names that are not in the Canon yet", "extract"], ["Show the reviews", "reviews"]].forEach(function (c) {
        add({ label: c[0], kid: c[2], run: function () { doc.dispatchEvent(new win.CustomEvent("scriobh:ai", { detail: c[1] })); } });
      });
    }
    G = "revise";
    add({ label: "Open Revising", run: function () { if (S.revising) S.revising.open(); } });
    add({ label: "Show the alternatives of this chapter", run: function () { if (S.inspector) S.inspector.open("alts", true); } });
    if (canEdit) add({ label: "Show the stash", run: function () { if (S.inspector) S.inspector.open("stash", true); } });
    G = "look";
    add({ label: "Show who is in this scene", run: function () { if (S.inspector) S.inspector.open("scene", true); } });
    G = "write";
    if (canEdit) add({ label: "Add files to this project\u2026", run: function () { go("/p/" + write.dataset.slug + "/import"); } });
    G = "look";
    add({ label: "Search this project", run: function () { go("/p/" + write.dataset.slug + "/search"); } });
    G = "write";
    // The format bar's own buttons (js/format.js): the same words, and nothing happens where the button is off (Source, a chapter held or read-only).
    if (canEdit) ["undo", "redo"].forEach(function (c) {
      var b = $('#fmtbar [data-cmd="' + c + '"]');
      add({ label: b ? b.dataset.tip : c, kid: c, run: function () {
        if (!b) return;
        if (S.tools) S.tools.update(); // the bar follows the editor a moment late: ask it now
        if (S.alts && S.alts.cmd(c)) return; // the editor is held for a change: it says so
        if (!b.disabled) { b.click(); return; }
        // Off: say why, in the button's own words where it has them (Source), as the tooltip does.
        var ro = $('.scriobh-prose[aria-readonly="true"]'), src = $(".scriobh-source:not([hidden])");
        if (S.toast) S.toast(src ? b.dataset.off : S.write && S.write.locked ? "This chapter is open for writing in another tab, so there is nothing to " + c + " here." : ro ? "This chapter cannot be edited, so there is nothing to " + c + "." : "There is nothing to " + c + " here.");
      } });
    });
    // Add link…: the format bar's Link button, which opens the link box on the selection (js/format.js). Mod+K is the palette, not this.
    if (canEdit) add({ label: M.link || "Add link\u2026", kid: "link", run: function () {
      var b = $('#fmtbar [data-cmd="link"]');
      if (b && !b.disabled) b.click(); else if (S.toast) S.toast(M.nolink || "There is no text to link here.");
    } });
    add({ label: "Show or hide Markdown source", kid: "source", run: function () { if (S.write) S.write.editor.toggleSource(); } });
    if (doc.getElementById("sprint-open")) add({ label: "Start or stop a sprint\u2026", run: function () { click("#sprint-open"); } });
    G = "chapters";
    if (write.dataset.next) add({ label: "Next chapter", kid: "chapter_next", run: function () { go(write.dataset.next); } });
    if (write.dataset.prev) add({ label: "Previous chapter", kid: "chapter_prev", run: function () { go(write.dataset.prev); } });
  }
  // Push now, from anywhere in the writing view: the same route the Git page's button uses, answered as JSON.
  function pushNow() {
    var csrf = ($('meta[name="csrf-token"]') || {}).content || "";
    var say = function (m) { if (S.toast) S.toast(m); };
    win.fetch("/ui/projects/" + write.dataset.project + "/git/push", { method: "POST", credentials: "same-origin", headers: { "X-CSRF-Token": csrf, "X-Scriobh-Fetch": "1", "Content-Type": "application/x-www-form-urlencoded" }, body: "_csrf=" + encodeURIComponent(csrf) }).then(function (r) {
      return r.json().then(function (j) { say(r.ok ? j.message + " Open Git sync to follow it." : ((j.error && j.error.message) || "The push could not be started. Open Git sync to see why.")); }, function () { say("The push could not be started. Open Git sync to see why."); });
    }, function () { say("Could not reach the server."); });
  }
  // The project's own pages, from any page of the project.
  var pm = /^\/p\/([^\/]+)/.exec(win.location.pathname), slug = pm && pm[1];
  if (slug) {
    G = "look";
    add({ label: "Go to the outline", run: function () { go("/p/" + slug + "/outline"); } });
    add({ label: "Go to the goals", run: function () { go("/p/" + slug + "/goals"); } });
    // Each of a project's own pages: the label, and where it is.
    [["Go to the corkboard", "cards"], ["Go to the status board", "board"], ["Go to the entities of this project", "entities"],
     ["Go to the Canon of this project", "canon/open"], ["Go to the people of this project", "people"],
     ["Go to the research of this project", "research"], ["Go to the research board", "research/board"], ["Go to the scratchpad of this project", "scratch"], ["Go to the attachments of this project", "files"], ["Go to the timeline of this project", "timeline"], ["Go to the AI page of this project", "ai"]].forEach(function (p) {
      add({ label: p[0], run: function () { go("/p/" + slug + "/" + p[1]); } });
    });
    add({ label: "Reading mode", run: function () { go("/p/" + slug + "/read" + (write ? "/" + write.dataset.doc : "")); } });
    add({ label: "Go to the editions (imported books) of this project", run: function () { go("/p/" + slug + "/editions"); } });
    G = "write";
    // Compile, on every page of the project; the words an editor would type for it are found by too (export, docx, pdf...).
    if (M.compile) add({ label: M.compile, kw: M.compile_kw, run: function () { go("/p/" + slug + "/compile"); } });
    G = "else";
    if (!write || canEdit) add({ label: "Git sync", run: function () { go("/p/" + slug + "/git"); } });
    if (write && canEdit) add({ label: "Push to Git now", run: function () { pushNow(); } });
    if (!write) add({ label: "Search this project", run: function () { go("/p/" + slug + "/search"); } });
    // A project with a passphrase: lock it now (js/gate.js covers the page and holds what is typed). The words come from the page.
    if (doc.body.dataset.gate) add({ label: doc.body.dataset.gateLockLabel || "", run: function () { click("[data-gate-lock]"); } });
  }
  G = "else";
  if (pal.dataset.writer === "true") {
    add({ label: "Import a folder or zip\u2026", run: function () { go("/import"); } });
    add({ label: "Import from a Git repository\u2026", run: function () { go("/import/git"); } });
  }
  add({ label: "AI providers and settings", run: function () { go("/settings/ai"); } });
  add({ label: "Canons", run: function () { go("/canons"); } });
  if (pal.dataset.writer === "true") add({ label: "New Canon\u2026", run: function () { dialog("/ui/canons/new"); } });
  var cm = /^\/c\/([^\/]+)/.exec(win.location.pathname);
  if (cm) [["Entities of this Canon", "entities"], ["Custom fields of this Canon", "fields"], ["Research of this Canon", "research"],
    ["Research board of this Canon", "research/board"], ["Scratchpad of this Canon", "scratch"], ["Attachments of this Canon", "files"], ["Timeline of this Canon", "timeline"]].forEach(function (p) {
    add({ label: p[0], run: function () { go("/c/" + cm[1] + "/" + p[1]); } });
  });
  G = "look";
  add({ label: "Search every project", run: function () { go("/search"); } });
  G = "else";
  add({ label: "Go to the writing studio", run: function () { go("/studio"); } });
  add({ label: "Writing goals", run: function () { go("/studio/goals"); } });
  G = "look";
  add({ label: "Keyboard shortcuts", kid: "help", run: function () { kbOpen(); } });
  G = "else";
  add({ label: "Settings", run: function () { go("/settings"); } });
  add({ label: "Archived projects", run: function () { go("/?state=archived"); } });
  add({ label: "Trash", run: function () { go("/?state=trashed"); } });
  add({ label: "Sign out", run: function () { var f = $("#signout"); if (f) f.requestSubmit(); } });
  // Chapters of the open project: found by typing, or all listed by the switcher. They are read from the rail each time the palette
  // opens (title, number, status), so a renamed, moved or re-marked chapter is never stale.
  var SL = { idea: "Idea", outline: "Outline", draft: "Draft", revise: "Revise", done: "Done" }, KIND = { short: "short story", blank: "book" };
  function chapters() {
    items = items.filter(function (o) { return o.grp !== "chapter"; });
    if (!write) return;
    (S.tree ? S.tree.chapters() : []).forEach(function (c) {
      add({ grp: "chapter", label: c.label, num: c.num, path: c.sub, st: SL[c.status] || "", here: c.id === write.dataset.doc, kw: ((c.num ? "chapter " + c.num + " " : "") + c.sub).trim(), href: c.href, run: function () { go(c.href); } });
    });
  }
  chapters();
  // The other books are asked for each time the palette opens (archived ones too, marked), so none is stale or missing.
  function loadProjects() {
    var mine = ++fetched;
    fetch("/api/v1/projects?state=all", { credentials: "same-origin", headers: { Accept: "application/json" } }).then(function (r) { return r.ok ? r.json() : null; }).then(function (j) {
      if (!j || mine !== fetched) return;
      items = items.filter(function (o) { return o.grp !== "project"; });
      j.items.forEach(function (p) {
        if (p.trashed || (write && p.id === write.dataset.project) || (slug && (p.slug === slug || p.address === slug))) return;
        add({ grp: "project", label: p.title, sub: (p.archived ? "Archived project \u00b7 " : "") + (KIND[p.kind] || p.kind || "book"), href: p.id, run: function () { go("/p/" + (p.address || p.slug) + (p.last_document_id ? "/d/" + p.last_document_id : "")); } });
      });
      render(true);
    }, function () { /* the commands still work without the list */ });
  }
  // The Canon's entries that the typed words name (a name or another name), asked of the project's entity list a moment after the last
  // key: the same op the drawer's Characters & places search calls. An answer for words no longer typed is dropped, and one that lands
  // never moves the row that is chosen (render keeps it).
  var ents = [], entQ = "", entSeq = 0, entWait = 0, pending = false, EK = { org: "organisation" };
  function askEntries(q) {
    clearTimeout(entWait);
    ents = []; entQ = ""; pending = false;
    ++entSeq;
    if (!write || mode === "switch" || q.length < 2) return;
    pending = true;
    entWait = setTimeout(function () {
      var mine = entSeq;
      fetch("/api/v1/projects/" + write.dataset.project + "/entities?limit=5&q=" + encodeURIComponent(q), { credentials: "same-origin", headers: { Accept: "application/json" } }).then(function (r) { return r.ok ? r.json() : null; }).then(function (j) {
        if (mine !== entSeq) return;
        pending = false; entQ = q;
        ents = ((j && j.items) || []).map(function (e) {
          var al = (e.aliases || []).filter(function (a) { return a.toLowerCase().indexOf(q) >= 0; })[0];
          return { grp: "entry", label: e.name, id: "ent-" + e.id, sub: (EK[e.kind] || e.kind) + (al && e.name.toLowerCase().indexOf(q) < 0 ? " \u00b7 also known as " + al : ""), href: e.id,
            run: function () { S.lookupWant = { entity: e.id }; if (S.inspector) S.inspector.open("canon", true); } };
        });
        render(true);
      }, function () { if (mine === entSeq) { pending = false; render(true); } });
    }, 120);
  }

  // ---- matching and painting ----------------------------------------------------------
  // The query is found whole inside the label (best at the start of a word), or each of its words begins a word of
  // the label. Letters scattered across a long title are not a match; short labels allow it, ranked last.
  function match(label, q, strict) {
    var l = label.toLowerCase(), at = l.indexOf(q), idx = [], i;
    if (at >= 0) {
      for (i = 0; i < q.length; i++) idx.push(at + i);
      return { idx: idx, score: (at === 0 || /[^a-z0-9]/.test(l[at - 1]) ? 0 : 50) + at };
    }
    var starts = [], used = {}, ok = true;
    l.replace(/[a-z0-9\u00c0-\uffff]+/g, function (w, p) { starts.push(p); return w; });
    q.split(/\s+/).filter(Boolean).forEach(function (w) {
      var s = starts.filter(function (p) { return !used[p] && l.substr(p, w.length) === w; })[0];
      if (s === undefined) { ok = false; return; }
      used[s] = 1;
      for (i = 0; i < w.length; i++) idx.push(s + i);
    });
    if (ok && idx.length) return { idx: idx.sort(function (a, b) { return a - b; }), score: 100 + idx[0] };
    // Last and least: letters in order, for a short command only (nw finds New project). A title (a chapter, a book, an entry) never bolds scattered letters.
    if (strict || l.length > 18) return null;
    idx = [];
    for (i = 0; idx.length < q.length && i < l.length; i++) if (l[i] === q.charAt(idx.length)) idx.push(i);
    return idx.length === q.length ? { idx: idx, score: 300 + idx[idx.length - 1] - idx[0] } : null;
  }
  // A command's keywords find it when its label does not: a match ranks after every label match, and no letter is bold.
  function kwMatch(o, q) {
    var k = o.kw && match(o.kw, q, true);
    return k && { idx: [], score: 200 + k.score };
  }
  // The rows come in groups, each with its heading: the chapters first when words are typed (and the Canon's entries before them), then
  // the commands as Write, Revise, Look up and the writing partner, the other books and the rest. The switcher has the chapters and the books.
  var HEAD = { entry: "Characters & places", chapters: "Chapters", write: "Write", revise: "Revise", look: "Look up", partner: "Writing partner", project: "Other books", else: "Elsewhere" };
  var ORDER = ["entry", "chapters", "write", "revise", "look", "partner", "project", "else"], CAP = { chapters: 12, project: 8 };
  var opts = [], activeKey = "", foot = $("#palette-foot"), emptyH = $("#palette-empty-h"), emptyP = $("#palette-empty-p");
  function bucket(o) { return o.grp === "entry" ? "entry" : o.grp === "chapter" ? "chapters" : o.grp === "project" ? "project" : o.cg; }
  function key(o) { return bucket(o) + "|" + o.label + "|" + (o.href || ""); }
  function span(cls, text) { var e = doc.createElement("span"); e.className = cls; e.textContent = text; return e; }
  function row(o, idx) {
    var li = doc.createElement("div"), lab = span("cmd-label", ""), set = {}, run = "", bold = false;
    li.id = o.id; li.setAttribute("role", "option");
    if (mode === "switch" && o.grp === "chapter" && o.num) lab.append(span("cmd-num", o.num), " "); // the space is for a screen reader and for copied text
    (idx || []).forEach(function (n) { set[n] = 1; });
    function flush() {
      if (!run) return;
      if (bold) { var b = doc.createElement("b"); b.textContent = run; lab.appendChild(b); } else lab.appendChild(doc.createTextNode(run));
      run = "";
    }
    for (var i = 0; i < o.label.length; i++) { if (!!set[i] !== bold) { flush(); bold = !!set[i]; } run += o.label[i]; }
    flush();
    li.appendChild(lab);
    var sub = o.grp === "chapter" ? (mode === "switch" ? [o.st, o.here ? "you are here" : ""] : [o.num, o.path]).filter(Boolean).join(" \u00b7 ") : o.sub;
    if (sub || o.kid) li.appendChild(span("cmd-key", sub || K(o.kid)));
    return li;
  }
  function render(keep) {
    var q = input.value.trim().toLowerCase(), by = {}, sw = mode === "switch", want = -1;
    items.forEach(function (o, n) {
      var m;
      if (sw ? !o.grp : o.grp && !q) return; // the switcher lists chapters and books; the palette lists its commands, and these when words are typed
      m = q ? (match(o.label, q, !!o.grp) || kwMatch(o, q)) : { idx: [], score: n };
      if (m) (by[bucket(o)] = by[bucket(o)] || []).push({ o: o, m: m });
    });
    if (q && !sw) ents.forEach(function (o, n) { (by.entry = by.entry || []).push({ o: o, m: match(o.label, q, true) || { idx: [], score: n } }); });
    shown = []; opts = [];
    var frag = doc.createDocumentFragment();
    var best = function (b) { return Math.min.apply(null, by[b].map(function (x) { return x.m.score; })); };
    // With words typed the Canon's entries stay first and the other groups go by how well their best row matches (the groups' own
    // order breaks a tie), so the best match is the first row whichever group it is in.
    ORDER.filter(function (b) { return by[b]; }).sort(function (a, b) { return q && a !== b ? (a === "entry" ? -1 : b === "entry" ? 1 : best(a) - best(b)) : 0; }).forEach(function (b) {
      var hits = by[b];
      if (q) hits.sort(function (x, y) { return x.m.score - y.m.score || (x.o.grp ? 0 : 1) - (y.o.grp ? 0 : 1); });
      if (q && CAP[b]) hits = hits.slice(0, CAP[b]);
      var g = doc.createElement("div"), h = span("eyebrow", sw && b === "chapters" ? "This book" : sw && b === "project" && !write ? "Books" : HEAD[b]);
      h.id = "ph-" + b; g.setAttribute("role", "group"); g.setAttribute("aria-labelledby", h.id);
      g.appendChild(h);
      hits.forEach(function (x) { var r = row(x.o, x.m.idx); g.appendChild(r); shown.push(x.o); opts.push(r); });
      frag.appendChild(g);
    });
    list.replaceChildren(frag);
    empty.hidden = shown.length > 0 || pending;
    emptyH.textContent = sw ? "No chapter or book matches" : "No command matches";
    emptyP.textContent = sw ? "Try part of a title." : "Try a name, a chapter or the first word of a command. Names and chapters of this book are found here too.";
    if (keep && activeKey) shown.forEach(function (o, n) { if (key(o) === activeKey) want = n; }); // the row that was chosen stays chosen
    if (want < 0 && !keep && sw && !q) shown.forEach(function (o, n) { if (o.here && want < 0) want = n; }); // the switcher starts on this chapter
    select(want >= 0 ? want : shown.length ? 0 : -1);
  }
  function select(n) {
    active = n;
    opts.forEach(function (li) { li.removeAttribute("aria-selected"); });
    var li = opts[n];
    activeKey = shown[n] ? key(shown[n]) : "";
    if (li) { li.setAttribute("aria-selected", "true"); input.setAttribute("aria-activedescendant", li.id); (li.previousElementSibling.classList.contains("eyebrow") ? li.previousElementSibling : li).scrollIntoView({ block: "nearest" }); } // a group's first row brings its heading with it
    else input.removeAttribute("aria-activedescendant");
  }

  // ---- opening, running ------------------------------------------------------------------
  function open(m) {
    if ($("dialog[open]:not(#palette)")) return;
    if (pal.open) { pal.close(); return; }
    shut();
    mode = m || "";
    chapters();
    returnTo = doc.activeElement;
    // The editor reads a key's change of selection a moment after the key: take it in now, before the palette has the
    // focus, so a command run from here (Add link…) acts on the words that were selected, all of them.
    var ev = S.write && S.write.editor && S.write.editor.view;
    if (ev && ev.dom.contains(returnTo) && ev.domObserver) ev.domObserver.flush();
    // A text box loses its caret when the dialog takes the page inert; it gets it back on close.
    caret = returnTo && returnTo.selectionStart != null ? [returnTo.selectionStart, returnTo.selectionEnd] : null;
    input.value = "";
    input.setAttribute("aria-expanded", "true");
    input.placeholder = mode === "switch" ? "Go to a chapter or a book" : write ? "Type a command, a name or a chapter" : "Type a command";
    input.setAttribute("aria-label", mode === "switch" ? "Go to" : "Command");
    foot.textContent = "\u2191 \u2193 to move \u00b7 \u21b5 to " + (mode === "switch" ? "go there" : "run") + " \u00b7 esc to close";
    askEntries("");
    loadProjects();
    render();
    pal.showModal();
    // Focused without the ring (batch A, card 2): the caret says typing goes here, and the ring is for focus a key moves to.
    input.blur(); input.focus({ focusVisible: false });
  }
  function run(o) {
    if (!o) return;
    var back = returnTo;
    pal.close();
    if (back && back.isConnected) { back.focus({ preventScroll: true }); if (caret) back.setSelectionRange(caret[0], caret[1]); }
    o.run();
  }
  input.addEventListener("input", function () { askEntries(input.value.trim().toLowerCase()); render(); });
  input.addEventListener("keydown", function (e) {
    if (e.isComposing || e.keyCode === 229) return;
    var n = shown.length;
    if (e.key === "ArrowDown") { e.preventDefault(); if (n) select((active + 1) % n); }
    else if (e.key === "ArrowUp") { e.preventDefault(); if (n) select((active - 1 + n) % n); }
    else if (e.key === "Home") { e.preventDefault(); if (n) select(0); }
    else if (e.key === "End") { e.preventDefault(); if (n) select(n - 1); }
    else if (e.key === "Enter") { e.preventDefault(); run(shown[active]); }
  });
  list.addEventListener("click", function (e) { var li = e.target.closest("[role=option]"); if (li) run(shown[opts.indexOf(li)]); });
  list.addEventListener("pointermove", function (e) {
    var li = e.target.closest("[role=option]"), n = li ? opts.indexOf(li) : -1;
    if (n >= 0 && n !== active) select(n);
  });
  var down = false;
  pal.addEventListener("pointerdown", function (e) { down = e.target === pal; });
  pal.addEventListener("click", function (e) { if (e.target === pal && down) pal.close(); });
  pal.addEventListener("close", function () {
    input.setAttribute("aria-expanded", "false");
    if (returnTo && returnTo.isConnected && (!doc.activeElement || doc.activeElement === doc.body)) returnTo.focus({ preventScroll: true });
  });
  doc.addEventListener("keydown", function (e) {
    // Mod+K is the palette on every page, the editor included; the link command has its own chord, Alt+Shift+K (F-063). Mod+Shift+P also opens it.
    if (e.defaultPrevented || !(e.ctrlKey || e.metaKey) || e.altKey) return;
    var k = e.key.toLowerCase();
    // Mod+/ also opens it: Firefox keeps Mod+Shift+P for private windows.
    if (e.shiftKey) { if (k === "p") { e.preventDefault(); open(""); } return; }
    if (k === "/") { e.preventDefault(); open(""); return; }
    if (k === "k") { e.preventDefault(); open(""); }
    else if (k === "o") { e.preventDefault(); open("switch"); }
  });
  doc.addEventListener("click", function (e) {
    if (e.target.closest("[data-palette-open]")) open("");
    else if (e.target.closest("[data-kb-open]")) { e.preventDefault(); kbOpen(); }
  });
  // ---- the shortcuts window (F-1250) ----------------------------------------------------------------------------------------
  // The fragment is fetched on first use and kept for the page, so a page that never opens it pays nothing. It goes into the page's
  // own #dialog, fetched here and not with htmx: a sign-in redirect must never replace the page or the text in it (the shell would
  // navigate), so anything but a plain answer is a toast.
  // The window's code is js/shortcuts.js, fetched when the window is first asked for (the header icon says where it is), so a page that
  // never opens it does not carry it.
  var kbLoading = false;
  function kbOpen() {
    var here = $("[data-kb-src]"), sc;
    if (S.kbwin) { S.kbwin(); return; }
    if (!here || kbLoading) return;
    kbLoading = true;
    sc = doc.createElement("script");
    sc.src = here.dataset.kbSrc;
    sc.onload = function () { kbLoading = false; if (S.kbwin) S.kbwin(); };
    sc.onerror = function () { kbLoading = false; if (S.toast) S.toast(here.dataset.none); };
    doc.head.appendChild(sc);
  }
  // :popover-open is not a selector every browser has: where it throws there is nothing to close.
  function shut() { try { doc.querySelectorAll("[popover]:popover-open").forEach(function (p) { p.hidePopover(); }); } catch (e) { /* none open */ } }
  if (navigator.keyboard && navigator.keyboard.getLayoutMap) navigator.keyboard.getLayoutMap().then(function (m) {
    layout = m;
    if (S.kbskin) S.kbskin($("#dialog-body"));
    // the format bar's tooltips were written before the layout was known
    Array.prototype.forEach.call(doc.querySelectorAll(".tb[data-keys]"), function (b) { if (b.title === b.dataset.on) b.title = b.dataset.on = b.dataset.tip + " (" + keyText(b.dataset.keys) + ")"; });
  }, function () { /* the US letters */ });
  // ? opens it from anywhere that is not typing: in the editor it is a question mark, and the way in there is the palette or the icon.
  doc.addEventListener("keydown", function (e) {
    var t = e.target;
    // AltGr is Control and Alt together on Windows: a ? made with it is still a ?
    var ag = e.getModifierState && e.getModifierState("AltGraph");
    if (e.key !== "?" || e.defaultPrevented || e.metaKey || e.repeat || (!ag && (e.ctrlKey || e.altKey)) || !t || t.isContentEditable || (t.closest && t.closest("input, textarea, select, [role=textbox], [role=combobox]"))) return;
    e.preventDefault();
    kbOpen();
  });
  // ---- the export dialog: fetch the file, so the page can say what was recorded -----------------------------
  doc.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.matches || !f.matches("form[data-download]")) return;
    e.preventDefault();
    var status = $("#export-status", f), btn = $("button[type=submit]", f), csrf = ($('meta[name="csrf-token"]') || {}).content || "";
    var fail = function (m) { status.textContent = m; status.hidden = false; };
    btn.disabled = true;
    status.hidden = true;
    fetch(f.action, { method: "POST", credentials: "same-origin", headers: { "X-CSRF-Token": csrf, "X-Scriobh-Fetch": "1", "Content-Type": "application/x-www-form-urlencoded" }, body: new URLSearchParams(new FormData(f)) })
      .then(function (r) {
        if (!r.ok) {
          return r.json().then(function (j) { throw new Error(r.status === 401 ? "Signed out. Sign in in another tab, then try again." : (j && j.error && j.error.message) || "The export did not go through."); },
            function () { throw new Error("The export did not go through."); });
        }
        var n = r.headers.get("X-Export-Documents"), id = r.headers.get("X-Export-Id");
        var name = (/filename="?([^";]+)"?/i.exec(r.headers.get("Content-Disposition") || "") || [])[1] || "export";
        return r.blob().then(function (b) {
          var a = doc.createElement("a");
          a.href = URL.createObjectURL(b);
          a.download = name;
          doc.body.appendChild(a);
          a.click();
          a.remove();
          setTimeout(function () { URL.revokeObjectURL(a.href); }, 5000);
          var left = r.headers.get("X-Export-Skipped"), note = left && f.dataset.skipped ? " " + f.dataset.skipped.split("{n}").join(left) : "";
          if (S.toast) S.toast("Exported " + n + (n === "1" ? " document" : " documents") + ". Recorded with a manifest (" + id + ")." + note);
          var d = $("#dialog");
          if (d && d.open) d.close();
        });
      })
      .catch(function (err) { fail(err.message || "Could not reach the server. Nothing was changed."); })
      .then(function () { btn.disabled = false; });
  });
  var hint = $("[data-mod]");
  if (hint && mac) hint.textContent = "⌘";
  S.palette = { open: open };
  S.keys = { text: keyText, mac: mac, map: KM, hints: kh, letter: letter, shut: shut, write: write };
})();
