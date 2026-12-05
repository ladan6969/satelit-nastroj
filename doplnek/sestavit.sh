#!/bin/bash
# PRIJIMAC_V1: E2 Studio pro přijímač – Go program pro arm (armv7), arm64 a mipsle (softfloat) + ipk doplňku a installer.sh
# do dist/prijimac/web (nahrání na web zvlášť, jen na pokyn). Klíč piconů jako u exe (sestavit.sh).
set -euo pipefail
cd "$(dirname "$0")/.."
GO=${GO_NOVE:-/mnt/data/odkladiste/go/bin/go}
export GOTOOLCHAIN=local GOCACHE=/mnt/data/odkladiste/go/cache CGO_ENABLED=0
read -r KID KSK < <(python3 skryj_klic.py) || true
KLIC=""
if [ -n "${KID:-}" ]; then KLIC="-X satelit-nastroj/picony.klicID=$KID -X satelit-nastroj/picony.klicSkryty=$KSK"; else echo "!! chybí ~/.config/e2studio/picony_klice"; fi
mkdir -p dist/prijimac
for a in arm arm64 mipsle; do
  GOOS=linux GOARCH=$a GOARM=7 GOMIPS=softfloat "$GO" build -trimpath -ldflags="-s -w $KLIC" -o dist/prijimac/e2studio-$a .
done
rm -rf dist/prijimac/web
python3 doplnek/build_ipk.py dist/prijimac dist/prijimac/web "${URL_WEBU:-https://ladan.cz/e2studio/prijimac}"
