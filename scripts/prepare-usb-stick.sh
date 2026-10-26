#!/bin/bash
# Bereitet einen USB-Stick für die remote_services-Methode vor:
# MBR, FAT32-Partition (4 GB) mit Boot-Flag, leere Datei remote_services, keine macOS-Metadaten.
# Aufruf: sudo bash scripts/prepare-usb-stick.sh diskN
set -euo pipefail

DISK="${1:-}"
[[ "$DISK" =~ ^disk[0-9]+$ ]] || { echo "FEHLER: Aufruf: sudo bash $0 diskN"; exit 1; }
[[ $EUID -eq 0 ]] || { echo "FEHLER: bitte mit sudo ausführen"; exit 1; }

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

diskutil partitionDisk "/dev/$DISK" 2 MBR FAT32 BOSE 4G "Free Space" EMPTY R
diskutil unmountDisk "/dev/$DISK"

# Boot-Flag (aktiv) auf Partition 1 setzen – diskutil kann das nicht
printf 'f 1\nw\nq\n' | fdisk -e "/dev/$DISK" >/dev/null 2>&1 || true
fdisk "/dev/$DISK" | grep -qE '^ ?\*1:' || { echo "FEHLER: Boot-Flag nicht gesetzt"; fdisk "/dev/$DISK"; exit 1; }

diskutil mount "/dev/${DISK}s1"
VOL=/Volumes/BOSE
[[ -d "$VOL" ]] || { echo "FEHLER: $VOL nicht gemountet"; exit 1; }
mdutil -i off "$VOL" >/dev/null 2>&1 || true
touch "$VOL/remote_services"
rm -rf "$VOL/.fseventsd" "$VOL/.Spotlight-V100" "$VOL/.Trashes" "$VOL/.TemporaryItems"
dot_clean -m "$VOL" 2>/dev/null || true
find "$VOL" -mindepth 1 -name '._*' -delete
sync

echo "--- Inhalt von $VOL ---"
ls -la "$VOL"
UNERWARTET=$(find "$VOL" -mindepth 1 ! -name remote_services | wc -l | tr -d ' ')
[[ -f "$VOL/remote_services" && ! -s "$VOL/remote_services" ]] || { echo "FEHLER: remote_services fehlt oder ist nicht leer"; exit 1; }
diskutil eject "/dev/$DISK"
[[ "$UNERWARTET" == "0" ]] || echo "WARNUNG: $UNERWARTET weitere Einträge auf dem Stick (siehe oben)"
echo "OK: remote_services angelegt, Boot-Flag gesetzt, Stick ausgeworfen."
