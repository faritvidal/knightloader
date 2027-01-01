#!/usr/bin/env bash
# Builds knightloader-bin for the Arch User Repository out of aur/.
#
#   aur-package.sh <version> <dist folder> <output>.tar.gz
#
# The dist folder holds the Linux zips under their names without a version. The
# output unpacks to the folder makepkg -si installs from, which is also what the
# AUR takes: PKGBUILD, .SRCINFO and the files beside them.
set -euo pipefail

version="${1#v}"
dist="$2"
out="$3"
root="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
pkg="$work/knightloader-bin"

mkdir "$pkg"
cp "$root"/aur/* "$pkg/"

sums() {
  local out='' file
  for file in "$@"; do
    out+=" '$(sha256sum "$file" | cut -d' ' -f1)'"
  done
  echo "(${out# })"
}

sed -i \
  -e "s/^pkgver=.*/pkgver=$version/" \
  -e "s/^sha256sums=.*/sha256sums=$(sums "$root/aur/knightloader.sh" "$root/aur/knightloader.desktop" "$root/desktop/installer/icon.png" "$root/LICENSE")/" \
  -e "s/^sha256sums_x86_64=.*/sha256sums_x86_64=$(sums "$dist/knightloader-linux-amd64.zip")/" \
  -e "s/^sha256sums_aarch64=.*/sha256sums_aarch64=$(sums "$dist/knightloader-linux-arm64.zip")/" \
  -e '/^# \.github/,/^# attaches/d' \
  "$pkg/PKGBUILD"

# .SRCINFO is what makepkg --printsrcinfo prints, which Ubuntu does not have.
(
  # shellcheck disable=SC1091
  source "$pkg/PKGBUILD"
  field() {
    local name="$1" value
    shift
    for value in "$@"; do
      printf '\t%s = %s\n' "$name" "$value"
    done
  }
  # shellcheck disable=SC2154
  {
    echo "pkgbase = $pkgname"
    field pkgdesc "$pkgdesc"
    field pkgver "$pkgver"
    field pkgrel "$pkgrel"
    field url "$url"
    for list in arch license depends optdepends provides conflicts options source sha256sums \
      source_x86_64 sha256sums_x86_64 source_aarch64 sha256sums_aarch64; do
      declare -n values="$list"
      field "$list" "${values[@]}"
    done
    printf '\npkgname = %s\n' "$pkgname"
  } > "$pkg/.SRCINFO"
)

tar -C "$work" --owner=0 --group=0 --sort=name -czf "$out" knightloader-bin
