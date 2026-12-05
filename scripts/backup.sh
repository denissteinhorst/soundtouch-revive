#!/bin/bash
# Vollständiges, nur lesendes Backup des SoundTouch:
# alle 13 MTD-Partitionen (nanddump, padbad), /mnt/nv, /etc, /opt/Bose/etc, U-Boot-Env, iptables, API-XMLs.
# Mit Wartungs-Stick: Zwischenablage auf dem Stick (/media/sda1), danach Übertragung und Prüfsummenvergleich.
# Ohne Stick (SoundTouch 10, Stick und USB-Kabel teilen sich eine Buchse; nur 122 MB RAM): alles direkt per
# SSH streamen, das Gerät berechnet die Prüfsummen getrennt, verglichen wird lokal.
# Aufruf: scripts/backup.sh   (ST10: STREV_HOST=soundtouch10 scripts/backup.sh)
set -euo pipefail
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
cd "$(dirname "$0")/.."

TS=$(date +%Y%m%d-%H%M)
REMOTE=/media/sda1/backup-$TS
LOCAL=backup/$TS
S() { ssh -F scripts/ssh_config "$STREV_HOST" "$@"; }

if ! S 'grep -q " /media/sda1 " /proc/mounts'; then
  echo "Backup $TS ohne Stick: direkt per SSH → $LOCAL"
  mkdir -p "$LOCAL"
  : > "$LOCAL/SHA256SUMS"
  for n in 0 1 2 3 4 5 6 7 8 9 10 11 12; do
    S "nanddump -q --bb=padbad /dev/mtd$n" > "$LOCAL/mtd$n.bin"
    echo "$(S "nanddump -q --bb=padbad /dev/mtd$n | sha256sum" | cut -d' ' -f1)  mtd$n.bin" >> "$LOCAL/SHA256SUMS"
  done
  # tar statt tar.gz: gzip würde die Prüfsumme vom Zeitpunkt abhängig machen, so ist sie reproduzierbar
  for t in mnt-nv:/mnt/nv:. etc:/:etc opt-bose-etc:/opt/Bose:etc; do
    IFS=: read -r name dir sub <<<"$t"
    S "tar -cf - -C $dir $sub" > "$LOCAL/$name.tar"
    echo "$(S "tar -cf - -C $dir $sub | sha256sum" | cut -d' ' -f1)  $name.tar" >> "$LOCAL/SHA256SUMS"
  done
  S 'fw_printenv 2>&1' > "$LOCAL/uboot-env.txt"
  S 'cat /proc/mtd /proc/cmdline /proc/mounts' > "$LOCAL/system.txt"
  S 'iptables-save 2>&1' > "$LOCAL/iptables.txt" || true
  for x in info presets sources networkInfo; do
    S "curl -s -m 10 http://127.0.0.1:8090/$x" > "$LOCAL/api-$x.xml" || true
  done
  (cd "$LOCAL" && shasum -a 256 -c SHA256SUMS)
  # restore-nv.sh erwartet mnt-nv.tar.gz (gleicher Inhalt wie das geprüfte mnt-nv.tar)
  gzip -n -c "$LOCAL/mnt-nv.tar" > "$LOCAL/mnt-nv.tar.gz"
  (cd "$LOCAL" && shasum -a 256 mnt-nv.tar.gz >> SHA256SUMS)
  grep -q "deviceID=" "$LOCAL/api-info.xml" || { echo "FEHLER: api-info.xml ohne deviceID"; exit 1; }
  echo "OK: Backup verifiziert in $LOCAL"
  exit 0
fi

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
scp -O -q -F scripts/ssh_config "$STREV_HOST:$REMOTE/*" "$LOCAL/"
(cd "$LOCAL" && shasum -a 256 -c SHA256SUMS)
echo "OK: Backup verifiziert in $LOCAL"
