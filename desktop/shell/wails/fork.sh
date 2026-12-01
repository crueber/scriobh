#!/usr/bin/env bash
# Writes the patched Wails the shell builds against: an exact copy of Wails v3.1.0 in desktop/shell/.wails/v3,
# with the patches in wails/patches applied in order. go.mod points at it with a relative replace.
#
# The copy comes from the Go module cache (go mod download fills it from the module proxy, checked against the checksum
# database), otherwise from a shallow clone of the tag. Either way its tree hash is checked against the pinned h1: hash
# of the v3.1.0 module, so a cache or a clone that is not exactly v3.1.0 is refused. Any patch that does not apply cleanly stops the script.
#
#   desktop/shell/wails/fork.sh
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
shell="$(cd "$here/.." && pwd)"
version="v3.1.0"
module="github.com/wailsapp/wails/v3"
# The tree hash of the v3.1.0 module (the h1: line go.sum would hold without the replace, also in the module proxy's
# checksum database).
tree="h1:ld0AXSicXiTTsIvmTq3qNn9FzCP8vIHRSJdkRLgaAo8="
out="$shell/.wails"

die() { echo "fork.sh: $*" >&2; exit 1; }

rm -rf "$out"
mkdir -p "$out"

src=""
# Asked outside any module, so the shell's own replace of Wails does not apply.
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
if dir="$(cd "$tmp" && GOFLAGS= go mod download -json "$module@$version" 2>/dev/null | sed -n 's/^[[:space:]]*"Dir": "\(.*\)",$/\1/p')" && [ -n "$dir" ] && [ -d "$dir" ]; then
  src="$dir"
  echo "fork.sh: Wails $version from the module cache"
  cp -R "$src" "$out/v3"
else
  echo "fork.sh: Wails $version is not in the module cache; cloning the tag"
  git clone --quiet --depth 1 --branch "$version" https://github.com/wailsapp/wails.git "$out/clone"
  mv "$out/clone/v3" "$out/v3"
  rm -rf "$out/clone"
fi
chmod -R u+w "$out/v3"

# The copy must be the module Go knows as v3.1.0: its tree hash is computed here and compared with the pinned one.
got="$(cd "$shell" && go run ./wails/dirhash "$out/v3" "$module@$version")"
[ "$got" = "$tree" ] || die "the copy of Wails is not $version (tree hash $got, want $tree)"

# A git repository in the copy, so each patch is applied, and can be read back, as one commit.
(
  cd "$out"
  git init --quiet
  # Files exactly as they are: Wails has a few with CRLF line ends, which a global autocrlf would rewrite.
  git config core.autocrlf false
  git config user.name fork
  git config user.email fork@localhost
  git add -A
  git commit --quiet -m "Wails $version, unchanged"
)

shopt -s nullglob
patches=("$here"/patches/*.patch)
[ "${#patches[@]}" -gt 0 ] || die "no patches in $here/patches"
for p in "${patches[@]}"; do
  name="$(basename "$p")"
  if ! (cd "$out" && git apply --check -p1 "$p" 2>"$tmp/apply.err"); then
    cat "$tmp/apply.err" >&2
    die "$name does not apply"
  fi
  (cd "$out" && git apply -p1 "$p" && git add -A && git commit --quiet -m "$name")
  echo "fork.sh: applied $name"
done
echo "fork.sh: patched Wails $version is in $out/v3"
