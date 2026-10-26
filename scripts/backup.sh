#!/bin/bash
# Vollständiges, nur lesendes Backup des SoundTouch:
# alle 13 MTD-Partitionen (nanddump, padbad), /mnt/nv, /etc, /opt/Bose/etc, U-Boot-Env, iptables, API-XMLs.
# Zwischenablage auf dem USB-Stick am Gerät (/media/sda1), danach Übertragung auf den Mac und Prüfsummenvergleich.
# Aufruf: scripts/backup.sh
set -euo pipefail
cd "$(dirname "$0")/.."

TS=$(date +%Y%m%d-%H%M)
REMOTE=/media/sda1/backup-$TS
LOCAL=backup/$TS
S() { ssh -F scripts/ssh_config soundtouch "$@"; }

echo "Backup $TS → $REMOTE (Gerät) → $LOCAL (Mac)"
S "D=$REMOTE" 'sh -s' <<'REMOTE_SCRIPT'
set -e
grep -q " /media/sda1 " /proc/mounts || { echo "FEHLER: USB-Stick nicht gemountet"; exit 1; }
mkdir -p "$D"
for n in 0 1 2 3 4 5 6 7 8 9 10 11 12; do
  nanddump -q --bb=padbad -f "$D/mtd$n.bin" "/dev/mtd$n" || { echo "FEHLER: nanddump mtd$n"; exit 1; }
done
fw_printenv > "$D/uboot-env.txt" 2>&1
cat /proc/mtd /proc/cmdline /proc/mounts > "$D/system.txt"
tar -czf "$D/mnt-nv.tar.gz" -C /mnt/nv .
tar -czf "$D/etc.tar.gz" -C / etc
tar -czf "$D/opt-bose-etc.tar.gz" -C /opt/Bose etc
iptables-save > "$D/iptables.txt" 2>&1 || true
for x in info presets sources networkInfo; do
  curl -s -m 10 "http://127.0.0.1:8090/$x" > "$D/api-$x.xml" || true
done
cd "$D" && sha256sum * > SHA256SUMS
sync
echo "Gerät: $(ls | wc -l) Dateien, $(du -sh . | cut -f1)"
REMOTE_SCRIPT

mkdir -p "$LOCAL"
scp -O -q -F scripts/ssh_config "soundtouch:$REMOTE/*" "$LOCAL/"
(cd "$LOCAL" && shasum -a 256 -c SHA256SUMS)
echo "OK: Backup verifiziert in $LOCAL"
