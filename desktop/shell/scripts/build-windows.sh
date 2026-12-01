#!/usr/bin/env bash
# Builds the Windows installer of the Go and Wails shell on Linux or macOS, with no Windows machine: the shell and the
# server cross-compiled by Go (no cgo), the shell's icon, version and manifest from desktop/shell/build/windows/winres,
# and an NSIS installer made by makensis from desktop/shell/build/windows/installer.nsi. Then it checks what it made
# (desktop/shell/scripts/verify-windows.sh). The installer is not signed.
#
#   desktop/shell/scripts/build-windows.sh
#   VERSION=v2.7.0 UPDATE_ENDPOINT=https://github.com/<owner>/<repo>/releases/latest/download/latest.json \
#     desktop/shell/scripts/build-windows.sh
#
# Output, for version 2.7.0 (desktop/VERSION, or the release tag in VERSION):
#   dist/scriobh-desktop-v2.7.0-windows-amd64-setup.exe   (the name the release has always published it under)
#   dist/scriobh-desktop-v2.7.0-windows-amd64-setup.exe.sha256, and a line in dist/SHA256SUMS.txt when that file is
#   already there (scripts/release-dist.sh makes it), kept sorted by name
#
# What the installer installs, per user, with no elevation, into %LOCALAPPDATA%\Scriobh (or where the last install
# was), exactly where the Tauri installer put the same two files, so that it updates a Tauri install in place:
#   scriobh-desktop.exe          the shell: -tags production, a GUI program (-H windowsgui), stamped with the version
#                                and the bundle kind "nsis"
#   scriobh-desktop-server.exe   the production server: -tags prod, no cgo (the same binary a server runs)
#   uninstall.exe
# What it registers, and every switch it honours, is in the header of installer.nsi.
#
# The shell is stamped with NO update source unless UPDATE_ENDPOINT is set (an https address; the public key is then
# desktop/updater.pub, or UPDATE_PUBKEY): a local build never checks for updates.
#
# Environment (the same as build-macos.sh):
#   SRC_DIR          the tree to build (default: the one this script is in)
#   DIST_DIR         where the installer goes (default: dist/ in that tree). Nothing in it is deleted.
#   BUILD_DIR        where the programs are staged (default: desktop/shell/build/windows/out; not committed)
#   VERSION          the release tag, as written (v2.7.0): stamped into the server, and without its v into the shell,
#                    the installer and Programs and Features. Otherwise desktop/VERSION.
#   UPDATE_ENDPOINT  the update address a release build is stamped with (https only); empty for every local build
#   UPDATE_PUBKEY    the base64 public key that goes with it (default: desktop/updater.pub)
#   APP_TAGS         extra build tags for the shell (never in a release)
#   SKIP_VERIFY=1    do not run the checks after the build
#   NSIS_CACHE       where the pinned NSIS is built when it has to be (default: scriobh-nsis beside Go's build cache)
#   BUILD_NSIS=1     build the pinned NSIS even when the machine's makensis is good enough (a way to try that path)
#
# NSIS. The script needs makensis with Include\Win\RestartManager.nsh, COM.nsh and Propkey.nsh (NSIS 3.09 or later;
# macOS: brew install makensis). Debian 12's and Ubuntu 22.04's nsis is 3.08 and lacks RestartManager.nsh, so when the
# machine's makensis cannot compile them, NSIS 3.13 is built from source, both archives checked against the SHA-256
# pinned below first (the same recipe and pins as the Tauri build's build-windows-cross.sh, at the tag desktop-tauri-last; on Debian or Ubuntu as root
# it installs scons g++ zlib1g-dev bzip2 with apt).
#
# Outbound requests (build time only; the installer and the app make none): proxy.golang.org (Go modules, unless
# cached), downloads.sourceforge.net (NSIS, only when it must be built) and apt's mirrors (only then).
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="${SRC_DIR:-$(cd "$here/../../.." && pwd)}"
desktop="$root/desktop"
shell="$desktop/shell"
dist="${DIST_DIR:-$root/dist}"
build="${BUILD_DIR:-$shell/build/windows/out}"
nsi_dir="$shell/build/windows"

NSIS_VERSION="3.13"
NSIS_SRC_SHA256="a8ffe024602d46b6d766f9e1ce30c324ad2a24daeacd3efc2642d436a0c157ac"   # nsis-3.13-src.tar.bz2
NSIS_ZIP_SHA256="ba63dffc4410ee89193e1cb5a41989991bd77c61068da17e3156d136b7b0b3d8"   # nsis-3.13.zip

say() { echo "build-windows: $*"; }
die() { echo "build-windows: FAIL: $*" >&2; exit 1; }
for tool in go git curl; do command -v "$tool" >/dev/null 2>&1 || die "$tool is not on PATH"; done
if command -v sha256sum >/dev/null 2>&1; then sha() { sha256sum "$@"; }; else sha() { shasum -a 256 "$@"; }; fi
sevenz() { command -v 7zz 2>/dev/null || command -v 7z 2>/dev/null || true; }

# ---- The version: a release's tag (VERSION=v2.7.0 stamps 2.7.0), otherwise desktop/VERSION.
version="$(tr -d ' \r\n' < "$desktop/VERSION")"
[ -n "$version" ] || die "desktop/VERSION is empty"
if [ -n "${VERSION:-}" ]; then
  case "$VERSION" in *[!A-Za-z0-9._+-]*) die "VERSION may hold only letters, digits and . _ + -: $VERSION" ;; esac
  case "$VERSION" in v[0-9]*) version="${VERSION#v}" ;; *) die "VERSION must be a release tag (v followed by a digit): $VERSION" ;; esac
fi
case "$version" in [0-9]*.[0-9]*.[0-9]*) ;; *) die "the version $version is not major.minor.patch" ;; esac
case "$version" in *[!0-9A-Za-z.+-]*) die "the version $version has characters a Windows version cannot" ;; esac
# Windows' fixed versions are four numbers: major.minor.patch.0, from the part before any -pre-release or +build.
core="${version%%[-+]*}"
case "$core" in *[!0-9.]*|*.*.*.*) die "the version $version does not start with three numbers" ;; esac
numeric="$core.0"
server_version="${VERSION:-$(git -C "$root" describe --tags --always --dirty --match 'v[0-9]*' 2>/dev/null || echo dev)}"
name="scriobh-desktop-v$version-windows-amd64-setup.exe"

# ---- The update source: none, unless a release asks for one, and then only over https.
endpoint="${UPDATE_ENDPOINT:-}"
pubkey=""
if [ -n "$endpoint" ]; then
  case "$endpoint" in https://*) ;; *) die "UPDATE_ENDPOINT must be an https address: $endpoint" ;; esac
  pubkey="${UPDATE_PUBKEY:-$(tr -d ' \r\n' < "$desktop/updater.pub")}"
  case "$pubkey" in *[!A-Za-z0-9+/=]*|"") die "the update public key is not one line of base64" ;; esac
fi
case " ${APP_TAGS:-} " in *" dev "*) [ -z "$endpoint" ] || die "a development build is never stamped with an update source" ;; esac

export GOMAXPROCS="${GOMAXPROCS:-2}"
started=$(date +%s)

# ---- NSIS: the machine's, when it can compile what installer.nsi includes; else the pinned release, built.
nsis_adequate() {
  local d rc=0
  d="$(mktemp -d "${TMPDIR:-/tmp}/scriobh-nsis-probe.XXXXXX")"
  printf 'Unicode true\n!include "Win\\COM.nsh"\n!include "Win\\Propkey.nsh"\n!include "Win\\RestartManager.nsh"\nOutFile "%s/probe.exe"\nSection\nSectionEnd\n' "$d" >"$d/probe.nsi"
  makensis -V1 "$d/probe.nsi" >"$d/log" 2>&1 || rc=$?
  [ "$rc" = 0 ] || sed 's/^/build-windows: nsis probe: /' "$d/log" >&2
  rm -rf "$d"
  return "$rc"
}
check_sha256() { # file hash
  local got
  got="$(sha "$1" | cut -d' ' -f1)"
  [ "$got" = "$2" ] || die "$1: SHA-256 is $got, expected $2; not using it"
}
build_pinned_nsis() {
  local cache="$1" home="$1/nsis-$NSIS_VERSION" work="$1/nsis-build" base c m=() z
  if [ -f "$home/.complete" ]; then return 0; fi
  for c in scons g++ bzip2; do command -v "$c" >/dev/null 2>&1 || m+=("$c"); done
  if [ "$(uname -s)" = Linux ] && [ ! -f /usr/include/zlib.h ]; then m+=("zlib1g-dev"); fi
  z="$(sevenz)"; [ -n "$z" ] || command -v unzip >/dev/null 2>&1 || m+=("p7zip-full")
  if [ "${#m[@]}" -gt 0 ]; then
    if [ "$(uname -s)" = Linux ] && command -v apt-get >/dev/null 2>&1 && [ "$(id -u)" = 0 ]; then
      say "installing with apt to build NSIS: scons g++ zlib1g-dev bzip2 p7zip-full (missing: ${m[*]})"
      export DEBIAN_FRONTEND=noninteractive
      apt-get update -qq
      apt-get install -y --no-install-recommends scons g++ zlib1g-dev bzip2 p7zip-full ca-certificates curl
    else
      die "to build NSIS $NSIS_VERSION these are needed: ${m[*]}"
    fi
  fi
  say "building NSIS $NSIS_VERSION from source (the makensis here cannot compile installer.nsi's includes)"
  # The install prefix is compiled into makensis as the place of its stubs and plugins, so it is built for its final
  # place; a build that stops half way has no .complete.
  rm -rf "$work" "$home"
  mkdir -p "$work" "$home/share" "$home/bin"
  base="https://downloads.sourceforge.net/project/nsis/NSIS%203/$NSIS_VERSION"
  curl -fsSL --retry 5 --retry-delay 5 -o "$work/src.tar.bz2" "$base/nsis-$NSIS_VERSION-src.tar.bz2"
  curl -fsSL --retry 5 --retry-delay 5 -o "$work/release.zip" "$base/nsis-$NSIS_VERSION.zip"
  check_sha256 "$work/src.tar.bz2" "$NSIS_SRC_SHA256"
  check_sha256 "$work/release.zip" "$NSIS_ZIP_SHA256"
  tar -xjf "$work/src.tar.bz2" -C "$work"
  # The compiler only; the stubs, plugins and include files come from the release archive.
  (cd "$work/nsis-$NSIS_VERSION-src" && scons -j"${GOMAXPROCS:-2}" makensis \
    PREFIX="$home" SKIPMISC=all SKIPPLUGINS=all SKIPSTUBS=all SKIPUTILS=all STRIP=0 VERSION="$NSIS_VERSION")
  cp "$work/nsis-$NSIS_VERSION-src/build/urelease/makensis/makensis" "$home/bin/makensis"
  z="$(sevenz)"
  if [ -n "$z" ]; then "$z" x -y -o"$work/release" "$work/release.zip" >/dev/null; else unzip -q "$work/release.zip" -d "$work/release"; fi
  mv "$work/release/nsis-$NSIS_VERSION" "$home/share/nsis"
  touch "$home/.complete"
  rm -rf "$work"
}
if [ "${BUILD_NSIS:-}" = 1 ] || ! command -v makensis >/dev/null 2>&1 || ! nsis_adequate; then
  nsis_cache="${NSIS_CACHE:-}"
  if [ -z "$nsis_cache" ]; then
    gocache="$(go env GOCACHE 2>/dev/null || true)"
    if [ -n "$gocache" ] && [ "$gocache" != off ]; then nsis_cache="$(dirname "$gocache")/scriobh-nsis"; else nsis_cache="${XDG_CACHE_HOME:-$HOME/.cache}/scriobh-nsis"; fi
  fi
  mkdir -p "$nsis_cache"
  build_pinned_nsis "$nsis_cache"
  unset NSISDIR
  export PATH="$nsis_cache/nsis-$NSIS_VERSION/bin:$PATH"
  nsis_adequate || die "the pinned NSIS $NSIS_VERSION cannot compile installer.nsi's includes either"
fi
say "makensis $(command -v makensis) $(makensis -VERSION 2>/dev/null || true); $(go version)"

# ---- The programs
[ -d "$shell/.wails/v3" ] || "$shell/wails/fork.sh"
mod="$(cd "$shell" && go list -m)"
ldflags="-s -w -H windowsgui -X $mod/update.version=$version -X $mod/update.bundle=nsis"
if [ -n "$endpoint" ]; then
  ldflags="$ldflags -X $mod/update.endpoint=$endpoint -X $mod/update.publicKey=$pubkey"
  say "the shell is stamped with the update source $endpoint"
else
  say "no update source: this build never checks for updates"
fi
tags="production${APP_TAGS:+ $APP_TAGS}"

rm -rf "$build"
mkdir -p "$build"
say "the server for windows/amd64 ($server_version)"
(cd "$root" && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags prod -ldflags "-s -w -X main.version=$server_version" -o "$build/scriobh-desktop-server.exe" ./cmd/scriobh)

# The shell's resources: a .syso beside its main package, which only a windows/amd64 build links. The tool runs for
# this machine (no GOOS from the cross build), and the file is removed however the build ends.
syso="$shell/cmd/scriobh-desktop/rsrc_windows_amd64.syso"
trap 'rm -f "$syso"' EXIT
say "the shell's icon, version $version ($numeric) and manifest"
(cd "$nsi_dir/winres" && GOOS= GOARCH= CGO_ENABLED=0 go run . -icon "$desktop/icons/icon.ico" -version "$version" -arch amd64 -out "$syso")
say "the shell for windows/amd64 (tags: $tags)"
(cd "$shell" && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags "$tags" -ldflags "$ldflags" -o "$build/scriobh-desktop.exe" ./cmd/scriobh-desktop)
rm -f "$syso"

# ---- The installer
# EstimatedSize, as Tauri's bundler computes it: the programs' sizes in KB (the installer adds uninstall.exe's).
size_kb=$(( ( $(wc -c < "$build/scriobh-desktop.exe") + $(wc -c < "$build/scriobh-desktop-server.exe") ) / 1024 ))
say "the installer (NSIS, lzma)"
makensis -V2 -INPUTCHARSET UTF8 \
  "-DVERSION=$version" "-DVERSIONWITHBUILD=$numeric" "-DSRCDIR=$build" "-DOUTFILE=$build/$name" \
  "-DICON=$desktop/icons/icon.ico" "-DLICENSE=$root/LICENSE" "-DESTIMATEDSIZE=$size_kb" \
  "$nsi_dir/installer.nsi"
[ -f "$build/$name" ] || die "makensis made no $build/$name"

if [ "${SKIP_VERIFY:-}" != 1 ]; then
  VERSION_EXPECTED="$version" ENDPOINT_EXPECTED="$endpoint" APP_TAGS="${APP_TAGS:-}" \
    "$here/verify-windows.sh" "$build/$name" "$build/scriobh-desktop.exe" "$build/scriobh-desktop-server.exe"
fi

# ---- Output
mkdir -p "$dist"
dist="$(cd "$dist" && pwd)"
cp "$build/$name" "$dist/$name"
(cd "$dist" && sha "$name" >"$name.sha256")
if [ -f "$dist/SHA256SUMS.txt" ]; then
  (cd "$dist" && { grep -v -F "  $name" SHA256SUMS.txt || true; cat "$name.sha256"; } | LC_ALL=C sort -k2 >SHA256SUMS.txt.new && mv SHA256SUMS.txt.new SHA256SUMS.txt)
fi
say "done in $(( $(date +%s) - started )) s:"
say "  $dist/$name ($(du -h "$dist/$name" | cut -f1), sha256 $(cut -d' ' -f1 "$dist/$name.sha256"))"
