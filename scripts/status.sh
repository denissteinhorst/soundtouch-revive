#!/bin/bash
# Zeigt den Zustand von soundtouch-revive auf dem Gerät.
set -euo pipefail
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
cd "$(dirname "$0")/.."
ssh -F scripts/ssh_config "$STREV_HOST" 'sh -s' <<'REMOTE'
echo "== Version: $(/mnt/nv/strev/bin/strev version 2>/dev/null)   Uptime: $(cut -d" " -f1 /proc/uptime) s"
[ -e /mnt/nv/strev_aus ] && echo "!! NOTSCHALTER AKTIV (/mnt/nv/strev_aus)"
echo "== Prozesse"
for p in $(pidof strev); do echo "  $(tr "\0" " " < /proc/$p/cmdline)  uid=$(awk "/^Uid/{print \$2}" /proc/$p/status)  RSS=$(awk "/VmRSS/{print \$2 \$3}" /proc/$p/status)"; done
echo "  sshd: $(pidof sshd >/dev/null && echo läuft || echo aus)   telnetd: $(pidof telnetd >/dev/null && echo läuft || echo aus)"
echo "== Bind-Mounts"; grep -E " /etc/(hosts|ntpservers.txt|init.d/Firewalls/update_iptables) " /proc/mounts | awk "{print \"  \" \$2}"
echo "== Override"; cmp -s /mnt/nv/strev/etc/OverrideSdkPrivateCfg.xml /mnt/nv/OverrideSdkPrivateCfg.xml && echo "  aktuell" || echo "  FEHLT/ABWEICHEND"
[ -e /sys/class/net/eth0 ] || { echo "== SoundTouch 10: SSH/Telnet nur über USB (usb0)"; iptables -S INPUT | grep -E "dport (22|23) " | sed "s/^/  /"; }
echo "== Firewall OUTPUT"; iptables -S OUTPUT | sed "s/^/  /"; echo "  STREV_OUT:"; iptables -S STREV_OUT | sed "s/^/    /"
echo "== Lauschende Ports"; netstat -tln | awk "NR>2{print \"  \" \$4}" | sort -u | tr "\n" " "; echo
echo "== Presets"; curl -s http://127.0.0.1:8090/presets | grep -oE "<preset id=\"[0-9]\"|<itemName>[^<]*" | sed "s/<preset id=/  Taste /; s/<itemName>/ /" | awk "NR%2{printf \"%s\", \$0; next} {print}"
echo "== Letzte Meldungen"; tail -n 8 /var/volatile/strev/boot.log 2>/dev/null; tail -n 8 /var/volatile/strev/core.log 2>/dev/null
REMOTE
