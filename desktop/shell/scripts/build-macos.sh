#!/usr/bin/env bash
# Builds the macOS app of the Go and Wails shell: Scriobh.app, its .dmg and its .app.tar.gz, in dist/ with the names
# desktop/scripts/build-macos.sh (the Tauri build) gives them, and checks what it made.
#
#   desktop/shell/scripts/build-macos.sh              # for this Mac's own architecture
#   desktop/shell/scripts/build-macos.sh arm64        # Apple silicon   (also: aarch64)
#   desktop/shell/scripts/build-macos.sh x86_64       # Intel           (also: x64, intel, amd64)
#   desktop/shell/scripts/build-macos.sh universal    # one app with both
#
# Output, for version 2.5.0 (read from desktop/src-tauri/tauri.conf.json, where the Tauri build reads it):
#   dist/Scriobh_2.5.0_aarch64.dmg   dist/Scriobh_2.5.0_aarch64.app.tar.gz   (and build/macos/<label>/Scriobh.app)
# With VERSION set to a release tag (v2.5.1) the files are named for it instead, as the Tauri build does.
#
# What is in the app:
#   Contents/MacOS/scriobh-desktop          the shell: cgo, -tags production, for macOS 13.0 and later
#   Contents/MacOS/scriobh-desktop-server   the production server: -tags prod, no cgo (the same binary a server runs)
#   Contents/Resources/icon.icns            from desktop/src-tauri/icons
#   Contents/Info.plist                     from desktop/shell/build/darwin/Info.plist
# The shell is stamped by the linker with the version and the bundle kind "app". It is stamped with NO update source
# unless UPDATE_ENDPOINT is set (an https address; the public key is then desktop/updater.pub, or UPDATE_PUBKEY): a
# local build never checks for updates.
#
# Signing: ad hoc (identity "-"), the server first, then the bundle. There is no Developer ID with this change.
#
# Environment:
#   SRC_DIR          the tree to build (default: the one this script is in)
#   DIST_DIR         where the .dmg and .app.tar.gz go (default: dist/ in that tree)
#   BUILD_DIR        where the .app is assembled (default: desktop/shell/build/macos in that tree; not committed)
#   VERSION          the release tag, as written: stamped into the server and used, without its v, in the file names
#   UPDATE_ENDPOINT  the update address a release build is stamped with (https only); empty for every local build
#   UPDATE_PUBKEY    the base64 public key that goes with it (default: desktop/updater.pub)
#   APP_TAGS         extra build tags for the shell (the smoke's "dev" for a development package; never in a release)
#   SKIP_VERIFY=1    do not run the checks after the build
#   SKIP_DMG=1       make no .dmg
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="${SRC_DIR:-$(cd "$here/../../.." && pwd)}"
desktop="$root/desktop"
shell="$desktop/shell"
dist="${DIST_DIR:-$root/dist}"
build="${BUILD_DIR:-$shell/build/macos}"

say() { echo "build-macos: $*"; }
# Under pipefail, `cmd | grep -q` fails when grep stops at its first match and cmd then dies of SIGPIPE; has() reads all
# of its input.
has() { grep "$@" >/dev/null; }
die() { echo "build-macos: FAIL: $*" >&2; exit 1; }

[ "$(uname -s)" = "Darwin" ] || die "this builds the macOS app and has to run on a Mac (this is $(uname -s))"
for tool in go lipo codesign hdiutil plutil otool tar shasum; do
  command -v "$tool" >/dev/null 2>&1 || die "$tool is not on PATH"
done

conf="$desktop/src-tauri/tauri.conf.json"
version="$(sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' "$conf" | head -1)"
[ -n "$version" ] || die "could not read the version from $conf"
case "$version" in *[!0-9A-Za-z.+-]*) die "the version $version has characters a bundle version cannot" ;; esac
copyright="$(sed -n 's/^ *"copyright": *"\([^"]*\)".*/\1/p' "$conf" | head -1)"
product="Scriobh"
identifier="app.scriobh"
main_bin="scriobh-desktop"
server_bin="scriobh-desktop-server"

name_version="$version"
if [ -n "${VERSION:-}" ]; then
  case "$VERSION" in *[!A-Za-z0-9._+-]*) die "VERSION may hold only letters, digits and . _ + -: $VERSION" ;; esac
  case "$VERSION" in v[0-9]*) name_version="${VERSION#v}" ;; *) name_version="$VERSION" ;; esac
  [ "$name_version" = "$version" ] || say "WARNING: the release is $VERSION but the app inside says $version (desktop/src-tauri/tauri.conf.json). The files are named for the release."
fi
server_version="${VERSION:-$(git -C "$root" describe --tags --always --dirty --match 'v[0-9]*' 2>/dev/null || echo dev)}"

case "${1:-$(uname -m)}" in
  arm64|aarch64|aarch64-apple-darwin)         req=arm64;     label=aarch64;   goarchs="arm64" ;;
  x86_64|x64|intel|amd64|x86_64-apple-darwin) req=x86_64;    label=x86_64;    goarchs="amd64" ;;
  universal|universal-apple-darwin)           req=universal; label=universal; goarchs="arm64 amd64" ;;
  *) die "unknown architecture '$1' (use arm64, x86_64 or universal)" ;;
esac
want_archs="$(for a in $goarchs; do [ "$a" = amd64 ] && echo x86_64 || echo arm64; done | sort | tr '\n' ' ')"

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

# The deployment target of every cgo object: without it the Objective-C objects say the SDK's macOS, not 13.0.
export MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"
export GOMAXPROCS="${GOMAXPROCS:-2}"
started=$(date +%s)

[ -d "$shell/.wails/v3" ] || "$shell/wails/fork.sh"
mod="$(cd "$shell" && go list -m)"
ldflags="-s -w -X $mod/update.version=$version -X $mod/update.bundle=app"
if [ -n "$endpoint" ]; then
  ldflags="$ldflags -X $mod/update.endpoint=$endpoint -X $mod/update.publicKey=$pubkey"
  say "the shell is stamped with the update source $endpoint"
else
  say "no update source: this build never checks for updates"
fi
tags="production${APP_TAGS:+ $APP_TAGS}"

out="$build/$label"
rm -rf "$out"
mkdir -p "$out/bin"
for a in $goarchs; do
  say "the server for darwin/$a ($server_version)"
  (cd "$root" && CGO_ENABLED=0 GOOS=darwin GOARCH="$a" go build -trimpath -tags prod -ldflags "-s -w -X main.version=$server_version" -o "$out/bin/$server_bin-$a" ./cmd/scriobh)
  say "the shell for darwin/$a (tags: $tags)"
  (cd "$shell" && CGO_ENABLED=1 GOOS=darwin GOARCH="$a" go build -trimpath -tags "$tags" -ldflags "$ldflags" -o "$out/bin/$main_bin-$a" ./cmd/scriobh-desktop)
done

app="$out/$product.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
for b in "$main_bin" "$server_bin"; do
  set -- $goarchs
  if [ $# -gt 1 ]; then
    lipo -create -output "$app/Contents/MacOS/$b" $(for a in $goarchs; do echo "$out/bin/$b-$a"; done)
  else
    cp "$out/bin/$b-$1" "$app/Contents/MacOS/$b"
  fi
  chmod 755 "$app/Contents/MacOS/$b"
done
cp "$desktop/src-tauri/icons/icon.icns" "$app/Contents/Resources/icon.icns"
esc() { printf '%s' "$1" | sed -e 's/[&/\]/\\&/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g'; }
sed -e "s/@VERSION@/$(esc "$version")/g" -e "s/@COPYRIGHT@/$(esc "$copyright")/g" "$shell/build/darwin/Info.plist" | sed '/^<!--/,/^-->/d' >"$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist" >/dev/null || die "the Info.plist made is not valid"
printf 'APPL????' >"$app/Contents/PkgInfo"

# Ad hoc: the server inside first, then the bundle (which signs the shell and seals the resources).
codesign --force --sign - --timestamp=none "$app/Contents/MacOS/$server_bin"
codesign --force --sign - --timestamp=none "$app"

mkdir -p "$dist"
tarball="$dist/${product}_${name_version}_${label}.app.tar.gz"
# One top-level folder (Scriobh.app), no ./ and no AppleDouble files: the layout the Tauri updater extracts.
rm -f "$tarball"
COPYFILE_DISABLE=1 tar -C "$out" -czf "$tarball" "$product.app"
dmg="$dist/${product}_${name_version}_${label}.dmg"
if [ "${SKIP_DMG:-}" != 1 ]; then
  stage="$out/dmg"
  mkdir -p "$stage"
  cp -R "$app" "$stage/"
  ln -s /Applications "$stage/Applications"
  rm -f "$dmg"
  hdiutil create -quiet -volname "$product" -srcfolder "$stage" -fs HFS+ -format UDZO -ov "$dmg"
  rm -rf "$stage"
fi

# The deployment target a Mach-O file names, for each architecture in it.
minos() { otool -l "$1" | awk '/LC_BUILD_VERSION/{b=1} b && /minos/{print $2; b=0}' | sort -u | tr '\n' ' ' | sed 's/ $//'; }

verify() {
  local plist="$app/Contents/Info.plist" got f
  say "checking $app"
  [ "$(plutil -extract CFBundleIdentifier raw "$plist")" = "$identifier" ] || die "CFBundleIdentifier is not $identifier"
  [ "$(plutil -extract CFBundleShortVersionString raw "$plist")" = "$version" ] || die "CFBundleShortVersionString is not $version"
  [ "$(plutil -extract CFBundleExecutable raw "$plist")" = "$main_bin" ] || die "CFBundleExecutable is not $main_bin"
  [ "$(plutil -extract LSMinimumSystemVersion raw "$plist")" = "13.0" ] || die "LSMinimumSystemVersion is not 13.0"
  [ "$(plutil -extract CFBundleURLTypes.0.CFBundleURLSchemes.0 raw "$plist")" = "scriobh" ] || die "the scriobh scheme is not declared"
  for k in NSCameraUsageDescription NSMicrophoneUsageDescription; do
    ! plutil -extract "$k" raw "$plist" >/dev/null 2>&1 || die "Info.plist has $k"
  done
  for f in "$app/Contents/MacOS/$main_bin" "$app/Contents/MacOS/$server_bin"; do
    [ -x "$f" ] || die "$f is missing or not executable"
    got="$(lipo -archs "$f" | tr ' ' '\n' | sort | tr '\n' ' ')"
    [ "$got" = "$want_archs" ] || die "$f has architectures [$got], expected [$want_archs]"
    got="$(minos "$f")"
    [ "$got" = "13.0" ] || die "$f says minos [$got], expected 13.0"
  done
  # The build's own values, read back from the shell: the version and the bundle kind, and an update source only when
  # one was given.
  strings -a "$app/Contents/MacOS/$main_bin" | has -F "$version" || die "the shell does not carry its version"
  if [ -z "$endpoint" ] && strings -a "$app/Contents/MacOS/$main_bin" | has 'releases/latest/download/latest.json'; then
    die "the shell names an update address although none was given"
  fi
  if strings -a "$app/Contents/MacOS/$main_bin" | has -E -- '--(sidecar|auto-dialogs|update-now|press-restart)' && case " ${APP_TAGS:-} " in *" dev "*) false ;; *) true ;; esac; then
    die "a release shell holds a development switch"
  fi
  codesign --verify --deep --strict "$app" || die "the signature of $app does not verify"
  say "  identifier $identifier, version $version, architectures: $want_archs, minos 13.0 (shell and server), signature verifies"
  say "checking $tarball"
  local list
  list="$(tar -tzf "$tarball")"
  [ "$(printf '%s\n' "$list" | cut -d/ -f1 | sort -u)" = "$product.app" ] || die "the archive has more than one top-level entry"
  ! printf '%s\n' "$list" | has '^\./' || die "the archive's paths start with ./"
  ! printf '%s\n' "$list" | has '/\._\|^\._' || die "the archive holds AppleDouble files"
  printf '%s\n' "$list" | has -x "$product.app/Contents/MacOS/$main_bin" || die "the archive does not hold the shell"
  printf '%s\n' "$list" | has -x "$product.app/Contents/MacOS/$server_bin" || die "the archive does not hold the server"
  say "  one top-level folder, no ./, no AppleDouble files"
  if [ "${SKIP_DMG:-}" != 1 ]; then
    say "checking $dmg"
    local mnt
    mnt="$(mktemp -d)"
    hdiutil attach -nobrowse -readonly -noautoopen -mountpoint "$mnt" "$dmg" >/dev/null || { rmdir "$mnt"; die "the .dmg does not mount"; }
    if [ ! -d "$mnt/$product.app" ]; then hdiutil detach -quiet "$mnt" || true; die "the .dmg holds no $product.app"; fi
    codesign --verify --deep --strict "$mnt/$product.app" || { hdiutil detach -quiet "$mnt" || true; die "the app inside the .dmg does not verify"; }
    hdiutil detach -quiet "$mnt" || hdiutil detach -force -quiet "$mnt" || true
    rmdir "$mnt" 2>/dev/null || true
    say "  the .dmg mounts and holds a signed $product.app"
  fi
}
[ "${SKIP_VERIFY:-}" = "1" ] || verify

say "done in $(( $(date +%s) - started )) s:"
say "  $app ($(du -sh "$app" | cut -f1))"
for f in "$tarball" "$dmg"; do
  [ -f "$f" ] && say "  $f ($(du -h "$f" | cut -f1), sha256 $(shasum -a 256 "$f" | cut -d' ' -f1))"
done
exit 0
