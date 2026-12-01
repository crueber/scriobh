#!/usr/bin/env bash
# Builds the Linux packages of the Go and Wails shell, the .deb and the AppImage, in dist/ with the names and the layout
# the Tauri build gave them (the v2.6.1 packages were the specification), checks what it made, and, with `check`, installs
# and starts them.
#
#   desktop/shell/scripts/build-linux.sh                 # both packages (the AppImage on x86_64 only)
#   desktop/shell/scripts/build-linux.sh deb             # the .deb alone
#   desktop/shell/scripts/build-linux.sh appimage        # the AppImage alone (x86_64)
#   desktop/shell/scripts/build-linux.sh deps            # apt: what the build needs on Ubuntu 22.04 (not Go)
#   desktop/shell/scripts/build-linux.sh check           # install and start what dist/ holds (linux-install-check.sh)
#
# Output, for version 2.6.1 (desktop/VERSION, or the release tag in VERSION):
#   dist/Scriobh_2.6.1_amd64.deb   dist/Scriobh_2.6.1_amd64.AppImage
# The .deb is named for the machine's architecture (dpkg --print-architecture), so a build on an arm64 machine makes
# Scriobh_<v>_arm64.deb; the release builds on x86_64. The AppImage's tools are x86_64 only.
#
# What is in them (the Tauri .deb's paths, package name, Depends and desktop entry, so the Arch recipe in desktop/arch
# repackages it unchanged and an installed Tauri package upgrades in place):
#   /usr/bin/scriobh-desktop                                 the shell: cgo, -tags "production gtk3", PIE
#   /usr/bin/scriobh-desktop-server                          the production server: -tags prod, no cgo, static
#   /usr/share/applications/Scriobh.desktop                  MimeType= registers scriobh://, .md and .epub
#   /usr/share/icons/hicolor/{32x32,128x128,256x256@2}/apps/scriobh-desktop.png   from desktop/icons
#   Package: scriobh   Depends: libwebkit2gtk-4.1-0, libgtk-3-0   no maintainer scripts (dpkg's own triggers update
#   the desktop and icon caches)
# The AppImage holds the same tree under usr/, the WebKitGTK it was built with (the library, its WebKitNetworkProcess
# and WebKitWebProcess and its injected bundle) and GTK's modules (linuxdeploy's GTK plugin), and starts through the
# AppRun the Tauri AppImage had (AppImageKit's, which changes to <AppDir>/usr first). WebKit finds its helpers and its
# injected bundle at paths compiled into libwebkit2gtk under /usr; in the bundled copy every "/usr" is rewritten to
# "././", so they are found under the AppDir's usr/, as the Tauri bundler did.
#
# The shell is built twice, and the linker stamps each with its bundle kind (desktop/shell/update/build.go): the .deb's
# as "deb", which only tells the person that a newer version exists, and the AppImage's as "appimage", which installs it.
# Both are stamped with the version, and with NO update source unless UPDATE_ENDPOINT is set (an https address; the
# public key is then desktop/updater.pub, or UPDATE_PUBKEY): a local build never checks for updates.
#
# THE APPIMAGE'S TOOLS are downloaded once into TOOLS_DIR and checked against the SHA-256 below before anything runs;
# a file that does not match fails the build. They are the ones the Tauri build used (its linux-deb.sh pinned the same
# three) plus the AppImage runtime, which appimagetool would otherwise fetch from the MOVING tag `continuous` of
# AppImage/type2-runtime at every build: here it is the fixed release 20251108, passed with LDAI_RUNTIME_FILE.
# linuxdeploy's GTK plugin is the copy inside the Wails module the shell builds against (fork.sh checks that module's
# tree hash), checked against its own SHA-256 too. The tools are unpacked (--appimage-extract) and run unpacked, so no
# FUSE is needed. NO_STRIP: linuxdeploy's own strip chokes on newer binaries' sections.
#
# CHECK is desktop/shell/scripts/linux-install-check.sh, run on each package in DIST_DIR: it installs the .deb with apt
# (on a clean machine that proves the Depends line) and starts the installed app headless, and unpacks and starts the
# AppImage; see that script.
#
# Under an x86_64 emulator on another architecture (binfmt with QEMU or Rosetta) an AppImage is refused with "Exec
# format error", because its header carries the AppImage magic bytes the emulator's binfmt entry does not match; the
# tools and the file checks then run a copy with those three bytes (8 to 10, unused when it runs) set to zero, and say so.
#
# Environment:
#   SRC_DIR          the tree to build (default: the one this script is in)
#   DIST_DIR         where the packages go (default: dist/ in that tree)
#   BUILD_DIR        where they are assembled (default: desktop/shell/build/linux in that tree; not committed)
#   TOOLS_DIR        where the AppImage tools are kept (default: ${XDG_CACHE_HOME:-~/.cache}/scriobh-appimage-tools)
#   VERSION          the release tag, as written: stamped into the server and the shell, and used, without its v, in the
#                    file names and the package version
#   UPDATE_ENDPOINT  the update address a release build is stamped with (https only); empty for every local build
#   UPDATE_PUBKEY    the base64 public key that goes with it (default: desktop/updater.pub)
#   APP_TAGS         extra build tags for the shell (the smoke's "dev" for a development package; never in a release)
#   SKIP_VERIFY=1    do not check the packages after the build
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="${SRC_DIR:-$(cd "$here/../../.." && pwd)}"
desktop="$root/desktop"
shell="$desktop/shell"
dist="${DIST_DIR:-$root/dist}"
build="${BUILD_DIR:-$shell/build/linux}"
tools="${TOOLS_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/scriobh-appimage-tools}"

say() { echo "build-linux: $*"; }
# Under pipefail, `cmd | grep -q` fails when grep stops at its first match and cmd then dies of SIGPIPE; has() reads all
# of its input.
has() { grep "$@" >/dev/null; }
die() { echo "build-linux: FAIL: $*" >&2; exit 1; }
as_root() { if [ "$(id -u)" = 0 ]; then "$@"; else sudo "$@"; fi; }

[ "$(uname -s)" = "Linux" ] || die "this builds the Linux packages and has to run on Linux (this is $(uname -s))"

product="Scriobh"
pkg="scriobh"
main_bin="scriobh-desktop"
server_bin="scriobh-desktop-server"
summary="A private place to write long things"

# The version: a release's tag (VERSION=v2.7.0 stamps 2.7.0 into the app and its packages), otherwise desktop/VERSION,
# the one place the app's own version is written.
version="$(tr -d ' \r\n' < "$desktop/VERSION")"
[ -n "$version" ] || die "desktop/VERSION is empty"
if [ -n "${VERSION:-}" ]; then
  case "$VERSION" in *[!A-Za-z0-9._+-]*) die "VERSION may hold only letters, digits and . _ + -: $VERSION" ;; esac
  case "$VERSION" in v[0-9]*) version="${VERSION#v}" ;; *) die "VERSION must be a release tag (v followed by a digit): $VERSION" ;; esac
fi
case "$version" in [0-9]*) ;; *) die "the version $version does not start with a digit" ;; esac
case "$version" in *[!0-9A-Za-z.+~-]*) die "the version $version has characters a package version cannot" ;; esac
name_version="$version"
server_version="${VERSION:-$(git -C "$root" describe --tags --always --dirty --match 'v[0-9]*' 2>/dev/null || echo dev)}"

arch="$(dpkg --print-architecture 2>/dev/null || true)"
case "$arch" in
  amd64) goarch=amd64 ;;
  arm64) goarch=arm64 ;;
  "") case "$(uname -m)" in x86_64) arch=amd64; goarch=amd64 ;; aarch64) arch=arm64; goarch=arm64 ;; *) die "unknown machine $(uname -m)" ;; esac ;;
  *) die "no build for the architecture $arch" ;;
esac
deb="$dist/${product}_${name_version}_${arch}.deb"
appimage="$dist/${product}_${name_version}_amd64.AppImage"

# The update source: none, unless a release asks for one, and then only over https.
endpoint="${UPDATE_ENDPOINT:-}"
pubkey=""
if [ -n "$endpoint" ]; then
  case "$endpoint" in
    https://*) ;;
    *) die "UPDATE_ENDPOINT must be an https address: $endpoint" ;;
  esac
  pubkey="${UPDATE_PUBKEY:-$(tr -d ' \r\n' < "$desktop/updater.pub")}"
  case "$pubkey" in *[!A-Za-z0-9+/=]*|"") die "the update public key is not one line of base64" ;; esac
fi
case " ${APP_TAGS:-} " in *" dev "*) [ -z "$endpoint" ] || die "a development build is never stamped with an update source" ;; esac
tags="production gtk3${APP_TAGS:+ $APP_TAGS}"

export GOMAXPROCS="${GOMAXPROCS:-2}"
# File times in the packages: the release's (SOURCE_DATE_EPOCH), else the commit's, else now.
epoch="${SOURCE_DATE_EPOCH:-$(git -C "$root" log -1 --format=%ct 2>/dev/null || date +%s)}"
export SOURCE_DATE_EPOCH="$epoch"

# ---- the programs ---------------------------------------------------------------------------------------------------

built=""
build_programs() {
  [ -z "$built" ] || return 0
  command -v go >/dev/null 2>&1 || die "go is not on PATH"
  [ -d "$shell/.wails/v3" ] || "$shell/wails/fork.sh"
  local mod ldflags kind
  mod="$(cd "$shell" && go list -m)"
  ldflags="-s -w -X $mod/update.version=$version"
  if [ -n "$endpoint" ]; then
    ldflags="$ldflags -X $mod/update.endpoint=$endpoint -X $mod/update.publicKey=$pubkey"
    say "the shell is stamped with the update source $endpoint"
  else
    say "no update source: this build never checks for updates"
  fi
  rm -rf "$build/bin"
  mkdir -p "$build/bin"
  say "the server for linux/$goarch ($server_version)"
  (cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build -trimpath -tags prod -ldflags "-s -w -X main.version=$server_version" -o "$build/bin/$server_bin" ./cmd/scriobh)
  for kind in deb appimage; do
    say "the shell for linux/$goarch, bundle $kind (tags: $tags)"
    (cd "$shell" && CGO_ENABLED=1 GOOS=linux GOARCH="$goarch" go build -trimpath -buildmode=pie -tags "$tags" -ldflags "$ldflags -X $mod/update.bundle=$kind" -o "$build/bin/$main_bin-$kind" ./cmd/scriobh-desktop)
  done
  # The two shells differ only in their stamped bundle kind: the same file twice would mean the stamp was lost.
  ! cmp -s "$build/bin/$main_bin-deb" "$build/bin/$main_bin-appimage" || die "the .deb's and the AppImage's shells are the same file: the bundle kind was not stamped"
  built=1
}

# stage_tree DIR KIND: the install tree under DIR/usr, with the shell built for KIND.
stage_tree() {
  local dir="$1" kind="$2" size
  mkdir -p "$dir/usr/bin" "$dir/usr/share/applications"
  install -m 0755 "$build/bin/$main_bin-$kind" "$dir/usr/bin/$main_bin"
  install -m 0755 "$build/bin/$server_bin" "$dir/usr/bin/$server_bin"
  # The Tauri bundler's names, kept as they were (256x256@2 included): the Arch recipe and existing installs see the
  # same files.
  for size in 32x32:32x32.png 128x128:128x128.png 256x256@2:128x128@2x.png; do
    install -D -m 0644 "$desktop/icons/${size#*:}" "$dir/usr/share/icons/hicolor/${size%%:*}/apps/$main_bin.png"
  done
  cat >"$dir/usr/share/applications/$product.desktop" <<EOF
[Desktop Entry]
Categories=Office;
Comment=$summary
Exec=$main_bin
StartupWMClass=$main_bin
Icon=$main_bin
Name=$product
Terminal=false
Type=Application
MimeType=text/markdown;application/epub+zip;x-scheme-handler/scriobh
EOF
  chmod 0644 "$dir/usr/share/applications/$product.desktop"
}

# ---- the .deb -------------------------------------------------------------------------------------------------------

step_deb() {
  command -v dpkg-deb >/dev/null 2>&1 || die "dpkg-deb is not on PATH"
  build_programs
  local stage="$build/deb/root"
  rm -rf "$build/deb"
  mkdir -p "$stage/DEBIAN"
  stage_tree "$stage" deb
  find "$stage" -type d -exec chmod 0755 {} +
  find "$stage" -exec touch -h -d "@$epoch" {} +
  cat >"$stage/DEBIAN/control" <<EOF
Package: $pkg
Version: $version
Architecture: $arch
Installed-Size: $(du -sk --apparent-size "$stage/usr" | cut -f1)
Maintainer: scriobh
Priority: optional
Depends: libwebkit2gtk-4.1-0, libgtk-3-0
Description: $summary
 Scríobh is a self-hosted, privacy-first long-form writing application. The desktop app runs the same server on this computer and shows it in a window.
EOF
  (cd "$stage" && find usr -type f | LC_ALL=C sort | xargs md5sum) >"$stage/DEBIAN/md5sums"
  chmod 0644 "$stage/DEBIAN/control" "$stage/DEBIAN/md5sums"
  mkdir -p "$dist"
  rm -f "$deb"
  dpkg-deb --root-owner-group -Zgzip --build "$stage" "$deb" >/dev/null
  say "made $deb"
  [ "${SKIP_VERIFY:-}" = 1 ] || verify_deb
}

verify_deb() {
  local f got
  say "checking $deb"
  [ "$(dpkg-deb -f "$deb" Package)" = "$pkg" ] || die "the package is not named $pkg"
  [ "$(dpkg-deb -f "$deb" Version)" = "$version" ] || die "the package version is not $version"
  [ "$(dpkg-deb -f "$deb" Architecture)" = "$arch" ] || die "the package is not for $arch"
  [ "$(dpkg-deb -f "$deb" Depends)" = "libwebkit2gtk-4.1-0, libgtk-3-0" ] || die "Depends is $(dpkg-deb -f "$deb" Depends)"
  got="$(dpkg-deb -c "$deb" | awk '{print $1, $2, $6}' | sed 's|\./||' | grep -v ' $' | LC_ALL=C sort)"
  for f in "-rwxr-xr-x root/root usr/bin/$main_bin" "-rwxr-xr-x root/root usr/bin/$server_bin" \
    "-rw-r--r-- root/root usr/share/applications/$product.desktop" \
    "-rw-r--r-- root/root usr/share/icons/hicolor/32x32/apps/$main_bin.png" \
    "-rw-r--r-- root/root usr/share/icons/hicolor/128x128/apps/$main_bin.png" \
    "-rw-r--r-- root/root usr/share/icons/hicolor/256x256@2/apps/$main_bin.png"; do
    printf '%s\n' "$got" | has -xF -e "$f" || die "the .deb does not hold $f"
  done
  [ "$(printf '%s\n' "$got" | grep -c '^-')" = 6 ] || die "the .deb holds other files: $(printf '%s\n' "$got" | grep '^-')"
  ! dpkg-deb -c "$deb" | awk '{print $6}' | grep -v '^\./usr/' | has -v '^\./$' || die "the .deb holds something outside /usr"
  local ctl
  ctl="$(mktemp -d)"
  dpkg-deb -e "$deb" "$ctl"
  [ "$(cd "$ctl" && ls | LC_ALL=C sort | tr '\n' ' ')" = "control md5sums " ] || die "the .deb has maintainer scripts or other control files: $(ls "$ctl")"
  rm -rf "$ctl"
  verify_programs "$build/deb/root/usr/bin"
  say "  package $pkg $version $arch, Depends libwebkit2gtk-4.1-0, libgtk-3-0, the six files at the Tauri .deb's paths, no maintainer scripts"
}

# verify_programs DIR: the shell and the server in DIR are what was asked for.
verify_programs() {
  local dir="$1" sv
  file -b "$dir/$main_bin" | has -E 'ELF 64-bit LSB pie executable' || die "the shell is not a PIE executable: $(file -b "$dir/$main_bin")"
  file -b "$dir/$server_bin" | has 'statically linked' || die "the server is not statically linked: $(file -b "$dir/$server_bin")"
  strings -a "$dir/$main_bin" | has -F "$version" || die "the shell does not carry its version"
  if [ -z "$endpoint" ] && strings -a "$dir/$main_bin" | has 'releases/latest/download/latest.json'; then
    die "the shell names an update address although none was given"
  fi
  if strings -a "$dir/$main_bin" | has -E -- '--(sidecar|auto-dialogs|update-now|press-restart)' && case " ${APP_TAGS:-} " in *" dev "*) false ;; *) true ;; esac; then
    die "a release shell holds a development switch"
  fi
  sv="$("$dir/$server_bin" --version)" || die "the server does not run"
  [ "$sv" = "$server_version" ] || die "the server reports '$sv', not '$server_version'"
}

# ---- the AppImage ---------------------------------------------------------------------------------------------------

# runnable FILE: FILE, or when this machine's binfmt emulator refuses AppImages ("Exec format error" from the magic
# bytes in their header), a copy beside it with those bytes zeroed. Prints the path to run.
runnable() {
  local f="$1" out rc=0
  out="$("$f" --appimage-version 2>&1)" || rc=$?
  if [ "$rc" = 126 ] || printf '%s' "$out" | has -i 'exec format error'; then
    cp "$f" "$f.nomagic"
    printf '\0\0\0' | dd of="$f.nomagic" bs=1 seek=8 conv=notrunc 2>/dev/null
    chmod 0755 "$f.nomagic"
    echo "build-linux: note: this machine's emulator refuses the AppImage magic; running $(basename "$f") with bytes 8 to 10 zeroed" >&2
    printf '%s' "$f.nomagic"
  else
    printf '%s' "$f"
  fi
}

# tool URL SHA256 NAME: the pinned download, in TOOLS_DIR, checked before use.
tool() {
  local url="$1" sum="$2" name="$3" tmp
  mkdir -p "$tools"
  if [ -f "$tools/$name" ] && echo "$sum  $tools/$name" | sha256sum -c --status - 2>/dev/null; then return 0; fi
  tmp="$(mktemp "$tools/.dl.XXXXXX")"
  curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o "$tmp" "$url"
  echo "$sum  $tmp" | sha256sum -c --status - || { rm -f "$tmp"; die "$url is not the file this script pins (sha256 $sum)"; }
  chmod 0755 "$tmp"
  mv "$tmp" "$tools/$name"
}

# unpacked NAME: the tool AppImage NAME unpacked once into TOOLS_DIR/NAME.d (checked again before it is unpacked).
unpacked() {
  local name="$1" run
  if [ ! -x "$tools/$name.d/squashfs-root/AppRun" ]; then
    rm -rf "$tools/$name.d" "$tools/$name.nomagic"
    mkdir -p "$tools/$name.d"
    run="$(runnable "$tools/$name")"
    (cd "$tools/$name.d" && "$run" --appimage-extract >/dev/null) || die "$name does not unpack"
    rm -f "$tools/$name.nomagic"
  fi
}

step_appimage() {
  [ "$(uname -m)" = x86_64 ] || die "the AppImage's tools are pinned for x86_64 only (this is $(uname -m))"
  command -v curl >/dev/null 2>&1 || die "curl is not on PATH"
  build_programs
  local gh=https://github.com appdir="$build/appimage/$product.AppDir" bin="$build/appimage/tools-bin" webkit f n
  tool "$gh/tauri-apps/binary-releases/releases/download/apprun-old/AppRun-x86_64" \
    f30140a43a0a59e46db21bdefdf749b9e9f2c6946e92afabbacf98b8ae73fb4f AppRun-x86_64
  tool "$gh/tauri-apps/binary-releases/releases/download/linuxdeploy-07333c6/linuxdeploy-x86_64.AppImage" \
    36a2d7e274d12e1050d0e9ecfe11d339ed54720b2bec464c286d53f8b07f5c62 linuxdeploy-07333c6-x86_64.AppImage
  tool "$gh/linuxdeploy/linuxdeploy-plugin-appimage/releases/download/1-alpha-20250213-1/linuxdeploy-plugin-appimage-x86_64.AppImage" \
    992d502a248e14ab185448ddf6f6e7d25558cb84d4623c354c3af350c25fccb3 linuxdeploy-plugin-appimage-1-alpha-20250213-1.AppImage
  tool "$gh/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64" \
    2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d runtime-x86_64-20251108
  local gtk_plugin="$shell/.wails/v3/internal/commands/linuxdeploy-plugin-gtk.sh"
  echo "baa283e1c344d19cf2205336356a45b20583d3f4a2aa82eb74127ff31fec9805  $gtk_plugin" | sha256sum -c --status - \
    || die "$gtk_plugin is not the linuxdeploy GTK plugin this script pins"
  unpacked linuxdeploy-07333c6-x86_64.AppImage
  unpacked linuxdeploy-plugin-appimage-1-alpha-20250213-1.AppImage
  rm -rf "$build/appimage"
  mkdir -p "$appdir" "$bin"
  # linuxdeploy finds its plugins on PATH by name.
  ln -s "$tools/linuxdeploy-plugin-appimage-1-alpha-20250213-1.AppImage.d/squashfs-root/AppRun" "$bin/linuxdeploy-plugin-appimage"
  install -m 0755 "$gtk_plugin" "$bin/linuxdeploy-plugin-gtk.sh"

  stage_tree "$appdir" appimage
  install -m 0755 "$tools/AppRun-x86_64" "$appdir/AppRun"
  install -m 0644 "$desktop/icons/128x128@2x.png" "$appdir/$product.png"
  ln -s "$product.png" "$appdir/.DirIcon"
  # WebKit's helper processes and injected bundle, from where this system's WebKitGTK keeps them, at the same path
  # under the AppDir.
  webkit="$(dirname "$(find -L /usr/lib /usr/lib64 -path '*/webkit2gtk-4.1/WebKitWebProcess' -type f 2>/dev/null | head -1)")"
  [ -x "$webkit/WebKitWebProcess" ] && [ -x "$webkit/WebKitNetworkProcess" ] && [ -f "$webkit/injected-bundle/libwebkit2gtkinjectedbundle.so" ] \
    || die "WebKitGTK 4.1's helper processes and injected bundle are not installed (libwebkit2gtk-4.1-dev)"
  case "$webkit" in /usr/*) ;; *) die "WebKitGTK's helpers are not under /usr: $webkit" ;; esac
  for f in "$webkit"/WebKit*Process "$webkit/injected-bundle/libwebkit2gtkinjectedbundle.so"; do
    install -D -m 0755 "$f" "$appdir$f"
  done
  # GIO's modules (TLS, proxy resolution, dconf settings) with their cache, and a hook that points GIO at them, as the
  # Tauri AppImage had them (linuxdeploy's GTK plugin in the Wails module leaves them out, and GIO would otherwise load
  # the system's, built against the system's GLib).
  local giodir
  giodir="$(pkg-config --variable=giomoduledir gio-2.0 2>/dev/null || true)"
  [ -d "$giodir" ] && compgen -G "$giodir/*.so" >/dev/null || die "GIO's modules are not installed (glib-networking; build-linux.sh deps)"
  mkdir -p "$appdir/usr/lib/gio/modules" "$appdir/apprun-hooks"
  for f in "$giodir"/*.so; do install -m 0755 "$f" "$appdir/usr/lib/gio/modules/"; done
  gio-querymodules "$appdir/usr/lib/gio/modules"
  printf '%s\n' '#! /usr/bin/env bash' '' '# GIO loads the modules bundled with this AppImage, not the system'"'"'s.' \
    'export GIO_MODULE_DIR="${APPDIR:-$(dirname "$(readlink -f "$0")")}/usr/lib/gio/modules"' >"$appdir/apprun-hooks/scriobh-gio-modules.sh"
  # The WebKit library, placed first and rewritten so that its compiled-in /usr paths name the AppDir's usr/ (AppRun
  # runs the app from there); linuxdeploy leaves a library that is already in the AppDir as it is.
  local lib
  lib="$(ldconfig -p | sed -n 's/^[[:space:]]*libwebkit2gtk-4\.1\.so\.0 (libc6,x86-64) => //p' | head -1)"
  [ -f "$lib" ] || die "libwebkit2gtk-4.1.so.0 is not installed"
  mkdir -p "$appdir/usr/lib"
  LC_ALL=C sed -e 's|/usr|././|g' "$lib" >"$appdir/usr/lib/libwebkit2gtk-4.1.so.0"
  chmod 0644 "$appdir/usr/lib/libwebkit2gtk-4.1.so.0"
  [ "$(stat -L -c %s "$lib")" = "$(stat -c %s "$appdir/usr/lib/libwebkit2gtk-4.1.so.0")" ] || die "rewriting the WebKit library changed its size"

  local out="$build/appimage/$product.AppImage" ver_label="${VERSION:-$version}"
  say "linuxdeploy (GTK plugin, then the AppImage plugin; version $ver_label)"
  (
    cd "$build/appimage"
    PATH="$bin:$PATH" ARCH=x86_64 NO_STRIP=true DEPLOY_GTK_VERSION=3 \
      LDAI_OUTPUT="$out" LDAI_RUNTIME_FILE="$tools/runtime-x86_64-20251108" LDAI_NO_APPSTREAM=1 \
      LINUXDEPLOY_OUTPUT_VERSION="$ver_label" \
      "$tools/linuxdeploy-07333c6-x86_64.AppImage.d/squashfs-root/AppRun" --appdir "$appdir" --plugin gtk --output appimage
  ) >"$build/appimage/linuxdeploy.log" 2>&1 || { tail -40 "$build/appimage/linuxdeploy.log" >&2; die "linuxdeploy failed (log: $build/appimage/linuxdeploy.log)"; }
  [ -f "$out" ] || die "linuxdeploy made no AppImage (log: $build/appimage/linuxdeploy.log)"
  mkdir -p "$dist"
  mv -f "$out" "$appimage"
  chmod 0755 "$appimage"
  say "made $appimage"
  if [ "${SKIP_VERIFY:-}" != 1 ]; then
    examine_appimage "$appimage"
    rm -rf "$examined"
  fi
}

# examine_appimage FILE: it unpacks, and holds what it must. The unpacked tree is left in $examined for the caller.
examined=""
examine_appimage() {
  local img="$1" work run root sv f
  [ -f "$img" ] || die "no AppImage at $img"
  work="$(mktemp -d)"
  cp "$img" "$work/app.AppImage"
  chmod 0755 "$work/app.AppImage"
  run="$(runnable "$work/app.AppImage")"
  (cd "$work" && "$run" --appimage-extract >/dev/null) || { rm -rf "$work"; die "$img does not unpack"; }
  root="$work/squashfs-root"
  for f in AppRun AppRun.wrapped "$product.desktop" .DirIcon "usr/bin/$main_bin" "usr/bin/$server_bin" "usr/share/applications/$product.desktop" \
    "usr/share/icons/hicolor/128x128/apps/$main_bin.png" usr/lib/libwebkit2gtk-4.1.so.0 usr/lib/libgtk-3.so.0 usr/lib/libjavascriptcoregtk-4.1.so.0 \
    apprun-hooks/linuxdeploy-plugin-gtk.sh apprun-hooks/scriobh-gio-modules.sh usr/lib/gio/modules/giomodule.cache usr/lib/gio/modules/libgiognutls.so \
    usr/lib/gdk-pixbuf-2.0/2.10.0/loaders.cache usr/lib/gdk-pixbuf-2.0/2.10.0/loaders/libpixbufloader-svg.so usr/lib/gtk-3.0/3.0.0/immodules.cache usr/share/glib-2.0/schemas/gschemas.compiled; do
    [ -e "$root/$f" ] || { (cd "$root" && find . -maxdepth 3 | sort | head -60) >&2; rm -rf "$work"; die "the AppImage lacks $f"; }
  done
  f="$(cd "$root" && find usr/lib -path '*/webkit2gtk-4.1/WebKitWebProcess' | head -1)"
  [ -n "$f" ] && [ -x "$root/$(dirname "$f")/WebKitNetworkProcess" ] && [ -f "$root/$(dirname "$f")/injected-bundle/libwebkit2gtkinjectedbundle.so" ] \
    || { rm -rf "$work"; die "the AppImage lacks WebKit's helper processes or its injected bundle"; }
  strings -a "$root/usr/lib/libwebkit2gtk-4.1.so.0" | has -F "././/lib/$(basename "$(dirname "$(dirname "$f")")")/webkit2gtk-4.1" \
    || { rm -rf "$work"; die "the bundled WebKit library does not look for its helpers under the AppDir"; }
  ! strings -a "$root/usr/lib/libwebkit2gtk-4.1.so.0" | has -E '^/usr/lib/.*webkit2gtk-4\.1' || { rm -rf "$work"; die "the bundled WebKit library still names /usr"; }
  has -x 'MimeType=text/markdown;application/epub+zip;x-scheme-handler/scriobh' "$root/$product.desktop" || { rm -rf "$work"; die "the AppImage's desktop entry does not register scriobh://"; }
  cmp -s "$root/AppRun.wrapped" "$tools/AppRun-x86_64" 2>/dev/null || [ ! -f "$tools/AppRun-x86_64" ] || { rm -rf "$work"; die "AppRun.wrapped is not the pinned AppRun"; }
  sv="$("$root/usr/bin/$server_bin" --version)" || { rm -rf "$work"; die "the AppImage's server does not run"; }
  if [ -n "${VERSION:-}" ] && [ "$sv" != "$VERSION" ]; then rm -rf "$work"; die "the AppImage's server reports '$sv', not '$VERSION'"; fi
  say "  the AppImage unpacks: AppRun (AppImageKit's, wrapped with the GTK hook), the shell, the server ('$sv'), the desktop entry,"
  say "  WebKit's helpers and injected bundle at $(dirname "$f"), and the WebKit library rewritten to find them; $(find "$root/usr/lib" -maxdepth 1 -name 'lib*.so*' | wc -l) libraries"
  examined="$work"
}

# ---- deps and check ------------------------------------------------------------------------------------------------

# What the build needs on Ubuntu 22.04 (the release runner), apart from Go: the C toolchain, GTK 3 and WebKitGTK 4.1 with
# their headers, dpkg-deb, and what the checks call; and what the AppImage bundles from this machine beyond the libraries
# (linuxdeploy's GTK plugin copies GIO's modules and GdkPixbuf's loaders when they are installed): GIO's TLS and proxy
# modules (glib-networking) and the SVG loader GTK's icons need (librsvg2-common), as the Tauri AppImage had.
step_deps() {
  export DEBIAN_FRONTEND=noninteractive
  as_root apt-get update
  as_root apt-get install -y --no-install-recommends build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev \
    libsoup-3.0-dev ca-certificates curl file git dpkg-dev binutils desktop-file-utils glib-networking librsvg2-common libglib2.0-bin
}

# Install and start the packages in DIST_DIR: desktop/shell/scripts/linux-install-check.sh on each.
step_check() {
  local f n=0
  for f in "$deb" "$appimage"; do
    [ -f "$f" ] || continue
    VERSION="${VERSION:-}" "$here/linux-install-check.sh" "$f"
    n=$((n + 1))
  done
  [ "$n" -gt 0 ] || die "no package in $dist to check"
}

if [ $# -eq 0 ]; then
  if [ "$(uname -m)" = x86_64 ]; then set -- deb appimage; else say "this is $(uname -m): the .deb only (the AppImage's tools are x86_64)"; set -- deb; fi
fi
started=$(date +%s)
for s in "$@"; do
  case "$s" in
    deb) step_deb ;;
    appimage) step_appimage ;;
    deps) step_deps ;;
    check) step_check ;;
    *) die "unknown step: $s (deps, deb, appimage, check)" ;;
  esac
done
say "done in $(( $(date +%s) - started )) s"
for f in "$deb" "$appimage"; do
  [ -f "$f" ] && say "  $f ($(du -h "$f" | cut -f1), sha256 $(sha256sum "$f" | cut -d' ' -f1))"
done
exit 0
