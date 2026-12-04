#!/usr/bin/env bash
# Checks that the Go shell's AppImage keeps the webview's storage and cookies where the Tauri shell kept them, in one
# home folder: the released Tauri 2.6.1 AppImage runs first, then the AppImage named here, twice. A regression case runs
# first in a home of its own: the released 2.7.2 AppImage, which kept them elsewhere (fixed in 2.7.3), must FAIL the same
# checks, so the check is known to catch what it is for.
#
#   desktop/shell/scripts/linux-storage-check.sh dist/Scriobh_<v>_amd64.AppImage
#   desktop/shell/scripts/linux-storage-check.sh --no-regression <AppImage>     # skip the 2.7.2 case
#
# What it asserts after each run of the AppImage under test (Xvfb and a session bus, a throwaway HOME):
#   - no folder named after the program (~/.local/share/scriobh-desktop, ~/.cache/scriobh-desktop): WebKitGTK's default
#     context, which 2.7.0 to 2.7.2 used;
#   - ~/.local/share/app.scriobh/cookies was written by this run, keeps a far-future marker cookie written into it after
#     the Tauri run (so the file was read, not only started afresh), and holds the server's scriobh_oidc cookie;
#   - the page storage's salt is the one the Tauri app made, and, when the server got the same port back (it asks for
#     the one it had), the page storage's entries are the Tauri app's: the same origin finds what its pages kept.
# Not asserted: a local draft typed into the editor (a release build cannot be driven to type), and the update itself
# (the AppImage is started over the same home, not installed by the Tauri updater).
#
# The released AppImages are downloaded from the GitHub releases and checked against the SHA-256 pinned below; a file
# that does not match fails the check. FIXTURE_DIR (default: a temporary folder) keeps them between runs.
# Needs: python3, curl, xvfb-run, dbus-run-session, and an x86_64 machine (or unsquashfs, which unpacks an AppImage
# that cannot be run here, as under emulation).
set -euo pipefail

TAURI_URL="https://github.com/crueber/scriobh/releases/download/v2.6.1/Scriobh_2.6.1_amd64.AppImage"
TAURI_SHA256="93d80feae98ab23247f999a540e00b5bf653a474b7849ca20af456acce552433"
PREFIX_URL="https://github.com/crueber/scriobh/releases/download/v2.7.2/Scriobh_2.7.2_amd64.AppImage"
PREFIX_SHA256="ef0883571a72f783005fa00d8de52764f0060d02c44db6f2ebaf0ac2845872b6"
RUN_SECONDS="${RUN_SECONDS:-90}"

say() { printf 'linux-storage-check: %s\n' "$*"; }
die() { printf 'linux-storage-check: FAIL: %s\n' "$*" >&2; exit 1; }

regression=1
if [ "${1:-}" = "--no-regression" ]; then regression=0; shift; fi
[ $# -eq 1 ] || die "usage: $0 [--no-regression] <the Go shell's AppImage>"
target="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
[ -f "$target" ] || die "no AppImage at $1"
for t in python3 curl xvfb-run dbus-run-session; do command -v "$t" >/dev/null || die "$t is needed"; done

work="$(mktemp -d)"
cleanup() { pkill -TERM -f "$work/" 2>/dev/null || true; sleep 1; pkill -KILL -f "$work/" 2>/dev/null || true; rm -rf "$work"; }
trap cleanup EXIT
fixtures="${FIXTURE_DIR:-$work/fixtures}"
mkdir -p "$fixtures"

fetch() { # url sha256 -> path
  local f
  f="$fixtures/$(basename "$1")"
  if [ ! -f "$f" ] || [ "$(sha256sum "$f" | cut -d' ' -f1)" != "$2" ]; then
    curl -fsSL --retry 3 -o "$f.part" "$1" || die "could not download $1"
    mv "$f.part" "$f"
  fi
  [ "$(sha256sum "$f" | cut -d' ' -f1)" = "$2" ] || die "$(basename "$f") does not match its pinned SHA-256"
  printf '%s' "$f"
}

unpack() { # appimage dir: the AppImage's own --appimage-extract, else unsquashfs at the offset its ELF header gives
  local img="$1" dir="$2" off
  mkdir -p "$dir"
  cp "$img" "$dir/a.AppImage"
  chmod 0755 "$dir/a.AppImage"
  if (cd "$dir" && ./a.AppImage --appimage-extract >/dev/null 2>&1) && [ -x "$dir/squashfs-root/AppRun" ]; then
    :
  else
    command -v unsquashfs >/dev/null || die "$(basename "$img") cannot be run here and unsquashfs is not installed"
    off="$(python3 -c 'import struct,sys
d=open(sys.argv[1],"rb").read(64)
print(struct.unpack("<Q",d[0x28:0x30])[0]+struct.unpack("<H",d[0x3A:0x3C])[0]*struct.unpack("<H",d[0x3C:0x3E])[0])' "$dir/a.AppImage")"
    rm -rf "$dir/squashfs-root"
    unsquashfs -q -d "$dir/squashfs-root" -o "$off" "$dir/a.AppImage" >/dev/null || die "$(basename "$img") does not unpack"
  fi
  rm -f "$dir/a.AppImage"
}

# run <unpacked dir> <home> <wait-for>: starts the app, waits until <wait-for> succeeds (or RUN_SECONDS), then asks it
# to quit (SIGTERM to its process group) and waits for every process of the run to end.
run_app() {
  local dir="$1" home="$2" cond="$3" pid waited=0
  mkdir -p "$home/xdg"
  chmod 0700 "$home/xdg"
  ( cd "$dir/squashfs-root" && exec env -u XDG_DATA_HOME -u XDG_CACHE_HOME -u XDG_CONFIG_HOME HOME="$home" XDG_RUNTIME_DIR="$home/xdg" \
      setsid xvfb-run -a dbus-run-session -- ./AppRun ) >"$dir.log" 2>&1 &
  pid=$!
  while [ "$waited" -lt "$RUN_SECONDS" ]; do
    if eval "$cond"; then break; fi
    if ! kill -0 "$pid" 2>/dev/null; then tail -20 "$dir.log" >&2; die "the app in $dir ended by itself"; fi
    sleep 2; waited=$((waited + 2))
  done
  sleep 5 # let the page finish what it writes
  # The shell first, as a person's quit would reach it (it stops its server); then whatever of the run is left.
  pkill -TERM -f "$dir/squashfs-root/usr/bin/scriobh-desktop\$" 2>/dev/null || pkill -TERM -f "$dir/squashfs-root/usr/bin/scriobh-desktop " 2>/dev/null || true
  waited=0
  while pgrep -f "$dir/squashfs-root/usr/bin/scriobh-desktop" >/dev/null && [ "$waited" -lt 40 ]; do sleep 1; waited=$((waited + 1)); done
  kill -TERM -- "-$pid" 2>/dev/null || true
  sleep 2
  pkill -KILL -f "$dir/squashfs-root" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
}

share() { printf '%s/.local/share' "$1"; }
cookie_file() { printf '%s/app.scriobh/cookies' "$(share "$1")"; }
port_of() { cat "$(share "$1")/scriobh/desktop/port" 2>/dev/null || true; }
entries() { local e out=""; for e in "$(share "$1")"/app.scriobh/storage/*; do [ -e "$e" ] && [ "${e##*/}" != salt ] && out="$out${e##*/} "; done; printf '%s' "$out"; }
salt_of() { sha256sum "$(share "$1")/app.scriobh/storage/salt" 2>/dev/null | cut -d' ' -f1 || true; }
mtime() { stat -c %Y "$1" 2>/dev/null || echo 0; }

# One home: the Tauri app, the marker cookie, then the AppImage under test twice. Prints one line per failed assertion
# (nothing when all passed).
cross_check() {
  local name="$2" home="$work/home-$2" marker t0 i d tport gport tentries tsalt cf
  mkdir -p "$home"
  run_app "$work/tauri" "$home" '[ -f "$(share "$home")/app.scriobh/storage/salt" ] && [ -s "$(cookie_file "$home")" ]'
  cf="$(cookie_file "$home")"
  [ -s "$cf" ] || die "the Tauri 2.6.1 app wrote no cookie file at $cf"
  grep -q 'scriobh_oidc' "$cf" || die "the Tauri 2.6.1 app's cookie file holds no scriobh_oidc"
  tport="$(port_of "$home")"; tentries="$(entries "$home")"; tsalt="$(salt_of "$home")"
  [ -n "$tsalt" ] || die "the Tauri 2.6.1 app made no page storage"
  marker="check-$(python3 -c 'import secrets; print(secrets.token_hex(8))')"
  printf '127.0.0.1\tFALSE\t/\tFALSE\t4102444800\tscriobh_storage_check\t%s\n' "$marker" >>"$cf"
  for i in 1 2; do
    t0="$(date +%s)"
    sleep 1
    run_app "$work/$name" "$home" "[ \"\$(mtime \"$cf\")\" -gt $t0 ]"
    for d in "$(share "$home")/scriobh-desktop" "$home/.cache/scriobh-desktop"; do
      if [ -e "$d" ]; then echo "run $i: ${d#"$home"/} exists (WebKitGTK's default context)"; fi
    done
    if [ "$(mtime "$cf")" -le "$t0" ]; then echo "run $i: the cookie file was not written by the Go shell"; fi
    if ! grep -q "scriobh_storage_check	$marker" "$cf" 2>/dev/null; then echo "run $i: the marker cookie written after the Tauri run is gone"; fi
    if ! grep -q 'scriobh_oidc' "$cf" 2>/dev/null; then echo "run $i: no scriobh_oidc cookie"; fi
    if [ "$(salt_of "$home")" != "$tsalt" ]; then echo "run $i: the page storage's salt changed"; fi
    gport="$(port_of "$home")"
    if [ -n "$tport" ] && [ "$gport" = "$tport" ]; then
      if [ "$(entries "$home")" != "$tentries" ]; then echo "run $i: the page storage's entries are [$(entries "$home")], the Tauri app's were [$tentries] (same port $tport)"; fi
    else
      echo "note: run $i: the server's port is $gport, the Tauri app's was $tport; the entries were not compared" >&2
    fi
  done
  return 0
}

say "fixtures: Tauri 2.6.1$( [ $regression = 1 ] && echo ' and the pre-fix 2.7.2') from the GitHub releases, pinned by SHA-256"
unpack "$(fetch "$TAURI_URL" "$TAURI_SHA256")" "$work/tauri"
unpack "$target" "$work/target"

if [ "$regression" = 1 ]; then
  unpack "$(fetch "$PREFIX_URL" "$PREFIX_SHA256")" "$work/prefix"
  found="$(cross_check "$work/prefix" prefix)"
  [ -n "$found" ] || die "the pre-fix 2.7.2 AppImage passed: this check does not catch the regression it is for"
  say "ok: the pre-fix 2.7.2 AppImage fails it, as it should:"
  printf '%s\n' "$found" | sed 's/^/    /'
fi

found="$(cross_check "$work/target" target)"
if [ -n "$found" ]; then
  printf '%s\n' "$found" | sed 's/^/    /' >&2
  die "$(basename "$target") does not keep the Tauri shell's webview storage and cookies"
fi
say "PASS: $(basename "$target"), started twice after the Tauri 2.6.1 app in one home, kept ~/.local/share/app.scriobh (page storage, salt and entries) and read and rewrote its cookie file (the marker and scriobh_oidc kept); no folder named after the program"
