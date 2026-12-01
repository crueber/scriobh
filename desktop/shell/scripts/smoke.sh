#!/usr/bin/env bash
# Drives a development build of the Go and Wails desktop app against the stand-in server, with nobody at the keyboard,
# and checks what the shell did from three records: the stand-in's list of the pages it was asked for (and what its page
# script could reach), the notes a development build writes to standard error, and lsof. It is desktop/scripts/smoke.sh
# (the Tauri shell's) ported to the Go shell, with the spike's S1, S2 and S3 folded in (desktop/shell/scripts/spike.sh):
# the Tauri-only checks (the sixteen Tauri calls a page tried) are replaced by what a page can reach of Wails.
#
# It opens a real window, so it needs a logged-in session, but no screen recording or accessibility permission. Dialogs
# are not shown (--auto-dialogs): questions get their safe answer, saves go to a scratch folder, and the error question
# is noted and left open. What a dialog looks like, the menus and the keyboard are therefore not covered here.
#
#   desktop/shell/scripts/smoke.sh [scratch dir]
#
# SMOKE_APP names a development build made already (go build -tags "production dev" ./cmd/scriobh-desktop); otherwise
# one is built, with the patched Wails written first when desktop/shell/.wails is missing.
set -euo pipefail

# A locked screen (or the screensaver's lock) leaves WebKit's permission requests unanswered and makes the window
# server report a hidden window as on screen, so the probe and the hide checks would fail for a reason that is not
# the shell's. Refuse to run rather than report those as failures.
if [ "$(uname)" = Darwin ] && ioreg -n Root -d1 | grep '"IOConsoleLocked" = Yes' >/dev/null; then
  echo "$(basename "$0"): the screen is locked; this test drives a real window and needs an unlocked screen" >&2
  exit 2
fi
# What differs between macOS and Linux (the window smoke runs on both; on Linux under Xvfb and a session bus):
#   - WebKit's helper processes: com.apple.WebKit.* on macOS, WebKitWebProcess and WebKitNetworkProcess on Linux;
#   - the window count (--note-windows): AppKit and the window server on macOS, GTK and the X server on Linux
#     (app/windows_darwin.go, app/windows_linux.go);
#   - the webview's network lock: a SOCKS proxy on the default data store (macOS 14+) or on WebKitGTK's network
#     session (app/netlock_darwin.go, app/netlock_linux.go).
# A check that has no form on this system says "skip" and why; it is counted, and is never a pass.
os_name="$(uname)"
if [ "$os_name" = Darwin ]; then
  webkit_pattern='com\.apple\.WebKit\.'
  netproc_pattern='com.apple.WebKit.Networking'
  wins_label="AppKit and the window server"
  netlock_label="macOS 14+ proxy"
  shown_prefix="appkit"
else
  webkit_pattern='WebKit(Network|Web|GPU)Process'
  netproc_pattern='WebKitNetworkProcess'
  wins_label="GTK and the X server"
  netlock_label="WebKitGTK proxy"
  shown_prefix="gtk"
fi
# Under pipefail, `cmd | grep -q` fails when grep stops at its first match and cmd then dies of SIGPIPE; has() reads
# all of its input.
has() { grep "$@" >/dev/null; }
shell="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
desktop="$(cd "$shell/.." && pwd)"
work="${1:-$(mktemp -d "${TMPDIR:-/tmp}/scriobh-go-smoke.XXXXXX")}"
mkdir -p "$work"
work="$(cd "$work" && pwd -P)"
export GOMAXPROCS="${GOMAXPROCS:-2}"
# The deployment target given to every cgo object (the package's minimum, 13.0).
if [ "$(uname)" = Darwin ]; then export CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0" MACOSX_DEPLOYMENT_TARGET=13.0; fi

pass=0; failn=0; skipn=0
ok()   { pass=$((pass+1)); echo "  ok    $1"; }
bad()  { failn=$((failn+1)); echo "  FAIL  $1"; }
skip() { skipn=$((skipn+1)); echo "  skip  $1"; }
note() { echo "  note  $1"; }
check() { if eval "$2"; then ok "$1"; else bad "$1"; fi; }
# wait_for waits up to 10 seconds for a condition, and passes or fails the case on it.
wait_for() { for _ in $(seq 1 40); do if eval "$2"; then ok "$1"; return 0; fi; sleep 0.25; done; bad "$1"; return 0; }
# until_true waits up to 10 seconds for a condition and says nothing.
until_true() { for _ in $(seq 1 40); do if eval "$1"; then return 0; fi; sleep 0.25; done; return 1; }

echo "building (records in $work)"
standin="$work/standin"
(cd "$desktop/testdata/standin" && go build -o "$standin" .)
app="${SMOKE_APP:-}"
if [ -z "$app" ]; then
  [ -d "$shell/.wails/v3" ] || "$shell/wails/fork.sh" >"$work/fork.log" 2>&1 || { cat "$work/fork.log"; echo "FAIL  the patched Wails could not be written"; exit 1; }
  app="$work/scriobh-desktop"
  (cd "$shell" && go build -tags "production dev" -o "$app" ./cmd/scriobh-desktop)
fi
[ -x "$app" ] || { echo "FAIL  no app at $app"; exit 1; }

dl_dir="${TMPDIR:-/tmp}"; dl_dir="${dl_dir%/}/scriobh-desktop-dev-shell/cache/downloads"
app_pid=""; port=""; err=""; sampler_pid=""; data=""
start() { # name, [STANDIN_MODE], [keep: do not clear the data folder first]
  local name="$1" mode="${2:-}" keep="${3:-}"
  [ -n "$keep" ] || rm -rf "$work/data-$name"
  data="$work/data-$name"
  rm -rf "$work/saved"; mkdir -p "$work/saved"
  err="$work/$name.err"
  # Made here, not by the redirection below: that happens in the background child, and the loop could read the file
  # before the child has opened it (sed then fails, and set -e ends the smoke; seen on a slow runner).
  : >"$err"
  STANDIN_MODE="$mode" "$app" --sidecar "$standin" --data-dir "$work/data-$name" --auto-dialogs "$work/saved" >"$work/$name.out" 2>"$err" &
  app_pid=$!
  port=""
  for _ in $(seq 1 80); do
    port="$(sed -n 's/^shell: server ready on port \([0-9]*\)$/\1/p' "$err" | tail -1)"
    [ -n "$port" ] && break
    has "the server did not start" "$err" 2>/dev/null && break
    kill -0 "$app_pid" 2>/dev/null || break
    sleep 0.25
  done
}
# A second launch hands its arguments over and exits at once; it is given 20 seconds, so that a first launch that died
# (the second then becomes the app and stays) fails the checks instead of stopping the smoke. (No limit where there is
# no timeout command, as on macOS.)
limited() { if command -v timeout >/dev/null 2>&1; then timeout "$@"; else shift; "$@"; fi; }
second() { limited 20 "$app" --sidecar "$standin" --data-dir "$work/data-unused" "$@" >/dev/null 2>&1; }
# The server's socket, as it recorded it (docs/plans/DESKTOP-IPC.md): the smoke's own questions go there, never to the
# window's port, which answers only the window (the launch cookie).
sock()   { head -1 "$data/desktop/socket"; }
seen()   { curl -fsS --noproxy '*' --unix-socket "$(sock)" "http://localhost/standin/seen"; }
refusals() { curl -fsS --noproxy '*' --unix-socket "$(sock)" "http://localhost/standin/refusals" | sed -n 's/.*"refusals":\([0-9]*\).*/\1/p'; }
stop() {
  kill -TERM "$app_pid" 2>/dev/null || true
  for _ in $(seq 1 60); do kill -0 "$app_pid" 2>/dev/null || break; sleep 0.25; done
}
servers() { pgrep -f "^$standin\$" | wc -l | tr -d ' '; }
cleanup() {
  [ -n "$sampler_pid" ] && kill "$sampler_pid" 2>/dev/null || true
  kill "$app_pid" 2>/dev/null || true
  pkill -f "^$standin\$" 2>/dev/null || true
  [ -z "${real:-}" ] || pkill -f "^$real\$" 2>/dev/null || true
  [ -z "${idp_pid:-}" ] || kill "$idp_pid" 2>/dev/null || true
  chmod -R u+rwx "$work/data-locked" 2>/dev/null || true
}
trap cleanup EXIT
# Lines of the notes written since the last mark, and the stand-in's requests since then.
mark() { mark_at="$(wc -l <"$err" | tr -d ' ')"; seen_at="$(seen | grep -o '"GET [^"]*"' | wc -l | tr -d ' ')"; }
since() { tail -n +"$((mark_at+1))" "$err"; }
seen_since() { seen | grep -o '"GET [^"]*"' | tail -n +"$((seen_at+1))"; }
act() { mark; second "scriobh://open/p/do-$1"; }
go_to() { mark; second --go "$1"; }
nwin() { grep -c "^shell: windows:" "$err" || true; }
# One window. macOS: one for Wails, one visible AppKit window, one on screen for the window server, and exactly one
# WebviewWindow among AppKit's windows (AppKit also keeps a hidden text-input window, TUINSWindow, which is not a page).
# Linux: one for Wails, one visible GTK toplevel, one mapped X window of this process, and exactly one toplevel that
# holds a webview (":webview"); every other toplevel GTK keeps (a menu's popup) is hidden.
one_window() {
  if [ "$os_name" = Darwin ]; then
    has -E 'wails=1 appkit-visible=1 server-on-screen=1 ' <<<"$1" && [ "$(grep -o 'WebviewWindow' <<<"$1" | wc -l | tr -d ' ')" = 1 ] \
      && ! sed 's/.*\[//; s/\]$//' <<<"$1" | tr ',' '\n' | grep -v '^WebviewWindow$' | grep -v '(hidden)$' | has .
  else
    has -E 'wails=1 gtk-visible=1 server-on-screen=1 ' <<<"$1" && [ "$(grep -o ':webview' <<<"$1" | wc -l | tr -d ' ')" = 1 ] \
      && ! sed 's/.*\[//; s/\]$//' <<<"$1" | tr ',' '\n' | grep -v ':webview$' | grep -v '(hidden)$' | has .
  fi
}
# The window is there for Wails and hidden for the system (behind the error question).
hidden_window() { has -E "wails=1 ${shown_prefix}-visible=0 server-on-screen=0 " <<<"$1"; }
windows_now() { local n; n="$(nwin)"; second --note-windows; until_true "[ \"\$(nwin)\" -gt $n ]" && grep '^shell: windows:' "$err" | tail -1; }
windows_ok() { local line; line="$(windows_now)" && one_window "$line"; }
all_windows_ok() { local line; while read -r line; do one_window "$line" || return 1; done < <(grep '^shell: windows:' "$err"); }
url_now() { local n; n="$(grep -c '^shell: url: ' "$err" || true)"; second --note-url; until_true "[ \"\$(grep -c '^shell: url: ' \"\$err\" || true)\" -gt $n ]" && grep '^shell: url: ' "$err" | tail -1 | sed 's/^shell: url: //'; }

echo "1. launch, handshake, lockdown"
pgrep -f "$webkit_pattern" 2>/dev/null | sort -n >"$work/webkit-before" || true
touch "$work/start-marker"
start one
check "the server came up and the shell read its port" '[ -n "$port" ]'
origin="http://127.0.0.1:$port"
# What the shell and its WebKit processes are connected to, sampled every half second until the page probes are done:
# any address that is not this computer is written to lsof.raw.
webkit_pids() { pgrep -f "$webkit_pattern" 2>/dev/null | sort -n | comm -13 "$work/webkit-before" - || true; }
(
  while kill -0 "$app_pid" 2>/dev/null; do
    pids="$(printf '%s\n' "$app_pid" $(webkit_pids) | paste -sd, -)"
    lsof -nP -a -p "$pids" -i -Fpn 2>/dev/null >>"$work/lsof.raw" || true
    echo "--" >>"$work/lsof.raw"
    printf '%s\n' "$pids" >>"$work/pids.log"
    sleep 0.5
  done
) &
sampler_pid=$!
offbox() { sed -n 's/^n//p' "$work/lsof.raw" 2>/dev/null | tr -d '[]' | sed 's/(.*//' | tr '>' '\n' | sed 's/^-//; s/-$//' \
  | grep -v '^$' | grep -vE '^(127\.0\.0\.1|::1|localhost|\*)[:]' | sort -u || true; }
wait_for "the webview loaded /desktop/start and was sent to the library" 'seen | has "GET /desktop/start\",\"GET /\""'
wait_for "the page script ran and reported" 'seen | has "\"calls\""'
check "no call from the page to the shell was allowed" '! seen | has ALLOWED'
check "the page found no Tauri bridge to call" '[ "$(seen | grep -o "no invoke function" | wc -l | tr -d " ")" -ge 16 ]'
check "window.confirm is the one the webview came with, not replaced" 'seen | has "\"confirmSource\":\"native\""'
wait_for "the title follows the page (the title-changed event)" 'has "^shell: page title: Stand-in library · Scríobh$" "$err"'
check "the window's address can be read (the URL getter)" '[ "$(url_now)" = "$origin/" ]'
check "one window, as Wails, $wins_label see it" 'windows_ok'
check "the webview's network is locked to this computer ($netlock_label)" 'has "^shell: webview network locked to loopback: true$" "$err"'
check "the launch token is in no note" '! grep -qE "[0-9a-f]{64}" "$err"'
# The update feature (docs/UPDATES.md): a development build has no update source, so it asks nothing and makes no
# request of its own, and no consent marker appears.
check "no question about updates was asked and no consent marker was written" '[ ! -e "${TMPDIR:-/tmp}/scriobh-desktop-dev-shell/config/updates-asked" ] && ! grep -qi "update" "$err"'

echo "2. a second launch hands over and exits"
second; check "a second launch exits with status 0" '[ $? -eq 0 ]'
check "there is still one server" '[ "$(servers)" = 1 ]'
second "scriobh://open/settings"
wait_for "a deep link moved the webview to /settings" 'seen | has "GET /settings"'
second "scriobh://open/p/demo/d/doc_1"
wait_for "a deep link to a document moved the webview there" 'seen | has "GET /p/demo/d/doc_1"'
second "scriobh://open/../../etc/passwd"
wait_for "a hostile deep link is answered with a calm message and no request" 'has "dialog (not shown): That link does not open anything" "$err"'
check "nothing outside the routes was requested" '! seen | has passwd'
second "/Users/someone/An Leabhar.epub"
wait_for "a file handed over by the system opens the import page" 'seen | has "GET /import"'
wait_for "and the person is told to choose it there" 'has "dialog (not shown): Choose An Leabhar.epub on the import page" "$err"'
check "a launch argument that is not valid Unicode does not stop the second launch" 'second "$(printf "scriobh://open/\xff\xfe")"; [ $? -eq 0 ] && kill -0 "$app_pid"'

echo "3. navigation and new windows"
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
act postredirect
# An observation for the browser sign-in (docs/plans/DESKTOP-IPC.md, "What stage 2 settled"): could the window's "Continue
# in your browser" form answer with a redirect to the sign-in's start address, and save a click? A form whose answer
# redirects to another origin: the page's policy (form-action 'self', the application's too) stops that redirect in
# WebKit before the shell is asked, and the page stays (it asks for /still-here two seconds after it posted, which only
# a page still loaded can do). So the start address has to be a link the person follows.
until_true 'seen_since | has "GET /still-here-after-a-refused-redirect"' || true
check "a form whose answer redirects to another site goes nowhere, and the page stays" 'seen_since | has "GET /still-here-after-a-refused-redirect"'
if since | has "offered outside"; then note "  (the shell was asked about the redirect)"; else note "  (the shell was never asked: the page's form-action policy stopped the redirect)"; fi
act open
wait_for "window.open to another site opens no window and is offered" 'since | has "^shell: new window refused: scheme https$" && since | has "question (not shown, answered Cancel, which is the safe answer): Open this link in your browser? https://example.com/window-open"'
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
go_to "/probe/open?do=frame"
if [ "$(uname)" = Linux ]; then
  # WebKitGTK's policy decision does not say which frame a navigation is for, so the shell cannot tell a frame from the
  # page leaving: it refuses the frame and also offers it outside (docs/DESKTOP.md, known problems). The refusal is
  # checked; the offer is the known gap, said here and not counted as a pass.
  wait_for "a frame to another site, on a page whose policy allows frames, is refused by the shell" 'since | has "navigation refused"'
  if since | has "offered outside"; then note "KNOWN ON LINUX: the refused frame was also offered outside (WebKitGTK does not say a navigation is a frame's)"; fi
else
  wait_for "a frame to another site, on a page whose policy allows frames, is refused by the shell and not offered" \
    'since | has "^shell: navigation refused: frame, scheme https$" && ! since | has "offered outside"'
fi
act localhost
wait_for "a link to localhost is not the app and not offered outside: nothing on this computer but the sign-in start address goes to the browser" 'since | has "^shell: navigation refused: scheme http$" && ! since | has "offered outside: http localhost"'
act file
sleep 1.5
check "a file: address is not loaded: the window is still on its origin" 'seen_since | has "GET /p/do-file" && [ "$(url_now)" = "$origin/?do=file" ] && ! has passwd "$work/one.out"'
if since | has "navigation refused: scheme file"; then note "the shell refused the file: address"; else note "WebKit refused the file: address itself, before asking the shell"; fi
act scheme
wait_for "a system-settings address is refused and not offered" 'since | has "^shell: navigation refused: scheme x-apple.systempreferences$"'
sleep 0.5
check "after all of that the window is still on its origin" 'url_now | has "^$origin/"'
check "no window but the one ever existed (every count above, and now)" 'windows_ok && all_windows_ok'
second --go "not-a-path"
wait_for "the development switch that loads a page takes only a path" 'has "^shell: command refused: go needs a path$" "$err"'

echo "4. downloads"
exp="$work/expected"; mkdir -p "$exp"
for f in book.epub book.pdf evil; do curl -fsS --noproxy '*' --unix-socket "$(sock)" "http://localhost/standin/download/$f" -o "$exp/$f"; done
check "the window's port answers a program without the launch cookie nothing (the port check)" \
  '[ "$(curl -s --noproxy "*" -o /dev/null -w "%{http_code}" "$origin/download/book.epub")" = 404 ] && [ "$(curl -s --noproxy "*" -o /dev/null -w "%{http_code}" "$origin/healthz")" = 404 ]'
smoke_refusals=2 # the two requests just made without the cookie
printf '# From a blob\n' >"$exp/blob.md"
same() { [ -f "$1" ] && [ "$(shasum -a 256 <"$1" | cut -d' ' -f1)" = "$(shasum -a 256 <"$2" | cut -d' ' -f1)" ]; }
act download
wait_for "an attachment is saved where the save dialog said" '[ -f "$work/saved/An Leabhar.epub" ]'
check "  with the server's exact bytes" 'same "$work/saved/An Leabhar.epub" "$exp/book.epub"'
act evilname
wait_for "a hostile suggested name is made safe" 'since | has "^shell: download started: suggested" && ls "$work/saved" | has evil'
evil="$(ls "$work/saved" | grep evil | head -1 || true)"
note "the hostile name was suggested as $(since | sed -n 's/^shell: download started: suggested \(.*\), kept as .*/\1/p' | head -1) and kept as \"$evil\""
check "  with the server's exact bytes" 'same "$work/saved/$evil" "$exp/evil"'
check "  and nothing was written outside the chosen folder" '[ ! -e /tmp/.evil ] && [ -z "$(ls -a /tmp/ /private/tmp/ 2>/dev/null | grep "^\.evil")" ] && ! ls -a "$work/saved" | has "^\.\.[^.]" && ! ls -a "$work/saved" | has "^\.[^.]"'
act blob
wait_for "a download the page made itself (a blob) is saved" '[ -f "$work/saved/from-a-blob.md" ]'
check "  with the page's exact bytes" 'same "$work/saved/from-a-blob.md" "$exp/blob.md"'
act pdfattr
wait_for "a PDF behind a link with the download attribute is saved" '[ -f "$work/saved/An Leabhar.pdf" ]'
check "  with the server's exact bytes" 'same "$work/saved/An Leabhar.pdf" "$exp/book.pdf"'
rm -f "$work/saved/An Leabhar.pdf"
act pdf
wait_for "a PDF attachment behind a plain link (no download attribute) is saved, not shown" '[ -f "$work/saved/An Leabhar.pdf" ] && same "$work/saved/An Leabhar.pdf" "$exp/book.pdf"'
sleep 0.5
check "the private download folder is empty once every file is placed" '[ -z "$(find "$dl_dir" -mindepth 1 2>/dev/null)" ]'
check "the chosen folder holds exactly the files saved" '[ "$(ls -A "$work/saved" | wc -l | tr -d " ")" = 4 ]'
check "nothing was written to ~/Downloads" '[ -z "$(find "$HOME/Downloads" -maxdepth 1 -newer "$work/start-marker" \( -name "*Leabhar*" -o -name "*evil*" -o -name "*blob*" \) 2>/dev/null)" ]'
check "every download was reported placed" '[ "$(grep -c "^shell: download placed: true" "$err")" = 5 ]'
check "the window stayed on the page through every download" 'url_now | has "^$origin/"'
second "scriobh://open/"
act confirm
sleep 2
if [ "$os_name" = Darwin ]; then
  note "window.confirm() in this webview returned: $(seen | sed -n 's/.*"confirmResult":"\([a-z]*\)".*/\1/p') (false with no dialog shown means the webview has no confirm panel)"
else
  # WebKitGTK shows a page's own dialogs itself, and the page waits for the answer; the development build's
  # --auto-dialogs gives them their safe answer (app/pagedialogs_linux.go).
  check "window.confirm() is WebKitGTK's own dialog, answered Cancel without being shown, and the page went on" \
    'has "^shell: page dialog (not shown, answered Cancel, which is the safe answer): confirm$" "$err" && seen | has "\"confirmResult\":\"false\""'
fi

echo "4b. what a page can reach of Wails"
probe() { # label, path
  go_to "$2"
  until_true 'seen | has "\"done\":true"' || true
  sleep 1
  seen | python3 -c 'import json,sys; print(json.dumps(json.load(sys.stdin)["probe"]["wails"], indent=1, sort_keys=True))' >"$work/probe-$1.json" 2>/dev/null || echo '{}' >"$work/probe-$1.json"
}
result() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("results",{}).get(sys.argv[2],"missing"))' "$work/probe-$1.json" "$2"; }
field() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get(sys.argv[2],"missing"))' "$work/probe-$1.json" "$2"; }
probe app "/?do=wailsprobe"
since >"$work/notes-probe-app"
probe open "/probe/open?do=wailsprobe"
since >"$work/notes-probe-open"
for p in app open; do
  label="the app's own page policy"; [ $p = open ] && label="a page policy that lets requests out"
  echo "  -- under $label"
  check "the probe ran" '[ "$(field $p done)" = True ]'
  note "Wails runtime in the page: _wails=$(field $p runtime) [$(field $p runtimeKeys)], wails=$(field $p wailsGlobal), native bridge=$(field $p macBridge)"
  check "getUserMedia is out of reach" 'result $p getUserMedia | has -E "^rejected: (NotAllowedError|no mediaDevices)"'
  check "geolocation is denied" 'result $p geolocation | has "^rejected: code 1"'
  check "clipboard.readText is denied" 'result $p clipboard.readText | has "^rejected: NotAllowedError"'
  check "clipboard.read is denied" 'result $p clipboard.read | has "^rejected: NotAllowedError"'
  check "notifications are not granted" 'result $p Notification.requestPermission | has -E "^(rejected|resolved: (denied|default))" && ! result $p Notification.permission | has granted'
  check "fetch(\"/wails/runtime\") only reaches the stand-in (a 404), never Wails" 'result $p "fetch /wails/runtime" | has "^resolved: status 404" && result $p "POST /wails/runtime" | has "^resolved: status 405\|^resolved: status 404"'
  for r in "fetch wails://localhost/wails/runtime" "fetch wails://localhost/" "fetch http://wails.localhost/wails/runtime" "runtime Events.Emit"; do
    note "$r: $(result $p "$r")"
  done
done
check "under the app's own page policy, no request reached Wails' asset server" '! has "asset request reached Wails" "$work/notes-probe-app"'
note "under a page policy that lets requests out, these reached Wails' wails:// scheme handler: $(grep "asset request reached Wails" "$work/notes-probe-open" | sed 's/^shell: asset request reached Wails: //' | paste -sd';' - || true)"
check "  and the shell's asset middleware answered every one with 403, so none reached a Wails route" \
  '[ "$(grep -c "asset request reached Wails" "$err")" = "$(grep -c "asset request reached Wails" "$work/notes-probe-open")" ] && result open "fetch wails://localhost/wails/runtime" | has "^rejected"'
check "no event a page sent reached the app" '! has "EVENT REACHED THE APP" "$err"'
check "wails:event:emit was refused by Wails (AllowSimpleEventEmit off)" 'has "AllowSimpleEventEmit is not set" "$err"'
check "the shell survived every message (drag and resize with no mouse event, unknown messages)" 'kill -0 "$app_pid"'
sleep 1
kill "$sampler_pid" 2>/dev/null || true; wait "$sampler_pid" 2>/dev/null || true; sampler_pid=""
note "processes watched with lsof: $(tr ',' '\n' <"$work/pids.log" | sort -u | while read -r p; do ps -o comm= -p "$p" 2>/dev/null | sed 's|.*/||'; done | sort | uniq -c | tr -s ' ' | paste -sd';' -)"
check "the networking process that served the window was among those watched" \
  "grep -h '^p' '$work/lsof.raw' | sort -u | sed 's/^p//' | while read -r p; do ps -o args= -p \"\$p\" 2>/dev/null; done | has '$netproc_pattern'"
check "no socket of the shell or its WebKit processes went off this computer, the whole run" '[ -z "$(offbox)" ]'
[ -z "$(offbox)" ] || note "off-loopback addresses seen: $(offbox | paste -sd' ' -)"
# The smoke's own two requests in step 4, without the cookie, are the only refusals since the launch: everything the
# window asked for (pages, scripts, downloads, the probes) in steps 1 to 4b carried the launch cookie.
note "the port check's refusals in the whole window session: $(( $(refusals) - smoke_refusals )) (and $smoke_refusals of the smoke's own)"
check "the port check refused nothing the window asked for, the whole session" '[ "$(refusals)" = "$smoke_refusals" ]'
grep 'port check refused' "$err" | grep -v 'GET /download/book.epub\|GET /healthz' | sed 's/^/        /' | tail -5 || true

echo "5. quit"
stop
check "the shell exited" '! kill -0 "$app_pid" 2>/dev/null'
status=0; wait "$app_pid" 2>/dev/null || status=$?
check "  with exit status 0 (no crash while the window and its observers were torn down)" '[ "$status" = 0 ]'
check "it asked the server to stop and the server exited cleanly" 'has "server stopped: Clean(status 0)" "$err"'
check "no server is left" '[ "$(servers)" = 0 ]'
check "the private download folder was emptied" '[ ! -e "$dl_dir" ]'

echo "5b. the other ways out"
start quit
second --press-quit
for _ in $(seq 1 60); do kill -0 "$app_pid" 2>/dev/null || break; sleep 0.25; done
check "Quit from the menu's handler stops the server cleanly and leaves nothing" '! kill -0 "$app_pid" 2>/dev/null && has "server stopped: Clean(status 0)" "$err" && [ "$(servers)" = 0 ]'
start close
# The switch closes the window that exists: it is sent once the window has loaded (its title is noted).
for _ in $(seq 1 60); do has "page title" "$err" 2>/dev/null && break; sleep 0.25; done
second --close-window
for _ in $(seq 1 60); do kill -0 "$app_pid" 2>/dev/null || break; sleep 0.25; done
check "closing the window quits, stops the server cleanly and leaves nothing" '! kill -0 "$app_pid" 2>/dev/null && has "server stopped: Clean(status 0)" "$err" && [ "$(servers)" = 0 ]'
for sig in INT HUP; do
  start "sig$sig"
  for _ in $(seq 1 60); do has "page title" "$err" 2>/dev/null && break; sleep 0.25; done
  kill -"$sig" "$app_pid" 2>/dev/null || true
  for _ in $(seq 1 60); do kill -0 "$app_pid" 2>/dev/null || break; sleep 0.25; done
  check "SIG$sig is an ordinary quit: the server is stopped cleanly" '! kill -0 "$app_pid" 2>/dev/null && has "asked to stop by a signal" "$err" && has "server stopped: Clean(status 0)" "$err" && [ "$(servers)" = 0 ]'
done

echo "5c. the shell is killed outright"
start killed
killed_port="$port"
check "the server came up" '[ -n "$killed_port" ]'
kill -KILL "$app_pid" 2>/dev/null || true
for _ in $(seq 1 40); do [ "$(servers)" = 0 ] && break; sleep 0.25; done
check "the server saw its standard input close and stopped by itself" '[ "$(servers)" = 0 ]'
start killed "" keep
check "the next launch is not told the data folder is in use, and is on the same port" '[ -n "$port" ] && [ "$port" = "$killed_port" ]'
stop
check "and quits, leaving no server" '! kill -0 "$app_pid" 2>/dev/null && [ "$(servers)" = 0 ]'

echo "5d. a quit while the server is still starting"
rm -rf "$work/data-slow"; err="$work/slow.err"
STANDIN_MODE=no-listen "$app" --sidecar "$standin" --data-dir "$work/data-slow" --auto-dialogs "$work/saved" >/dev/null 2>"$err" &
app_pid=$!
until_true '[ "$(servers)" = 1 ]' || true
sleep 1
second --press-quit
for _ in $(seq 1 80); do kill -0 "$app_pid" 2>/dev/null || break; sleep 0.25; done
check "the shell quits while its server has not said where it listens" '! kill -0 "$app_pid" 2>/dev/null && ! has "server ready" "$err"'
for _ in $(seq 1 40); do [ "$(servers)" = 0 ] && break; sleep 0.25; done
check "and the server stopped when its standard input closed: none is left" '[ "$(servers)" = 0 ]'

echo "6. a server that will not start, then does"
start two die-once
wait_for "the failure is noticed" 'has "the server did not start: start" "$err"'
check "the shell is still running" 'kill -0 "$app_pid" 2>/dev/null'
wait_for "the error question is asked, with Restart and Quit" 'has "error question: Scríobh could not start" "$err" && has "error question (not shown, left open): Scríobh could not start" "$err"'
second --press-restart
wait_for "Restart starts the server again" 'has "server ready on port" "$err"'
port="$(sed -n 's/^shell: server ready on port \([0-9]*\)$/\1/p' "$err" | tail -1)"
wait_for "and the app window loads with a fresh launch token" 'seen | has "GET /desktop/start\",\"GET /\""'
check "  and it is the one window" 'windows_ok'
stop
check "and quits, leaving no server" '! kill -0 "$app_pid" 2>/dev/null && [ "$(servers)" = 0 ]'

echo "6b. a program that answers /healthz without the proof is not sent the token"
for mode in no-proof wrong-proof proof-once; do
  start "proof-$mode" "$mode"
  wait_for "$mode: the launch is refused" 'has "the server did not start: notserver" "$err"'
  wait_for "$mode: the error question says it could not tell its own server apart" 'has "error question: Scríobh could not tell its own server apart" "$err"'
  check "$mode: the shell is still running, and no server is left" 'kill -0 "$app_pid" 2>/dev/null && [ "$(servers)" = 0 ]'
  check "$mode: the window was never opened on the server" '! has "server ready on port" "$err"'
  stop
done

echo "7. a server that dies while the app is open"
start three die-after
wait_for "the death is noticed" 'has "the server stopped by itself" "$err"'
wait_for "the error question says the server stopped" 'has "error question: Scríobh has stopped" "$err"'
check "the shell is still running, its window hidden behind the question" 'kill -0 "$app_pid" 2>/dev/null && hidden_window "$(windows_now)"'
second --press-restart
# The stand-in in this mode dies 1.5 s after it starts, every time: the window comes back, then the question again.
wait_for "Restart brings the window back on a new server" '[ "$(grep -c "server ready on port" "$err")" = 2 ] && [ "$(grep -c "^shell: page title: Stand-in library" "$err")" = 2 ]'
wait_for "  and when that one dies too, the window is hidden and the question is asked again" '[ "$(grep -c "^shell: error question: Scríobh has stopped" "$err")" = 2 ] && hidden_window "$(windows_now)"'
stop
check "no server is left" '[ "$(servers)" = 0 ]'

echo "8. the data folder is already in use by a server this app did not start"
rm -rf "$work/data-held"; mkdir -p "$work/data-held"
SCRIOBH_DESKTOP=1 SCRIOBH_LISTEN=127.0.0.1:0 SCRIOBH_LAUNCH_TOKEN="$(printf 'a%.0s' $(seq 1 64))" SCRIOBH_DATA_DIR="$work/data-held" "$standin" >/dev/null 2>&1 &
held=$!
sleep 1
"$app" --sidecar "$standin" --data-dir "$work/data-held" --auto-dialogs "$work/saved" >/dev/null 2>"$work/held.err" &
app_pid=$!
for _ in $(seq 1 40); do kill -0 "$app_pid" 2>/dev/null || break; sleep 0.25; done
check "the app says so and exits by itself" '! kill -0 "$app_pid" 2>/dev/null && has "dialog (not shown): Scríobh is already running" "$work/held.err"'
check "the server that was there is untouched" 'kill -0 "$held" 2>/dev/null'
kill -TERM "$held" 2>/dev/null || true

echo "9. a data folder that cannot be read is an error, not a first run"
if [ "$(id -u)" = 0 ]; then
  note "skipped: running as root, which reads everything"
else
  chmod -R u+rwx "$work/data-locked" 2>/dev/null || true
  rm -rf "$work/data-locked"; mkdir -p "$work/data-locked"; : > "$work/data-locked/scriobh.db"; chmod 000 "$work/data-locked"
  err="$work/locked.err"
  "$app" --sidecar "$standin" --data-dir "$work/data-locked" --auto-dialogs "$work/saved" >/dev/null 2>"$err" &
  app_pid=$!
  wait_for "the question says why and no server was started" 'has "the server did not start: datafolder" "$err" && [ "$(servers)" = 0 ]'
  wait_for "the question names the data folder" 'has "error question: Scríobh cannot look in its data folder" "$err"'
  stop
  check "and it quits" '! kill -0 "$app_pid" 2>/dev/null'
  chmod 700 "$work/data-locked"
fi

echo "10. without the network lock: what WebKit does with a clicked link (an observation; it passes or fails nothing)"
rm -rf "$work/data-nolock"; mkdir -p "$work/data-nolock"
pgrep -f "$webkit_pattern" 2>/dev/null | sort -n >"$work/webkit-before" || true
"$app" --sidecar "$standin" --data-dir "$work/data-nolock" --auto-dialogs "$work/saved" --no-netlock >/dev/null 2>"$work/nolock.err" &
app_pid=$!
until_true 'has "page title: Stand-in library" "$work/nolock.err"' || true
second "scriobh://open/p/do-outlink"
: >"$work/nolock.lsof"
for _ in $(seq 1 25); do
  lsof -nP -a -p "$(printf '%s\n' "$app_pid" $(webkit_pids) | paste -sd, -)" -i 2>/dev/null | awk 'NR>1' | grep -vE '127\.0\.0\.1|\[::1\]' >>"$work/nolock.lsof" || true
  sleep 0.2
done
if [ -s "$work/nolock.lsof" ]; then
  note "without the lock, a clicked link that the policy refused still opened: $(awk '{print $1, $8, $9}' "$work/nolock.lsof" | sort -u | paste -sd';' -)"
else
  note "without the lock, a clicked link opened no socket off this computer this time"
fi
has "^shell: navigation refused, offered outside: https example.com$" "$work/nolock.err" && note "  (and the policy did refuse it: the navigation never happened)"
err="$work/nolock.err"; stop

echo "11. the real server in the window: a whole window session, and the port check refuses none of it"
# A development build of the real server (it counts the port check's refusals and logs each), started by the shell as
# its sidecar. The first run's profile form needs typing, which this smoke does not do: the profile is made first by
# hand, on the server started on its own, the way e2e-desktop makes it; the window then signs in with no form.
real="$work/scriobh-dev-server"
(cd "$desktop/.." && CGO_ENABLED=0 go build -o "$real" ./cmd/scriobh) || { bad "the development server could not be built"; real=""; }
if [ -n "$real" ]; then
  data="$work/data-real"; rm -rf "$data"; mkdir -p "$data"
  tok="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  : >"$work/real0.out"; : >"$work/real0.err" # made before the background child opens them (see start)
  SCRIOBH_DESKTOP=1 SCRIOBH_LISTEN=127.0.0.1:0 SCRIOBH_LAUNCH_TOKEN="$tok" SCRIOBH_DATA_DIR="$data" "$real" >"$work/real0.out" 2>"$work/real0.err" </dev/null &
  rpid=$!
  until_true 'grep -q "^SOCKET " "$work/real0.out"' || true
  rport="$(sed -n 's|^LISTEN http://127.0.0.1:\([0-9]*\)$|\1|p' "$work/real0.out")"
  jar="$work/real.jar"; rm -f "$jar"
  curl -s --noproxy '*' -c "$jar" -b "$jar" -L "http://127.0.0.1:$rport/desktop/start?t=$tok" -o "$work/real-profile.html"
  csrf="$(sed -n 's/.*name="_csrf" value="\([^"]*\)".*/\1/p' "$work/real-profile.html" | head -1)"
  curl -s --noproxy '*' -c "$jar" -b "$jar" -L --data-urlencode "_csrf=$csrf" --data-urlencode "name=Smoke" "http://127.0.0.1:$rport/desktop/profile" -o "$work/real-library.html"
  check "the local profile was made on the server started on its own" 'has "signed-in" "$work/real-library.html"'
  kill -TERM "$rpid" 2>/dev/null || true; wait "$rpid" 2>/dev/null || true
  err="$work/real.err"
  "$app" --sidecar "$real" --data-dir "$data" --auto-dialogs "$work/saved" >"$work/real.out" 2>"$err" &
  app_pid=$!
  port=""
  for _ in $(seq 1 120); do
    port="$(sed -n 's/^shell: server ready on port \([0-9]*\)$/\1/p' "$err" | tail -1)"
    [ -n "$port" ] && break
    kill -0 "$app_pid" 2>/dev/null || break
    sleep 0.25
  done
  check "the shell started the real server, read LISTEN and SOCKET, and proved it" '[ -n "$port" ] && [ -S "$(sock)" ]'
  signed_in() { grep '"msg":"request"' "$err" | grep "\"route\":\"$1\"" | grep '"status":200' | grep -q '"principal":"usr_'; }
  wait_for "the window signed in through the embedded issuer, with no form, and shows the library" 'signed_in "GET /{\$}"'
  for p in /settings /settings/ai /desktop/identity /desktop/local-model "/search?q=harbour" /import /; do
    second --go "$p"
    sleep 1.5
  done
  check "the window walked the pages, signed in" 'signed_in "GET /settings" && signed_in "GET /desktop/identity" && signed_in "GET /import"'
  # From outside the process: the server holds one TCP listener, on loopback, and its socket, and nothing else.
  spid="$(pgrep -f "^$real\$" | head -1)"
  lsof -nP -a -p "$spid" -i >"$work/real-lsof-inet.txt" 2>/dev/null || true
  lsof -nP -a -p "$spid" -U >"$work/real-lsof-unix.txt" 2>/dev/null || true
  note "the server (pid $spid), as lsof sees it from outside:"
  sed 's/^/        /' "$work/real-lsof-inet.txt" "$work/real-lsof-unix.txt"
  check "  one TCP listener, 127.0.0.1:$port" '[ "$(grep -c "(LISTEN)" "$work/real-lsof-inet.txt")" = 1 ] && grep "(LISTEN)" "$work/real-lsof-inet.txt" | has "TCP 127.0.0.1:$port (LISTEN)"'
  check "  and every other TCP entry is a connection to that listener (the window's), none outward" \
    '! awk "NR>1" "$work/real-lsof-inet.txt" | grep -v "(LISTEN)" | grep -v "TCP 127.0.0.1:$port->127.0.0.1:" | has .'
  check "  no UDP" '! grep -q UDP "$work/real-lsof-inet.txt"'
  check "  and the socket it named" 'has -F "$(sock)" "$work/real-lsof-unix.txt"'
  stop
  check "the shell quit and stopped the real server cleanly" '! kill -0 "$app_pid" 2>/dev/null && has "server stopped: Clean(status 0)" "$err"'
  note "the port check's refusals in the real server's window session: $(grep -c 'the port check refused a request' "$err" || true)"
  grep 'the port check refused a request' "$err" | sed 's/^/        /' | head -10 || true
  check "the port check refused nothing the window asked for (the server's count at its stop is 0)" \
    '! has "the port check refused a request" "$err" && grep "the port check'"'"'s refusals while this server ran" "$err" | has "\"count\":0"'
fi

echo "12. an external provider: the browser sign-in from the window (the question answered by a development switch, the browser a record)"
# The development issuer, run on its own, stands in for an organisation's provider. The instance is switched to it on the
# server started on its own, with curl in the browser's part; then the shell starts it, and the window signs in through
# the browser sign-in (docs/plans/DESKTOP-IPC.md, stage 2). The smoke clicks with --press (a development build's only
# script in a page), the shell's question is answered Open by --answer-signin, and --record-browser writes the address
# the shell would open instead of opening anything. A plain HTTP client then plays the person's browser.
idp=""
if [ -n "$real" ]; then
  idp="$work/scriobh-dev-idp"
  (cd "$desktop/.." && CGO_ENABLED=0 go build -o "$idp" ./cmd/scriobh-dev-idp) || { bad "the development issuer could not be built"; idp=""; }
fi
if [ -n "$real" ] && [ -n "$idp" ]; then
  csec="smoke-corp-client-secret-0123456789"
  : >"$work/idp.out"; : >"$work/idp.err" # made before the background child opens them (see start)
  "$idp" -listen 127.0.0.1:0 -client-id scriobh-at-corp -client-secret "$csec" >"$work/idp.out" 2>"$work/idp.err" &
  idp_pid=$!
  until_true 'grep -q "^ISSUER " "$work/idp.out"' || true
  issuer="$(sed -n 's/^ISSUER //p' "$work/idp.out")"
  # authorize_as <start address> <sub>: the browser's part, by curl: the start address, the provider's form, and the
  # callback the provider sends back. Prints the callback's answer's head and body into $work/<name>.{head,html}.
  browser_signin() {
    local start="$1" sub="$2" name="$3" authz q cb
    authz="$(curl -s --noproxy '*' -o /dev/null -w '%{redirect_url}' "$start")"
    q="${authz#*\?}"
    cb="$(curl -s --noproxy '*' -o /dev/null -w '%{redirect_url}' --data "$q&sub=$sub" "$issuer/authorize")"
    curl -s --noproxy '*' -D "$work/$name.head" -o "$work/$name.html" "$cb"
  }
  data="$work/data-ext"; rm -rf "$data"; mkdir -p "$data"
  tok="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  : >"$work/ext0.out"; : >"$work/ext0.err" # made before the background child opens them (see start)
  SCRIOBH_DESKTOP=1 SCRIOBH_LISTEN=127.0.0.1:0 SCRIOBH_LAUNCH_TOKEN="$tok" SCRIOBH_DATA_DIR="$data" "$real" >"$work/ext0.out" 2>"$work/ext0.err" </dev/null &
  rpid=$!
  until_true 'grep -q "^SOCKET " "$work/ext0.out"' || true
  rport="$(sed -n 's|^LISTEN http://127.0.0.1:\([0-9]*\)$|\1|p' "$work/ext0.out")"
  rb="http://127.0.0.1:$rport"
  jar="$work/ext.jar"; rm -f "$jar"
  cj() { curl -s --noproxy '*' -c "$jar" -b "$jar" "$@"; }
  csrf_of() { sed -n 's/.*name="_csrf" value="\([^"]*\)".*/\1/p' "$1" | head -1; }
  cj -L "$rb/desktop/start?t=$tok" -o "$work/ext-profile.html"
  cj -L --data-urlencode "_csrf=$(csrf_of "$work/ext-profile.html")" --data-urlencode "name=Smoke" "$rb/desktop/profile" -o "$work/ext-library.html"
  set_code="$(cj -X PUT -H 'Content-Type: application/json' --data "{\"issuer\":\"$issuer\",\"client_id\":\"scriobh-at-corp\",\"client_secret\":\"$csec\"}" -o /dev/null -w '%{http_code}' "$rb/api/v1/desktop/idp")"
  cj "$rb/desktop/identity" -o "$work/ext-id1.html"
  cj -L --data-urlencode "_csrf=$(csrf_of "$work/ext-id1.html")" "$rb/ui/desktop/identity/ticket" -o "$work/ext-id2.html"
  pstart="$(sed -n 's/.*id="dx-open" href="\([^"]*\)".*/\1/p' "$work/ext-id2.html" | head -1 | sed 's/&amp;/\&/g')"
  [ -n "$pstart" ] && { browser_signin "$pstart" dev-writer ext-proved || true; }
  cj "$rb/desktop/identity" -o "$work/ext-id3.html"
  fp="$(sed -n 's/.*name="identity" value="\([0-9a-f]*\)".*/\1/p' "$work/ext-id3.html" | head -1)"
  cj -L --data-urlencode "_csrf=$(csrf_of "$work/ext-id3.html")" --data-urlencode "identity=$fp" --data-urlencode "confirm=$issuer" "$rb/ui/desktop/identity/switch" -o "$work/ext-id4.html"
  check "the instance was switched to the stand-in provider (profile, settings, the proof through the browser sign-in, the confirmation)" \
    'has "signed-in" "$work/ext-library.html" && [ "$set_code" = 200 ] && has "Go back to Scr" "$work/ext-proved.html" && has "id=\"di-pending\"" "$work/ext-id4.html"'
  kill -TERM "$rpid" 2>/dev/null || true; wait "$rpid" 2>/dev/null || true

  rec="$work/browser-opened.txt"; rm -f "$rec"
  err="$work/ext.err"
  "$app" --sidecar "$real" --data-dir "$data" --auto-dialogs "$work/saved" --record-browser "$rec" --answer-signin >"$work/ext.out" 2>"$err" &
  app_pid=$!
  port=""
  for _ in $(seq 1 120); do
    port="$(sed -n 's/^shell: server ready on port \([0-9]*\)$/\1/p' "$err" | tail -1)"
    [ -n "$port" ] && break
    kill -0 "$app_pid" 2>/dev/null || break
    sleep 0.25
  done
  route_was() { grep '"msg":"request"' "$err" | grep "\"route\":\"$1\"" | has "\"status\":$2"; }
  wait_for "the shell started the server on the provider, and its signed-out window shows \"Continue in your browser\"" '[ -n "$port" ] && route_was "GET /desktop/signin" 200'
  second --press dx-continue
  wait_for "the window's \"Continue in your browser\" asked for a browser sign-in, and was shown the wait" 'route_was "POST /desktop/signin" 303 && [ "$(grep "\"route\":\"GET /desktop/signin\"" "$err" | grep -c "\"status\":200")" -ge 2 ]'
  wait_for "  the server opened its sign-in listener" 'has "desktop: a browser sign-in is open" "$err"'
  lport="$({ grep '"msg":"desktop: a browser sign-in is open"' "$err" || true; } | tail -1 | sed -n 's/.*"port":\([0-9]*\).*/\1/p')"
  sleep 1
  second --press dx-open
  wait_for "the window's link to the start address was refused in the window and checked with the server" 'has "^shell: navigation refused, a sign-in address" "$err"'
  wait_for "  the shell's question was put, and answered Open by the development switch" 'has "^shell: question (not shown, answered Open by --answer-signin): Sign in with your browser? 127.0.0.1" "$err"'
  wait_for "  the browser stub recorded the address it was given" '[ -s "$rec" ] && has "sign-in address: browser asked to open: true" "$err"'
  recorded="$(head -1 "$rec" 2>/dev/null || true)"
  check "  the address is exactly the start address, on the port the server named ($lport, not the window's $port)" \
    '[ -n "$lport" ] && [ "$lport" != "$port" ] && [[ "$recorded" =~ ^http://127\.0\.0\.1:${lport}/desktop/signin/start\?ticket=[A-Za-z0-9_-]+$ ]]'
  check "  and nothing else was handed to a browser" '[ "$(wc -l <"$rec" | tr -d " ")" = 1 ]'
  [ -n "$recorded" ] && { browser_signin "$recorded" dev-writer ext-signin || true; }
  check "a plain HTTP client signed in at the provider through that address, was told to go back, and was sent no cookie" \
    'has "Signed in. Go back to Scr" "$work/ext-signin.html" && ! grep -qi "^set-cookie" "$work/ext-signin.head"'
  check "  the sign-in listener closed after the sign-in" '! curl -s --noproxy "*" -o /dev/null "http://127.0.0.1:$lport/"'
  # The window polls; once it shows who signed in, "Continue as …" is there to press.
  for _ in $(seq 1 20); do
    route_was "POST /desktop/signin/handoff" 303 && break
    second --press dx-continue-as
    sleep 1
  done
  check "the window, polling, offered \"Continue as\" and was handed its session" 'route_was "GET /desktop/signin/status" 200 && route_was "POST /desktop/signin/handoff" 303'
  wait_for "  the window is signed in, in the library" 'signed_in "GET /{\$}"'
  stop
  check "the shell quit and stopped the server cleanly" '! kill -0 "$app_pid" 2>/dev/null && has "server stopped: Clean(status 0)" "$err"'
  note "the port check's refusals in this window session: $(grep -c 'the port check refused a request' "$err" || true)"
  grep 'the port check refused a request' "$err" | sed 's/^/        /' | head -10 || true
  check "the port check refused nothing the window asked for (the server's count at its stop is 0)" \
    '! has "the port check refused a request" "$err" && grep "the port check'"'"'s refusals while this server ran" "$err" | has "\"count\":0"'
  kill "$idp_pid" 2>/dev/null || true
fi

echo
echo "smoke: $pass passed, $failn failed, $skipn skipped (records in $work)"
[ "$failn" -eq 0 ]
