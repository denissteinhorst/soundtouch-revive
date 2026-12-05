#!/bin/bash
# Display-Helfer vom Mac aus (Wartungs-Stick muss stecken; Passwort per scripts/askpass.sh oder Eingabe).
#   scripts/display.sh text [-s Sek] [-size px] [-valign top|center|bottom] [-invert] "Zeile 1" ["Zeile 2" …]
#   scripts/display.sh layout [-s Sek] '{"elements":[{"kind":"text","text":"Titel"},{"kind":"rule"},{"kind":"space","height":8}]}'
#   scripts/display.sh effect [-s Sek] [-fps n] matrix   (Animation, max. 15 Bilder/s)
#   scripts/display.sh png [-s Sek] bild.png       (beliebige Größe, wird auf 128×100 Graustufen eingepasst)
#   scripts/display.sh snapshot [ziel.png]          (aktuellen Displayinhalt holen, Standard: display.png)
#   scripts/display.sh clear
set -euo pipefail
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
cd "$(dirname "$0")/.."
S() { ssh -F scripts/ssh_config "$STREV_HOST" "$@"; }
q() { printf '%q ' "$@"; }
case "${1:-}" in
  text) shift; S "/mnt/nv/strev/bin/strev display text $(q "$@")" ;;
  layout) shift; S "/mnt/nv/strev/bin/strev display layout $(q "$@")" ;;
  effect) shift; S "/mnt/nv/strev/bin/strev display effect $(q "$@")" ;;
  png)
    shift; args=(); while [[ $# -gt 1 ]]; do args+=("$1"); shift; done
    [[ -f "${1:-}" ]] || { echo "Bild fehlt"; exit 1; }
    scp -O -q -F scripts/ssh_config "$1" "$STREV_HOST":/tmp/strev-display.png
    S "/mnt/nv/strev/bin/strev display png $(q "${args[@]+"${args[@]}"}") /tmp/strev-display.png; rm -f /tmp/strev-display.png" ;;
  snapshot)
    out="${2:-display.png}"
    S '/mnt/nv/strev/bin/strev display snapshot /tmp/strev-snap.png && cat /tmp/strev-snap.png && rm -f /tmp/strev-snap.png' > "$out"
    echo "gespeichert: $out" ;;
  clear) S /mnt/nv/strev/bin/strev display clear ;;
  *) sed -n '2,9p' "$0"; exit 2 ;;
esac
