#!/usr/bin/env bash
# The Wails spike on macOS: builds the patched Wails (wails/fork.sh), the stand-in server and cmd/spike, runs the spike
# with nobody at the keyboard, and checks S1 (navigation and new windows), S2 (downloads) and the macOS part of S3
# (what a page can reach, and no socket off this computer) from three records: the stand-in's list of the requests it
# was sent and what its page script could reach, the spike's notes on standard error, and lsof. Each case prints PASS
# or FAIL; INFO lines are observations that pass or fail nothing.
#
# It opens a real window, so it needs a logged-in session, but no screen recording or accessibility permission.
# WebKit keeps the window's website data under ~/Library/WebKit/scriobh-wails-spike and ~/Library/Caches/scriobh-wails-spike
# (named after the binary), apart from the app's.
#
#   desktop/shell/scripts/spike.sh [scratch dir]
#
# SPIKE_NO_FORK=1 keeps an existing desktop/shell/.wails instead of writing it again. SPIKE_TAGS sets the build tags
# (default "production", as a release would be built).
set -euo pipefail

# A locked screen (or the screensaver's lock) leaves WebKit's permission requests unanswered and makes the window
# server report a hidden window as on screen, so the probe and the hide checks would fail for a reason that is not
# the shell's. Refuse to run rather than report those as failures.
if [ "$(uname)" = Darwin ] && ioreg -n Root -d1 | grep '"IOConsoleLocked" = Yes' >/dev/null; then
  echo "$(basename "$0"): the screen is locked; this test drives a real window and needs an unlocked screen" >&2
  exit 2
fi
# Under pipefail, `cmd | grep -q` fails when grep stops at its first match and cmd then dies of SIGPIPE; has() reads
# all of its input.
has() { grep "$@" >/dev/null; }
shell="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
desktop="$(cd "$shell/.." && pwd)"
work="${1:-$(mktemp -d "${TMPDIR:-/tmp}/scriobh-wails-spike.XXXXXX")}"
mkdir -p "$work"
work="$(cd "$work" && pwd -P)"
export GOMAXPROCS="${GOMAXPROCS:-2}"

pass=0; failn=0
ok()   { pass=$((pass+1)); echo "PASS  $1"; }
bad()  { failn=$((failn+1)); echo "FAIL  $1"; }
info() { echo "INFO  $1"; }
check() { if eval "$2"; then ok "$1"; else bad "$1"; fi; }
# wait_for waits up to 10 seconds for a condition, and passes or fails the case on it.
wait_for() { for _ in $(seq 1 40); do if eval "$2"; then ok "$1"; return 0; fi; sleep 0.25; done; bad "$1"; return 0; }
# until_true waits up to 10 seconds for a condition and says nothing.
until_true() { for _ in $(seq 1 40); do if eval "$1"; then return 0; fi; sleep 0.25; done; return 1; }

echo "building (records in $work)"
if [ "${SPIKE_NO_FORK:-}" != 1 ] || [ ! -d "$shell/.wails/v3" ]; then
  "$shell/wails/fork.sh" >"$work/fork.log" 2>&1 || { cat "$work/fork.log"; echo "FAIL  the patched Wails could not be written"; exit 1; }
fi
(cd "$desktop/testdata/standin" && go build -o "$work/standin" .)
# The deployment target given to every cgo object, so the linker does not warn that some were built for a newer macOS.
tags="${SPIKE_TAGS-production}"
(cd "$shell" && CGO_CFLAGS="-mmacosx-version-min=11.3" CGO_LDFLAGS="-mmacosx-version-min=11.3" go build -tags "$tags" -o "$work/scriobh-wails-spike" ./cmd/spike)
echo "built with tags: ${tags:-none}"

err="$work/spike.err"
save="$work/saved"; dl="$work/downloads"; data="$work/data"
rm -rf "$save" "$dl" "$data"; mkdir -p "$save" "$dl" "$data"
touch "$work/start-marker"
# The WebKit helper processes that exist before the spike: those that appear after it are taken to be its own.
pgrep -f 'com\.apple\.WebKit\.' 2>/dev/null | sort -n >"$work/webkit-before" || true

rm -f "$work/in"; mkfifo "$work/in"
"$work/scriobh-wails-spike" --standin "$work/standin" --data-dir "$data" --save-dir "$save" --downloads-dir "$dl" <"$work/in" >"$work/spike.out" 2>"$err" &
spike_pid=$!
exec 3>"$work/in"
send() { echo "$*" >&3; }
sampler_pid=""
cleanup() {
  [ -n "$sampler_pid" ] && kill "$sampler_pid" 2>/dev/null || true
  exec 3>&- 2>/dev/null || true
  kill "$spike_pid" 2>/dev/null || true
  pkill -f "^$work/standin\$" 2>/dev/null || true
}
trap cleanup EXIT

port=""
for _ in $(seq 1 80); do
  port="$(sed -n 's/^shell: server ready on port \([0-9]*\)$/\1/p' "$err" | tail -1)"
  [ -n "$port" ] && break
  kill -0 "$spike_pid" 2>/dev/null || break
  sleep 0.25
done
if [ -z "$port" ]; then cat "$err"; echo "FAIL  the spike did not start the stand-in"; exit 1; fi
origin="http://127.0.0.1:$port"
seen() { curl -fsS "$origin/standin/seen"; }
# Lines of the notes written since the last mark.
mark() { mark_at="$(wc -l <"$err" | tr -d ' ')"; seen_at="$(seen | grep -o '"GET [^"]*"' | wc -l | tr -d ' ')"; }
since() { tail -n +"$((mark_at+1))" "$err"; }
seen_since() { seen | grep -o '"GET [^"]*"' | tail -n +"$((seen_at+1))"; }
act() { mark; send "go /p/do-$1"; }
nwin() { grep -c "^shell: windows:" "$err" || true; }
# One window: one for Wails, one visible AppKit window, one on screen for the window server, and exactly one
# WebviewWindow among AppKit's windows (AppKit also keeps a hidden text-input window, TUINSWindow, which is not a page).
one_window() { has -E 'wails=1 appkit-visible=1 server-on-screen=1 ' <<<"$1" && [ "$(grep -o 'WebviewWindow' <<<"$1" | wc -l | tr -d ' ')" = 1 ] \
  && ! sed 's/.*\[//; s/\]$//' <<<"$1" | tr ',' '\n' | grep -v '^WebviewWindow$' | grep -v '(hidden)$' | has .; }
windows_ok() { local n; n="$(nwin)"; send windows; until_true "[ \"\$(nwin)\" -gt $n ]" && one_window "$(grep '^shell: windows:' "$err" | tail -1)"; }
all_windows_ok() { local line; while read -r line; do one_window "$line" || return 1; done < <(grep '^shell: windows:' "$err"); }

# What the shell and its WebKit processes are connected to, sampled every half second for the whole run: any address
# that is not this computer is written to outside.log.
webkit_pids() { pgrep -f 'com\.apple\.WebKit\.' 2>/dev/null | sort -n | comm -13 "$work/webkit-before" - || true; }
(
  while kill -0 "$spike_pid" 2>/dev/null; do
    pids="$(printf '%s\n' "$spike_pid" $(webkit_pids) | paste -sd, -)"
    lsof -nP -a -p "$pids" -i -Fpn 2>/dev/null >>"$work/lsof.raw" || true
    echo "--" >>"$work/lsof.raw"
    printf '%s\n' "$pids" >>"$work/pids.log"
    sleep 0.5
  done
) &
sampler_pid=$!
outside() { sed -n 's/^n//p' "$work/lsof.raw" 2>/dev/null | tr -d '[]' | sed 's/(.*//' | tr '>' '\n' | sed 's/^-//; s/-$//' \
  | grep -v '^$' | grep -vE '^(127\.0\.0\.1|::1|localhost|\*)[:]' | sort -u || true; }

echo
echo "0. the window"
wait_for "the window loaded /desktop/start and was sent to the library" 'seen | has "GET /desktop/start\",\"GET /\""'
wait_for "the title follows the page (title-changed event)" 'has "^shell: page title: Stand-in library · Scríobh$" "$err"'
send url
wait_for "the window's address can be read (URL getter)" 'has "^shell: url: $origin/$" "$err"'
check "one window, as Wails, AppKit and the window server see it" 'windows_ok'
info "$(grep '^shell: windows:' "$err" | tail -1 | sed 's/^shell: //')"
check "the webview's network is locked to this computer (macOS 14+ proxy)" 'has "^shell: webview network locked to loopback: true$" "$err"'

echo
echo "S1. navigation and new windows"
act external
wait_for "a script that leaves for another site is refused and offered" 'since | has "^shell: navigation refused, offered outside: https example.com$"'
until_true 'since | has "^shell: question (not shown"' || true
check "the refusal was noted before the question was put (no question inside the webview callback)" \
  '[ "$(since | grep -n "navigation refused, offered outside" | head -1 | cut -d: -f1)" -lt "$(since | grep -n "question (not shown" | head -1 | cut -d: -f1)" ]'
sleep 0.5
act outlink
wait_for "a clicked link to another site is refused and offered" 'since | has "^shell: navigation refused, offered outside: https example.com$"'
act redirect
wait_for "a server redirect to another site is refused and offered" 'since | has "^shell: navigation refused, offered outside: https example.com$" && seen_since | has "GET /redirect-out"'
act open
wait_for "window.open to another site opens no window and is offered" 'since | has "^shell: new window refused: scheme https$" && since | has "question (not shown, answered no): Open this link in your browser? https://example.com/window-open"'
check "  and no second window exists" windows_ok
act openlocal
wait_for "window.open to an app page opens no window" 'since | has "^shell: new window refused: scheme http$"'
wait_for "  and the app page is loaded in the one window instead" 'seen_since | has "GET /settings"'
check "  and no second window exists" windows_ok
act blanklink
wait_for "a target=_blank link to another site opens no window and is offered" 'since | has "^shell: new window refused: scheme https$" && since | has "https://example.com/blank-link"'
check "  and no second window exists" windows_ok
act blanklocal
wait_for "a target=_blank link to an app page opens no window and loads in the window" 'since | has "^shell: new window refused: scheme http$" && seen_since | has "GET /import"'
check "  and no second window exists" windows_ok
act frame
sleep 1.5
if since | has "navigation refused"; then
  check "a frame to another site is refused by the shell" 'since | has "^shell: navigation refused: frame, scheme https$"'
else
  ok "a frame to another site is refused (by the page's own policy, before the shell is asked)"
fi
mark; send "go /probe/open?do=frame"
wait_for "a frame to another site, on a page whose policy allows frames, is refused by the shell and not offered" \
  'since | has "^shell: navigation refused: frame, scheme https$" && ! since | has "offered outside"'
act localhost
wait_for "a link to localhost is not the app: refused and offered outside" 'since | has "^shell: navigation refused, offered outside: http localhost$"'
act file
sleep 1.5
send url
check "a file: address is not loaded: the window is still on its origin" 'seen_since | has "GET /p/do-file" && until_true "since | grep \"^shell: url: \" | has \"^shell: url: $origin/?do=file\$\""'
if since | has "navigation refused: scheme file"; then info "the shell refused the file: address"; else info "WebKit refused the file: address itself, before asking the shell"; fi
act scheme
wait_for "a system-settings address is refused and not offered" 'since | has "^shell: navigation refused: scheme x-apple.systempreferences$"'
sleep 0.5
mark; send url
wait_for "after all of that the window is still on its origin" 'since | grep "^shell: url: " | has "^shell: url: $origin/"'
check "no window but the one ever existed (every count above, and now)" 'windows_ok && all_windows_ok'

echo
echo "S2. downloads"
exp="$work/expected"; mkdir -p "$exp"
curl -fsS "$origin/download/book.epub" -o "$exp/book.epub"
curl -fsS "$origin/download/book.pdf" -o "$exp/book.pdf"
curl -fsS "$origin/download/evil" -o "$exp/evil"
printf '# From a blob\n' >"$exp/blob.md"
same() { [ -f "$1" ] && [ "$(shasum -a 256 <"$1" | cut -d' ' -f1)" = "$(shasum -a 256 <"$2" | cut -d' ' -f1)" ]; }
act download
wait_for "an attachment lands at the destination" '[ -f "$save/An Leabhar.epub" ]'
check "  with the server's exact bytes" 'same "$save/An Leabhar.epub" "$exp/book.epub"'
act evilname
wait_for "a hostile suggested name is made safe" 'since | has "^shell: download started: suggested" && ls "$save" | has evil'
evil="$(ls "$save" | grep evil | head -1 || true)"
info "the hostile name was suggested as $(since | sed -n 's/^shell: download started: suggested \(.*\), kept as .*/\1/p' | head -1) and kept as \"$evil\""
check "  with the server's exact bytes" 'same "$save/$evil" "$exp/evil"'
check "  and nothing was written outside the destination" '[ -z "$(ls -a /tmp/ /private/tmp/ 2>/dev/null | grep "^\.evil")" ] && ! ls -a "$save" | has "^\.\.[^.]" && ! ls -a "$save" | has "^\.[^.]"'
act blob
wait_for "a download the page made itself (a blob) lands at the destination" '[ -f "$save/from-a-blob.md" ]'
check "  with the page's exact bytes" 'same "$save/from-a-blob.md" "$exp/blob.md"'
act pdfattr
wait_for "a PDF behind a link with the download attribute lands at the destination" '[ -f "$save/An Leabhar.pdf" ]'
check "  with the server's exact bytes" 'same "$save/An Leabhar.pdf" "$exp/book.pdf"'
rm -f "$save/An Leabhar.pdf"
act pdf
wait_for "a PDF attachment behind a plain link (no download attribute) is saved, not shown" '[ -f "$save/An Leabhar.pdf" ] && same "$save/An Leabhar.pdf" "$exp/book.pdf"'
sleep 0.5
check "the private download folder is empty once every file is placed" '[ -z "$(find "$dl" -mindepth 1 2>/dev/null)" ]'
check "the destination holds exactly the files saved" '[ "$(ls -A "$save" | wc -l | tr -d " ")" = 4 ]'
check "nothing was written to ~/Downloads" '[ -z "$(find "$HOME/Downloads" -maxdepth 1 -newer "$work/start-marker" \( -name "*Leabhar*" -o -name "*evil*" -o -name "*blob*" \) 2>/dev/null)" ]'
check "every download was reported placed" '[ "$(grep -c "^shell: download placed: true" "$err")" = 5 ]'
check "the window stayed on the page through every download" 'send url; sleep 0.5; grep "^shell: url: " "$err" | tail -1 | has "^shell: url: $origin/"'

echo
echo "S3. what a page can reach (macOS)"
probe() { # label, path
  mark; send "go $2"
  if until_true 'seen | has "\"done\":true"' ; then :; fi
  sleep 1
  seen | python3 -c 'import json,sys; print(json.dumps(json.load(sys.stdin)["probe"]["wails"], indent=1, sort_keys=True))' >"$work/probe-$1.json" 2>/dev/null || echo '{}' >"$work/probe-$1.json"
}
result() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("results",{}).get(sys.argv[2],"missing"))' "$work/probe-$1.json" "$2"; }
field() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get(sys.argv[2],"missing"))' "$work/probe-$1.json" "$2"; }
probe app "/p/do-wailsprobe"
since >"$work/notes-probe-app"
probe open "/probe/open?do=wailsprobe"
since >"$work/notes-probe-open"
for p in app open; do
  label="the app's own page policy"; [ $p = open ] && label="a page policy that lets requests out"
  echo "  -- under $label"
  check "the probe ran" '[ "$(field $p done)" = True ]'
  info "Wails runtime in the page: _wails=$(field $p runtime) [$(field $p runtimeKeys)], wails=$(field $p wailsGlobal), native bridge=$(field $p macBridge)"
  check "getUserMedia is out of reach" 'result $p getUserMedia | has -E "^rejected: (NotAllowedError|no mediaDevices)"'
  info "getUserMedia: $(result $p getUserMedia | cut -c1-80) (WebKit's source checks macOS's camera and microphone permission before it asks the window's deny policy, so this answer is macOS's and WebKit's; which macOS state gave it here, the missing usage descriptions or the permission of the app that launched the spike, was not pinned down)"
  check "geolocation is denied" 'result $p geolocation | has "^rejected: code 1"'
  check "clipboard.readText is denied" 'result $p clipboard.readText | has "^rejected: NotAllowedError"'
  check "clipboard.read is denied" 'result $p clipboard.read | has "^rejected: NotAllowedError"'
  check "notifications are not granted" 'result $p Notification.requestPermission | has -E "^(rejected|resolved: (denied|default))" && ! result $p Notification.permission | has granted'
  check "fetch(\"/wails/runtime\") only reaches the stand-in (a 404), never Wails" 'result $p "fetch /wails/runtime" | has "^resolved: status 404" && result $p "POST /wails/runtime" | has "^resolved: status 405\|^resolved: status 404"'
  for r in "fetch wails://localhost/wails/runtime" "fetch wails://localhost/" "fetch http://wails.localhost/wails/runtime" "runtime Events.Emit"; do
    info "$r: $(result $p "$r")"
  done
done
check "under the app's own page policy, no request reached Wails' asset server" '! has "asset request reached Wails" "$work/notes-probe-app"'
info "under a page policy that lets requests out, these reached Wails' wails:// scheme handler: $(grep "asset request reached Wails" "$work/notes-probe-open" | sed 's/^shell: asset request reached Wails: //' | paste -sd';' - || true)"
check "  and the shell's asset middleware answered every one with 403, so none reached a Wails route" \
  '[ "$(grep -c "asset request reached Wails" "$err")" = "$(grep -c "asset request reached Wails" "$work/notes-probe-open")" ] && result open "fetch wails://localhost/wails/runtime" | has "^rejected"'
check "no event a page sent reached the app" '! has "EVENT REACHED THE APP" "$err"'
check "wails:event:emit was refused by Wails (AllowSimpleEventEmit off)" 'has "AllowSimpleEventEmit is not set" "$err"'
check "the shell survived every message (drag and resize with no mouse event, unknown messages)" 'kill -0 "$spike_pid"'
info "Wails' own log lines about page messages: $(grep -E 'level=(WARN|ERROR)' "$err" | sed 's/.*msg=//' | cut -c1-90 | sort | uniq -c | tr -s ' ' | paste -sd';' -)"
info "wails:runtime:ready was accepted $(grep -c '^shell: wails runtime ready$' "$err") times; the probe sent it twice (Wails' injected runtime itself did not send it on these pages)"
sleep 1
kill "$sampler_pid" 2>/dev/null || true; wait "$sampler_pid" 2>/dev/null || true; sampler_pid=""
info "processes watched with lsof: $(tr ',' '\n' <"$work/pids.log" | sort -u | while read -r p; do ps -o comm= -p "$p" 2>/dev/null | sed 's|.*/||'; done | sort | uniq -c | tr -s ' ' | paste -sd';' -)"
check "the networking process that served the window was among those watched" \
  "grep -h '^p' '$work/lsof.raw' | sort -u | sed 's/^p//' | while read -r p; do ps -o comm= -p \"\$p\" 2>/dev/null; done | has 'com.apple.WebKit.Networking'"
check "no socket of the shell or its WebKit processes went off this computer, the whole run" '[ -z "$(outside)" ]'
[ -z "$(outside)" ] || info "off-loopback addresses seen: $(outside | paste -sd' ' -)"

echo
echo "the end"
send quit
for _ in $(seq 1 40); do kill -0 "$spike_pid" 2>/dev/null || break; sleep 0.25; done
check "the spike quit when asked" '! kill -0 "$spike_pid" 2>/dev/null'
status=0; wait "$spike_pid" 2>/dev/null || status=$?
check "  with exit status 0 (no crash while the window and its observers were torn down)" '[ "$status" = 0 ]'
check "and the stand-in stopped with it" '! pgrep -f "^$work/standin\$" >/dev/null'

echo
echo "S3, without the network lock: what WebKit does with a clicked link (an observation; it passes or fails nothing)"
rm -rf "$data"; mkdir -p "$data"
rm -f "$work/in2"; mkfifo "$work/in2"
pgrep -f 'com\.apple\.WebKit\.' 2>/dev/null | sort -n >"$work/webkit-before"
SPIKE_NO_NETLOCK=1 "$work/scriobh-wails-spike" --standin "$work/standin" --data-dir "$data" --save-dir "$save" --downloads-dir "$dl" <"$work/in2" >/dev/null 2>"$work/nolock.err" &
spike_pid=$!
exec 3>"$work/in2"
until_true 'has "page title: Stand-in library" "$work/nolock.err"' || true
send "go /p/do-outlink"
: >"$work/nolock.lsof"
for _ in $(seq 1 25); do
  lsof -nP -a -p "$(printf '%s\n' "$spike_pid" $(webkit_pids) | paste -sd, -)" -i 2>/dev/null | awk 'NR>1' | grep -vE '127\.0\.0\.1|\[::1\]' >>"$work/nolock.lsof" || true
  sleep 0.2
done
if [ -s "$work/nolock.lsof" ]; then
  info "without the lock, a clicked link that the policy refused still opened: $(awk '{print $1, $8, $9}' "$work/nolock.lsof" | sort -u | paste -sd';' -)"
else
  info "without the lock, a clicked link opened no socket off this computer this time"
fi
has "^shell: navigation refused, offered outside: https example.com$" "$work/nolock.err" && info "  (and the policy did refuse it: the navigation never happened)"
send quit
for _ in $(seq 1 40); do kill -0 "$spike_pid" 2>/dev/null || break; sleep 0.25; done

echo
echo "spike: $pass passed, $failn failed (records in $work)"
[ "$failn" -eq 0 ]
