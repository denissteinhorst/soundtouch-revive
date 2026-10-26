#!/bin/bash
# Bereitet einen USB-Stick für die remote_services-Methode vor:
# MBR, FAT32-Partition (4 GB) mit Boot-Flag, leere Datei remote_services, keine macOS-Metadaten.
# Aufruf: sudo bash scripts/prepare-usb-stick.sh diskN [--nur-bereinigen]
#   --nur-bereinigen: nicht neu partitionieren, nur Inhalt/Boot-Flag herstellen und prüfen
# Benötigt mtools (brew install mtools): macOS sperrt .Spotlight-V100 auf gemounteten
# Volumes, deshalb wird der Inhalt ungemountet direkt auf der Partition bearbeitet.
set -euo pipefail

DISK="${1:-}"
MODE="${2:-}"
[[ "$DISK" =~ ^disk[0-9]+$ ]] || { echo "FEHLER: Aufruf: sudo bash $0 diskN"; exit 1; }
[[ $EUID -eq 0 ]] || { echo "FEHLER: bitte mit sudo ausführen"; exit 1; }
MTOOLS=/opt/homebrew/bin
[[ -x "$MTOOLS/mdir" ]] || { echo "FEHLER: mtools fehlt (brew install mtools)"; exit 1; }
export MTOOLS_SKIP_CHECK=1 MTOOLS_NO_VFAT=0

INFO=$(diskutil info -plist "/dev/$DISK")
get() { plutil -extract "$1" raw -o - - <<<"$INFO" 2>/dev/null || echo ""; }
INTERNAL=$(get Internal)
SIZE=$(get TotalSize)
WHOLE=$(get WholeDisk)
MEDIA=$(get MediaName)

[[ "$WHOLE" == "true" ]] || { echo "FEHLER: $DISK ist keine ganze Disk"; exit 1; }
[[ "$INTERNAL" == "false" ]] || { echo "FEHLER: $DISK ist eine interne Disk – Abbruch"; exit 1; }
diskutil list external physical | grep -q "^/dev/$DISK " || { echo "FEHLER: $DISK ist keine externe physische Disk"; exit 1; }
(( SIZE > 0 && SIZE <= 256000000000 )) || { echo "FEHLER: unerwartete Größe ($SIZE Byte)"; exit 1; }

echo "Ziel: /dev/$DISK – $MEDIA – $((SIZE / 1000000)) MB"
echo "ALLE DATEN AUF DIESEM STICK GEHEN VERLOREN."
read -r -p "Zum Fortfahren JA eingeben: " ANTWORT
[[ "$ANTWORT" == "JA" ]] || { echo "Abgebrochen."; exit 1; }

if [[ "$MODE" != "--nur-bereinigen" ]]; then
  diskutil partitionDisk "/dev/$DISK" 2 MBR FAT32 BOSE 4G "Free Space" EMPTY R
fi
diskutil unmountDisk "/dev/$DISK"

# Boot-Flag (aktiv) auf Partition 1 setzen – diskutil kann das nicht
printf 'f 1\nw\nq\n' | fdisk -e "/dev/$DISK" >/dev/null 2>&1 || true
diskutil unmountDisk "/dev/$DISK" >/dev/null
fdisk "/dev/$DISK" | grep -qE '^ ?\*1:' || { echo "FEHLER: Boot-Flag nicht gesetzt"; fdisk "/dev/$DISK"; exit 1; }

PART="/dev/${DISK}s1"
# Alles außer remote_services entfernen (ungemountet, per mtools)
"$MTOOLS/mdir" -a -b -i "$PART" ::/ 2>/dev/null | sed 's|^::/||' | while read -r NAME; do
  [[ -z "$NAME" || "$NAME" == "remote_services" ]] && continue
  echo "entferne: $NAME"
  "$MTOOLS/mdeltree" -i "$PART" "::/$NAME" 2>/dev/null || "$MTOOLS/mdel" -i "$PART" "::/$NAME"
done
# leere Datei remote_services sicherstellen
LEER=$(mktemp); : > "$LEER"
"$MTOOLS/mcopy" -o -i "$PART" "$LEER" ::/remote_services
rm -f "$LEER"
sync

echo "--- Inhalt der Partition ---"
LISTE=$("$MTOOLS/mdir" -a -b -i "$PART" ::/ | sed 's|^::/||')
echo "$LISTE"
"$MTOOLS/mdir" -a -i "$PART" ::/
[[ "$LISTE" == "remote_services" ]] || { echo "FEHLER: unerwarteter Inhalt auf dem Stick"; exit 1; }
diskutil eject "/dev/$DISK"
echo "OK: remote_services angelegt, Boot-Flag gesetzt, Stick ausgeworfen."
