#!/usr/bin/env bash
# The desktop IPC probe on macOS (docs/plans/DESKTOP-IPC.md, phase 1): builds the patched Wails and cmd/ipcprobe, and
# runs the probe three times with nobody at the keyboard. The window loads its pages from wails://localhost; the shell's
# asset middleware passes them over a Unix socket to a throwaway server (launches 1 and 2) or serves them itself
# (launch 3, --direct, to tell the engine's behaviour from the proxy's). Launch 2 reuses launch 1's website data, so
# what persists across a relaunch is seen. The webview's network lock points at a loopback listener this script owns,
# with nothing excluded, so every connection WebKit tries is counted, however short.
#
# Each case prints PASS or FAIL against what the IPC design needs; INFO lines are observations. A FAIL here is a
# finding about the engine, not a broken test.
#
# It opens a real window (a logged-in session is needed, no accessibility permission). WebKit keeps the probe's website
# data under ~/Library/WebKit/scriobh-ipc-probe and ~/Library/Caches/scriobh-ipc-probe (named after the binary, apart
# from the app's); the script clears both before launch 1.
#
#   desktop/shell/scripts/ipcprobe.sh <scratch dir>
#
# IPCPROBE_NO_FORK=1 keeps an existing desktop/shell/.wails.
set -euo pipefail
shell="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
[ $# -eq 1 ] || { echo "usage: $0 <scratch dir>" >&2; exit 2; }
work="$1"
mkdir -p "$work"
work="$(cd "$work" && pwd -P)"
export GOMAXPROCS="${GOMAXPROCS:-2}"
bin="$work/scriobh-ipc-probe"

echo "building (records in $work)"
if [ "${IPCPROBE_NO_FORK:-}" != 1 ] || [ ! -d "$shell/.wails/v3" ]; then
  "$shell/wails/fork.sh" >"$work/fork.log" 2>&1 || { cat "$work/fork.log"; echo "FAIL  the patched Wails could not be written"; exit 1; }
fi
(cd "$shell" && CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0" go build -tags production -o "$bin" ./cmd/ipcprobe)

rm -rf "$HOME/Library/WebKit/scriobh-ipc-probe" "$HOME/Library/Caches/scriobh-ipc-probe"

# The lock's proxy: a loopback listener that records every connection WebKit makes to it.
counter_pid=""
python3 -c '
import socket, sys, time
s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", 0)); s.listen(64)
open(sys.argv[1] + ".port", "w").write(str(s.getsockname()[1]))
log = open(sys.argv[1], "a", buffering=1)
while True:
    c, a = s.accept(); c.settimeout(1)
    try: d = c.recv(16)
    except Exception: d = b""
    log.write("%d accept first-bytes=%s\n" % (time.time() * 1000, d.hex())); c.close()
' "$work/accepts" &
counter_pid=$!
probe_pid=""
cleanup() {
  [ -n "$probe_pid" ] && kill "$probe_pid" 2>/dev/null || true
  [ -n "$counter_pid" ] && kill "$counter_pid" 2>/dev/null || true
}
trap cleanup EXIT
for _ in $(seq 1 40); do [ -s "$work/accepts.port" ] && break; sleep 0.25; done
lockport="$(cat "$work/accepts.port")"

# launch <label> [flags]: one run, until the page reports the end of its sequence or two minutes pass.
launch() {
  local label="$1" d="$work/$1"; shift
  rm -rf "$d"; mkdir -p "$d/save"
  mkfifo "$d/in"
  pgrep -f 'com\.apple\.WebKit\.' 2>/dev/null | sort -n >"$d/webkit-before" || true
  "$bin" --sock-dir "$d/sock" --save-dir "$d/save" --lock-port "$lockport" "$@" <"$d/in" >"$d/out" 2>"$d/err" &
  probe_pid=$!
  exec 3>"$d/in"
  local after=0
  for _ in $(seq 1 240); do
    pids="$(printf '%s\n' "$probe_pid" $(pgrep -f 'com\.apple\.WebKit\.' 2>/dev/null | sort -n | comm -13 "$d/webkit-before" - || true) | paste -sd, -)"
    echo "$pids" >>"$d/pids"
    lsof -nP -a -p "$pids" -i -Fpcn 2>/dev/null >>"$d/lsof" || true
    grep -q '"v":"done"' "$d/err" && break
    if grep -q '"v":"redirects next"' "$d/err"; then after=$((after+1)); [ $after -gt 16 ] && break; fi
    kill -0 "$probe_pid" 2>/dev/null || break
    sleep 0.5
  done
  echo url >&3; sleep 1
  if grep -q '"v":"redirects next"' "$d/err" && ! grep -q '"v":"done"' "$d/err"; then
    # The navigation through redirects did not land: load the page that posts a form answered with a 303.
    echo "go /probe/landed?via=formredir" >&3; sleep 5; echo url >&3; sleep 1
  fi
  echo quit >&3; exec 3>&-
  for _ in $(seq 1 20); do kill -0 "$probe_pid" 2>/dev/null || break; sleep 0.25; done
  kill "$probe_pid" 2>/dev/null || true
  probe_pid=""
  echo "  launch $label finished"
}

echo "running"
launch 1-socket
launch 2-socket-again
launch 3-direct --direct
# Without the lock: the same answers for cookies and redirects show the lock is not what changes them. The page leaves
# out its click on another site's link (it would reach that site).
launch 4-socket-nolock --netlock off
kill "$counter_pid" 2>/dev/null || true; counter_pid=""

python3 - "$work" <<'PY'
import json, os, sys
work = sys.argv[1]
passed = failed = 0
def res(ok, msg):
    global passed, failed
    if ok: passed += 1
    else: failed += 1
    print(("PASS  " if ok else "FAIL  ") + msg)
def info(msg): print("INFO  " + msg)

def load(label):
    recs, notes = [], []
    for line in open(os.path.join(work, label, "err"), errors="replace"):
        if line.startswith("probe: "):
            try: recs.append(json.loads(line[7:]))
            except ValueError: pass
        elif line.startswith("shell: "):
            notes.append(line[7:].rstrip("\n"))
    rep = {}
    for r in recs:
        if r["ev"] == "report":
            try: rep.setdefault(r["k"], json.loads(r["v"]))
            except ValueError: rep.setdefault(r["k"], r["v"])
    return recs, notes, rep, open(os.path.join(work, label, "err"), errors="replace").read()

runs = {l: load(l) for l in ("1-socket", "2-socket-again", "3-direct", "4-socket-nolock")}
for label, (recs, notes, rep, raw) in runs.items():
    print("\n== launch " + label)
    reqs = [r for r in recs if r["ev"] == "req"]
    bodies = {r["kind"]: r for r in recs if r["ev"] == "body"}
    cancels = {r["id"]: r for r in recs if r["ev"] == "cancel"}
    s = rep.get("streams", {})
    # 1. streaming
    sse = (s.get("sse") or {}).get("arrivals", [])
    ats = [a["at"] for a in sse]
    res(len(sse) == 5 and all(200 < b - a < 400 for a, b in zip(ats, ats[1:])), "1. EventSource delivers each event as it is sent (arrivals ms: %s)" % ats)
    fs = s.get("fetchStream", "")
    try: chunks = [c["at"] for c in json.loads(fs[4:])["chunks"]]
    except Exception: chunks = []
    res(len(chunks) == 5 and all(200 < b - a < 400 for a, b in zip(chunks, chunks[1:])), "1. a fetch stream delivers each chunk as it is sent (arrivals ms: %s)" % chunks)
    # 2. disconnect
    for cid, what in (("abort-fetch", "an aborted fetch"), ("sse-close", "EventSource.close()"), ("leave-sse", "leaving the page (EventSource)"),
                      ("leave-fetch", "leaving the page (fetch stream)"), ("leave-hang", "leaving the page (pending fetch)")):
        c = cancels.get(cid)
        res(c is not None, "2. %s ends the server's request context%s" % (what, " after %d ms" % c["ms"] if c else ""))
    # 3. cookies
    c = rep.get("cookies", {})
    first = next((r for r in reqs if r["path"] == "/"), {})
    info("cookies: before=%r afterSingles=%r afterMulti=%r afterSinglesAuth=%r document.cookie after a script set one=%r" % (
        c.get("before"), c.get("afterSingles"), c.get("afterMulti"), c.get("afterSinglesAuth"), c.get("docCookieAfterScript")))
    res(bool(c.get("afterSingles")), "3. a cookie set by a response (one Set-Cookie per response) comes back on the next request")
    res("c_js=1" in (c.get("docCookieAfterScript") or ""), "3. a cookie a page script sets is kept (document.cookie)")
    res(any("Cookie" in r for r in reqs), "3. any request at all carried a Cookie header (%d requests)" % len(reqs))
    if label == "2-socket-again":
        res("Cookie" in first, "3. the persistent cookie from launch 1 comes back on launch 2's first request")
    # 4. redirects
    fr = rep.get("fetchRedirects", {})
    for code in ("301", "302", "303", "307"):
        v = fr.get(code, {})
        res(isinstance(v, dict) and v.get("redirected") is True, "4. fetch follows a %s (got status %s, redirected=%s, Location visible to the script: %r)" % (
            code, v.get("status") if isinstance(v, dict) else v, v.get("redirected") if isinstance(v, dict) else "-", v.get("location") if isinstance(v, dict) else "-"))
    x = fr.get("xhr302", {})
    res(isinstance(x, dict) and x.get("status") == 200, "4. XMLHttpRequest follows a 302 (got status %s)" % (x.get("status") if isinstance(x, dict) else x))
    url = [n for n in notes if n.startswith("url: ")]
    landed302 = any(r["path"] == "/probe/landed" and "via=nav302" in r.get("query", "") for r in reqs)
    res(landed302, "4. a navigation through a 302 and a 303 (each setting a cookie) lands on the target")
    info("4. the window's address after that navigation: %s" % (url[0][5:] if url else "none noted"))
    form303 = [r for r in reqs if r["path"] == "/probe/formpost" and "via=form303" in r.get("query", "")]
    res(bool(form303) and any(r["path"] == "/probe/landed" and "via=form303" in r.get("query", "") for r in reqs),
        "4. a native form post answered with a 303 lands on the target (the post reached the server: %s)" % bool(form303))
    info("4. the window's address after that form post: %s" % (url[-1][5:] if len(url) > 1 else "none noted"))
    # 5. bodies
    for kind in ("fetch-urlencoded-string", "fetch-urlsearchparams", "fetch-json", "fetch-formdata", "fetch-blob", "fetch-arraybuffer", "fetch-keepalive",
                 "xhr-urlencoded", "xhr-formdata", "form200", "multitext", "multipart"):
        b = bodies.get(kind)
        res(bool(b and b.get("ok")), "5. body intact: %s (%s)" % (kind, "len %s of %s, server %s ms" % (b.get("len"), b.get("want"), b.get("ms")) if b else "no request"))
    bo = rep.get("bodies", {})
    info("5. sendBeacon: %s" % bo.get("beacon"))
    for k in ("fetchFormData5MB", "fetchBlob5MB", "xhrFormData5MB"):
        if isinstance(bo.get(k), dict): info("5. %s round trip in the page: %s ms" % (k, bo[k].get("clientMs")))
    # 6. downloads
    started = [n for n in notes if n.startswith("download started")]
    res(any("/probe/download " in n or n.endswith("/probe/download") or "probe-download" in n for n in started), "6. an attachment from the scheme starts a download")
    res(any("blob:" in n for n in started), "6. a blob: link with download starts a download")
    res(any("download-pdf" in n or "probe.pdf" in n for n in started), "6. a link with the download attribute to an attachment starts a download")
    info("6. downloads noted: %s" % (started or "none"))
    info("6. requests for the attachment URLs reached the server: %s" % [r["path"] for r in reqs if r["path"].startswith("/probe/download")])
    # 7. what the webview says about where a request comes from
    seen = {}
    for r in reqs:
        key = (r["method"], r["path"].split("?")[0])
        if key[1] in ("/", "/probe/body", "/probe/formpost", "/probe/cookie/echo", "/probe/sse", "/probe/landed", "/probe/probe.js"):
            seen.setdefault(key, set()).add("Origin=%s Sec-Fetch-Site=%s Sec-Fetch-Mode=%s Referer=%s" % (r.get("Origin"), r.get("Sec-Fetch-Site"), r.get("Sec-Fetch-Mode"), r.get("Referer")))
    for k, v in sorted(seen.items()):
        info("7. %s %s: %s" % (k[0], k[1], "; ".join(sorted(v))))
    res(not any("wailsHeaders" in r for r in reqs), "7. no X-Wails-* header reached the server")
    info("7. Host the server saw: %s" % sorted({r["host"] for r in reqs}))
    # 8. secure context and storage
    e = rep.get("env", {})
    info("5. Wails' fetch and XHR body shim is in the page: %s" % e.get("fetchShim"))
    info("8. isSecureContext=%s crypto.subtle digest=%s randomUUID=%s clipboard.writeText=%s" % (e.get("secure"), e.get("digest"), e.get("randomUUID", "")[:6], e.get("clipboardWrite")))
    info("8. serviceWorker.register: sync=%s async=%s" % (e.get("swRegisterSync"), e.get("swRegister")))
    info("8. localStorage previous=%r IndexedDB %s caches=%s Worker=%s" % (e.get("lsPrev"), e.get("idb"), e.get("caches"), e.get("worker")))
    if label == "2-socket-again":
        res(bool(e.get("lsPrev")), "8. localStorage written in launch 1 is there in launch 2")
        res("prev=launch" in (e.get("idb") or ""), "8. IndexedDB written in launch 1 is there in launch 2")
    res(e.get("secure") is True, "8. the page is a secure context")
    # 9. the Wails runtime on the same origin
    w = rep.get("wails", {})
    r9 = w.get("results", {})
    info("9. injected runtime: _wails=%s [%s] wails=%s bridge=%s" % (w.get("runtime"), w.get("runtimeKeys"), w.get("wailsGlobal"), w.get("bridge")))
    for k in ("fetch /wails/runtime", "POST /wails/runtime", "fetch /wails/runtime.js", "import /wails/runtime.js", "fetch /wails/transport.js",
              "runtime Events.Emit", "runtime Browser.OpenURL", "runtime Window.SetTitle", "fetch wails://other/", "fetch http://127.0.0.1:9/"):
        info("9. %s: %s" % (k, r9.get(k)))
    res(all(str(r9.get(k, "")).startswith(("ok: status 403", "err")) for k in ("fetch /wails/runtime", "POST /wails/runtime", "fetch /wails/runtime.js", "fetch /wails/transport.js")),
        "9. every Wails route on the page's own origin is answered 403 by the shell's middleware")
    res("EVENT REACHED THE APP" not in raw, "9. no event a page sent reached the app")
    res("AllowSimpleEventEmit is not set" in raw, "9. wails:event:emit was refused by Wails (AllowSimpleEventEmit off)")
    info("9. wails:runtime:ready accepted %d times" % sum(1 for n in notes if n == "wails runtime ready"))
    # 11. navigation lock
    if label != "4-socket-nolock":
        res(any(n.startswith("navigation refused: main=true new=false https://example.com/probe-click") for n in notes), "11. a clicked link to another site is refused by the policy")
    info("11. other refusals noted: %s" % [n for n in notes if n.startswith(("navigation refused", "asset request for another host"))])
    # 10. sockets
    lsof = open(os.path.join(work, label, "lsof")).read()
    # Sampling every half second shows that nothing listens; it can miss a short connection (the counter below is exact).
    res("\nn" not in "\n" + lsof, "10. lsof sampling saw no TCP or UDP socket on the probe or its WebKit processes (%d samples; short connections can be missed)" % sum(1 for _ in open(os.path.join(work, label, "pids"))))

acc = open(os.path.join(work, "accepts")).read().splitlines() if os.path.exists(os.path.join(work, "accepts")) else []
print("\n== all launches")
info("10. connections WebKit made to the lock's proxy (loopback), launches 1 to 3: %d %s" % (len(acc), acc))
clicks = sum(1 for l in ("1-socket", "2-socket-again", "3-direct") if any(n.startswith("navigation refused: main=true new=false https://example.com/probe-click") for n in runs[l][1]))
res(len(acc) == clicks, "10. with the lock, the only connections WebKit tried were one per clicked outside link, and they went to the lock's loopback port (%d connections, %d clicks)" % (len(acc), clicks))
print("\nipcprobe: %d passed, %d failed (records in %s)" % (passed, failed, work))
sys.exit(1 if failed else 0)
PY
