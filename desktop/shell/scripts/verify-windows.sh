#!/usr/bin/env bash
# Looks inside the Windows installer build-windows.sh made and fails when it is not what installed copies need. It
# never runs a Windows program: it reads files. What it proves is the make-up of the package (the files inside, the
# programs' machine, subsystem, resources and stamps, and the registry keys, values and switches compiled into the
# installer's script), not that the installer installs or the app runs (desktop/shell/scripts/wine-install-check.sh
# and windows-smoke.ps1 go further).
#
#   desktop/shell/scripts/verify-windows.sh <setup.exe> <scriobh-desktop.exe> <scriobh-desktop-server.exe>
#
# Environment: VERSION_EXPECTED (default: desktop/VERSION), ENDPOINT_EXPECTED (the update address the shell must
# carry, or empty for none), APP_TAGS (as given to the build; a "dev" build may hold the development switches).
# Needs 7z (or 7zz) and python3.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
installer="${1:?usage: verify-windows.sh <setup.exe> <scriobh-desktop.exe> <scriobh-desktop-server.exe>}"
app="${2:?missing the shell}"
server="${3:?missing the server}"
want="${VERSION_EXPECTED:-$(tr -d ' \r\n' < "$here/../../VERSION")}"
endpoint="${ENDPOINT_EXPECTED:-}"
fail() { echo "verify-windows: FAIL: $*" >&2; exit 1; }
ok() { echo "verify-windows: ok: $*"; }
has() { grep "$@" >/dev/null; }
sevenz="$(command -v 7zz 2>/dev/null || command -v 7z 2>/dev/null || true)"
[ -n "$sevenz" ] || fail "7z is not installed"
command -v python3 >/dev/null 2>&1 || fail "python3 is not installed"
if command -v sha256sum >/dev/null 2>&1; then hash() { sha256sum "$1" | cut -d' ' -f1; }; else hash() { shasum -a 256 "$1" | cut -d' ' -f1; }; fi
tmp="$(mktemp -d "${TMPDIR:-/tmp}/scriobh-verify-windows.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT

# 1. An NSIS installer holding the two programs and the uninstaller, and nothing else but NSIS's own plugins and
#    bitmaps (and no downloader plugin among them).
listing="$("$sevenz" l "$installer")"
has '^Type = Nsis' <<<"$listing" || fail "$installer is not an NSIS installer according to 7z"
echo "$listing" | sed -n '/^-----/,$p' | sed 's/^/    /'
names="$(echo "$listing" | sed -n '/^-----/,/^-----/p' | sed '1d;$d' | awk '{print $NF}' | LC_ALL=C sort)"
files="$(grep -v '^\$PLUGINSDIR/' <<<"$names" | tr '\n' ' ')"
[ "$files" = "scriobh-desktop-server.exe scriobh-desktop.exe uninstall.exe " ] || fail "the installer holds [$files], want exactly scriobh-desktop.exe, scriobh-desktop-server.exe and uninstall.exe"
while read -r p; do
  case "$p" in
    '$PLUGINSDIR/System.dll'|'$PLUGINSDIR/nsDialogs.dll'|'$PLUGINSDIR/modern-wizard.bmp'|'$PLUGINSDIR/modern-header.bmp') ;;
    *) fail "the installer carries an unexpected plugin or file: $p" ;;
  esac
done < <(grep '^\$PLUGINSDIR/' <<<"$names" || true)
ok "NSIS installer holding exactly scriobh-desktop.exe, scriobh-desktop-server.exe and uninstall.exe (and NSIS's System and nsDialogs)"

# 2. The programs inside are the ones built.
"$sevenz" x -y -o"$tmp/x" "$installer" scriobh-desktop.exe scriobh-desktop-server.exe >/dev/null
[ "$(hash "$tmp/x/scriobh-desktop.exe")" = "$(hash "$app")" ] || fail "scriobh-desktop.exe in the installer is not the shell built"
[ "$(hash "$tmp/x/scriobh-desktop-server.exe")" = "$(hash "$server")" ] || fail "scriobh-desktop-server.exe in the installer is not the server built"
ok "both programs in the installer are byte for byte the ones built"

# 3. PE headers: x86-64; the shell a GUI program, the server a console program (the shell starts it with
#    CREATE_NO_WINDOW). The installer's own stub is a 32-bit GUI program asking for no elevation.
python3 -I - "$tmp/x/scriobh-desktop.exe" "$tmp/x/scriobh-desktop-server.exe" "$installer" <<'PY' || fail "PE header check"
import struct, sys
def pe(path):
    d = open(path, "rb").read()
    if d[:2] != b"MZ": raise SystemExit(f"{path}: not a PE file")
    off = struct.unpack_from("<I", d, 0x3C)[0]
    if d[off:off+4] != b"PE\0\0": raise SystemExit(f"{path}: no PE signature")
    machine = struct.unpack_from("<H", d, off+4)[0]
    magic = struct.unpack_from("<H", d, off+24)[0]
    subsystem = struct.unpack_from("<H", d, off+24+68)[0]
    return d, machine, magic, subsystem
names = {2: "WINDOWS_GUI", 3: "WINDOWS_CUI"}
for path, sub, label in ((sys.argv[1], 2, "scriobh-desktop.exe"), (sys.argv[2], 3, "scriobh-desktop-server.exe")):
    _, machine, magic, subsystem = pe(path)
    if machine != 0x8664: raise SystemExit(f"{label}: machine {machine:#x}, want 0x8664 (x86-64)")
    if magic != 0x20B: raise SystemExit(f"{label}: not a PE32+ image")
    if subsystem != sub: raise SystemExit(f"{label}: subsystem {names.get(subsystem, subsystem)}, want {names[sub]}")
    print(f"verify-windows: ok: {label}: PE32+ x86-64, subsystem {names[subsystem]}")
d, machine, magic, subsystem = pe(sys.argv[3])
if subsystem != 2: raise SystemExit("the installer is not a GUI program")
if b'requestedExecutionLevel level="asInvoker"' not in d[:1 << 20]:
    raise SystemExit("the installer's manifest does not ask for asInvoker (RequestExecutionLevel user)")
if b'level="requireAdministrator"' in d[:1 << 20] or b'level="highestAvailable"' in d[:1 << 20]:
    raise SystemExit("the installer's manifest asks for elevation")
print("verify-windows: ok: the installer is a GUI program whose manifest asks for asInvoker (no elevation prompt)")
PY

# 4. The shell's resources: its version, its icon where Wails and Windows look for it, and its manifest.
"$sevenz" x -y -tPE -o"$tmp/r" "$tmp/x/scriobh-desktop.exe" '.rsrc' >/dev/null || fail "no resources in scriobh-desktop.exe"
# 7z puts the resources under a folder per language when there is more than one (.rsrc/0/..., .rsrc/1033/...).
rsrc() { find "$tmp/r/.rsrc" -path "*/$1" -type f | head -1; }
[ -n "$(rsrc version.txt)" ] || fail "no version resource in scriobh-desktop.exe"
res="$(python3 -I -c 'import sys; sys.stdout.write(open(sys.argv[1], "rb").read().decode("utf-16-le", "replace"))' "$(rsrc version.txt)" | tr -d '\r')"
echo "$res" | grep -E 'FILEVERSION|PRODUCTVERSION|"(CompanyName|FileVersion|ProductVersion|ProductName|FileDescription)"' | sed 's/^ */    /'
for kv in "FileVersion:$want" "ProductVersion:$want" "ProductName:Scriobh" "FileDescription:Scriobh" "CompanyName:scriobh"; do
  echo "$res" | has -E "\"${kv%%:*}\", *\"${kv#*:}\"" || fail "the shell's version resource does not say ${kv%%:*} ${kv#*:}"
done
for g in 3 32512; do
  [ -n "$(rsrc "GROUP_ICON/$g")" ] || fail "the shell has no icon group $g (3: Wails' window and dialog icon; 32512: the window class's and Explorer's)"
done
manifest="$(f="$(rsrc MANIFEST/1)"; [ -z "$f" ] || cat "$f")"
has 'Microsoft.Windows.Common-Controls' <<<"$manifest" || fail "the shell's manifest does not ask for Common Controls 6"
has 'asInvoker' <<<"$manifest" || fail "the shell's manifest does not say asInvoker"
ok "the shell carries version $want, icon groups 3 and 32512, and a manifest with Common Controls 6 and asInvoker"

# 5. The shell's stamps: its version, an update source only when one was given, no development switch in a release.
strings -a "$tmp/x/scriobh-desktop.exe" | has -F "$want" || fail "the shell does not carry its version"
if [ -n "$endpoint" ]; then
  strings -a "$tmp/x/scriobh-desktop.exe" | has -F "$endpoint" || fail "the shell does not carry the update source $endpoint"
elif strings -a "$tmp/x/scriobh-desktop.exe" | has 'releases/latest/download/latest.json'; then
  fail "the shell names an update address although none was given"
fi
case " ${APP_TAGS:-} " in
  *" dev "*) ;;
  *) ! strings -a "$tmp/x/scriobh-desktop.exe" | has -E -- '--(sidecar|auto-dialogs|update-now|press-restart)' || fail "a release shell holds a development switch" ;;
esac
ok "the shell is stamped with $want and $( [ -n "$endpoint" ] && echo "the update source $endpoint" || echo "no update source" )"

# 6. The installer's and the uninstaller's scripts: the registry keys and values, shortcuts and switches Tauri's
#    installer had (read from the released 2.6.1 installer and its uninstall.exe with nsis-strings.py), and no
#    WebView2 step or address of any kind. NSIS stores a string once and lets a shorter one share its tail, and a
#    variable ($INSTDIR) breaks a string where it stands, so a string is there when some line ends with it.
"$sevenz" x -y -o"$tmp/u" "$installer" uninstall.exe >/dev/null
python3 -I "$here/nsis-strings.py" "$installer" >"$tmp/strings"
python3 -I "$here/nsis-strings.py" "$tmp/u/uninstall.exe" >"$tmp/un-strings"
check_strings() { # what file; the strings, one per line, on standard input
  python3 -I -c '
import sys
lines = open(sys.argv[2], encoding="utf-8").read().splitlines()
missing = [w for w in sys.stdin.read().splitlines() if w and not any(l.endswith(w) for l in lines)]
if missing:
    print("verify-windows: FAIL: the " + sys.argv[1] + " script lacks: " + " ".join("[" + m + "]" for m in missing), file=sys.stderr)
    sys.exit(1)
' "$1" "$2"
}
check_strings installer "$tmp/strings" <<EOF || exit 1
Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\Scriobh
Software\\scriobh\\Scriobh
MainBinaryName
DisplayName
DisplayIcon
DisplayVersion
Publisher
InstallLocation
UninstallString
NoModify
NoRepair
EstimatedSize
scriobh
$want
/M=uninstall.exe /S=0K /G=0
\\scriobh-desktop.exe"
\\scriobh-desktop-server.exe
\\uninstall.exe"
Software\\Classes\\.md
Software\\Classes\\.markdown
Software\\Classes\\.epub
Markdown document_backup
MD File
MARKDOWN File
EPUB book_backup
EPUB File
Software\\Classes\\Markdown document\\DefaultIcon
Software\\Classes\\Markdown document\\shell\\open\\command
Software\\Classes\\EPUB book\\DefaultIcon
Software\\Classes\\EPUB book\\shell\\open\\command
Open with Scriobh
\\scriobh-desktop.exe",0
\\scriobh-desktop.exe" "%1"
URL Protocol
URL:app.scriobh protocol
Software\\Classes\\scriobh\\DefaultIcon
Software\\Classes\\scriobh\\shell\\open\\command
\\Scriobh.lnk
Oleaut32::SysAllocString(w "app.scriobh") i.r3
/P
/UPDATE
/NS
/R
/ARGS
EOF
ok "the installer writes the uninstall key and its values, Software\\scriobh\\Scriobh, the .md .markdown .epub associations, the scriobh: scheme and the shortcuts (AppUserModelID app.scriobh) as Tauri's did, and reads /P /UPDATE /NS /R /ARGS"
check_strings uninstaller "$tmp/un-strings" <<EOF || exit 1
Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\Scriobh
Software\\Microsoft\\Windows\\CurrentVersion\\Run
Software\\Classes\\.md
Markdown document_backup
Software\\Classes\\Markdown document
Software\\Classes\\.markdown
Software\\Classes\\.epub
EPUB book_backup
Software\\Classes\\EPUB book
Software\\Classes\\scriobh\\shell\\open\\command
Software\\Classes\\scriobh
\\scriobh-desktop.exe" "%1"
\\scriobh-desktop-server.exe
\\Scriobh.lnk
/P
/UPDATE
EOF
ok "the uninstaller removes the uninstall key, the associations, the scheme (when it is still this install's) and the shortcuts, and reads /P /UPDATE"
for f in "$tmp/strings" "$tmp/un-strings"; do
  for bad in go.microsoft.com EdgeUpdate WebView2 NSISdl inetc nsis_tauri_utils 'http://' 'https://' 'Roaming'; do
    ! grep -qiF -- "$bad" "$f" || fail "the $( [ "$f" = "$tmp/strings" ] && echo installer || echo uninstaller )'s script contains '$bad'"
  done
done
ok "neither script has a WebView2 step, a download plugin or an address"
