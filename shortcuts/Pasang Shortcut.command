#!/bin/bash
# Tanda tangani shortcut lalu buka di app Shortcuts. Jalan di Mac saja.
set -euo pipefail
cd "$(dirname "$0")"
name="Catat ke Kantong"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# `shortcuts sign` menolak input yang tidak berakhiran .shortcut
plutil -convert binary1 -o "$tmp/$name.shortcut" catat-ke-kantong.plist
open -gja Shortcuts || true   # signing butuh app Shortcuts jalan
sleep 2
if ! shortcuts sign --mode anyone --input "$tmp/$name.shortcut" --output "$name.shortcut"; then
  echo
  echo "Gagal menandatangani. Cek: sudah login iCloud di Mac ini dan ada internet, lalu jalankan lagi."
  exit 1
fi
open "$name.shortcut"
echo "Beres. Klik Add Shortcut / Set Up Shortcut di jendela yang terbuka."
