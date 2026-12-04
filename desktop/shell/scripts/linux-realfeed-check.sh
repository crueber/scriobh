#!/usr/bin/env bash
# A released AppImage updates itself from the REAL update feed (https://github.com/crueber/scriobh/releases/latest/
# download/latest.json) through its own updater, with "Restart to Update" chosen in its menu and "Restart Now" pressed
# by an accessibility client (AT-SPI). Then the file is compared with the release's own, and started on the same home.
# Run by hand, in a throwaway Ubuntu 22.04 (amd64) container or machine; it reaches github.com.
#
#   desktop/shell/scripts/linux-realfeed-check.sh Scriobh_2.6.1_amd64.AppImage    # the Tauri app to the current release
#   desktop/shell/scripts/linux-realfeed-check.sh Scriobh_2.7.2_amd64.AppImage    # a Go app to the current release
#
# What it shows: the updater's check of the real feed, the download, the signature check against the key built into
# the released app, the menu item and the question, and the AppImage replaced by the release's file (the same SHA-256);
# then that file started on the same home keeps ~/.local/share/app.scriobh and rewrites its cookie file. What it does
# not show: the app's own relaunch (started here instead, which is all that can be done where an AppImage cannot run
# itself, as under emulation), a person's click, and a real desktop.
# Needs apt (it installs python3-pyatspi, at-spi2-core, xvfb, dbus, procps, curl and squashfs-tools).
set -uo pipefail
say() { printf 'linux-realfeed-check: %s\n' "$*"; }
die() { printf 'linux-realfeed-check: FAIL: %s\n' "$*" >&2; exit 1; }
[ $# -eq 1 ] && [ -f "$1" ] || die "usage: $0 <released AppImage>"
start="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
if command -v apt-get >/dev/null; then
  apt-get update -qq >/dev/null 2>&1
  apt-get install -y -qq --no-install-recommends python3 python3-pyatspi at-spi2-core xvfb xauth dbus dbus-x11 procps curl squashfs-tools >/dev/null 2>&1 || die "apt-get install failed"
fi
H="$(mktemp -d)"; W="$(mktemp -d)"
trap 'pkill -f "$W/" 2>/dev/null; rm -rf "$H" "$W"' EXIT
mkdir -p "$H/xdg" "$H/.config/app.scriobh"; chmod 700 "$H/xdg"
# The update question answered yes (automatic checks), and the first-run notices said.
for m in updates-asked updates-automatic notice-keychain-unavailable notice-key-missing notice-key-file-over-keychain; do : >"$H/.config/app.scriobh/$m"; done
cp "$start" "$W/Scriobh.AppImage"; chmod 755 "$W/Scriobh.AppImage"
offset() { python3 -c 'import struct,sys
d=open(sys.argv[1],"rb").read(64)
print(struct.unpack("<Q",d[0x28:0x30])[0]+struct.unpack("<H",d[0x3A:0x3C])[0]*struct.unpack("<H",d[0x3C:0x3E])[0])' "$1"; }
unsquashfs -q -d "$W/r" -o "$(offset "$W/Scriobh.AppImage")" "$W/Scriobh.AppImage" >/dev/null || die "the AppImage does not unpack"
before="$(sha256sum "$W/Scriobh.AppImage" | cut -d' ' -f1)"
latest="$(curl -fsSL https://github.com/crueber/scriobh/releases/latest/download/latest.json)" || die "no latest.json"
ver="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["version"])' "$latest")"
url="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["platforms"]["linux-x86_64-appimage"]["url"])' "$latest")"
curl -fsSL -o "$W/expected.AppImage" "$url" || die "could not download $url"
want="$(sha256sum "$W/expected.AppImage" | cut -d' ' -f1)"
say "start: $(basename "$start") (sha256 $before); the feed offers $ver (sha256 $want)"
[ "$before" != "$want" ] || die "the AppImage given is already the release the feed names"

cat >"$W/click.py" <<'PY'
import pyatspi, sys, time
def find(acc, pred, d=0):
    if d > 14 or acc is None: return None
    try:
        if pred(acc): return acc
        for i in range(acc.childCount):
            r = find(acc.getChildAtIndex(i), pred, d + 1)
            if r: return r
    except Exception: pass
    return None
def anywhere(pred):
    desk = pyatspi.Registry.getDesktop(0)
    for i in range(desk.childCount):
        r = find(desk.getChildAtIndex(i), pred)
        if r: return r
    return None
end = time.time() + 420
item = None
while time.time() < end and not item:
    item = anywhere(lambda a: (a.name or "").startswith("Restart to Update"))
    if not item: time.sleep(3)
if not item: print("no 'Restart to Update' menu item appeared", flush=True); sys.exit(1)
print("menu item:", repr(item.name), flush=True)
item.queryAction().doAction(0)
pressed = set(); end = time.time() + 120
while time.time() < end and "Restart Now" not in pressed:
    for label in ("Restart Now", "Update Anyway"):
        if label in pressed: continue
        b = anywhere(lambda a: a.name == label and a.getRoleName() == "push button")
        if b: b.queryAction().doAction(0); pressed.add(label); print("pressed:", label, flush=True)
    time.sleep(2)
sys.exit(0 if "Restart Now" in pressed else 1)
PY
cat >"$W/session.sh" <<EOF
export GTK_MODULES=gail:atk-bridge NO_AT_BRIDGE=0
/usr/libexec/at-spi-bus-launcher --launch-immediately >/dev/null 2>&1 &
sleep 2
( cd "$W/r" && APPIMAGE="$W/Scriobh.AppImage" ./AppRun >"$W/app.log" 2>&1 ) &
python3 "$W/click.py"
sleep 60
EOF
HOME="$H" XDG_RUNTIME_DIR="$H/xdg" timeout 600 xvfb-run -a dbus-run-session -- bash "$W/session.sh" 2>&1 | grep -E '^(menu item|pressed|no )' | sed 's/^/  /'
pkill -f "$W/r/" 2>/dev/null; sleep 2
after="$(sha256sum "$W/Scriobh.AppImage" | cut -d' ' -f1)"
[ "$after" = "$want" ] || { tail -20 "$W/app.log" >&2; die "the AppImage was not replaced with the release's (sha256 $after)"; }
say "ok: the app replaced its AppImage with the release's $ver file, from the real feed (sha256 $after)"
rm -rf "$W/r2"; unsquashfs -q -d "$W/r2" -o "$(offset "$W/Scriobh.AppImage")" "$W/Scriobh.AppImage" >/dev/null || die "the new AppImage does not unpack"
t0="$(date +%s)"; sleep 1
( cd "$W/r2" && HOME="$H" XDG_RUNTIME_DIR="$H/xdg" timeout 80 xvfb-run -a dbus-run-session -- ./AppRun >"$W/app2.log" 2>&1 )
c="$H/.local/share/app.scriobh/cookies"
[ "$(stat -c %Y "$c" 2>/dev/null || echo 0)" -gt "$t0" ] || die "the $ver app did not write ~/.local/share/app.scriobh/cookies"
grep -q scriobh_oidc "$c" || die "no scriobh_oidc cookie after the $ver app ran"
say "PASS: $(basename "$start") updated itself to $ver from the real feed; the $ver app, started on the same home, keeps ~/.local/share/app.scriobh and its cookies"
