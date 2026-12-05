#!/bin/bash
# Restore Stufe 3: vergleicht /mnt/nv auf dem Gerät mit mnt-nv.tar.gz aus einem Backup
# und spielt abweichende oder fehlende Originaldateien zurück.
# Aufruf: scripts/restore-nv.sh [--dry-run] [--remove-extra] [backup/<ts>]
#   --remove-extra  löscht zusätzlich Dateien, die im Backup nicht vorkommen (z. B. /mnt/nv/strev)
#   ohne Backup-Angabe wird das älteste Backup dieses Geräts verwendet (= Originalzustand, Geräte-ID aus api-info.xml)
# Presets.xml wird nicht als Datei zurückgespielt (BoseApp verwaltet sie) – dafür scripts/uninstall.sh nutzen.
set -euo pipefail
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
cd "$(dirname "$0")/.."

DRY=0; EXTRA=0
while [[ "${1:-}" == --* ]]; do
  case "$1" in --dry-run) DRY=1 ;; --remove-extra) EXTRA=1 ;; *) echo "Unbekannte Option $1"; exit 1 ;; esac
  shift
done
S() { ssh -F scripts/ssh_config "$STREV_HOST" "$@"; }
# Nie das Backup eines anderen Geräts zurückspielen (mehrere Lautsprecher im selben Repo)
DEV=$(S 'curl -s -m 10 http://127.0.0.1:8090/info' | grep -o 'deviceID="[0-9A-F]*"' | head -1)
[[ -n "$DEV" ]] || { echo "FEHLER: Geräte-ID nicht lesbar"; exit 1; }
if [[ -n "${1:-}" ]]; then
  BACKUP="${1%/}"
  grep -q "$DEV" "$BACKUP/api-info.xml" 2>/dev/null || { echo "FEHLER: $BACKUP gehört nicht zu diesem Gerät ($DEV)"; exit 1; }
else
  BACKUP=$(for d in $(ls -d backup/2*/ 2>/dev/null | sort); do grep -q "$DEV" "${d}api-info.xml" 2>/dev/null && { echo "${d%/}"; break; }; done)
  [[ -n "$BACKUP" ]] || { echo "FEHLER: kein Backup für dieses Gerät ($DEV) unter backup/"; exit 1; }
fi
echo "Backup: $BACKUP ($DEV)"
TAR="$BACKUP/mnt-nv.tar.gz"
[[ -f "$TAR" ]] || { echo "FEHLER: $TAR fehlt"; exit 1; }
(cd "$BACKUP" && grep ' mnt-nv.tar.gz$' SHA256SUMS | shasum -a 256 -c -) >/dev/null || { echo "FEHLER: Prüfsumme $TAR falsch"; exit 1; }

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
mkdir "$TMP/orig"
tar -xzf "$TAR" -C "$TMP/orig"
(cd "$TMP/orig" && find . -type f -exec shasum -a 256 {} + | awk '{print $2, $1}' | LC_ALL=C sort) > "$TMP/soll.txt"
S 'cd /mnt/nv && find . -type f -exec sha256sum {} + | awk "{print \$2, \$1}"' | LC_ALL=C sort > "$TMP/ist.txt"

LC_ALL=C join -a1 -a2 -e FEHLT -o 0,1.2,2.2 "$TMP/soll.txt" "$TMP/ist.txt" > "$TMP/vergleich.txt"
: > "$TMP/zurueck.txt"; : > "$TMP/extra.txt"
while read -r f soll ist; do
  [[ "$soll" == "$ist" ]] && continue
  if [[ "$soll" == FEHLT ]]; then echo "$f" >> "$TMP/extra.txt"; continue; fi
  [[ "$f" == ./BoseApp-Persistence/1/Presets.xml ]] && { echo "übersprungen (über API): $f"; continue; }
  echo "$f" >> "$TMP/zurueck.txt"
done < "$TMP/vergleich.txt"

echo "Backup: $BACKUP"
echo "--- abweichend/fehlend (werden zurückgespielt): $(wc -l < "$TMP/zurueck.txt")"; sed 's/^/  /' "$TMP/zurueck.txt"
echo "--- nur auf dem Gerät: $(wc -l < "$TMP/extra.txt") $([[ $EXTRA == 1 ]] && echo '(werden gelöscht)' || echo '(bleiben, --remove-extra zum Löschen)')"; sed 's/^/  /' "$TMP/extra.txt"

if [[ $DRY == 1 ]]; then echo "--- TROCKENLAUF: nichts verändert"; exit 0; fi
[[ -s "$TMP/zurueck.txt" || ( $EXTRA == 1 && -s "$TMP/extra.txt" ) ]] || { echo "Nichts zu tun."; exit 0; }

if [[ -s "$TMP/zurueck.txt" ]]; then
  tar -czf "$TMP/restore.tar.gz" -C "$TMP/orig" -T "$TMP/zurueck.txt"
  scp -O -q -F scripts/ssh_config "$TMP/restore.tar.gz" "$STREV_HOST":/tmp/strev-restore.tar.gz
  S 'tar -xzf /tmp/strev-restore.tar.gz -C /mnt/nv && rm /tmp/strev-restore.tar.gz'
fi
if [[ $EXTRA == 1 && -s "$TMP/extra.txt" ]]; then
  S 'cd /mnt/nv && xargs rm -f' < "$TMP/extra.txt"
fi
# reboot -f: ohne Shutdown-Skripte, damit BoseApp die zurückgespielten Dateien nicht überschreibt
S 'sync; reboot -f' || true
echo "OK: Dateien zurückgespielt, Gerät startet neu."
