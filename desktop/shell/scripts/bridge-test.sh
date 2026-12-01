#!/usr/bin/env bash
# The update bridge, rehearsed on this Mac, in two hops:
#   1. an installed Tauri app updates itself, through its own updater, to the Go and Wails shell, which then opens the
#      same data folder and the same keychain item (S6 in docs/plans/DESKTOP-WAILS-BUILD.md);
#   2. that Go shell then updates itself, through the Go updater, to a newer Go shell (the path every later update
#      takes: if it is broken in the first Go release, no later release can repair it).
#
#   desktop/shell/scripts/bridge-test.sh            # build everything, run both hops, check what they left
#   BRIDGE_SKIP_BUILD=1 desktop/shell/scripts/bridge-test.sh   # run again with the builds already made
#   BRIDGE_VERIFY_ONLY=1 desktop/shell/scripts/bridge-test.sh  # only the checks, on what the last run left
#
# The Tauri app is built from TAURI_REF (default: the tag desktop-tauri-last, the last commit that still had the Tauri
# tree; it needs Rust, Cargo and npm on this Mac, for this rehearsal only — nothing in the build of the app does). The Go
# shells are built from this commit (HEAD) by the release script, desktop/shell/scripts/build-macos.sh, and signed by
# scriobh-sign, the release's signer.
#
# docs/UPDATES.md wanted a staging GitHub repository for this; the owner decided against one (its decision 12), so the
# rehearsal is local. What is the real thing and what is not:
#   - real: the Tauri updater plugin's download, its minisign check against the key the app was built with, its install
#     of the package over the running bundle and the restart; the Go shell's start from the replaced bundle, its keychain
#     read (the item the Tauri app made) and its server on the same data folder; the Go updater's check, download,
#     signature check, bundle swap and relaunch; the release's packaging and signing.
#   - not real: both updating apps are development builds, with the unattended switches --update-now and --update-restart
#     in place of the person's clicks, and --auto-dialogs answers every question "no" (the Go dev build keeps its
#     arguments across a restart; a release build does not); the update address and the packages are on 127.0.0.1 over
#     http, so the copies' source checks also accept that one host, with the same path rules as github.com; the key is a
#     throwaway one made here. On the way, macOS asks twice whether the new program may read the keychain item (once for
#     each new shell: the designed prompt, docs/UPDATES.md): choose Always Allow.
#
# NOTHING OF THE REAL APP IS TOUCHED. Everything runs from copies (git worktrees under the work folder) in which every
# name the app finds its things by is changed to the test's: the bundle identifier (single instance, WebKit storage, the
# shell's own folders), the data folder (in both shells and in the server, which finds its own) and the keychain service.
# The copies are checked for leftovers of the real names before anything is built, and the built apps are checked again
# before they run. The real app, its data folder and its keychain item are never named.
#
# Environment: BRIDGE_WORK (default ~/.cache/scriobh-bridge), BRIDGE_PORT (default 47391), BRIDGE_TIMEOUT (seconds to
# wait for each hop, default 300), TAURI_REF (default desktop-tauri-last).
set -euo pipefail

say() { printf 'bridge: %s\n' "$*"; }
die() { printf 'bridge: FAILED: %s\n' "$*" >&2; exit 1; }
[ "$(uname -s)" = Darwin ] || die "macOS only"

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"
work="${BRIDGE_WORK:-$HOME/.cache/scriobh-bridge}"
port="${BRIDGE_PORT:-47391}"
timeout="${BRIDGE_TIMEOUT:-300}"
tauri_ref="${TAURI_REF:-desktop-tauri-last}"
src="$work/src"         # HEAD: the Go shells
tsrc="$work/src-tauri"  # TAURI_REF: the Tauri app

# The test's names. Never the real ones: checked here, before anything uses them.
name="Scriobh Bridge Test"
ident="app.scriobh.bridgetest"
from_version="2.6.1"
mid_version="2.7.0"
to_version="2.7.1"
[ "$name" != "Scriobh" ] && [ "$ident" != "app.scriobh" ] || die "the test's names must not be the real ones"
data="$HOME/Library/Application Support/$name"
apps="$work/Applications"
app="$apps/Scriobh.app"
feed="$work/feed"
owner_repo="bridge/test"
endpoint="http://127.0.0.1:$port/$owner_repo/releases/latest/download/latest.json"
arch="$(uname -m)"; [ "$arch" = arm64 ] && label=aarch64 || label=x86_64
pkg() { printf '%s/dist/Scriobh_%s_%s.app.tar.gz' "$work" "$1" "$label"; }

# ---------------------------------------------------------------------------------------------- the test's leftovers
clean_test_state() {
  pkill -f "$apps/Scriobh.app/Contents/MacOS/" 2>/dev/null || true
  sleep 1
  rm -rf "$data" "$HOME/Library/Application Support/$ident" "$HOME/Library/Caches/$ident" \
    "$HOME/Library/WebKit/$ident" "$HOME/Library/HTTPStorages/$ident" "$HOME/Library/HTTPStorages/$ident.binarycookies" \
    "$HOME/Library/WebKit/$ident.dev" "$HOME/Library/HTTPStorages/$ident.dev" "$HOME/Library/HTTPStorages/$ident.dev.binarycookies"
  while security delete-generic-password -s "$name" >/dev/null 2>&1; do :; done
}

# ------------------------------------------------------------------------------------------------ the copies, renamed
# patch DIR SIDE: SIDE is go (HEAD) or tauri (TAURI_REF).
patch_copy() {
  python3 - "$1" "$2" "$name" "$ident" <<'PY'
import pathlib, re, sys
src, side, name, ident = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3], sys.argv[4]

def sub(rel, old, new, count=1):
    p = src / rel
    s = p.read_text()
    n = s.count(old)
    if n != count:
        sys.exit(f"bridge: patch: {rel}: expected {count} of {old!r}, found {n}")
    p.write_text(s.replace(old, new))

# The server works out its own data folder (and the Go shell asks it).
p = src / "internal/desktopsock/datadir.go"
s, n = re.subn(r'"Application Support", "Scriobh"', f'"Application Support", "{name}"', p.read_text())
if n < 1:
    sys.exit("bridge: patch: internal/desktopsock/datadir.go: no data folder name found")
p.write_text(s)

if side == "tauri":
    # The identifier and the starting version come from the build configuration; the source checks accept 127.0.0.1
    # over http too, with the same path rules as github.com.
    pol = "desktop/src-tauri/src/update_policy.rs"
    sub(pol, 'if url.scheme() != "https" || host.ends_with(".invalid")',
             'if (url.scheme() != "https" && host != "127.0.0.1") || host.ends_with(".invalid")')
    sub(pol, '''            if url.scheme() == "https"
                && url.host_str() == Some("github.com")
                && plain_name(owner)''',
             '''            if ((url.scheme() == "https" && url.host_str() == Some("github.com"))
                || (url.scheme() == "http" && url.host_str() == Some("127.0.0.1")))
                && plain_name(owner)''')
    sub(pol, '''    url.scheme() == "https"
        && url.host_str() == Some("github.com")
        && url.port().is_none()''',
             '''    ((url.scheme() == "https" && url.host_str() == Some("github.com") && url.port().is_none())
        || (url.scheme() == "http" && url.host_str() == Some("127.0.0.1")))''')
    sub("desktop/src-tauri/src/datadir.rs", '.join("Application Support").join("Scriobh")', f'.join("Application Support").join("{name}")')
    sub("desktop/src-tauri/src/keychain.rs", 'pub const SERVICE: &str = "Scriobh";', f'pub const SERVICE: &str = "{name}";')
else:
    sub("desktop/shell/app/options_release.go", 'const uniqueID = "app.scriobh"', f'const uniqueID = "{ident}"')
    sub("desktop/shell/app/options_dev.go", 'const uniqueID = "app.scriobh.dev"', f'const uniqueID = "{ident}.dev"')
    sub("desktop/shell/update/policy/env.go", 'const Identifier = "app.scriobh"', f'const Identifier = "{ident}"')
    sub("desktop/shell/datadir/datadir.go", 'const Identifier = "app.scriobh"', f'const Identifier = "{ident}"')
    sub("desktop/shell/keychain/keychain.go", 'Service = "Scriobh"', f'Service = "{name}"')
    sub("desktop/shell/build/darwin/Info.plist", "<string>app.scriobh</string>", f"<string>{ident}</string>")
    sub("desktop/shell/scripts/build-macos.sh", 'identifier="app.scriobh"', f'identifier="{ident}"')
    # The Go updater's source checks accept 127.0.0.1 over http too, with the same path rules as github.com, and the
    # build script stamps that address into a development build (for its unattended switches).
    pol = "desktop/shell/update/policy/policy.go"
    loop = '!(u.Scheme == "http" && u.Hostname() == "127.0.0.1")'
    sub(pol, 'if err != nil || u.Scheme != "https" || u.Opaque != "" {', f'if err != nil || (u.Scheme != "https" && {loop}) || u.Opaque != "" {{')
    sub(pol, 'u.Scheme != "https" || u.Opaque != "" || u.User != nil', f'(u.Scheme != "https" && {loop}) || u.Opaque != "" || u.User != nil')
    sub(pol, 'if p := u.Port(); p != "" && p != "443" {', 'if p := u.Port(); p != "" && p != "443" && u.Hostname() != "127.0.0.1" {')
    sub(pol, 'host != "github.com" || len(seg) != 6', '(host != "github.com" && host != "127.0.0.1") || len(seg) != 6', count=2)
    bm = "desktop/shell/scripts/build-macos.sh"
    sub(bm, '    https://*) ;;', '    https://*|http://127.0.0.1:*) ;;')
    sub(bm, 'case " ${APP_TAGS:-} " in *" dev "*) [ -z "$endpoint" ] || die "a development build is never stamped with an update source" ;; esac\n', '')
PY
  local left
  left="$(cd "$1" && grep -rnE '"app\.scriobh"|"app\.scriobh\.dev"|<string>app\.scriobh</string>|Service = "Scriobh"|SERVICE: &str = "Scriobh"|"Application Support", "Scriobh"|join\("Scriobh"\)' \
    internal/desktopsock desktop/shell/app desktop/shell/datadir desktop/shell/keychain desktop/shell/update desktop/shell/build/darwin \
    desktop/src-tauri/src --include='*.go' --include='*.rs' --include='*.plist' 2>/dev/null | grep -v _test | grep -v '/tests/' || true)"
  if [ "$2" = go ]; then left="$(printf '%s\n' "$left" | grep -v 'desktop/src-tauri/' || true)"; fi
  if [ "$2" = tauri ]; then left="$(printf '%s\n' "$left" | grep -v 'desktop/shell/' || true)"; fi
  left="$(printf '%s\n' "$left" | grep -v 'APPDATA' | grep -v '^$' || true)"
  [ -z "$left" ] || die "real names left in the $2 copy:
$left"
  say "the $2 copy is renamed: identifier $ident, data folder \"$name\", keychain service \"$name\""
}

worktree() { # worktree DIR REF
  git -C "$repo" worktree remove --force "$1" 2>/dev/null || true
  git -C "$repo" worktree prune
  git -C "$repo" worktree add -q --detach "$1" "$2"
  say "a copy of $2: $(git -C "$1" log -1 --format='%h %s' | cut -c1-80)"
}

build() {
  rm -rf "${work:?}"/{src,src-tauri,key,dist,tauri-app,Applications,feed,bin}
  mkdir -p "$work/key" "$work/dist" "$work/bin"
  git -C "$repo" rev-parse -q --verify "$tauri_ref^{commit}" >/dev/null || die "no $tauri_ref here: git fetch the tag, or set TAURI_REF"
  worktree "$tsrc" "$tauri_ref"
  worktree "$src" HEAD
  patch_copy "$tsrc" tauri
  patch_copy "$src" go

  # The signer and a throwaway key.
  (cd "$src/desktop/shell" && go build -o "$work/bin/scriobh-sign" ./cmd/scriobh-sign)
  TAURI_SIGNING_PRIVATE_KEY_PASSWORD=bridge "$work/bin/scriobh-sign" generate --out "$work/key/bridge" >/dev/null
  local pub; pub="$(cat "$work/key/bridge.key.pub")"

  # The Tauri app, debug, at the starting version, pointed at the local feed.
  python3 - "$work/tauri-config.json" "$ident" "$from_version" "$pub" "$endpoint" <<'PY'
import json, sys
out, ident, version, pub, endpoint = sys.argv[1:]
json.dump({"identifier": ident, "version": version, "bundle": {"createUpdaterArtifacts": False},
           "plugins": {"updater": {"endpoints": [endpoint], "pubkey": pub, "requireSignedVersion": True,
                                   "dangerousInsecureTransportProtocol": True}}}, open(out, "w"), indent=1)
PY
  say "the Tauri app $from_version (debug, from $tauri_ref)"
  (cd "$tsrc/desktop" && npm ci --no-audit --no-fund --loglevel=error)
  (cd "$tsrc" && bash desktop/scripts/sidecar.sh)
  (cd "$tsrc/desktop" && CI=true APPLE_SIGNING_IDENTITY=- CARGO_TARGET_DIR="$work/target-tauri" \
    npx tauri build --debug --bundles app --config "$work/tauri-config.json")
  local built="$work/target-tauri/debug/bundle/macos/Scriobh.app"
  [ -d "$built" ] || die "the Tauri build made no $built"
  mkdir -p "$work/tauri-app" && ditto "$built" "$work/tauri-app/Scriobh.app"

  # The Go shells, development builds with the test's update source, at the two later versions; signed.
  (cd "$src" && bash desktop/shell/wails/fork.sh >/dev/null)
  local v
  for v in "$mid_version" "$to_version"; do
    say "the Go shell $v"
    (cd "$src" && APP_TAGS=dev UPDATE_ENDPOINT="$endpoint" UPDATE_PUBKEY="$pub" VERSION="v$v" DIST_DIR="$work/dist" \
      bash desktop/shell/scripts/build-macos.sh >/dev/null)
    [ -f "$(pkg "$v")" ] || die "no $(pkg "$v")"
    TAURI_SIGNING_PRIVATE_KEY="$(cat "$work/key/bridge.key")" TAURI_SIGNING_PRIVATE_KEY_PASSWORD=bridge \
      "$work/bin/scriobh-sign" sign --version "$v" "$(pkg "$v")" >/dev/null
    "$work/bin/scriobh-sign" verify --version "$v" --pubkey "$work/key/bridge.key.pub" "$(pkg "$v")" >/dev/null || die "the $v package does not verify"
  done
}

check_built_apps() {
  local t="$work/tauri-app/Scriobh.app" v plist
  [ "$(plutil -extract CFBundleIdentifier raw "$t/Contents/Info.plist")" = "$ident" ] || die "the Tauri app's identifier is not $ident"
  [ "$(plutil -extract CFBundleShortVersionString raw "$t/Contents/Info.plist")" = "$from_version" ] || die "the Tauri app is not $from_version"
  for v in "$mid_version" "$to_version"; do
    rm -rf "$work/peek"; mkdir -p "$work/peek"
    tar -xzf "$(pkg "$v")" -C "$work/peek" Scriobh.app/Contents/Info.plist
    plist="$work/peek/Scriobh.app/Contents/Info.plist"
    [ "$(plutil -extract CFBundleIdentifier raw "$plist")" = "$ident" ] || die "the Go $v app's identifier is not $ident"
    [ "$(plutil -extract CFBundleShortVersionString raw "$plist")" = "$v" ] || die "the Go package $v says another version"
  done
  rm -rf "$work/peek"
  say "every app carries the test identifier: Tauri $from_version, Go $mid_version and $to_version"
}

# ------------------------------------------------------------------------------------------------------- the updates
# announce VERSION: latest.json names that version's package.
announce() {
  local v="$1" base="http://127.0.0.1:$port/$owner_repo/releases"
  mkdir -p "$feed/$owner_repo/releases/download/v$v"
  cp "$(pkg "$v")" "$feed/$owner_repo/releases/download/v$v/"
  python3 - "$feed/$owner_repo/releases/latest/download/latest.json" "$v" "$(cat "$(pkg "$v").sig")" \
    "$base/download/v$v/$(basename "$(pkg "$v")")" "darwin-$label-app" <<'PY'
import datetime, json, os, sys
out, version, sig, url, key = sys.argv[1:]
tmp = out + ".tmp"
json.dump({"version": version, "notes": "bridge test", "pub_date": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
           "platforms": {key: {"signature": sig, "url": url}}}, open(tmp, "w"), indent=1)
os.replace(tmp, out)
PY
}

serve_feed() {
  rm -rf "$feed"; mkdir -p "$feed/$owner_repo/releases/latest/download"
  announce "$mid_version"
  (cd "$feed" && exec python3 -m http.server "$port" --bind 127.0.0.1) >"$work/feed.log" 2>&1 &
  feed_pid=$!
  trap 'kill $feed_pid 2>/dev/null || true' EXIT
  for _ in $(seq 1 50); do curl -fsS "$endpoint" >/dev/null 2>&1 && break; sleep 0.2; done
  say "the feed is up on 127.0.0.1:$port and announces $mid_version"
}

wait_for() { # wait_for VERSION: the bundle says VERSION and a shell runs from it
  local waited=0 v
  while :; do
    v="$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist" 2>/dev/null || true)"
    [ "$v" = "$1" ] && pgrep -f "$app/Contents/MacOS/scriobh-desktop" >/dev/null && break
    [ "$waited" -lt "$timeout" ] || die "the app did not become $1 within $timeout s (macOS may be waiting for Always Allow on the keychain item \"$name\")"
    sleep 2; waited=$((waited + 2))
  done
  say "the bundle is now $1 and a shell is running from it (after $waited s)"
}

run_updates() {
  rm -rf "$apps"; mkdir -p "$apps" "$work/dialogs"
  ditto "$work/tauri-app/Scriobh.app" "$app"
  say "starting the Tauri app $from_version from $app"
  "$app/Contents/MacOS/scriobh-desktop" --data-dir "$data" --keychain-service "$name" --update-now --update-restart \
    --auto-dialogs "$work/dialogs" >"$work/tauri.log" 2>&1 &
  # Once the Tauri app has taken the 2.7.0 package, the feed announces 2.7.1, for the Go shell's own check.
  local waited=0
  until grep -q "GET /$owner_repo/releases/download/v$mid_version/" "$work/feed.log"; do
    [ "$waited" -lt "$timeout" ] || die "the Tauri app did not download $mid_version"
    sleep 1; waited=$((waited + 1))
  done
  announce "$to_version"
  say "the Tauri app took the $mid_version package; the feed now announces $to_version"
  say "macOS will ask twice about the keychain item \"$name\", once for each new shell: choose Always Allow"
  wait_for "$to_version"
}

# ------------------------------------------------------------------------------------------------------- the checks
verify() {
  local fails=0 sock="$data/desktop/scriobh.sock" health n
  ok()  { say "ok: $*"; }
  bad() { say "NOT OK: $*"; fails=$((fails + 1)); }
  grep -q "GET /$owner_repo/releases/download/v$mid_version/" "$work/feed.log" && ok "hop 1: the Tauri app downloaded the Go $mid_version package" || bad "hop 1: no download of $mid_version"
  grep -q "GET /$owner_repo/releases/download/v$to_version/" "$work/feed.log" && ok "hop 2: the Go $mid_version shell downloaded the Go $to_version package" || bad "hop 2: no download of $to_version"
  [ "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist" 2>/dev/null)" = "$to_version" ] && ok "the bundle is $to_version" || bad "the bundle is not $to_version"
  if go version "$app/Contents/MacOS/scriobh-desktop" >/dev/null 2>&1; then ok "the shell in the bundle is the Go one"; else bad "the shell in the bundle is not a Go binary"; fi
  say "waiting for the server (macOS may ask about the keychain item \"$name\": choose Always Allow)"
  for _ in $(seq 1 180); do health="$(curl -fsS --unix-socket "$sock" http://localhost/healthz 2>/dev/null || true)"; case "$health" in *'"ok"'*) break ;; esac; sleep 1; done
  case "$health" in *'"ok"'*) ok "the server answers on the test data folder's socket: $health" ;; *) bad "no answer on $sock" ;; esac
  pgrep -fl "$app/Contents/MacOS/scriobh-desktop-server" >/dev/null && ok "that server runs from the updated bundle" || bad "no server from the updated bundle"
  n="$(security dump-keychain 2>/dev/null | grep -c "\"svce\"<blob>=\"$name\"" || true)"
  # With a database in the folder the Go shell only reads the keychain; it makes a key only for an empty folder, and
  # refuses to start the server with no key. So a running server and one item mean the key the Tauri app made was read.
  [ "$n" = 1 ] && ok "one keychain item for the test service, made by the Tauri app and read by both Go shells" || bad "$n keychain items for \"$name\""
  [ -f "$data/scriobh.db" ] && ok "the data folder holds the database the Tauri app made" || bad "no database in $data"
  if [ "$fails" -eq 0 ]; then say "PASS: Tauri $from_version -> Go $mid_version -> Go $to_version, on the same data and key"; else die "$fails check(s) did not pass; logs in $work"; fi
}

if [ -n "${BRIDGE_VERIFY_ONLY:-}" ]; then verify; exit 0; fi
if [ -z "${BRIDGE_SKIP_BUILD:-}" ]; then build; fi
check_built_apps
clean_test_state
serve_feed
run_updates
verify
say "the test app is still running from $app; quit it, then rerun with BRIDGE_SKIP_BUILD=1 to repeat"
