#!/usr/bin/env bash
# Installs and starts a Linux package of the Go shell the way a person would, headless, and fails on anything wrong. It
# needs no Go and no build packages: run it on a clean Debian or Ubuntu machine or container, as root (or with sudo),
# to prove the .deb's Depends line and the AppImage's bundle.
#
#   desktop/shell/scripts/linux-install-check.sh dist/Scriobh_2.6.1_amd64.deb
#   desktop/shell/scripts/linux-install-check.sh dist/Scriobh_2.6.1_amd64.AppImage
#
# The .deb:
#   1. apt-get install of the file, BEFORE anything else is installed, so apt resolves its dependencies from its Depends
#      line alone; dpkg says it is installed; the shell, the server beside it and the desktop entry (which registers
#      scriobh://) are on disk; ldd finds every library of the installed shell; the server reports its version;
#   2. then a display and a session bus (xvfb, dbus) and desktop/scripts/launch-check.sh /usr/bin/scriobh-desktop: the
#      installed app starts with a throwaway HOME, its server answers GET /healthz on its socket
#      (<XDG_DATA_HOME>/scriobh/desktop/scriobh.sock), the window's port answers a plain request nothing, and SIGTERM
#      quits it with no server and no lock left, while the first-run "keychain could not be used" dialog is open
#      (LAUNCH_CHECK_NO_NOTICE_MARKER=1: an open GTK dialog used to keep the app alive after SIGTERM, Wails patch 0007).
# The AppImage (a bare container is first given the libraries every desktop has and AppImages leave out):
#   1. it unpacks (--appimage-extract) and holds the shell, the server, the desktop entry, WebKit's helper processes and
#      injected bundle and the WebKit library rewritten to find them under the AppDir; the server reports the version
#      (VERSION, when set);
#   2. the same launch check, the AppImage run with APPIMAGE_EXTRACT_AND_RUN=1 (no FUSE), the shell found below it.
#
# Under an x86_64 emulator on another architecture (binfmt with QEMU or Rosetta) an AppImage is refused with "Exec
# format error", because its header carries the AppImage magic bytes the emulator's binfmt entry does not match; a copy
# with those three bytes (8 to 10, unused when it runs) set to zero is run instead, and the output says so.
#
# Environment: VERSION (a release tag the server must report), and launch-check.sh's own (LAUNCH_CHECK_START_WAIT,
# LAUNCH_CHECK_QUIT_WAIT, ...).
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$here/../../.." && pwd)"
launch_check="$root/desktop/scripts/launch-check.sh"
main_bin="scriobh-desktop"
server_bin="scriobh-desktop-server"

say() { echo "linux-install-check: $*"; }
has() { grep "$@" >/dev/null; }
die() { echo "linux-install-check: FAIL: $*" >&2; exit 1; }
as_root() { if [ "$(id -u)" = 0 ]; then "$@"; else sudo "$@"; fi; }

pkgfile="${1:?usage: linux-install-check.sh <file.deb | file.AppImage>}"
[ -f "$pkgfile" ] || die "no such file: $pkgfile"
pkgfile="$(cd "$(dirname "$pkgfile")" && pwd)/$(basename "$pkgfile")"
[ -x "$launch_check" ] || die "no $launch_check"
export DEBIAN_FRONTEND=noninteractive

apt_ok() { command -v apt-get >/dev/null 2>&1; }
launch_tools() {
  apt_ok || { say "no apt-get: the launch check's tools (xvfb-run, dbus-run-session, curl, python3, lsof) must be installed"; return 0; }
  as_root apt-get install -y --no-install-recommends xvfb xauth dbus procps python3 curl lsof x11-utils fonts-dejavu-core >/dev/null
}

# runnable FILE: FILE, or a copy with the AppImage magic zeroed when this machine's emulator refuses it.
runnable() {
  local f="$1" out rc=0
  out="$("$f" --appimage-version 2>&1)" || rc=$?
  if [ "$rc" = 126 ] || printf '%s' "$out" | has -i 'exec format error'; then
    cp "$f" "$f.nomagic"
    printf '\0\0\0' | dd of="$f.nomagic" bs=1 seek=8 conv=notrunc 2>/dev/null
    chmod 0755 "$f.nomagic"
    echo "linux-install-check: note: this machine's emulator refuses the AppImage magic; running a copy with bytes 8 to 10 zeroed" >&2
    printf '%s' "$f.nomagic"
  else
    printf '%s' "$f"
  fi
}

check_deb() {
  apt_ok || die "a .deb is checked with apt-get (Debian or Ubuntu)"
  local pkg listing f entry missing ver
  pkg="$(dpkg-deb -f "$pkgfile" Package)"
  say "package: $pkg $(dpkg-deb -f "$pkgfile" Version) $(dpkg-deb -f "$pkgfile" Architecture); Depends: $(dpkg-deb -f "$pkgfile" Depends)"
  [ "$(dpkg-deb -f "$pkgfile" Architecture)" = "$(dpkg --print-architecture)" ] || die "the package is for $(dpkg-deb -f "$pkgfile" Architecture), this machine is $(dpkg --print-architecture)"
  as_root apt-get update >/dev/null
  as_root apt-get install -y --no-install-recommends "$pkgfile" >/dev/null || die "apt-get could not install $pkgfile"
  [ "$(dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null || true)" = "install ok installed" ] || die "dpkg does not say $pkg is installed"
  say "ok: apt installed $pkg and its dependencies ($(dpkg-query -W -f='${Depends}' "$pkg"))"
  listing="$(dpkg -L "$pkg")"
  for f in "/usr/bin/$main_bin" "/usr/bin/$server_bin"; do
    printf '%s\n' "$listing" | has -xF "$f" || die "$f is not in the package's file list"
    [ -x "$f" ] || die "$f is not an executable file on disk"
  done
  entry="$(printf '%s\n' "$listing" | grep -E '^/usr/share/applications/.*\.desktop$' | head -1 || true)"
  [ -n "$entry" ] || die "the package installs no desktop entry"
  has -x "Exec=$main_bin" "$entry" || die "the desktop entry does not start $main_bin"
  has 'x-scheme-handler/scriobh' "$entry" || die "the desktop entry does not register scriobh://"
  missing="$(ldd "/usr/bin/$main_bin" 2>&1 | grep 'not found' || true)"
  [ -z "$missing" ] || die "the installed shell has unresolved libraries:
$missing"
  say "ok: the shell, the server beside it and $entry are on disk; ldd resolves all $(ldd "/usr/bin/$main_bin" | wc -l) libraries of the shell"
  ver="$("/usr/bin/$server_bin" --version)" || die "the installed server does not run"
  [ -z "${VERSION:-}" ] || [ "$ver" = "$VERSION" ] || die "the installed server reports '$ver', not '$VERSION'"
  say "ok: the installed server reports '$ver'"
  launch_tools
  LAUNCH_CHECK_NO_NOTICE_MARKER=1 "$launch_check" "/usr/bin/$main_bin"
  say "PASS: the .deb installed with apt, and the installed app started, answered /healthz on its socket and quit cleanly"
}

work=""
check_appimage() {
  local img run sq f sv
  apt_ok && as_root apt-get update >/dev/null
  launch_tools
  # An AppImage leaves out, by design, the libraries every desktop has (linuxdeploy's excludelist: fontconfig, FreeType,
  # HarfBuzz, FriBidi, X11 and xcb, OpenGL, EGL and GBM, Wayland's client library, expat): the same thirteen the Tauri
  # AppImage expected of the system (ldd of both, unpacked, in a bare Ubuntu 22.04). A bare container is given them here.
  if apt_ok; then
    as_root apt-get install -y --no-install-recommends libfontconfig1 libfreetype6 libharfbuzz0b libx11-6 libx11-xcb1 libxcb1 \
      libgl1 libegl1 libgbm1 libdrm2 libexpat1 libfribidi0 libwayland-client0 >/dev/null
  fi
  work="$(mktemp -d)"
  trap 'rm -rf "${work:-}"' EXIT
  img="$work/$(basename "$pkgfile")"
  cp "$pkgfile" "$img"
  chmod 0755 "$img"
  run="$(runnable "$img")"
  (cd "$work" && "$run" --appimage-extract >/dev/null) || die "the AppImage does not unpack"
  sq="$work/squashfs-root"
  for f in AppRun AppRun.wrapped Scriobh.desktop "usr/bin/$main_bin" "usr/bin/$server_bin" usr/lib/libwebkit2gtk-4.1.so.0 apprun-hooks/linuxdeploy-plugin-gtk.sh \
    usr/lib/gio/modules/giomodule.cache usr/lib/gio/modules/libgiognutls.so; do
    [ -e "$sq/$f" ] || die "the AppImage lacks $f"
  done
  f="$(cd "$sq" && find usr/lib -path '*/webkit2gtk-4.1/WebKitWebProcess' | head -1)"
  [ -n "$f" ] && [ -x "$sq/$(dirname "$f")/WebKitNetworkProcess" ] && [ -f "$sq/$(dirname "$f")/injected-bundle/libwebkit2gtkinjectedbundle.so" ] \
    || die "the AppImage lacks WebKit's helper processes or its injected bundle"
  has -a -F "././/lib/" "$sq/usr/lib/libwebkit2gtk-4.1.so.0" || die "the bundled WebKit library does not look for its helpers under the AppDir"
  has 'x-scheme-handler/scriobh' "$sq/Scriobh.desktop" || die "the AppImage's desktop entry does not register scriobh://"
  sv="$("$sq/usr/bin/$server_bin" --version)" || die "the AppImage's server does not run"
  [ -z "${VERSION:-}" ] || [ "$sv" = "$VERSION" ] || die "the AppImage's server reports '$sv', not '$VERSION'"
  say "ok: the AppImage unpacks and holds the shell, the server ('$sv'), the desktop entry, WebKit's helpers ($(dirname "$f")) and the rewritten WebKit library"
  APPIMAGE_EXTRACT_AND_RUN=1 LAUNCH_CHECK_SHELL_NAME="$main_bin" "$launch_check" "$run" "$sq/usr/bin/$server_bin"
  say "PASS: the AppImage unpacked, and started (extract and run), answered /healthz on its socket and quit cleanly"
}

case "$pkgfile" in
  *.deb) check_deb ;;
  *.AppImage) check_appimage ;;
  *) die "not a .deb or an .AppImage: $pkgfile" ;;
esac
