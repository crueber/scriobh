// Edit mode: the margin of every mark (I6, part B).
(function () {
  "use strict";
  var doc = document, win = window, S = win.scriobh, W = S && S.write, E = win.scriobhEditor, body = doc.body, box = doc.getElementById("write"), paper = doc.getElementById("paper");
  if (!W || !E || !box || !paper || !W.editor || !W.editor.view || S.editm) return;
  var ed = W.editor, view = ed.view, prose = view.dom, api = W.api, P = W.cfg.project, DOC = W.cfg.id, SLUG = W.cfg.slug, proj = "/api/v1/projects/" + P;
  var GAP = 10, LEAD = 17, M = {};
  try { M = JSON.parse((doc.getElementById("editm-msg") || { dataset: {} }).dataset.msg || "{}"); } catch (e) { M = {}; }
  function T(k, d, v) { var s = M[k] || d; return v ? s.replace(/\{([a-zA-Z0-9_]+)\}/g, function (m, p) { return p in v ? String(v[p]) : m; }) : s; }
  function el(tag, cls, text) { var e = doc.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function words(s) { return (String(s).match(/[^\s]+/g) || []).length; }
  function say(m) { var l = doc.getElementById("live"); if (l) { l.textContent = ""; win.setTimeout(function () { l.textContent = m; }, 40); } }
  function note(m) { if (S.toast) S.toast(m); else say(m); }
  var sheet = null;
  try { sheet = new win.CSSStyleSheet(); } catch (e) { return; }
  var KIND = { character: "Character", place: "Place", item: "Item", org: "Organisation", concept: "Concept" };
  // The kinds the Show in the margin card lists: its letters, its sample and its words.
  var KINDS = [["E", "names", "Names"], ["W", "wordings", "Other wordings"], ["C", "comments", "Comments"], ["S", "suggestions", "Suggestions"], ["G", "greyed", "Greyed out"], ["L", "checks", "Checks"]];
  var LAB = { long_sentence: ["L", "Long sentence"], hedge_words: ["H", "Hedge word"], punctuation_fix: ["P", "Punctuation"], convoluted_sentence: ["T", "Tangled sentence"], tone_mismatch: ["N", "Tone"], trim_filler: ["R", "Filler"], trim_adverbs: ["R", "Adverb"], trim_repetition: ["R", "Repetition"], trim_dialogue_tags: ["R", "Dialogue tag"] };
  var on = false, set = null, setDoc = null, notes = [], hide = {}, openKey = "", sig = "", timer = 0, lastKey = 0, obs = null, top = null, listed = null, nobs = null;
  var data = { ment: null, cm: {}, lab: {}, sug: [], nofit: 0 }, loaded = false;
  view.dom.addEventListener("keydown", function () { lastKey = Date.now(); }, true);

  // ---- where the marks are ---------------------------------------------------------------------------------------------
  function current() {
    if (!set) return null;
    if (setDoc !== view.state.doc) { set = ed.alts.mapSet(set, setDoc, view.state.doc); setDoc = view.state.doc; }
    return set;
  }
  function decorFn() { return on ? current() : null; }
  function span(els) {
    var a = Infinity, b = -Infinity;
    els.forEach(function (e) { try { var f = view.posAtDOM(e, 0), t = view.posAtDOM(e, e.childNodes.length); if (f < a) a = f; if (t > b) b = t; } catch (x) { /* not in the text */ } });
    return a < b ? { from: a, to: b } : null;
  }
  function group(sel, attr) { var g = {}; [].forEach.call(prose.querySelectorAll(sel), function (e) { var k = e.getAttribute(attr) || ""; (g[k] = g[k] || []).push(e); }); return g; }
  function bodyOf(md) { var t = md.replace(/\n+$/, ""), i = t.lastIndexOf("\n"), l = i >= 0 ? t.slice(i + 1) : t; return l.indexOf("<!-- scriobh:alts ") === 0 ? md.slice(0, md.lastIndexOf(l)) : md; }
  // The server's places (offsets in the saved text) as the editor's positions, block by block (the stored text has lost the spaces a paragraph starts and ends with).
  function place(rs) {
    var live = rs.filter(Boolean);
    if (!live.length || !ed.alts) return rs.map(function () { return null; });
    var blocks = [], cum = 0, got = ed.alts.rangesOf(bodyOf(W.serverMd), live), j = 0, out = rs.map(function (r) { return r ? got[j++] : null; });
    view.state.doc.descendants(function (n, pos) {
      if (!n.isTextblock) return true;
      var l = 0, tr = 0;
      if (!n.type.spec.code) { var tx = n.textBetween(0, n.content.size, "", "￼"); l = (/^[ \t]+/.exec(tx) || [""])[0].length; tr = l === tx.length ? 0 : (/[ \t]+$/.exec(tx) || [""])[0].length; }
      blocks.push({ pcs: pos + 1 - cum, add: cum + l }); cum += l + tr;
      return false;
    });
    function at(p) { var lo = 0, hi = blocks.length - 1, k = -1; while (lo <= hi) { var mid = (lo + hi) >> 1; if (blocks[mid].pcs <= p) { k = mid; lo = mid + 1; } else hi = mid - 1; } return k < 0 ? p : p + blocks[k].add; }
    return out.map(function (r) { return r && { from: at(r.from), to: at(r.to) }; });
  }
  function textOf(a, b) { return view.state.doc.textBetween(a, b, "", "￼"); }
  // Every mark of the chapter, in the text's order: { g: kind letter, l: its key letter, id, from, to, d: what its note needs }.
  function marks() {
    var out = [], g, saved = !W.unsaved();
    var occ = [], last = null, seen = {}, cnt = {};
    [].forEach.call(prose.querySelectorAll(".mention"), function (e) {
      var k = e.getAttribute("data-mention"), r = span([e]);
      if (!r) return;
      if (last && last.k === k && r.from <= last.to) last.to = Math.max(last.to, r.to); else { last = { k: k, from: r.from, to: r.to }; occ.push(last); }
    });
    occ.forEach(function (o) { cnt[o.k] = (cnt[o.k] || 0) + 1; });
    occ.forEach(function (o) { if (!seen[o.k]) { seen[o.k] = 1; out.push({ g: "E", l: "E", id: "E" + o.k, from: o.from, to: o.to, d: Number(o.k), n: cnt[o.k] }); } });
    if (S.alts && S.alts.marksOf) S.alts.marksOf().forEach(function (m) { if (m.to > m.from) out.push({ g: "W", l: "W", id: m.id, from: m.from, to: m.to }); });
    g = group(".cm-mark", "data-cm");
    Object.keys(g).forEach(function (k) { var r = span(g[k]); if (r) out.push({ g: "C", l: "C", id: k, from: r.from, to: r.to }); });
    var gh = {};
    [].forEach.call(prose.querySelectorAll(".scriobh-ghost"), function (e) { var b = e.closest("p, li, h1, h2, h3, h4, h5, h6, blockquote"); if (!b) return; var i = [].indexOf.call(prose.querySelectorAll("p, li, h1, h2, h3, h4, h5, h6, blockquote"), b); (gh[i] = gh[i] || []).push(e); });
    Object.keys(gh).forEach(function (k) { var r = span(gh[k]); if (r) out.push({ g: "G", l: "G", id: "G" + k, from: r.from, to: r.to }); });
    if (saved && ed.alts) {
      var open = Object.keys(data.lab).map(function (k) { return data.lab[k]; }).filter(function (m) { return m.anchor && m.anchor.state === "placed"; }), rs = place(open.map(function (m) { return { start: m.anchor.start, end: m.anchor.end }; }));
      open.forEach(function (m, i) { var r = rs[i]; if (r && r.to > r.from && textOf(r.from, r.to) === (m.quote || textOf(r.from, r.to))) out.push({ g: "L", l: (LAB[m.kind] || ["L"])[0], id: m.id, from: r.from, to: r.to }); });
      marksS(out);
    }
    out.sort(function (a, b) { return a.from - b.from || a.to - b.to; });
    var n = {};
    out.forEach(function (a) { n[a.l] = (n[a.l] || 0) + 1; a.key = a.l + n[a.l]; });
    return out;
  }
  // Suggestions: each change of an open one where the saved text puts it, checked against the words that stand there; one that does not fit is counted, not drawn.
  function plainish(t) { return String(t || "").replace(/[*_~`]/g, ""); }
  function marksS(out) {
    var open = data.sug, rs = [], at = [];
    data.nofit = 0;
    var md = bodyOf(W.serverMd);
    // a suggestion the text has moved on from is found again by its words, if they are there once (as Accept finds them)
    open.forEach(function (sg, i) { sg.changes.forEach(function (c) { var f = sg.stale && c.original ? md.indexOf(c.original) : -1; rs.push(sg.stale ? (c.start !== c.end && f >= 0 && md.indexOf(c.original, f + 1) < 0 ? { start: f, end: f + c.original.length } : null) : { start: c.start, end: c.end }); at.push(i); }); });
    var pl = place(rs), mine = open.map(function () { return []; }), bad = {}, k = 0;
    open.forEach(function (sg, i) {
      sg.changes.forEach(function (c) {
        var r = pl[k++];
        if (r && (c.start === c.end ? r.from === r.to : r.to > r.from && plainish(textOf(r.from, r.to)) === plainish(c.original))) mine[i].push({ c: c, r: r }); else bad[i] = 1;
      });
    });
    open.forEach(function (sg, i) {
      if (bad[i] || !mine[i].length) { data.nofit++; return; }
      var f = mine[i][0].r;
      out.push({ g: "S", l: "S", id: sg.id, from: f.from, to: f.to, d: { sg: sg, rs: mine[i] } });
    });
  }

  // ---- what each note says ---------------------------------------------------------------------------------------------
  function live(key) { var s = current(), f = s && s.find().filter(function (d) { return d.spec && d.spec.id === key; })[0]; return f ? { from: f.from, to: f.to } : null; }
  function selectKey(key) { var r = live(key); if (r) { ed.alts.select(r.from, r.to); view.focus(); } return r; }
  function short(t) { return t.length > 28 ? t.slice(0, 27) + "…" : t; }
  function whoOf(a) { return !a || !a.name ? "" : a.kind === "link" ? T("link_name", "{name} (from a link)", { name: a.name }) : a.kind === "label" ? T("word_name", "{name} (from a Word file)", { name: a.name }) : a.name; }
  function altRun(fn) { if (S.alts && S.alts.run) return S.alts.run(fn); note(T("could_not", "That did not work. Nothing was changed.")); return Promise.resolve(null); }
  function describe(a) {
    var m, t = textOf(a.from, a.to);
    if (a.g === "E") {
      var it = data.ment && data.ment[a.d], b = it && it.entity, n = a.n;
      return { kl: T("k_name", "Name"), ks: b ? b.name : t, ke: b ? KIND[b.kind] || b.kind : "", p: [b ? b.summary || T("no_summary", "No summary yet.") : T("name_wait", "The Canon entry is on its way.")],
        q: b ? (it.ambiguous ? T("ambiguous", "These words could also mean another entity.") : n === 1 ? T("named_1", "Named once in this chapter.") : T("named_n", "Named {n} times in this chapter.", { n: n })) : "", mk: String(a.d),
        acts: b ? [{ t: T("open_panel", "Open in the panel"), a: "panel", x: b.id, go: 1 }, { t: T("open_entry", "Open the entry page"), href: "/p/" + SLUG + "/e/" + b.id }] : [] };
    }
    if (a.g === "W") {
      var al = S.alts && S.alts.items.filter(function (x) { return x.id === a.id; })[0], vs = al ? al.variants : [], cur = al && al.chosen_variant_id;
      return { kl: T("k_wording", "Wordings"), ks: t, ke: vs.length ? vs.filter(function (v) { return v.id !== cur; }).map(function (v) { return v.text; }).join(", ") : "", p: [T("wording_line", "{n} wordings. The words in the text now are the one in use.", { n: vs.length })],
        vs: vs.map(function (v) { return { t: v.text, on: v.id === cur, id: v.id }; }), x: a.id, acts: [{ t: T("all_wordings", "All wordings…"), a: "revising", x: "alts" }] };
    }
    if (a.g === "C") {
      var th = data.cm[a.id], first = th ? th.body : "", who = whoOf(th && th.author);
      return { kl: T("k_comment", "Comment"), ks: who ? who + " · " + first : T("comment_wait", "Open the thread"), p: th ? [first] : [], h: who, q: th && th.replies && th.replies.length ? T("replies_n", "{n} replies.", { n: th.replies.length }) : "",
        acts: [{ t: T("reply", "Reply"), a: "thread", x: a.id, go: 1 }].concat(th && th.can_resolve ? [{ t: T("dealt", "Dealt with"), a: "resolve", x: a.id }] : [], [{ t: T("show_text", "Show in the text"), a: "select", x: a.key }]) };
    }
    if (a.g === "G") {
      var nw = words(t);
      return { kl: T("k_greyed", "Greyed out"), ks: T("greyed_sum", "{n} words, not counted", { n: nw }), p: [T("greyed_line", "Still in the chapter, in quieter ink. It is never deleted and never counted.")],
        acts: W.cfg.canEdit ? [{ t: T("bring_back", "Bring back"), a: "revive", x: a.key, go: 1 }, { t: T("put_aside", "Put aside"), a: "stash", x: a.key }] : [] };
    }
    if (a.g === "S") {
      var sg = a.d.sg, who = whoOf(sg.author), c0 = sg.changes[0], when = new Date(sg.created_at).toLocaleDateString(undefined, { day: "numeric", month: "long" });
      var sum = sg.changes.length > 1 ? T("changes_n", "{n} changes", { n: sg.changes.length }) : !c0.text ? T("cut", "cut “{t}”", { t: short(plainish(c0.original)) }) : c0.start === c0.end ? T("adds", "adds “{t}”", { t: short(plainish(c0.text)) }) : T("swaps", "“{o}” → “{t}”", { o: short(plainish(c0.original)), t: short(plainish(c0.text)) });
      return { kl: T("k_suggestion", "Suggestion"), ks: who + " · " + sum, h: who + " · " + when, sw: a.d.rs.map(function (x) { return { o: plainish(x.c.original), i: plainish(x.c.text) }; }), p: [sg.note || ""],
        acts: W.cfg.canEdit ? [{ t: T("accept", "Accept"), a: "sug", x: sg.id, btn: 1, go: 1 }, { t: T("dismiss", "Dismiss"), a: "sugno", x: sg.id, btn: 1 }] : [] };
    }
    m = data.lab[a.id];
    var nm = (LAB[m && m.kind] || ["L", "Check"])[1];
    return { kl: nm, ks: m ? m.reason || m.quote : "", p: [m ? m.reason || "" : ""], acts: !m ? [] : (m.action && m.action !== "none" ? [{ t: T("accept", "Accept"), a: "lab", x: m.id, go: 1 }] : [{ t: T("resolve", "Resolve"), a: "lab", x: m.id, go: 1 }]).concat([{ t: T("dismiss", "Dismiss"), a: "labdismiss", x: m.id }, { t: T("open_lab", "Open in the Lab"), a: "revising", x: "lab" }]) };
  }
  function act(a, n) {
    var x = a.x, base = "/api/v1/projects/" + P;
    if (a.a === "panel") { S.lookupWant = { entity: x }; if (S.inspector) S.inspector.open("canon", false); return; }
    if (a.a === "revising") { if (S.revising) S.revising.open(x); return; }
    if (a.a === "thread") { var m = prose.querySelector('.cm-mark[data-cm="' + x + '"]'); if (m) m.dispatchEvent(new win.MouseEvent("click", { bubbles: true })); return; }
    if (a.a === "select") { selectKey(x); return; }
    if (a.a === "resolve") { api("POST", base + "/comments/" + x + "/resolve", {}).then(function (r) { if (r.ok) { refreshSoon(); win.setTimeout(function () { if (S.cmarks) S.cmarks.refresh(); }, 300); } else note(T("could_not", "That did not work. Nothing was changed.")); }); return; }
    if (a.a === "revive") { if (selectKey(x) && S.alts) S.alts.reviveSelection(); return; }
    if (a.a === "stash") { if (selectKey(x) && S.alts) S.alts.cmd("stash"); return; }
    if (a.a === "choose") { if (S.alts) S.alts.choose(n.x, x).then(function () { win.setTimeout(refreshSoon, 400); }); return; }
    if (a.a === "lab") { altRun(function (rev, tab) { return api("POST", base + "/ai/lab/accept", { document_id: DOC, mark_id: x, base_revision: rev, tab_id: tab }); }).then(function (r) { if (r && r.ok) saved(); }); return; }
    if (a.a === "labdismiss") { api("POST", base + "/ai/lab/dismiss", { document_id: DOC, mark_ids: [x] }).then(function (r) { if (r.ok) { delete data.lab[x]; sig = ""; scan(); saved(); } else note(T("could_not", "That did not work. Nothing was changed.")); }); return; }
    if (a.a === "sug") { altRun(function (rev, tab) { return api("POST", base + "/suggestions/" + x + "/accept", { base_revision: rev, tab_id: tab }); }).then(function (r) { if (r && r.ok) { say(T("accepted", "Accepted. It is one step in the chapter’s versions.")); saved(); } }); return; }
    if (a.a === "sugno") { api("POST", base + "/suggestions/" + x + "/reject", {}).then(function (r) { if (r.ok) { data.sug = data.sug.filter(function (q) { return q.id !== x; }); sig = ""; scan(); say(T("dismissed", "Dismissed. The text was not changed.")); } else note(T("could_not", "That did not work. Nothing was changed.")); }); return; }
    if (S.editmAct) S.editmAct(a, n);
  }
  // The page's own nudge to the scripts that redraw after a save (the Lab's marks, the comments', the names').
  function saved() { doc.dispatchEvent(new win.CustomEvent("scriobh:saved", { detail: {} })); refreshSoon(); }

  // ---- one note --------------------------------------------------------------------------------------------------------
  function button(a, n) {
    if (a.href) { var l = el("a", "", a.t); l.href = a.href; return l; }
    var b = el("button", a.btn ? "btn small" + (a.go ? " solid" : "") : a.go ? "go" : "", a.t); b.type = "button";
    if (a.off) b.disabled = true; else b.addEventListener("click", function () { act(a, n); });
    return b;
  }
  function noteDOM(n) {
    var d = el("details", "mn"), s = el("summary"), ks = el("span", "ks", n.ks), b = el("div", "mbody");
    d.id = "em-n" + n.key; d.contentEditable = "false"; d.dataset.key = n.key; d.dataset.id = n.id; d.dataset.k = n.g; if (n.mk) d.dataset.mk = n.mk;
    if (n.ke) ks.append(" ", el("em", "", "· " + n.ke));
    s.append(el("span", "kk", n.key), el("span", "kl", n.kl), ks, el("span", "kx"));
    s.lastChild.setAttribute("aria-hidden", "true");
    d.append(s, b);
    if (n.h) b.append(el("p", "nh", n.h));
    (n.p || []).forEach(function (t) { if (t) b.append(el("p", "", t)); });
    if (n.sw) n.sw.forEach(function (w) { var q = el("p", "swap"); if (w.o) q.append(el("s", "", w.o)); if (w.o && w.i) q.append(" "); if (w.i) q.append(el("u", "", w.i)); b.append(q); });
    if (n.q) b.append(el("p", "q", n.q));
    if (n.vs) { var ul = el("div", "wl"); n.vs.forEach(function (v) { var r = el("div", v.on ? "i sel" : "i"); r.append(el("span", "", v.t)); if (v.on) r.append(el("small", "", T("in_text", "in the text now"))); else if (W.cfg.canEdit) r.append(button({ t: T("use_this", "Use this"), a: "choose", x: v.id }, n)); ul.append(r); }); b.append(ul); }
    if (n.acts && n.acts.length) {
      var na = el("div", "na"), bt = el("div", "btns");
      n.acts.forEach(function (a) { (a.btn ? bt : na).append(button(a, n)); });
      if (bt.firstChild) b.append(bt);
      if (na.firstChild) b.append(na);
    }
    if (openKey === n.id) d.open = true;
    return d;
  }
  // ---- the decorations -------------------------------------------------------------------------------------------------
  function build(list) {
    var decos = [], D = E.Decoration, d = view.state.doc, lvl = {};
    notes = [];
    list.forEach(function (a) {
      var n = describe(a), $f = d.resolve(a.from), lv;
      n.key = a.key; n.g = a.g; n.id = a.id; notes.push(n);
      if (a.g === "S") a.d.rs.forEach(function (x) {
        if (x.r.to > x.r.from) decos.push(D.inline(x.r.from, x.r.to, { class: "em-sd" }));
        if (x.c.text) decos.push(D.widget(x.r.to, function () { var m = el("span", "em-si"); m.contentEditable = "false"; m.setAttribute("aria-hidden", "true"); return m; }, { side: 1, key: "si" + a.id + x.r.to, ignoreSelection: true }));
      });
      if (a.g === "G") decos.push(D.node($f.before($f.depth), $f.after($f.depth), { class: "em-bar em-g", "data-key": a.key }, { id: a.key }));
      else {
        lv = lvl[a.from] = (lvl[a.from] || 0) + 1;
        decos.push(D.inline(a.from, a.to, a.g === "L" ? { class: "em-k em-lab", "data-k": "L", "data-l": a.l } : { class: "em-k" }, { id: a.key }));
        decos.push(D.widget(a.from, function () { var k = el("span", "em-key" + (lv > 1 ? " k2" : "")); k.dataset.key = a.key; k.dataset.k = a.g; k.contentEditable = "false"; k.setAttribute("aria-hidden", "true"); return k; }, { side: -1, key: "k" + a.key + lv, ignoreSelection: true }));
      }
      decos.push(D.widget($f.end(), function () { return noteDOM(n); }, { side: 1, key: "n" + a.key + JSON.stringify([n.kl, n.ks, n.ke, n.p, n.q, n.vs, n.acts && n.acts.map(function (x) { return x.t; })]), stopEvent: function () { return true; }, ignoreSelection: true }));
    });
    set = E.DecorationSet.create(d, decos); setDoc = d;
  }
  function scan() {
    win.clearTimeout(timer);
    if (!on) return;
    if (!S.margin) { W.lazy(box.dataset.marginSrc, "margin", function () { soon(0); }); return; } // no note is drawn before the placer is there to put it
    if (W.unsaved() || Date.now() - lastKey < 1200) { timer = win.setTimeout(scan, 1200); return; }
    if (doc.getElementById("cmp-page")) { win.requestAnimationFrame(lay); return; } // the text is held read only: its marks wait
    var list = marks(), s = list.map(function (a) { return a.key + a.id + ":" + a.from + "-" + a.to; }).join(" ") + "|" + JSON.stringify(data.lab) + JSON.stringify(data.cm) + data.sug.map(function (q) { return q.id + q.stale; }).join() + "|" + data.nofit + (S.alts ? S.alts.items.length : "") + JSON.stringify((S.alts && S.alts.items || []).map(function (x) { return x.chosen_variant_id; })) + (data.ment ? data.ment.length : "");
    paper.classList.toggle("em-beside", geo().beside);
    if (s !== sig) { sig = s; build(list); S.decorate(ed, "editm", decorFn); }
    card(list);
    win.requestAnimationFrame(lay);
  }
  function soon(ms) { win.clearTimeout(timer); timer = win.setTimeout(scan, ms || 300); }
  function refreshSoon() { win.clearTimeout(refreshSoon.t); refreshSoon.t = win.setTimeout(load, 700); }

  // ---- the data behind the notes ---------------------------------------------------------------------------------------
  function load() {
    var jobs = [
      api("GET", "/api/v1/docs/" + DOC + "/mentions?spans=true").then(function (r) { if (r.ok && r.json) data.ment = r.json.items || []; })
    ];
    if (W.cfg.canEdit) jobs.push(api("GET", proj + "/comments?document_id=" + encodeURIComponent(DOC) + "&plain=true&status=open&limit=200").then(function (r) { if (r.ok && r.json) { data.cm = {}; (r.json.items || []).forEach(function (t) { data.cm[t.thread_id] = t; }); } }));
    if (W.cfg.canReview) jobs.push(api("GET", proj + "/suggestions?document_id=" + encodeURIComponent(DOC) + "&status=open&limit=200").then(function (r) { if (r.ok && r.json) data.sug = (r.json.items || []).filter(function (q) { return q.status === "open"; }); }));
    if (W.cfg.canEdit) jobs.push(api("GET", proj + "/ai/lab/marks?document_id=" + encodeURIComponent(DOC) + "&status=open").then(function (r) { if (r.ok && r.json) { data.lab = {}; (r.json.marks || []).forEach(function (m) { if (m.status === "open") data.lab[m.id] = m; }); } }));
    return Promise.all(jobs.map(function (j) { return j.catch(function () { /* a kind that cannot be read has no notes */ }); })).then(function () { loaded = true; if (on) scan(); });
  }

  // ---- the margin ------------------------------------------------------------------------------------------------------
  // Whether the margin has room beside the text, and how wide it is. The class is set before a note or the head card is put on the page, so that nothing is ever
  // drawn in the text's flow and then taken out of it: the browser would keep the view still by scrolling, and the text would end up a card's height off.
  function geo() {
    var host = doc.getElementById("cmp-page") || prose, col = host.getBoundingClientRect(), dr = doc.querySelector("#inspector.is-open"), room = (dr ? dr.getBoundingClientRect().left : win.innerWidth) - col.right - 72;
    return { host: host, col: col, beside: win.innerWidth >= 1280 && room >= 240, w: Math.round(Math.min(300, room)) };
  }
  // Under 1280 px nothing is drawn in the text's flow: a note is closed to the eye (the key on the text is its mark, the note is reached by a click on the mark or by Tab),
  // and the one that is open is an overlay under its paragraph, or above it, placed by the margin's own placer, one at a time.
  function near() {
    var n = prose.querySelector(".mn[open]"), a = n && prose.querySelector('[data-key="' + n.dataset.key + '"]:not(.mn)'), r = a && (a.getClientRects()[0] || a.getBoundingClientRect());
    if (r && S.margin) S.margin(n, r, 340);
  }
  function wide() { return paper.classList.contains("em-beside"); }
  function show(n) { [].forEach.call(prose.querySelectorAll(".mn[open]"), function (o) { if (o !== n) o.open = false; }); n.open = true; lay(); }
  function lay() {
    if (!on) return;
    var g = geo(), host = g.host, col = g.col, beside = g.beside, w = g.w, rules = [], rows = [], pr = paper.getBoundingClientRect(), floor = -Infinity;
    paper.classList.toggle("em-beside", beside);
    if (!beside) { var nt = doc.querySelector(".notices > *"), nr = nt && nt.getBoundingClientRect(); sheet.replaceSync(nr && nr.height && nr.top > win.innerHeight / 2 ? "#em-top{bottom:" + Math.round(win.innerHeight - nr.top + 8) + "px}" : ""); near(); return; } // the head card stands clear of a notice
    if (S.margin && S.margin.clear) S.margin.clear("em-n");
    if (top) { rules.push("#em-top{left:" + Math.round(col.right + 64 - pr.left) + "px;top:" + Math.round(col.top - pr.top) + "px;width:" + w + "px}"); floor = col.top + top.offsetHeight + GAP; }
    [].forEach.call(host.querySelectorAll(".mn"), function (n) {
      var a = host.querySelector('[data-key="' + n.dataset.key + '"]:not(.mn)');
      if (!a || !n.getClientRects().length) return;
      var r = a.getClientRects()[0] || a.getBoundingClientRect(), blk = getComputedStyle(a).display === "block";
      rows.push({ n: n, y: r.top + (blk ? 16 : r.height / 2) });
    });
    rows.sort(function (p, q) { return p.y - q.y; });
    var bottom = floor;
    rows.forEach(function (o) {
      var vt = Math.max(o.y - LEAD, bottom), op = o.n.offsetParent ? o.n.offsetParent.getBoundingClientRect() : pr;
      rules.push("#" + o.n.id + "{left:" + Math.round(col.right + 64 - op.left) + "px;top:" + Math.round(vt - op.top) + "px;width:" + w + "px;--dy:" + Math.round(vt + LEAD - o.y) + "px}");
      bottom = vt + o.n.offsetHeight + GAP;
    });
    sheet.replaceSync(rules.join("\n"));
  }
  // Show in the margin: the box of each kind, its sample, its name and its count; a kind that is off leaves the margin and the text's marks.
  function card(list) {
    var cnt = {}, total = 0;
    list.forEach(function (a) { cnt[a.g] = (cnt[a.g] || 0) + 1; });
    if (!top) {
      top = el("div", "em-top"); top.id = "em-top";
      var dt = el("details", "showm"), sm = el("summary"), ul = el("ul");
      sm.append(el("span", "eyebrow", T("show", "Show in the margin")), el("span", "n"), el("span", "kx"));
      sm.lastChild.setAttribute("aria-hidden", "true");
      KINDS.forEach(function (k) {
        var li = el("li"), lb = el("label"), cb = el("input"), smp = el("span", "smp"), x = el("span", { E: "mention", W: "scriobh-alt", C: "cm-mark", G: "scriobh-ghost", L: "em-lab" }[k[0]] || "", "tide");
        cb.type = "checkbox"; cb.checked = true; cb.dataset.k = k[0];
        if (k[0] === "L") x.dataset.k = "L";
        if (k[0] === "S") { x.textContent = ""; x.append(el("s", "", "ti"), el("u", "", "de")); }
        smp.append(x);
        lb.append(cb, el("span", "kind", k[0]), smp, el("span", "lb", T("kind_" + k[1], k[2])), el("span", "c"));
        li.append(lb); ul.append(li);
        cb.addEventListener("change", function () { hide[k[0]] = !cb.checked; paper.classList.toggle("em-hide-" + k[0], !cb.checked); card(listed || []); soon(0); });
      });
      dt.append(sm, ul, el("p", "fine", T("show_fine", "A kind that is off leaves the margin and the text’s marks. The words never move.")));
      top.append(dt);
      var en = el("p", "em-enter"), b1 = el("button", "link", T("cmp_version", "Compare with a version")), b2 = el("button", "link", T("cmp_edition", "Compare with an edition"));
      b1.type = b2.type = "button"; b1.addEventListener("click", startV); b2.addEventListener("click", startD);
      en.append(b1); if (W.cfg.canEdit) en.append(b2);
      top.append(en);
      dt.addEventListener("toggle", function () { win.requestAnimationFrame(lay); });
      var head = paper.querySelector(".doc-head");
      head.after(top);
    }
    listed = list;
    sugCard();
    [].forEach.call(top.querySelectorAll("li"), function (li, i) { var k = KINDS[i][0], c = cnt[k] || 0; li.querySelector(".c").textContent = hide[k] ? c + " · " + T("hidden", "hidden") : String(c); li.classList.toggle("off", !!hide[k]); if (!hide[k]) total += c; });
    top.querySelector(".n").textContent = T("marks_n", "{n} marks", { n: total });
  }
  // The head card of the suggestions waiting: how many, from whom, how many no longer fit, and Accept all… (asked once, then one change in the versions).
  var sugEl = null, sugSig = "", askAll = false;
  function sugCard() {
    var n = data.sug.length, sg = n + "|" + data.nofit + "|" + askAll + "|" + data.sug.map(function (q) { return q.id; }).join();
    if (!n) { if (sugEl) { sugEl.remove(); sugEl = null; sugSig = ""; } return; }
    if (sg === sugSig && sugEl) return;
    sugSig = sg;
    if (!sugEl) { sugEl = el("div", "mhead"); sugEl.id = "em-sug"; top.prepend(sugEl); }
    var by = {}, kids = [], bt = el("div", "btns");
    data.sug.forEach(function (q) { var w = whoOf(q.author) || "?"; by[w] = (by[w] || 0) + 1; });
    kids.push(el("span", "eyebrow", T("k_suggestions", "Suggestions")), el("h3", "", T("waiting_n", "{n} waiting", { n: n })),
      el("p", "", T("from_line", "From {l}.", { l: Object.keys(by).map(function (w) { return w + " " + by[w]; }).join(", ") }) + (data.nofit ? " " + (data.nofit === 1 ? T("nofit_1", "1 no longer fits the text.") : T("nofit", "{n} no longer fit the text.", { n: data.nofit })) : "")));
    if (W.cfg.canEdit) {
      if (askAll) kids.push(el("p", "q", T("accept_all_ask", "Accept the {n} as one change? It is one step in the chapter’s versions.", { n: n })));
      var go = el("button", "btn small solid", askAll ? T("accept_all_do", "Accept all") : T("accept_all", "Accept all…")), no = el("button", "btn small", T("cancel", "Cancel"));
      go.type = no.type = "button";
      go.addEventListener("click", function () { if (!askAll) { askAll = true; sugSig = ""; card(listed || []); sugEl.querySelector(".btn").focus(); return; } askAll = false; sugSig = ""; var ids = data.sug.map(function (q) { return q.id; }); altRun(function (rev, tab) { return api("POST", proj + "/suggestions/accept_all", { document_id: DOC, suggestion_ids: ids, base_revision: rev, tab_id: tab }); }).then(function (r) { if (r && r.ok) { var sk = (r.res.skipped || []).length; note(sk ? T("accepted_some", "Accepted {n}. {k} could not be applied: they no longer fit the text.", { n: (r.res.applied || []).length, k: sk }) : T("accepted", "Accepted. It is one step in the chapter’s versions.")); saved(); } }); });
      no.addEventListener("click", function () { askAll = false; sugSig = ""; card(listed || []); });
      bt.append(go); if (askAll) bt.append(no);
      kids.push(bt);
    }
    sugEl.replaceChildren.apply(sugEl, kids);
  }
  // One note open at a time.
  paper.addEventListener("toggle", function (e) {
    var d = e.target; if (!d.classList || !d.classList.contains("mn")) return;
    if (d.open) { openKey = d.dataset.id; [].forEach.call(d.parentNode.closest("#cmp-page, .scriobh-prose").querySelectorAll(".mn[open]"), function (o) { if (o !== d) o.open = false; }); }
    else { if (openKey === d.dataset.id) openKey = ""; if (S.margin && S.margin.clear && d.id) S.margin.clear(d.id); }
    win.requestAnimationFrame(lay);
  }, true);
  // A click on a changed paragraph of a read comparison opens its note.
  paper.addEventListener("click", function (e) {
    var p = e.target.closest && e.target.closest("#cmp-page p.chg"), n;
    if (!p || e.target.closest(".mn")) return;
    n = p.parentNode.querySelector('.mn[data-key="' + p.dataset.key + '"]'); if (n) n.open = !n.open;
  });
  // A click on a mark opens its note; a later mention of a name opens the note of its first.
  prose.addEventListener("click", function (e) {
    if (e.target.closest && e.target.closest(".mn")) return;
    var a = e.target.closest && e.target.closest(".em-k, .mention, .scriobh-alt, .cm-mark, .scriobh-ghost, .em-bar"), n = null, f;
    if (!a) return;
    if (a.classList.contains("mention")) n = prose.querySelector('.mn[data-mk="' + a.getAttribute("data-mention") + '"]');
    else { f = live2(a); n = f && prose.querySelector('.mn[data-key="' + f + '"]'); }
    if (n && !n.open) show(n);
  });
  paper.addEventListener("focusin", function (e) { var d = e.target.matches && e.target.matches(".scriobh-prose .mn > summary") && e.target.parentNode; if (d && !wide() && !d.open) show(d); });
  win.addEventListener("keydown", function (e) { var d = on && e.key === "Escape" && !wide() && e.target.closest && e.target.closest(".scriobh-prose .mn[open]"); if (d) { e.stopPropagation(); d.open = false; view.focus(); } }, true); // before the edges' own Esc
  prose.addEventListener("pointerdown", function (e) { var o = !wide() && !e.target.closest(".mn") && prose.querySelector(".mn[open]"); if (o) o.open = false; });
  function scrolled() { if (!wide() && prose.querySelector(".mn[open]")) win.requestAnimationFrame(lay); }
  // The key of the mark a DOM element belongs to: the nearest keyed decoration around the click.
  function live2(a) {
    var pos; try { pos = view.posAtDOM(a, 0); } catch (x) { return ""; }
    var s = current(), hit = s && s.find(pos, pos + 1).filter(function (d) { return d.spec && d.spec.id && d.from <= pos && d.to >= pos; })[0];
    return hit ? hit.spec.id : "";
  }
  // ---- a version or an edition, read on the page ---------------------------------------------------------------------------
  // The page's own read-only comparison (js/compare.js: the editor hidden and held, a notice line with Back to my text, Esc) with Edit's head card in the margin
  // and a key and a note for each changed paragraph: a bar for a change since a version (V), a double bar for a difference from an edition (D).
  var cmp = null, head = null, ver = "/api/v1/docs/" + DOC, cmpSeq = 0, cmpBusy = 0;
  function fail(r) { var e = (r && r.json && r.json.error) || {}; return r && r.status === 409 ? T("conflict", "This chapter changed somewhere else. Reload the page, then try again.") : e.message || T("could_not", "That did not work. Nothing was changed."); }
  function ago(iso) {
    var d = new Date(iso), t = new Date(), n, hm = d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
    t.setHours(0, 0, 0, 0); n = Math.round((t - new Date(d.getFullYear(), d.getMonth(), d.getDate())) / 864e5);
    return (n === 0 ? T("today", "Today") : n === 1 ? T("yesterday", "Yesterday") : d.toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" })) + ", " + hm;
  }
  function assets() {
    var pv = doc.getElementById("ipanel-versions"), href = pv && pv.dataset.css, css = new Promise(function (ok, no) {
      if (!href || doc.querySelector('link[href="' + href + '"]')) return ok();
      var l = el("link"); l.rel = "stylesheet"; l.href = href; l.onload = ok; l.onerror = no; doc.head.appendChild(l);
    });
    return Promise.all([S.compare ? 0 : S.loadScript(box.dataset.compareSrc), css]);
  }
  function plainWords(n) { var c = n.cloneNode(true); [].forEach.call(c.querySelectorAll(".sr-only"), function (x) { x.remove(); }); return words(c.textContent); }
  // A key, a bar and a note for each changed paragraph of the page being read. Idempotent: the notes it made are made again.
  function annotate() {
    var page = doc.getElementById("cmp-page"), k = cmp && cmp.kind.toUpperCase();
    if (!page || !k) return;
    [].forEach.call(page.querySelectorAll(".mn"), function (x) { x.remove(); });
    [].forEach.call(page.querySelectorAll("p.chg"), function (p, i) {
      var key = k + (i + 1), a = 0, d = 0, hs = [], n, m;
      [].forEach.call(p.querySelectorAll("ins"), function (x) { a += plainWords(x); });
      [].forEach.call(p.querySelectorAll("del"), function (x) { d += plainWords(x); });
      p.dataset.key = key; p.classList.add("em-bar", "em-" + k.toLowerCase());
      if (k === "V") {
        var sum = a && d ? T("v_both", "{a} words added, {d} taken out", { a: a, d: d }) : a ? (a === 1 ? T("v_added_1", "1 word added") : T("v_added", "{a} words added", { a: a })) : (d === 1 ? T("v_cut_1", "1 word taken out") : T("v_cut", "{d} words taken out", { d: d }));
        m = { kl: T("k_changed", "Changed"), ks: sum, p: [cmp.foreign ? sum + "." : T("v_since", "{s} since {w}.", { s: sum, w: ago(cmp.items[cmp.i].created_at) })] };
      } else {
        hs = (cmp.hunks || []).filter(function (h) { return h.p === i; });
        m = { kl: T("k_edition", "Edition"), ks: hs.map(function (h) { return h.h.kind === "replace" ? T("d_reworded", "reworded") : h.h.kind === "added" ? T("d_only_book", "only in the book") : T("d_only_edition", "only in the edition"); }).join(", "), p: [], sw: [], acts: [] };
        hs.forEach(function (h) {
          if (h.h.kind !== "added") m.p.push(T("d_in_edition", "In the edition: “{t}”", { t: short2(plainish(h.h.base)) }));
          if (h.h.kind !== "removed") m.p.push(T("d_in_book", "In the book: “{t}”", { t: short2(plainish(h.h.head)) }));
          if (h.h.offer_refused) m.p.push(T("d_not_offered", "Not offered: {r}", { r: h.h.offer_refused }));
          else if (W.cfg.canEdit) m.acts.push({ t: cmp.done[h.h.id] ? T("d_suggested", "Suggested") : T("d_suggest", "Suggest this change"), a: "dsug", x: h.h.id, btn: 1, go: !cmp.done[h.h.id], off: !!cmp.done[h.h.id] });
        });
        m.acts.push({ t: T("d_next", "Next difference"), a: "dnext", x: String(i), btn: 1 });
        m.q = T("d_waits", "It waits in Review as a suggestion; the text does not change until someone accepts it.");
      }
      m.key = key; m.g = k; m.id = key; n = noteDOM(m); p.after(n);
    });
    win.requestAnimationFrame(lay);
  }
  // The page's own compare draws the text; this remembers which page is ours, so another script's compare taking over is noticed.
  function shown(m) { S.compare.show(m, back); if (cmp) cmp.page = doc.getElementById("cmp-page"); }
  function short2(t) { t = t.trim(); return t.length > 90 ? t.slice(0, 89) + "…" : t; }
  function seg(label, on, fn) { var b = el("button", "btn small", label); b.type = "button"; b.setAttribute("aria-pressed", String(!!on)); b.addEventListener("click", fn); return b; }
  function btn(label, fn, cls, off) { var b = el("button", "btn small" + (cls ? " " + cls : ""), label); b.type = "button"; if (off) b.disabled = true; else b.addEventListener("click", fn); return b; }
  function leaveCmp() { cmpSeq++; cmpBusy = 0; if (S.compare && S.compare.leave) S.compare.leave(true); }
  function back() { cmpSeq++; cmpBusy = 0; cmp = null; if (head) { head.remove(); head = null; } if (top) top.classList.remove("em-cmpon"); sig = ""; soon(150); }
  function drawHead() {
    var c = cmp, v = c.kind === "v" ? c.items[c.i] : null, h = el("div", "mhead em-cmphead"), kids = [], bt = el("div", "btns"), r = c.r || {};
    h.id = "em-cmp";
    kids.push(el("span", "eyebrow", c.kind === "v" && c.mode === "read" ? T("reading", "Reading") : T("comparing", "Comparing with")));
    kids.push(el("h3", "", v ? ago(v.created_at) : c.eds[c.e].label || T("an_edition", "An edition")));
    if (v) kids.push(el("p", "q", T("v_meta", "{r} · {n} words{a}", { r: v.label || ({ autosave: T("r_autosave", "Autosaved"), manual: T("r_kept", "Kept"), snapshot: T("r_kept", "Kept"), restore: T("r_restore", "Restored"), import: T("r_import", "Imported"), "suggestion-accepted": T("r_sug", "Suggestion accepted"), "ai-accepted": T("r_check", "Check accepted"), alternative: T("r_alt", "Wording chosen"), cut: T("r_cut", "Cut"), split: T("r_split", "Split"), join: T("r_join", "Joined") })[v.reason] || v.reason, n: v.word_count, a: v.author_name ? " · " + T("by", "by {a}", { a: v.author_name }) : "" })));
    else kids.push(el("p", "q", T("d_meta", "An edition, imported {d}", { d: new Date(c.eds[c.e].imported_at).toLocaleDateString(undefined, { day: "numeric", month: "long" }) })));
    var s1 = el("div", "seg");
    s1.setAttribute("role", "group"); s1.setAttribute("aria-label", T("compare_with", "Compare with"));
    s1.append(seg(T("a_version", "A version"), c.kind === "v", function () { if (c.kind !== "v") { leaveCmp(); startV(); } }));
    if (W.cfg.canEdit) s1.append(seg(T("an_edition", "An edition"), c.kind === "d", function () { if (c.kind !== "d") { leaveCmp(); startD(); } }));
    kids.push(s1);
    if (v) {
      var s2 = el("div", "seg");
      s2.setAttribute("role", "group"); s2.setAttribute("aria-label", T("how_show", "How to show it"));
      [["read", T("read_it", "Read it")], ["word", T("by_word", "By word")], ["paragraph", T("by_para", "By paragraph")]].forEach(function (m) { s2.append(seg(m[1], c.mode === m[0], function () { if (c.mode !== m[0]) { c.mode = m[0]; vgo(); } })); });
      kids.push(s2);
      var st = r.stats || {};
      kids.push(el("p", "", c.mode === "read" ? T("v_read_line", "This is the text of that version, on the page.") : !r.changed ? T("v_same", "No difference from the text now.") : T("v_totals", "{a} words added, {d} taken out. Added words are underlined; taken-out words are struck through.", { a: st.added_words || 0, d: st.removed_words || 0 })));
      if (r.coarse) kids.push(el("p", "q", T("v_coarse", "Approximate: a long passage changed too much to compare word by word.")));
      var stp = el("div", "step");
      stp.append(btn("‹ " + T("earlier", "Earlier"), function () { c.i++; vgo(); }, "", c.i >= c.items.length - 1), btn(T("later", "Later") + " ›", function () { c.i--; vgo(); }, "", c.i <= 0), el("span", "", T("v_of", "version {i} of {n}", { i: c.i + 1, n: c.items.length })));
      kids.push(stp);
      if (W.cfg.canEdit) bt.append(btn(T("go_back", "Go back to this version"), function () { goBack(v); }, "solid"));
      bt.append(btn(T("back_text", "Back to my text"), leaveCmp));
      kids.push(bt);
      if (W.cfg.canEdit) kids.push(el("p", "q", T("go_back_note", "Going back keeps what you have now as a version, and you can undo it.")));
    } else {
      var hn = c.hunks || [], ob = c.step ? c.step.words : { added: 0, removed: 0 };
      if (c.eds.length > 1) { var sl = el("select"); sl.setAttribute("aria-label", T("edition", "Edition")); c.eds.forEach(function (e, i) { var o = el("option", "", e.label); o.value = i; o.selected = i === c.e; sl.append(o); }); sl.addEventListener("change", function () { c.e = Number(sl.value); leaveCmpThen(function () { cmp = { kind: "d", eds: c.eds, e: c.e, done: {} }; dload(); }); }); kids.push(sl); }
      kids.push(el("p", "", !c.step ? T("d_none", "This chapter is not in that edition.") : (hn.length === 1 ? T("d_totals_1", "1 difference in this chapter. {a} words are only in the book, {r} only in the edition. Underlined is only in the book, struck is only in the edition.", { a: ob.added || 0, r: ob.removed || 0 }) : T("d_totals", "{n} differences in this chapter. {a} words are only in the book, {r} only in the edition. Underlined is only in the book, struck is only in the edition.", { n: hn.length, a: ob.added || 0, r: ob.removed || 0 }))));
      if (c.lost) kids.push(el("p", "q", T("d_lost", "{n} could not be placed on the page and is left out.", { n: c.lost })));
      if (hn.length) {
        var sp = el("div", "step"), at = c.k || 0;
        sp.append(btn("‹ " + T("previous", "Previous"), function () { stepD(-1); }), btn(T("next", "Next") + " ›", function () { stepD(1); }), el("span", "", T("d_of", "difference {i} of {n}", { i: at + 1, n: hn.length })));
        kids.push(sp);
      }
      var offer = hn.filter(function (x) { return !x.h.offer_refused && !c.done[x.h.id]; });
      if (W.cfg.canEdit && offer.length) bt.append(btn(offer.length === 1 ? T("d_suggest_one", "Suggest the change") : T("d_suggest_all", "Suggest the {n} changes", { n: offer.length }), function () { suggestD(offer.map(function (x) { return x.h.id; })); }, "solid"));
      bt.append(btn(T("back_text", "Back to my text"), leaveCmp));
      kids.push(bt);
      if (W.cfg.canEdit && c.step && c.step.offer && c.step.offer.take) {
        if (c.ask) { kids.push(el("p", "q", T("d_take_ask", "Put this chapter back as the edition had it? Your text is saved as a version first, and the history undoes it."))); var b2 = el("div", "btns"); b2.append(btn(T("d_take_do", "Put it back"), takeD, "solid"), btn(T("cancel", "Cancel"), function () { c.ask = false; drawHead(); })); kids.push(b2); }
        else { var q = el("p", "q"), lk = el("button", "link", T("d_take", "Put this chapter back as the edition had it…")); lk.type = "button"; lk.addEventListener("click", function () { c.ask = true; drawHead(); var s = head && head.querySelector(".solid"); if (s) s.focus(); }); q.append(lk); kids.push(q); }
      }
    }
    h.append.apply(h, kids);
    if (head) head.replaceWith(h); else top.prepend(h);
    head = h; top.classList.add("em-cmpon");
    win.requestAnimationFrame(lay);
  }
  function leaveCmpThen(fn) { if (S.compare && S.compare.active && S.compare.active()) { var b = cmp; cmp = null; S.compare.leave(false); cmp = b; } fn(); }
  function stepD(d) {
    var c = cmp, n = c.hunks.length, k = ((c.k || 0) + d + n) % n, page = doc.getElementById("cmp-page"), p = page && page.querySelectorAll("p.chg")[c.hunks[k].p], nt = p && page.querySelector('.mn[data-key="' + p.dataset.key + '"]');
    c.k = k; drawHead();
    if (nt) { nt.open = true; nt.scrollIntoView({ block: "center" }); }
  }
  function prepare() {
    return W.flushAll().then(function (ok) {
      if (!ok) { note(T("not_saved", "Your text is not saved yet, so nothing was compared. It is safe in the editor.")); return false; }
      return assets().then(function () { return true; });
    }, function () { note(T("offline", "Could not reach the server. Nothing was changed.")); return false; });
  }
  function startV() {
    if (cmp || cmpBusy) return;
    var b = cmpBusy = ++cmpSeq;
    prepare().then(function (ok) {
      if (!ok || !on || cmpSeq !== b) return;
      return api("GET", ver + "/revisions?limit=100").then(function (r) {
        if (!on || cmpSeq !== b) return;
        var items = ((r.json && r.json.items) || []).filter(function (v) { return !v.current; });
        if (!r.ok || !items.length) { note(r.ok ? T("v_none", "There is no earlier version to compare with yet.") : fail(r)); return; }
        cmp = { kind: "v", items: items, i: 0, mode: "word" };
        return vgo();
      });
    }).catch(function () {
      if (on && cmpBusy === b) note(T("offline", "Could not reach the server. Nothing was changed."));
    }).then(function () { if (cmpBusy === b) cmpBusy = 0; });
  }
  function vgo() {
    var c = cmp, v = c && c.items && c.items[c.i];
    if (!c || !v) return Promise.resolve();
    var read = c.mode === "read", q = read ? "/revision?revision_id=" + encodeURIComponent(v.id) : "/revisions/diff?from=" + encodeURIComponent(v.id) + "&to=current&unit=" + c.mode, seq = ++cmpSeq;
    return api("GET", ver + q).then(function (r) {
      if (seq !== cmpSeq || cmp !== c || !on) return;
      if (!r.ok || !r.json) { note(fail(r)); if (!c.page) cmp = null; return; }
      c.r = r.json;
      var w = ago(v.created_at);
      shown({ segments: read ? [{ op: "equal", text: r.json.content }] : r.json.segments || [], name: (read ? T("v_name_read", "The version from {w}, read only", { w: w }) : T("v_name", "Comparison with the version from {w}, read only", { w: w })),
        notice: (read ? T("v_notice_read", "Reading the version from {w}. The page is read only until you go back to your text.", { w: w }) : T("v_notice", "Comparing with {w}. The page is read only until you go back to your text.", { w: w })) });
      drawHead(); annotate();
    }, function () {
      if (seq === cmpSeq && on) { note(T("offline", "Could not reach the server. Nothing was changed.")); if (cmp === c && !c.page) cmp = null; }
    });
  }
  function goBack(v) {
    var c = cmp, seq = cmpSeq;
    W.flushAll().then(function (ok) {
      if (seq !== cmpSeq || cmp !== c || !on) return;
      if (!ok) { note(T("not_saved_back", "Your text is not saved yet, so nothing was restored. It is safe in the editor.")); return; }
      return api("POST", ver + "/revisions/restore", { revision_id: v.id, base_revision: W.rev, tab_id: W.tab }).then(function (r) {
        if (seq !== cmpSeq || cmp !== c || !on) return;
        if (!r.ok || !r.json) { note(fail(r)); return; }
        if (r.json.unchanged) { note(T("same", "That is already the text on the page.")); return; }
        W.adopt(r.json.item); leaveCmp(); note(T("restored", "Went back to the version from {w}. The text it replaced is kept in the history.", { w: ago(v.created_at) }));
      });
    }).catch(function () {
      if (seq === cmpSeq && on) note(T("offline", "Could not reach the server. Nothing was changed."));
    });
  }
  function startD() {
    if (cmp || cmpBusy) return;
    var b = cmpBusy = ++cmpSeq;
    prepare().then(function (ok) {
      if (!ok || !on || cmpSeq !== b) return;
      return api("GET", proj + "/editions").then(function (r) {
        if (!on || cmpSeq !== b) return;
        var eds = (r.json && r.json.items) || [];
        if (!r.ok || !eds.length) { note(r.ok ? T("d_no_editions", "This book has no edition to compare with.") : fail(r)); return; }
        cmp = { kind: "d", eds: eds, e: 0, done: {} };
        return dload();
      });
    }).catch(function () {
      if (on && cmpBusy === b) note(T("offline", "Could not reach the server. Nothing was changed."));
    }).then(function () { if (cmpBusy === b) cmpBusy = 0; });
  }
  function dload() {
    var c = cmp, e = c && c.eds && c.eds[c.e];
    if (!c || !e) return Promise.resolve();
    var base = proj + "/editions/" + e.id + "/diff", seq = ++cmpSeq;
    return api("GET", base).then(function (r) {
      if (seq !== cmpSeq || cmp !== c || !on) return;
      if (!r.ok || !r.json) { note(fail(r)); if (!c.page) cmp = null; return; }
      var st = (r.json.steps || []).filter(function (s) { return (s.head || []).some(function (x) { return x.document_id === DOC; }); })[0];
      c.step = st || null; c.hunks = [];
      if (!st) { shown({ segments: [{ op: "equal", text: bodyOf(W.serverMd) }], name: T("d_name", "Comparison with {e}, read only", { e: e.label }), notice: T("d_notice", "Comparing with {e}. The page is read only until you go back to your text.", { e: e.label }) }); drawHead(); return; }
      return api("GET", base + "?chapter=" + encodeURIComponent(st.key)).then(function (r2) {
        if (seq !== cmpSeq || cmp !== c || !on) return;
        var s2 = r2.ok && r2.json && (r2.json.steps || []).filter(function (x) { return x.key === st.key; })[0];
        if (!s2) { note(r2.status === 403 || r2.status === 404 ? T("d_editor", "Only an editor can read an edition’s text.") : fail(r2)); if (!c.page) cmp = null; return; }
        c.step = s2;
        var md = bodyOf(W.serverMd), segs = [], at = 0, hs = s2.hunks || [], ne = 0, total = 0;
        c.lost = 0;
        var pieces = function (t) { return t.split(/(\n+)/).filter(function (x) { return x && x.charAt(0) !== "\n"; }).length; };
        var add = function (g, x) { segs.push(g); if (g.op !== "equal") { if (x) x.n += pieces(g.text); total += pieces(g.text); } };
        hs.forEach(function (h) {
          var x = { h: h, first: total, n: 0 }, hd = String(h.head || "").replace(/^\n+|\n+$/g, ""), i, pos;
          if (h.kind === "removed") { var b = h.before ? md.indexOf(h.before, at) : -1; pos = b >= 0 ? b + h.before.length : at; if (pos > at) add({ op: "equal", text: md.slice(at, pos) }); add({ op: "delete", text: "\n\n" + h.base }, x); at = pos; c.hunks.push(x); return; }
          i = md.indexOf(hd, at);
          if (i < 0) { c.lost++; return; }
          if (i > at) add({ op: "equal", text: md.slice(at, i) });
          if (h.kind === "added") add({ op: "insert", text: hd }, x); else (h.segments || []).forEach(function (g) { add({ op: g.op, text: g.text }, g.op === "equal" ? null : x); });
          at = i + hd.length; c.hunks.push(x);
        });
        if (at < md.length) add({ op: "equal", text: md.slice(at) });
        shown({ segments: segs, name: T("d_name", "Comparison with {e}, read only", { e: e.label }), notice: T("d_notice", "Comparing with {e}. The page is read only until you go back to your text.", { e: e.label }) });
        var pg = doc.getElementById("cmp-page"), els = pg.querySelectorAll("ins, del"), ps = [].slice.call(pg.querySelectorAll("p.chg"));
        c.hunks.forEach(function (x) { var e1 = els[x.first], pp = e1 && e1.closest("p.chg"); x.p = pp ? ps.indexOf(pp) : -1; });
        if (els.length !== total) c.hunks.forEach(function (x) {
          var first = x.h.kind === "replace" ? ((x.h.segments || []).filter(function (g) { return g.op !== "equal"; })[0] || {}).text : x.h.kind === "added" ? x.h.head : x.h.base, nd = plainish(String(first || "").trim()).slice(0, 30);
          x.p = ps.findIndex(function (p) { return p.textContent.indexOf(nd) >= 0; });
        });
        c.hunks = c.hunks.filter(function (x) { if (x.p >= 0) return true; c.lost++; return false; });
        c.k = 0; drawHead(); annotate();
      });
    }).catch(function () {
      if (seq === cmpSeq && on) { note(T("offline", "Could not reach the server. Nothing was changed.")); if (cmp === c && !c.page) cmp = null; }
    });
  }
  function suggestD(ids) {
    var c = cmp, seq = cmpSeq;
    W.flushAll().then(function (ok) {
      if (seq !== cmpSeq || cmp !== c || !on) return;
      if (!ok) { note(T("not_saved", "Your text is not saved yet, so nothing was compared. It is safe in the editor.")); return; }
      var made = 0, skipped = 0, err = null, chunks = [];
      for (var q = 0; q < ids.length; q += 20) chunks.push(ids.slice(q, q + 20));
      return chunks.reduce(function (pr, ch) {
        return pr.then(function () {
          if (err || seq !== cmpSeq || cmp !== c || !on) return;
          return api("POST", proj + "/editions/" + c.eds[c.e].id + "/suggest", { chapter: c.step.key, base_revision: W.rev, hunks: ch }).then(function (r) {
            if (!r.ok || !r.json) { err = r; return; }
            (r.json.created || []).forEach(function (x) { c.done[x.hunk] = true; made++; });
            skipped += (r.json.skipped || []).length;
          });
        });
      }, Promise.resolve()).then(function () {
        if (seq !== cmpSeq || !on) return;
        if (err && !made) { note(fail(err)); return; }
        note((made === 1 ? T("d_made_1", "Made 1 suggestion. It waits in Review.") : T("d_made", "Made {n} suggestions. They wait in Review.", { n: made })) + (skipped ? " " + T("d_skipped", "{n} could not be offered.", { n: skipped }) : "") + (err ? " " + fail(err) : ""));
        if (cmp === c) { drawHead(); annotate(); }
        refreshSoon();
      });
    }).catch(function () {
      if (seq === cmpSeq && on) note(T("offline", "Could not reach the server. Nothing was changed."));
    });
  }
  function takeD() {
    var c = cmp, seq = cmpSeq;
    W.flushAll().then(function (ok) {
      if (seq !== cmpSeq || cmp !== c || !on) return;
      if (!ok) return;
      return api("POST", proj + "/editions/" + c.eds[c.e].id + "/take", { chapter: c.step.key, base_revision: W.rev, confirm_guess: !!(c.step.offer && c.step.offer.confirm) }).then(function (r) {
        if (seq !== cmpSeq || cmp !== c || !on) return;
        if (!r.ok || !r.json) { note(fail(r)); return; }
        return api("GET", ver).then(function (d) { if (seq !== cmpSeq || cmp !== c || !on) return; if (d.ok && d.json) W.adopt(d.json.item); leaveCmp(); note(r.json.unchanged ? T("same", "That is already the text on the page.") : T("d_taken", "The chapter is as the edition had it. Your text before it is kept in the history.")); });
      });
    }).catch(function () {
      if (seq === cmpSeq && on) note(T("offline", "Could not reach the server. Nothing was changed."));
    });
  }
  // The page's compare is shared: History's drawer draws into it too. This watches it, so the keys and notes follow whoever drew it, and Edit's own state
  // (the head card, the hidden Show card) is put away the moment its page is gone or another script's has taken its place.
  new win.MutationObserver(function () {
    if (!on) return;
    var pg = doc.getElementById("cmp-page");
    if (cmp && !cmp.foreign && cmp.page && cmp.page !== pg) back();
    if (!cmp && pg) cmp = { kind: "v", foreign: true, items: [{}], i: 0, page: null };
    if (cmp && cmp.foreign) {
      if (!pg) cmp = null;
      else if (cmp.page !== pg || pg.querySelector("p.chg:not([data-key])")) { cmp.page = pg; annotate(); }
    }
  }).observe(paper, { childList: true });
  S.editmCompare = { version: startV, edition: startD };
  S.editmAct = function (a, n) {
    if (a.a === "dsug") suggestD([a.x]);
    else if (a.a === "dnext") { var c = cmp; if (c && c.hunks && c.hunks.length) stepD(1); }
  };

  // ---- on and off ------------------------------------------------------------------------------------------------------
  function start() {
    on = true; sig = "";
    doc.adoptedStyleSheets = doc.adoptedStyleSheets.concat([sheet]);
    obs = new win.MutationObserver(function (rs) { if (rs.some(function (r) { return !(r.target.closest && r.target.closest(".mn")); })) soon(500); });
    obs.observe(prose, { childList: true, subtree: true });
    win.addEventListener("resize", lay);
    win.addEventListener("scroll", scrolled, { passive: true });
    nobs = doc.querySelector(".notices") && new win.MutationObserver(function () { win.requestAnimationFrame(lay); });
    if (nobs) nobs.observe(doc.querySelector(".notices"), { childList: true });
    doc.addEventListener("scriobh:saved", saved2);
    doc.addEventListener("scriobh:event", evt);
    if (box.dataset.marginSrc) W.lazy(box.dataset.marginSrc, "margin", function () { S.margin.layAll = lay; }); // S.margin places one note beside its line; this places every note on the same geometry
    load();
    soon(200);
    (doc.fonts && doc.fonts.ready ? doc.fonts.ready : Promise.resolve()).then(function () { soon(100); });
  }
  function saved2() { win.clearTimeout(saved2.t); saved2.t = win.setTimeout(load, 2600); }
  function evt(e) { var t = (e.detail && e.detail.type) || ""; if (/^(comment|suggestion|edition)\./.test(t)) refreshSoon(); }
  function stop() {
    cmpSeq++; cmpBusy = 0;
    if (cmp && !cmp.foreign && S.compare && S.compare.active && S.compare.active()) S.compare.leave(false);
    cmp = null; head = null; sugEl = null; sugSig = ""; askAll = false;
    [].forEach.call(doc.querySelectorAll("#cmp-page .mn"), function (x) { x.remove(); });
    [].forEach.call(doc.querySelectorAll("#cmp-page [data-key]"), function (x) { x.removeAttribute("data-key"); x.classList.remove("em-bar", "em-v", "em-d"); });
    on = false; win.clearTimeout(timer); win.clearTimeout(refreshSoon.t); win.clearTimeout(saved2.t);
    if (obs) obs.disconnect();
    if (nobs) nobs.disconnect();
    win.removeEventListener("resize", lay); win.removeEventListener("scroll", scrolled); doc.removeEventListener("scriobh:saved", saved2); doc.removeEventListener("scriobh:event", evt);
    doc.adoptedStyleSheets = doc.adoptedStyleSheets.filter(function (s) { return s !== sheet; });
    sheet.replaceSync("");
    if (S.margin && S.margin.clear) S.margin.clear("em-n");
    S.decorate(ed, "editm", decorFn);
    set = null; sig = ""; if (top) { top.remove(); top = null; } listed = null;
    paper.className = paper.className.replace(/\bem-\S+/g, "").trim();
    hide = {};
  }
  function sync() { var m = body.classList.contains("mode-edit"); if (m && !on) start(); else if (!m && on) stop(); }
  new win.MutationObserver(sync).observe(body, { attributes: true, attributeFilter: ["class"] });
  S.editm = { scan: scan, lay: lay, get on() { return on; }, data: data, marks: function () { return notes; } };
  sync();
})();
