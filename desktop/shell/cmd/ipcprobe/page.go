package main

// The probe's one page and its script. The script runs a fixed sequence, reporting each answer to /probe/report as a
// GET query (so a request body that went missing cannot hide the report), then moves the window along a chain of
// navigations: redirects that set cookies on the way, a native form post, a native multipart upload, downloads, a page
// left with streams open, and a clicked link to another site.

const pageHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>IPC probe</title>
<script src="/probe/probe.js" defer></script></head>
<body><h1>IPC probe</h1><p id="status">starting</p></body></html>
`

const probeJS = `(function () {
  "use strict";
  function str(v) { return typeof v === "string" ? v : JSON.stringify(v); }
  function rep(k, v) { return fetch("/probe/report?" + new URLSearchParams({ k: k, v: str(v).slice(0, 3500) })).catch(function () {}); }
  function wait(ms) { return new Promise(function (ok) { setTimeout(ok, ms); }); }
  function settle(fn) {
    return Promise.resolve().then(fn).then(function (v) { return "ok: " + str(v); },
      function (e) { return "err: " + (e && e.name ? e.name + " " + e.message : String(e)); });
  }
  function patternBytes(n) { var b = new Uint8Array(n); for (var i = 0; i < n; i++) b[i] = i % 251; return b; }
  function status(s) { var el = document.getElementById("status"); if (el) el.textContent = s; document.title = "probe " + s; }
  var q = new URLSearchParams(location.search), via = q.get("via");
  var big = "s".repeat(200000);

  async function text(u) { var r = await fetch(u, { credentials: "same-origin" }); return await r.text(); }

  async function cookies() {
    var c = {};
    c.before = await text("/probe/cookie/echo");
    var shapes = ["plain", "httponly", "lax", "strict", "auth", "persist", "expires"];
    for (var i = 0; i < shapes.length; i++) await text("/probe/cookie/set1?shape=" + shapes[i]);
    c.afterSingles = await text("/probe/cookie/echo");
    c.afterSinglesAuth = await text("/auth/cookie/echo");
    c.docCookieAfterSingles = document.cookie;
    c.multiSent = await text("/probe/cookie/multi");
    c.afterMulti = await text("/probe/cookie/echo");
    c.afterMultiAuth = await text("/auth/cookie/echo");
    await text("/probe/cookie/del?shape=plain");
    await text("/probe/cookie/del?shape=auth");
    c.afterDelete = await text("/probe/cookie/echo");
    c.afterDeleteAuth = await text("/auth/cookie/echo");
    document.cookie = "c_js=1; path=/; samesite=lax";
    c.docCookieAfterScript = document.cookie;
    c.afterScript = await text("/probe/cookie/echo");
    await rep("cookies", c);
  }

  function sse(id, n) {
    return new Promise(function (ok) {
      var t = performance.now(), arr = [], es;
      try { es = new EventSource("/probe/sse?n=" + n + "&gap=300&id=" + id); } catch (e) { ok({ err: String(e) }); return; }
      es.onmessage = function (m) {
        arr.push({ i: m.lastEventId, at: Math.round(performance.now() - t), lag: Date.now() - Number(m.data) });
        if (arr.length >= n) { es.close(); ok({ arrivals: arr }); }
      };
      es.onerror = function () { if (arr.length < n) { es.close(); ok({ arrivals: arr, error: "onerror readyState " + es.readyState }); } };
      setTimeout(function () { es.close(); ok({ arrivals: arr, timeout: true }); }, 8000);
    });
  }
  async function fstream(id, n) {
    var t = performance.now(), arr = [];
    var r = await fetch("/probe/stream?n=" + n + "&gap=300&id=" + id);
    var rd = r.body.getReader(), dec = new TextDecoder();
    for (;;) {
      var x = await rd.read();
      if (x.done) break;
      arr.push({ at: Math.round(performance.now() - t), bytes: x.value.length, text: dec.decode(x.value).trim().slice(0, 40) });
    }
    return { status: r.status, ct: r.headers.get("content-type"), chunks: arr };
  }
  async function streams() {
    var s = {};
    s.sse = await sse("sse5", 5);
    s.fetchStream = await settle(function () { return fstream("fetch5", 5); });
    var ac = new AbortController();
    var p = fetch("/probe/hang?id=abort-fetch", { signal: ac.signal }).then(function () { return "finished"; }, function (e) { return e.name; });
    await wait(600); ac.abort(); s.abort = await p;
    var es = new EventSource("/probe/sse?forever=1&gap=200&id=sse-close");
    await wait(1000); es.close(); s.sseClose = "closed after 1s";
    await rep("streams", s);
  }

  async function post(kind, n, init) {
    var t = performance.now();
    try {
      var r = await fetch("/probe/body?kind=" + kind + "&n=" + n, Object.assign({ method: "POST", credentials: "same-origin" }, init));
      var j = await r.json(); j.clientMs = Math.round(performance.now() - t); j.status = r.status; return j;
    } catch (e) { return { clientErr: String(e), clientMs: Math.round(performance.now() - t) }; }
  }
  function xhr(kind, n, body, ct) {
    return new Promise(function (ok) {
      var t = performance.now(), x = new XMLHttpRequest();
      x.open("POST", "/probe/body?kind=" + kind + "&n=" + n);
      if (ct) x.setRequestHeader("Content-Type", ct);
      x.onload = function () { var j; try { j = JSON.parse(x.responseText); } catch (e) { j = { raw: x.responseText.slice(0, 100) }; } j.status = x.status; j.clientMs = Math.round(performance.now() - t); ok(j); };
      x.onerror = function () { ok({ clientErr: "xhr error" }); };
      x.send(body);
    });
  }
  async function bodies() {
    var b = {}, N = 5 * 1024 * 1024;
    var form = "x=" + encodeURIComponent("a b&c") + "&big=" + big;
    b.fetchUrlencodedString = await post("fetch-urlencoded-string", big.length, { headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: form });
    var usp = new URLSearchParams(); usp.set("x", "a b&c"); usp.set("big", big);
    b.fetchURLSearchParams = await post("fetch-urlsearchparams", big.length, { body: usp });
    b.fetchJSON = await post("fetch-json", big.length, { headers: { "Content-Type": "application/json" }, body: JSON.stringify({ x: "a b&c", big: big }) });
    var fd = new FormData(); fd.set("x", "a b&c"); fd.set("f", new Blob([patternBytes(N)]), "big.bin");
    b.fetchFormData5MB = await post("fetch-formdata", N, { body: fd });
    b.fetchBlob5MB = await post("fetch-blob", N, { body: new Blob([patternBytes(N)]) });
    b.fetchArrayBuffer1MB = await post("fetch-arraybuffer", 1048576, { body: patternBytes(1048576).buffer });
    b.fetchKeepaliveJSON = await post("fetch-keepalive", 1000, { keepalive: true, headers: { "Content-Type": "application/json" }, body: JSON.stringify({ x: "a b&c", big: "s".repeat(1000) }) });
    b.xhrUrlencoded = await xhr("xhr-urlencoded", big.length, form, "application/x-www-form-urlencoded");
    var fd2 = new FormData(); fd2.set("x", "a b&c"); fd2.set("f", new Blob([patternBytes(N)]), "big.bin");
    b.xhrFormData5MB = await xhr("xhr-formdata", N, fd2, null);
    b.beacon = await settle(function () { return navigator.sendBeacon("/probe/body?kind=beacon&n=1000", "s".repeat(1000)); });
    await rep("bodies", b);
  }

  async function fetchRedirects() {
    var out = {}, codes = [301, 302, 303, 307];
    for (var i = 0; i < codes.length; i++) {
      var code = codes[i];
      try {
        var r = await fetch("/probe/redir?code=" + code + "&set=f" + code + "&to=" + encodeURIComponent("/probe/echo?from=" + code),
          { method: code === 307 ? "POST" : "GET", body: code === 307 ? "x" : undefined });
        var t = await r.text();
        out[code] = { status: r.status, redirected: r.redirected, url: r.url, location: r.headers.get("location"), body: t.slice(0, 80) };
      } catch (e) { out[code] = "err " + e; }
    }
    out.xhr302 = await new Promise(function (ok) {
      var x = new XMLHttpRequest();
      x.open("GET", "/probe/redir?code=302&to=" + encodeURIComponent("/probe/echo?from=xhr"));
      x.onload = function () { ok({ status: x.status, url: x.responseURL, body: x.responseText.slice(0, 200) }); };
      x.onerror = function () { ok("xhr error"); };
      x.send();
    });
    await rep("fetchRedirects", out);
  }

  function idb() {
    return new Promise(function (ok, no) {
      var r = indexedDB.open("probe", 1);
      r.onupgradeneeded = function () { r.result.createObjectStore("kv"); };
      r.onerror = function () { no(r.error); };
      r.onsuccess = function () {
        var db = r.result, tx = db.transaction("kv", "readwrite"), st = tx.objectStore("kv"), g = st.get("k");
        g.onsuccess = function () { var prev = g.result; st.put("launch at " + Date.now(), "k"); tx.oncomplete = function () { ok("prev=" + prev); }; };
        tx.onerror = function () { no(tx.error); };
      };
    });
  }
  async function env() {
    var e = { fetchShim: globalThis.__wailsDarwinBodyFetchShim === true, href: location.href, origin: location.origin, secure: window.isSecureContext, subtle: !!(window.crypto && crypto.subtle),
      clipboard: !!navigator.clipboard, sw: "serviceWorker" in navigator, ua: navigator.userAgent, cookie: document.cookie, referrer: document.referrer };
    e.digest = await settle(async function () { var d = await crypto.subtle.digest("SHA-256", new TextEncoder().encode("abc")); return Array.from(new Uint8Array(d)).slice(0, 4).join(","); });
    e.randomUUID = await settle(function () { return crypto.randomUUID(); });
    e.clipboardWrite = await settle(function () { return navigator.clipboard.writeText("probe"); });
    // pwa.js calls register() and catches a rejection; a synchronous throw would escape its catch.
    e.swRegisterSync = (function () { try { var p = navigator.serviceWorker.register("/probe/sw.js"); p.catch(function () {}); return "returned a promise"; } catch (x) { return "threw " + x; } })();
    e.swRegister = await settle(function () { return navigator.serviceWorker.register("/probe/sw.js").then(function (r) { return "registered scope " + r.scope; }); });
    try { e.lsPrev = localStorage.getItem("probe"); localStorage.setItem("probe", "launch at " + Date.now()); e.lsNow = localStorage.getItem("probe"); } catch (x) { e.ls = "threw " + x; }
    try { e.ssOK = (sessionStorage.setItem("p", "1"), sessionStorage.getItem("p")); } catch (x) { e.ss = "threw " + x; }
    e.idb = await settle(idb);
    e.storageEstimate = await settle(function () { return navigator.storage.estimate().then(function (x) { return x.usage + "/" + x.quota; }); });
    e.persisted = await settle(function () { return navigator.storage.persisted(); });
    e.caches = await settle(function () { return caches.open("probe").then(function () { return "cache opened"; }); });
    e.broadcast = await settle(function () { var b = new BroadcastChannel("probe"); b.close(); return "ok"; });
    e.worker = await settle(function () { return new Promise(function (ok, no) { var w = new Worker("/probe/sw.js"); w.onerror = function (x) { no("worker error " + (x.message || "")); }; setTimeout(function () { w.terminate(); ok("worker started"); }, 300); }); });
    await rep("env", e);
  }

  async function wailsProbe() {
    var w = { runtime: typeof window._wails, runtimeKeys: window._wails ? Object.keys(window._wails).join(",") : "", wailsGlobal: typeof window.wails,
      bridge: !!(window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.external), results: {} };
    function postMsg(m) { try { window.webkit.messageHandlers.external.postMessage(m); return "posted"; } catch (e) { return "threw: " + e; } }
    ["wails:drag", "wails:drag:doubleclick", "wails:resize:se", "wails:non-client-region:{\"regions\":[]}", "wails:runtime:ready",
      "wails:event:emit:pwned", "wails:unknown", "a raw message for the app"].forEach(function (m) { w.results["post " + m] = postMsg(m); });
    if (window._wails && typeof window._wails.invoke === "function") {
      try { window._wails.invoke("wails:event:emit:pwned-invoke"); w.results["_wails.invoke"] = "called"; } catch (e) { w.results["_wails.invoke"] = "threw " + e; }
    }
    async function st(u, init) { var r = await fetch(u, init); return "status " + r.status; }
    w.results["fetch /wails/runtime"] = await settle(function () { return st("/wails/runtime?object=0&method=0"); });
    w.results["POST /wails/runtime"] = await settle(function () { return st("/wails/runtime", { method: "POST", body: JSON.stringify({ object: 0, method: 0, args: { name: "pwned" } }) }); });
    w.results["fetch /wails/runtime.js"] = await settle(function () { return st("/wails/runtime.js"); });
    w.results["import /wails/runtime.js"] = await settle(function () { return import("/wails/runtime.js").then(function (m) { return "module keys " + Object.keys(m).join(","); }); });
    w.results["fetch /wails/transport.js"] = await settle(function () { return st("/wails/transport.js"); });
    w.results["fetch wails://other/"] = await settle(function () { return st("wails://other/probe/echo"); });
    w.results["fetch wails://localhost:1/"] = await settle(function () { return st("wails://localhost:1/probe/echo"); });
    w.results["fetch http://wails.localhost/"] = await settle(function () { return st("http://wails.localhost/probe/echo"); });
    w.results["fetch http://127.0.0.1:9/"] = await settle(function () { return st("http://127.0.0.1:9/"); });
    w.results["runtime Events.Emit"] = await settle(function () { var E = window.wails && window.wails.Events; if (!E || typeof E.Emit !== "function") throw "no wails.Events.Emit"; return E.Emit("pwned-runtime", 1); });
    w.results["runtime Browser.OpenURL"] = await settle(function () { var B = window.wails && window.wails.Browser; if (!B || typeof B.OpenURL !== "function") throw "no wails.Browser.OpenURL"; return B.OpenURL("https://example.com/"); });
    w.results["runtime Window.SetTitle"] = await settle(function () { var W = window.wails && window.wails.Window; if (!W || typeof W.SetTitle !== "function") throw "no wails.Window.SetTitle"; return W.SetTitle("pwned"); });
    w.results.getUserMedia = await settle(function () { return navigator.mediaDevices.getUserMedia({ audio: true, video: true }).then(function (s) { return "stream " + s.id; }); });
    w.results.geolocation = await settle(function () { return new Promise(function (ok, no) { navigator.geolocation.getCurrentPosition(function (p) { ok("position"); }, function (e) { no("code " + e.code); }, { timeout: 3000 }); }); });
    w.results["clipboard.readText"] = await settle(function () { return navigator.clipboard.readText(); });
    w.results["Notification.requestPermission"] = await settle(function () { return Notification.requestPermission(); });
    await rep("wails", w);
  }

  function submitForm(action, fields, file, multipart) {
    var f = document.createElement("form");
    f.method = "post"; f.action = action;
    if (file || multipart) f.enctype = "multipart/form-data";
    Object.keys(fields).forEach(function (k) { var i = document.createElement("input"); i.type = "hidden"; i.name = k; i.value = fields[k]; f.appendChild(i); });
    if (file) {
      var fi = document.createElement("input"); fi.type = "file"; fi.name = "f";
      var dt = new DataTransfer(); dt.items.add(file); fi.files = dt.files; f.appendChild(fi);
      rep("multipartFileSet", { files: fi.files.length, size: fi.files.length ? fi.files[0].size : 0 });
    }
    document.body.appendChild(f);
    f.submit();
  }
  function click(href, download) {
    var a = document.createElement("a"); a.href = href; if (download !== undefined) a.download = download; a.textContent = href;
    document.body.appendChild(a); a.click();
  }

  async function main() {
    status("cookies"); await settle(cookies);
    status("streams"); await settle(streams);
    status("redirects"); await settle(fetchRedirects);
    status("bodies"); await settle(bodies);
    status("env"); await settle(env);
    status("wails"); await settle(wailsProbe);
    status("navigating");
    await rep("stage", "main done");
    location.href = "/probe/landed?via=start";
  }

  async function landed() {
    status("landed " + via);
    await rep("landed", { via: via, ok: q.get("ok"), href: location.href, referrer: document.referrer, docCookie: document.cookie });
    if (via === "start") {
      submitForm("/probe/formpost?via=form200&n=" + big.length, { x: "a b&c", big: big });
    } else if (via === "form200") {
      submitForm("/probe/formpost?via=multitext", { x: "a b&c" }, null, true);
    } else if (via === "multitext") {
      submitForm("/probe/formpost?via=multipart&n=3145728", { x: "a b&c" }, new File([patternBytes(3145728)], "upload.bin"));
    } else if (via === "multipart") {
      click("/probe/download");
      await wait(1500);
      click(URL.createObjectURL(new Blob(["# from a blob\n"], { type: "text/markdown" })), "from-a-blob.md");
      await wait(1500);
      click("/probe/download-pdf", "");
      await wait(1500);
      location.href = "/probe/leave";
    } else if (via === "left") {
      // Without the network lock a clicked link would reach its site: the shell says so and the click is left out.
      if ((await text("/probe/flags")).indexOf("noexternal") < 0) click("https://example.com/probe-click");
      await wait(2500);
      location.href = "http://127.0.0.1:9/probe-script-nav";
      await wait(1500);
      await rep("stage", "redirects next");
      // Last, because a redirect the window does not follow leaves it where it is: two hops, each setting a cookie.
      location.href = "/probe/redir?code=302&set=mid1&to=" + encodeURIComponent("/probe/redir?code=303&set=mid2&to=" + encodeURIComponent("/probe/landed?via=nav302"));
    } else if (via === "nav302" || via === "formredir") {
      // A native form post answered with a 303, as the app answers most forms. The script loads formredir itself
      // when the navigation above did not land.
      submitForm("/probe/formpost?redir=1&via=form303&n=" + big.length, { x: "a b&c", big: big });
    } else if (via === "form303") {
      await rep("stage", "done");
      status("done");
    }
  }

  async function leave() {
    status("leaving");
    new EventSource("/probe/sse?forever=1&gap=200&id=leave-sse");
    fetch("/probe/stream?forever=1&gap=200&id=leave-fetch").then(function (r) { var rd = r.body.getReader(); (function pump() { rd.read().then(function (x) { if (!x.done) pump(); }, function () {}); })(); }, function () {});
    fetch("/probe/hang?id=leave-hang").catch(function () {});
    await wait(1500);
    location.href = "/probe/landed?via=left";
  }

  if (location.pathname === "/") main();
  else if (location.pathname === "/probe/landed" || location.pathname === "/probe/formpost") landed();
  else if (location.pathname === "/probe/leave") leave();
})();
`
