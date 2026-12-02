#!/bin/bash
# Sestaví dist/e2studio.exe (Windows 10/11, Go 1.22+) a dist/e2studio-win7.exe (Windows 7/8, Go 1.20 – poslední s podporou W7).
# Verze pro W7 se aktualizuje z version_win7.json, aby uživatelé W7 nedostali verzi, která jim nepoběží.
set -euo pipefail
cd "$(dirname "$0")"
GO_NOVE=${GO_NOVE:-/mnt/data/odkladiste/go/bin/go}
GO_W7=${GO_W7:-/mnt/data/odkladiste/go1.20/bin/go}
export GOTOOLCHAIN=local
# klíč podpisu piconů z ladan.cz (mimo repozitář, viz picony/podpis.go); bez něj program nabídne jen picony z GitHubu
read -r KID KSK < <(python3 skryj_klic.py) || true
KLIC=""
if [ -n "${KID:-}" ]; then KLIC="-X satelit-nastroj/picony.klicID=$KID -X satelit-nastroj/picony.klicSkryty=$KSK"; else echo "!! chybí ~/.config/e2studio/picony_klice – sestavení bez velikostí z ladan.cz"; fi
GOOS=windows GOARCH=amd64 GOCACHE=/mnt/data/odkladiste/go/cache "$GO_NOVE" build -trimpath -ldflags="-s -w $KLIC" -o dist/e2studio.exe .
sed 's/^go 1\.[0-9]*$/go 1.20/' go.mod > go_win7.mod && cp go.sum go_win7.sum
GOOS=windows GOARCH=amd64 GOCACHE=/mnt/data/odkladiste/go/cache120 GOFLAGS=-modfile=go_win7.mod "$GO_W7" build -trimpath \
  -ldflags="-s -w $KLIC -X satelit-nastroj/aktualizace.URL=https://github.com/ladan6969/satelit-nastroj/releases/latest/download/version_win7.json -X satelit-nastroj/aktualizace.Zaloha=https://ladan.cz/e2studio/version_win7.json" -o dist/e2studio-win7.exe .
rm -f go_win7.mod go_win7.sum
grep -aq bcryptprimitives dist/e2studio-win7.exe && { echo "!! e2studio-win7.exe používá bcryptprimitives (W7 ho nemá)"; exit 1; }
ls -la dist/e2studio.exe dist/e2studio-win7.exe
