#!/usr/bin/env bash
# lx: the download table at the top of a release page (lx-release.yml).
# usage: lx_download_table.sh VERSION TAG OWNER/REPO DIST_DIR
#
# Fails when a file of DIST_DIR is not in the table or the table names a file that
# is not there, so a new build cannot be forgotten and no link can be dead.
set -euo pipefail

VERSION="$1"
BASE="https://github.com/$3/releases/download/$2"
DIST="$4"
SEEN="$(mktemp)"
trap 'rm -f "$SEEN"' EXIT

# file NAME LABEL — one link; NAME is checked against DIST_DIR.
file() {
  if [ ! -f "$DIST/$1" ]; then
    echo "download table: no file $1" >&2
    return 1
  fi
  echo "$1" >> "$SEEN"
  printf '[%s](%s/%s)' "$2" "$BASE" "$1"
}

# row TITLE, then pairs NAME LABEL.
row() {
  local line="| **$1** | " separator="" link
  shift
  while [ $# -gt 0 ]; do
    link="$(file "$1" "$2")"
    line="$line$separator$link"
    separator=" · "
    shift 2
  done
  echo "$line |"
}

B="sing-box-$VERSION"
echo "| System / Система | Download / Скачать |"
echo "|---|---|"
row "Windows" \
  "$B-windows-amd64.zip" "x64" \
  "$B-windows-arm64.zip" "ARM64" \
  "$B-windows-386-legacy-windows-7.zip" "Windows 7 (32-bit)"
row "macOS" \
  "$B-darwin-arm64.tar.gz" "Apple Silicon" \
  "$B-darwin-amd64.tar.gz" "Intel" \
  "$B-darwin-amd64-legacy-macos-10.13.tar.gz" "Intel, macOS 10.13–12"
row "Linux, routers / роутеры" \
  "$B-linux-amd64.tar.gz" "x64" \
  "$B-linux-386.tar.gz" "x86" \
  "$B-linux-arm64.tar.gz" "ARM64" \
  "$B-linux-armv7.tar.gz" "ARMv7" \
  "$B-linux-mipsle-softfloat.tar.gz" "MIPS LE" \
  "$B-linux-mips-softfloat.tar.gz" "MIPS BE" \
  "$B-linux-riscv64.tar.gz" "RISC-V"
row "Small flash / мало места (UPX)" \
  "$B-linux-arm64.upx.tar.gz" "ARM64" \
  "$B-linux-mipsle-softfloat.upx.tar.gz" "MIPS LE"
row "Android, for developers / для разработчиков" \
  "libbox-$VERSION.aar" "AAR" \
  "libbox-legacy-$VERSION.aar" "AAR, SDK 21+"
row "Checksums / контрольные суммы" \
  "SHA256SUMS" "SHA256SUMS"

MISSING="$(cd "$DIST" && find . -maxdepth 1 -type f | sed 's|^\./||' | grep -vxFf "$SEEN" || true)"
if [ -n "$MISSING" ]; then
  echo "download table: not in the table: $MISSING" >&2
  exit 1
fi
