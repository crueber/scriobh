#!/usr/bin/env bash
# Runs the Windows installer under Wine and checks what it leaves on disk and in the registry: a fresh silent
# install, an update over an earlier install (the released Tauri installer, when one is given), the update's
# registry compared with the earlier install's, and the uninstaller. The person's folders (%AppData%\Scriobh, the
# writing, and %LOCALAPPDATA%\app.scriobh, the shell's markers and the webview's storage) get a file each before the
# update and must still have it after the update and after the uninstall.
#
#   desktop/shell/scripts/wine-install-check.sh <new setup.exe> [<earlier setup.exe>]
#
# Needs wine with 32-bit support (the NSIS installer is a 32-bit program; Debian: dpkg --add-architecture i386;
# apt install wine wine32 wine64) and python3. It makes a throwaway WINEPREFIX and never starts the app: Wine has no
# WebView2, and the switches /R and /ARGS (which start it) are left out here.
#
# What Wine can show: the files the installer writes, the registry values it writes and deletes (HKCU), the shortcut
# files, the exit codes, and that /UPDATE overwrites in place. What it cannot: Restart Manager closing a running app
# (Wine's is a stub), the shortcut's AppUserModelID, Explorer reading the associations, SmartScreen, and the app
# itself. Those need Windows (windows-smoke.ps1).
set -euo pipefail
new="$(cd "$(dirname "${1:?usage: wine-install-check.sh <new setup.exe> [<earlier setup.exe>]}")" && pwd)/$(basename "$1")"
old=""
if [ -n "${2:-}" ]; then old="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"; fi
say() { echo "wine-install-check: $*"; }
fail() { echo "wine-install-check: FAIL: $*" >&2; exit 1; }
ok() { echo "wine-install-check: ok: $*"; }
command -v wine >/dev/null 2>&1 || fail "wine is not installed"
command -v python3 >/dev/null 2>&1 || fail "python3 is not installed"

work="$(mktemp -d "${TMPDIR:-/tmp}/scriobh-wine.XXXXXX")"
trap 'wineserver -k >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
export WINEPREFIX="$work/prefix" WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml="
wineboot -i >/dev/null 2>&1
wineserver -w

win() { wine "$@" 2>/dev/null | tr -d '\r'; }
# A Windows folder as this machine's path.
unix() { winepath -u "$1" 2>/dev/null | tr -d '\r'; }
appdata="$(unix "$(win cmd /c echo %APPDATA%)")"
local_appdata="$(unix "$(win cmd /c echo %LOCALAPPDATA%)")"
start_menu="$appdata/Microsoft/Windows/Start Menu/Programs"
desktop_dir="$(unix "$(win cmd /c echo %USERPROFILE%)")/Desktop"
instdir="$local_appdata/Scriobh"
win_instdir="C:\\users\\$(whoami)\\AppData\\Local\\Scriobh"
key='HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\Scriobh'

run() { # an installer or uninstaller and its switches; waits for it and every program it started
  local rc=0
  wine "$@" >/dev/null 2>&1 || rc=$?
  wineserver -w
  return "$rc"
}
value() { # the data of a registry value (key, name; an empty name is the key's default value)
  local out
  if [ -z "$2" ]; then out="$(win reg query "$1" /ve 2>/dev/null)" || return 1
  else out="$(win reg query "$1" /v "$2" 2>/dev/null)" || return 1; fi
  awk -v n="${2:-(Default)}" 'BEGIN{FS="    "} $2==n {print $4; found=1; exit} END{exit !found}' <<<"$out"
}
export_hkcu() { # the parts of HKCU an install touches, as sorted lines, to compare
  local f="$work/export.reg"
  rm -f "$f"
  win reg export 'HKCU\Software' "$(winepath -w "$f" 2>/dev/null | tr -d '\r')" /y >/dev/null || fail "reg export failed"
  python3 -I - "$f" <<'PY'
import sys
text = open(sys.argv[1], "rb").read().decode("utf-16")
section = ""
for line in text.splitlines():
    line = line.strip()
    if line.startswith("["):
        section = line
        continue
    if not line or not any(s in section for s in ("Uninstall\\Scriobh", "\\scriobh\\", "Classes\\.md", "Classes\\.markdown", "Classes\\.epub", "Markdown document", "EPUB book", "Classes\\scriobh", "CurrentVersion\\Run]")):
        continue
    print(section + " " + line)
PY
}
files_of() { (cd "$1" && find . -type f | LC_ALL=C sort | tr '\n' ' '); }

check_installed() { # version
  [ "$(files_of "$instdir")" = "./scriobh-desktop-server.exe ./scriobh-desktop.exe ./uninstall.exe " ] || fail "the install folder holds [$(files_of "$instdir")]"
  local want got
  while IFS='|' read -r name want; do
    got="$(value "$key" "$name")" || fail "$key has no $name"
    [ "$got" = "$want" ] || fail "$key $name is [$got], want [$want]"
  done <<EOF
DisplayName|Scriobh
DisplayVersion|$1
Publisher|scriobh
MainBinaryName|scriobh-desktop.exe
DisplayIcon|"$win_instdir\\scriobh-desktop.exe"
InstallLocation|"$win_instdir"
UninstallString|"$win_instdir\\uninstall.exe"
NoModify|0x1
NoRepair|0x1
EOF
  value "$key" EstimatedSize >/dev/null || fail "$key has no EstimatedSize"
  [ "$(value 'HKCU\Software\scriobh\Scriobh' '')" = "$win_instdir" ] || fail "HKCU\\Software\\scriobh\\Scriobh does not name the install folder"
  [ "$(value 'HKCU\Software\Classes\scriobh\shell\open\command' '')" = "\"$win_instdir\\scriobh-desktop.exe\" \"%1\"" ] || fail "the scriobh: scheme does not open the app"
  value 'HKCU\Software\Classes\scriobh' 'URL Protocol' >/dev/null || fail "the scriobh: scheme is not marked as a URL protocol"
  for ext in md markdown epub; do
    got="$(value "HKCU\\Software\\Classes\\.$ext" '')" || fail ".$ext is not associated"
    case "$ext:$got" in md:"Markdown document"|markdown:"Markdown document"|epub:"EPUB book") ;; *) fail ".$ext is associated with [$got]" ;; esac
  done
  [ "$(value 'HKCU\Software\Classes\Markdown document\shell\open\command' '')" = "\"$win_instdir\\scriobh-desktop.exe\" \"%1\"" ] || fail "Markdown documents do not open with the app"
}

# ---- 1. A fresh silent install.
say "a fresh install: $(basename "$new") /S"
run "$new" /S || fail "the silent install exited with $?"
ver="$(value "$key" DisplayVersion)"
check_installed "$ver"
[ -f "$start_menu/Scriobh.lnk" ] || fail "no Start menu shortcut ($start_menu/Scriobh.lnk)"
[ -f "$desktop_dir/Scriobh.lnk" ] || fail "no desktop shortcut (a silent install makes one, as Tauri's does)"
ok "installed $ver per user into $instdir: the three files, the uninstall key and its values, the install folder's key, the scheme, the associations, the Start menu and desktop shortcuts"

# The same installer again, as an update: nothing in the registry changes, and .md keeps its earlier class as its
# backup (Tauri's installer wrote the app's own class there on every update).
before="$(export_hkcu)"
run "$new" /S /UPDATE || fail "the update over the same version exited with $?"
check_installed "$ver"
[ "$(export_hkcu)" = "$before" ] || fail "an update over the same install changed the registry:
$(diff <(echo "$before") <(export_hkcu) || true)"
ok "an update over the same install changes nothing in the registry"

# ---- 2. The uninstaller, silent.
mkdir -p "$appdata/Scriobh" "$local_appdata/app.scriobh"
echo "writing" >"$appdata/Scriobh/sentinel.txt"
echo "marker" >"$local_appdata/app.scriobh/sentinel.txt"
say "uninstall: uninstall.exe /S"
run "$instdir/uninstall.exe" /S || fail "the uninstaller exited with $?"
[ ! -e "$instdir" ] || fail "the install folder is still there: [$(files_of "$instdir")]"
! win reg query "$key" >/dev/null 2>&1 || fail "the uninstall key is still there"
! win reg query 'HKCU\Software\Classes\scriobh' >/dev/null 2>&1 || fail "the scriobh: scheme is still registered"
! win reg query 'HKCU\Software\Classes\Markdown document' >/dev/null 2>&1 || fail "the Markdown document class is still there"
for ext in md markdown epub; do
  got="$(value "HKCU\\Software\\Classes\\.$ext" '' || true)"
  [ -z "$got" ] || fail ".$ext still points at [$got] after the uninstall (it had no class before the install)"
done
[ ! -e "$start_menu/Scriobh.lnk" ] || fail "the Start menu shortcut is still there"
[ ! -e "$desktop_dir/Scriobh.lnk" ] || fail "the desktop shortcut is still there"
[ "$(cat "$appdata/Scriobh/sentinel.txt")" = writing ] || fail "%AppData%\\Scriobh was touched by the uninstaller"
[ "$(cat "$local_appdata/app.scriobh/sentinel.txt")" = marker ] || fail "%LOCALAPPDATA%\\app.scriobh was touched by the uninstaller"
ok "the uninstaller removed the folder, the key, the scheme, the associations and the shortcuts, and left %AppData%\\Scriobh and %LOCALAPPDATA%\\app.scriobh alone"

# ---- 3. An update over an earlier install, as the updaters run it (silently here; they pass /P, which only adds a
#         progress window), then the earlier installer over this one (going back by hand).
if [ -n "$old" ]; then
  say "the earlier install: $(basename "$old") /S"
  run "$old" /S || fail "the earlier installer exited with $?"
  oldver="$(value "$key" DisplayVersion)"
  check_installed "$oldver"
  before="$(export_hkcu)"
  shortcut_before="$(cksum <"$start_menu/Scriobh.lnk")"
  rm -f "$desktop_dir/Scriobh.lnk"   # a person who deleted their desktop shortcut: an update does not bring it back
  say "the update: $(basename "$new") /S /UPDATE"
  run "$new" /S /UPDATE || fail "the update exited with $?"
  check_installed "$ver"
  after="$(export_hkcu)"
  changed="$(diff <(echo "$before") <(echo "$after") | grep '^[<>]' | grep -v -E '"(DisplayVersion|EstimatedSize)"=' || true)"
  [ -z "$changed" ] || fail "the update changed more of the registry than DisplayVersion and EstimatedSize:
$changed"
  [ "$(cksum <"$start_menu/Scriobh.lnk")" = "$shortcut_before" ] || fail "the update rewrote the Start menu shortcut"
  [ ! -e "$desktop_dir/Scriobh.lnk" ] || fail "the update made a desktop shortcut"
  [ "$(cat "$appdata/Scriobh/sentinel.txt")" = writing ] || fail "%AppData%\\Scriobh was touched by the update"
  [ "$(cat "$local_appdata/app.scriobh/sentinel.txt")" = marker ] || fail "%LOCALAPPDATA%\\app.scriobh was touched by the update"
  ok "the update from $oldver to $ver overwrote the install in place: in HKCU only DisplayVersion and EstimatedSize changed, the shortcuts were left as they were, the person's folders untouched"
  say "back again: $(basename "$old") /S over $ver"
  run "$old" /S || fail "the earlier installer over this one exited with $?"
  check_installed "$oldver"
  run "$instdir/uninstall.exe" /S || fail "the earlier uninstaller exited with $?"
  ! win reg query "$key" >/dev/null 2>&1 || fail "the earlier uninstaller left the uninstall key"
  [ "$(cat "$appdata/Scriobh/sentinel.txt")" = writing ] || fail "%AppData%\\Scriobh was touched"
  ok "the earlier installer goes back over this install, and its uninstaller removes it"

  # A person who chose another folder for the earlier install: the update goes there, and nowhere else.
  win_instdir='C:\Elsewhere\Scriobh'
  instdir="$(unix "$win_instdir")"
  say "the earlier install into another folder: $(basename "$old") /S /D=$win_instdir"
  run "$old" /S "/D=$win_instdir" || fail "the earlier installer exited with $?"
  check_installed "$oldver"
  say "the update: $(basename "$new") /S /UPDATE"
  run "$new" /S /UPDATE || fail "the update exited with $?"
  check_installed "$ver"
  [ ! -e "$local_appdata/Scriobh" ] || fail "the update made $local_appdata/Scriobh although the install is in $win_instdir"
  run "$instdir/uninstall.exe" /S || fail "the uninstaller exited with $?"
  [ ! -e "$instdir" ] || fail "the uninstaller left $instdir"
  ! win reg query "$key" >/dev/null 2>&1 || fail "the uninstaller left the uninstall key"
  ok "an earlier install in $win_instdir is updated in place there, and nothing is put in %LOCALAPPDATA%\\Scriobh"
fi
say "all checks passed"
