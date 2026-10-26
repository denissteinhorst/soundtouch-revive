#!/bin/bash
# Installiert bzw. aktualisiert soundtouch-revive auf dem SoundTouch (idempotent, auch nach Factory Reset).
# Voraussetzung: SSH-Zugang (Wartungs-Stick mit remote_services gesteckt), Backup unter backup/.
# Aufruf: scripts/install.sh [--keep-password]
set -euo pipefail
cd "$(dirname "$0")/.."
KEEP=0; [[ "${1:-}" == "--keep-password" ]] && KEEP=1
S() { ssh -F scripts/ssh_config soundtouch "$@"; }
C() { scp -O -q -F scripts/ssh_config "$@"; }
HOST=$(ssh -G -F scripts/ssh_config soundtouch | awk '$1=="hostname"{print $2}')

ls backup/2*/SHA256SUMS >/dev/null 2>&1 || { echo "FEHLER: kein Backup unter backup/ – zuerst scripts/backup.sh"; exit 1; }
S true || { echo "FEHLER: kein SSH-Zugang (Wartungs-Stick gesteckt?)"; exit 1; }
scripts/build.sh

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
C soundtouch:/mnt/nv/strev/etc/orig/update_iptables build/device/update_iptables.orig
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
C build/strev soundtouch:/mnt/nv/strev/bin/strev.new
C src/device/strev-boot.sh src/device/strev-fw.sh soundtouch:/mnt/nv/strev/bin/
C src/device/hosts src/device/ntpservers.txt src/device/OverrideSdkPrivateCfg.xml build/device/update_iptables soundtouch:/mnt/nv/strev/etc/
C src/device/rc.local soundtouch:/mnt/nv/rc.local.new
S 'set -e; cd /mnt/nv/strev
mv bin/strev.new bin/strev; mv /mnt/nv/rc.local.new /mnt/nv/rc.local
[ -f etc/shadow ] || cp -p etc/orig/shadow etc/shadow
chmod 755 bin/strev bin/strev-boot.sh bin/strev-fw.sh etc/update_iptables /mnt/nv/rc.local
chmod 644 etc/hosts etc/ntpservers.txt etc/OverrideSdkPrivateCfg.xml; chmod 600 etc/shadow
chown 0:65534 /mnt/nv/strev/data; chmod 750 /mnt/nv/strev/data; [ -f /mnt/nv/strev/data/config.json ] && chmod 600 /mnt/nv/strev/data/config.json; true'

echo "--- Prüfsummen vergleichen"
L=$(shasum -a 256 build/strev src/device/strev-boot.sh src/device/strev-fw.sh src/device/hosts src/device/ntpservers.txt src/device/OverrideSdkPrivateCfg.xml build/device/update_iptables src/device/rc.local | awk '{print $1}')
R=$(S 'cd /mnt/nv/strev && sha256sum bin/strev bin/strev-boot.sh bin/strev-fw.sh etc/hosts etc/ntpservers.txt etc/OverrideSdkPrivateCfg.xml etc/update_iptables /mnt/nv/rc.local' | awk '{print $1}')
[[ "$L" == "$R" ]] || { echo "FEHLER: Prüfsummen weichen ab"; exit 1; }
echo "Prüfsummen OK"

echo "--- Passwort und Neustart"
if [[ $KEEP == 0 ]] || ! S 'test -f /mnt/nv/strev/data/auth.json'; then
  echo ">>> Das folgende Passwort jetzt notieren – es wird nicht erneut angezeigt."
  # Passwort und Neustart in einer Sitzung: danach verlangt SSH das neue Passwort
  S '/mnt/nv/strev/bin/strev passwd && rm -f /mnt/nv/strev_aus && sync && reboot' || true
else
  S 'rm -f /mnt/nv/strev_aus; sync; reboot' || true
fi
sleep 30
for i in $(seq 1 60); do
  curl -sk -m 3 -o /dev/null "https://$HOST/login" && break
  sleep 5
done
curl -sk -m 5 -o /dev/null -w "Weboberfläche: HTTP %{http_code}\n" "https://$HOST/login"
echo "Zertifikat (SHA-256): $(S /mnt/nv/strev/bin/strev fingerprint 2>/dev/null || echo '?')"
echo "OK: https://$HOST/"
