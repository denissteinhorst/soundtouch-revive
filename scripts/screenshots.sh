#!/bin/bash
# Erzeugt Screenshots der Weboberfläche mit erfundenen Daten (Demo, nur lokal, kein Gerät nötig).
# Ergebnis: docs/screenshots/*.png. Braucht Go und Google Chrome bzw. Chromium.
# Aufruf: scripts/screenshots.sh
set -euo pipefail
cd "$(dirname "$0")/.."
command -v go >/dev/null || PATH="$HOME/.local/go/bin:/usr/local/go/bin:$PATH"
CHROME=$(command -v google-chrome || command -v chromium || command -v chromium-browser || echo "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")
OUT=docs/screenshots
TMP=$(mktemp -d)
mkdir -p "$OUT" build
(cd src && go build -o ../build/strev-demo ./cmd/strev-demo)

pids=()
trap 'kill "${pids[@]}" 2>/dev/null; rm -rf "$TMP"' EXIT
build/strev-demo -listen 127.0.0.1:8098 -model st20 >"$TMP/st20.log" 2>&1 & pids+=($!)
build/strev-demo -listen 127.0.0.1:8097 -model st10 >"$TMP/st10.log" 2>&1 & pids+=($!)
sleep 1

# shot <Datei> <Port> <Pfad> <Breite>x<Höhe>
shot() {
  local prof="$TMP/profil-$1"
  "$CHROME" --headless=new --disable-gpu --hide-scrollbars --no-first-run --user-data-dir="$prof" \
    --window-size="${4/x/,}" --virtual-time-budget=4000 --screenshot="$OUT/$1.png" "http://127.0.0.1:$2$3" >/dev/null 2>&1
  echo "$OUT/$1.png"
}
shot anmelden             8098 /login      1280x900
shot anmelden-handy       8098 /login      412x860
shot einstellungen        8098 /demo-login 1280x1760
shot einstellungen-handy  8098 /demo-login 412x1700
shot st10-einstellungen   8097 /demo-login 1280x1760
