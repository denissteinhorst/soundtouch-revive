#!/bin/bash
# Installiert bzw. aktualisiert soundtouch-revive auf dem SoundTouch (idempotent, auch nach Factory Reset).
# Voraussetzung: SSH-Zugang (Wartungs-Stick mit remote_services gesteckt), Backup unter backup/.
# Aufruf: scripts/install.sh
# Danach: Passwort (NNNN-NNNN) steht nach dem Neustart 30 s im Display (ST10: Lauter + Leiser im Standby, wird
# vorgelesen); es gilt für die Weboberfläche bis zum nächsten Start.
# SoundTouch 10: STREV_HOST=soundtouch10 scripts/install.sh (über das USB-Kabel)
set -euo pipefail
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
cd "$(dirname "$0")/.."
S() { ssh -F scripts/ssh_config "$STREV_HOST" "$@"; }
C() { scp -O -q -F scripts/ssh_config "$@"; }
HOST=$(ssh -G -F scripts/ssh_config "$STREV_HOST" | awk '$1=="hostname"{print $2}')

S true || { echo "FEHLER: kein SSH-Zugang (Wartungs-Stick gesteckt? ST10: USB-Kabel und STREV_HOST=soundtouch10)"; exit 1; }
# Hartes Gate: verifiziertes Backup genau dieses Geräts (Geräte-ID aus api-info.xml)
DEV=$(S 'curl -s -m 10 http://127.0.0.1:8090/info' | grep -o 'deviceID="[0-9A-F]*"' | head -1)
[[ -n "$DEV" ]] || { echo "FEHLER: Geräte-ID nicht lesbar"; exit 1; }
grep -l "$DEV" backup/2*/api-info.xml 2>/dev/null | while read -r f; do [[ -f "$(dirname "$f")/SHA256SUMS" ]] && echo ok; done | grep -q ok \
  || { echo "FEHLER: kein Backup für dieses Gerät ($DEV) unter backup/ – zuerst scripts/backup.sh"; exit 1; }
scripts/build.sh
# Modell bestimmen (ST10 = kein eth0; dort startet sshd nach einem Neustart erst ~30 s später)
S 'test -e /sys/class/net/eth0' && USBMODEL=0 || USBMODEL=1

echo "--- Originale sichern (einmalig)"
S 'sh -s' <<'REMOTE'
set -e
O=/mnt/nv/strev/etc/orig
mkdir -p $O /mnt/nv/strev/bin /mnt/nv/strev/data
for pair in hosts:/etc/hosts shadow:/etc/shadow ntpservers.txt:/etc/ntpservers.txt update_iptables:/etc/init.d/Firewalls/update_iptables; do
  f=${pair%%:*}; dst=${pair#*:}
  [ -f $O/$f ] && continue
  grep -q " $dst " /proc/mounts && { echo "FEHLER: $dst ist überlagert, Original fehlt"; exit 1; }
  cp -p $dst $O/$f && echo "gesichert: $dst"
done
chmod 600 $O/shadow
REMOTE

echo "--- update_iptables aus dem Original erzeugen"
mkdir -p build/device
C "$STREV_HOST":/mnt/nv/strev/etc/orig/update_iptables build/device/update_iptables.orig
python3 -I - build/device/update_iptables.orig build/device/update_iptables <<'PY'
import sys
src, dst = sys.argv[1:]
s = open(src).read()
needle = '\t$(block_remote_traffic "$@")\n'
assert s.count(needle) == 1, "Einfügestelle nicht eindeutig"
s = s.replace(needle, needle + '\t$([ -x /mnt/nv/strev/bin/strev-fw.sh ] && /mnt/nv/strev/bin/strev-fw.sh print)\n')
s = s.replace('#!/bin/sh\n', '#!/bin/sh\n# soundtouch-revive: Original + Egress-Regeln (Zeile nach block_remote_traffic). Bind-Mount aus /mnt/nv/strev/etc.\n', 1)
open(dst, 'w').write(s)
PY
bash -n build/device/update_iptables
xmllint --noout src/device/OverrideSdkPrivateCfg.xml
for f in src/device/*.sh src/device/rc.local; do sh -n "$f"; done

echo "--- Dienste anhalten"
S 'for p in $(pgrep -f "[s]trev-boot.sh"); do kill $p; done; killall strev 2>/dev/null; sleep 1; true'

echo "--- Dateien übertragen"
C build/strev "$STREV_HOST":/mnt/nv/strev/bin/strev.new
C src/device/strev-boot.sh src/device/strev-fw.sh "$STREV_HOST":/mnt/nv/strev/bin/
C src/device/hosts src/device/ntpservers.txt src/device/OverrideSdkPrivateCfg.xml build/device/update_iptables "$STREV_HOST":/mnt/nv/strev/etc/
C src/device/rc.local "$STREV_HOST":/mnt/nv/rc.local.new
if [[ $USBMODEL == 1 ]]; then
  # SoundTouch 10: LED-Helligkeit (ledfix). Als .new kopieren und umbenennen: Rhino hat die laufende
  # Bibliothek geladen, Überschreiben an Ort und Stelle brächte Rhino zum Absturz.
  S 'mkdir -p /mnt/nv/strev/lib'
  C src/device/ledfix/libledfix.so "$STREV_HOST":/mnt/nv/strev/lib/libledfix.so.new
  C src/device/rhino-ledfix.sh "$STREV_HOST":/mnt/nv/strev/bin/rhino-ledfix.sh.new
  S 'cd /mnt/nv/strev && chmod 644 lib/libledfix.so.new && chmod 755 bin/rhino-ledfix.sh.new && mv lib/libledfix.so.new lib/libledfix.so && mv bin/rhino-ledfix.sh.new bin/rhino-ledfix.sh'
fi
S 'set -e; cd /mnt/nv/strev
mv bin/strev.new bin/strev; mv /mnt/nv/rc.local.new /mnt/nv/rc.local
rm -f etc/shadow   # SSH ohne Passwort (nur mit Wartungs-Stick), /etc/shadow wird nicht mehr überlagert
chmod 755 bin/strev bin/strev-boot.sh bin/strev-fw.sh etc/update_iptables /mnt/nv/rc.local
chmod 644 etc/hosts etc/ntpservers.txt etc/OverrideSdkPrivateCfg.xml
chown 0:65534 /mnt/nv/strev/data; chmod 750 /mnt/nv/strev/data; [ -f /mnt/nv/strev/data/config.json ] && chmod 600 /mnt/nv/strev/data/config.json; true'

echo "--- Prüfsummen vergleichen"
L=$(shasum -a 256 build/strev src/device/strev-boot.sh src/device/strev-fw.sh src/device/hosts src/device/ntpservers.txt src/device/OverrideSdkPrivateCfg.xml build/device/update_iptables src/device/rc.local | awk '{print $1}')
R=$(S 'cd /mnt/nv/strev && sha256sum bin/strev bin/strev-boot.sh bin/strev-fw.sh etc/hosts etc/ntpservers.txt etc/OverrideSdkPrivateCfg.xml etc/update_iptables /mnt/nv/rc.local' | awk '{print $1}')
[[ "$L" == "$R" ]] || { echo "FEHLER: Prüfsummen weichen ab"; exit 1; }
if [[ $USBMODEL == 1 ]]; then
  L=$(shasum -a 256 src/device/ledfix/libledfix.so src/device/rhino-ledfix.sh | awk '{print $1}')
  R=$(S 'cd /mnt/nv/strev && sha256sum lib/libledfix.so bin/rhino-ledfix.sh' | awk '{print $1}')
  [[ "$L" == "$R" ]] || { echo "FEHLER: Prüfsummen ledfix weichen ab"; exit 1; }
fi
echo "Prüfsummen OK"

echo "--- Neustart"
# Das Sitzungspasswort (NNNN-NNNN) erzeugt strev core bei jedem Start neu und zeigt es 30 s im Display an.
S 'rm -f /mnt/nv/strev_aus; sync; reboot' || true
sleep 30
for i in $(seq 1 60); do
  curl -sk -m 3 -o /dev/null "https://$HOST/login" && break
  sleep 5
done
curl -sk -m 5 -o /dev/null -w "Weboberfläche: HTTP %{http_code}\n" "https://$HOST/login"
echo "Zertifikat (SHA-256): $(echo | openssl s_client -connect "$HOST:443" 2>/dev/null | openssl x509 -noout -fingerprint -sha256 2>/dev/null | cut -d= -f2)"
if [[ $USBMODEL == 0 ]]; then
  echo "Passwort: steht jetzt 30 s im Display des Lautsprechers (NNNN-NNNN)."
else
  echo "Passwort: im Standby Lauter + Leiser gleichzeitig drücken, das Gerät liest Adresse und Passwort vor."
fi
echo "OK: https://$HOST/"
