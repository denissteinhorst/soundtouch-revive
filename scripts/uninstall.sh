#!/bin/bash
# Restore Stufe 1: entfernt soundtouch-revive vollständig vom Gerät und stellt die Original-Presets wieder her.
# Aufruf: scripts/uninstall.sh [--dry-run] [backup/<ts>]
#   ohne Backup-Angabe wird das älteste Backup unter backup/ verwendet (= Originalzustand)
set -euo pipefail
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
cd "$(dirname "$0")/.."

DRY=0
[[ "${1:-}" == "--dry-run" ]] && { DRY=1; shift; }
BACKUP="${1:-$(ls -d backup/2*/ 2>/dev/null | sort | head -1)}"
BACKUP="${BACKUP%/}"
[[ -f "$BACKUP/api-presets.xml" ]] || { echo "FEHLER: $BACKUP/api-presets.xml fehlt"; exit 1; }
HOST=$(ssh -G -F scripts/ssh_config "$STREV_HOST" | awk '$1=="hostname"{print $2}')
S() { ssh -F scripts/ssh_config "$STREV_HOST" "$@"; }

echo "Gerät: $HOST, Original-Presets aus: $BACKUP/api-presets.xml"
[[ $DRY == 1 ]] && echo "--- TROCKENLAUF: es wird nichts verändert ---"

REMOTE_STEPS='
set -u
run() { if [ "$DRY" = 1 ]; then echo "[würde] $*"; else echo "[führe aus] $*"; "$@"; fi; }
pids=$(pgrep -f "[s]trev-boot.sh" 2>/dev/null; pidof strev 2>/dev/null)
[ -n "$pids" ] && run kill $pids
for f in /etc/hosts /etc/shadow /etc/ntpservers.txt /etc/init.d/Firewalls/update_iptables; do
  grep -q " $f " /proc/mounts && run umount "$f"
done
run /etc/init.d/Firewalls/update_iptables eth0 wlan0
if [ -e /mnt/nv/strev/data/clock-off ]; then  # Bose-Uhr wieder einschalten (strev hatte sie abgeschaltet)
  cfg=$(curl -s http://127.0.0.1:8090/clockDisplay | sed "s/userEnable=\"false\"/userEnable=\"true\"/")
  if [ "$DRY" = 1 ]; then echo "[würde] Bose-Uhr einschalten"; else curl -s -H "Content-Type: application/xml" --data-binary "$cfg" http://127.0.0.1:8090/clockDisplay >/dev/null; echo "[führe aus] Bose-Uhr eingeschaltet"; fi
fi
for f in /mnt/nv/rc.local /mnt/nv/OverrideSdkPrivateCfg.xml; do [ -e "$f" ] && run rm -f "$f"; done
[ -d /mnt/nv/strev ] && run rm -rf /mnt/nv/strev
true
'
S "DRY=$DRY" 'sh -s' <<<"$REMOTE_STEPS"

# Original-Presets einzeln per /storePreset zurückschreiben
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
python3 -I - "$BACKUP/api-presets.xml" "$TMP" <<'PY'
import sys, xml.etree.ElementTree as ET
root = ET.parse(sys.argv[1]).getroot()
for p in root.findall("preset"):
    with open(f"{sys.argv[2]}/preset-{p.get('id')}.xml", "wb") as f:
        f.write(ET.tostring(p, encoding="utf-8"))
PY
for f in "$TMP"/preset-*.xml; do
  if [[ $DRY == 1 ]]; then
    echo "[würde] POST http://$HOST:8090/storePreset $(basename "$f")"
  else
    curl -sf -m 10 -H 'Content-Type: application/xml' --data-binary @"$f" "http://$HOST:8090/storePreset" >/dev/null \
      && echo "Preset $(basename "$f" .xml) wiederhergestellt" || echo "WARNUNG: $(basename "$f") fehlgeschlagen"
  fi
done

if [[ $DRY == 1 ]]; then
  echo "[würde] reboot"
else
  S reboot || true
  echo "OK: deinstalliert, Gerät startet neu."
fi
