#!/bin/bash
# Nur lesende Bestandsaufnahme des SoundTouch. Schreibt NICHTS auf dem Gerät.
# Ausgabe: backup/round1/inventory-<datum>.txt (gitignored, enthält Seriennummern/Tokens)
set -euo pipefail
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
cd "$(dirname "$0")/.."
OUT="backup/round1/inventory-$(date +%Y%m%d-%H%M%S).txt"
mkdir -p backup/round1
ssh -F scripts/ssh_config "$STREV_HOST" 'sh -s' > "$OUT" 2>&1 <<'REMOTE'
s() { echo; echo "=== $* ==="; }
s uname;        uname -a; cat /proc/version
s cpuinfo;      cat /proc/cpuinfo
s meminfo;      cat /proc/meminfo; free
s uptime;       uptime
s mtd;          cat /proc/mtd
s partitions;   cat /proc/partitions
s mounts;       cat /proc/mounts
s df;           df -h 2>&1 || df
s devices;      ls -la /dev/mtd* /dev/mmcblk* /dev/ubi* 2>&1
s release;      cat /etc/*release* /etc/version* 2>&1; ls -la /etc/ | head -100
s opt-bose;     ls -la /opt/Bose /opt/Bose/etc 2>&1
s sdkcfg;       cat /opt/Bose/etc/SoundTouchSdkPrivateCfg.xml 2>&1
s bose-etc-xml; for f in /opt/Bose/etc/*.xml; do echo "--- $f"; head -80 "$f"; done 2>&1
s mnt-nv;       ls -laR /mnt/nv 2>&1 | head -200
s override;     ls -la /mnt/nv/OverrideSdkPrivateCfg.xml /mnt/nv/remote_services 2>&1
s presets;      cat /mnt/nv/BoseApp-Persistence/1/Presets.xml
s sources;      cat /mnt/nv/BoseApp-Persistence/1/Sources.xml 2>&1
s sysconfig;    ls -la /mnt/nv/BoseApp-Persistence/1/; head -50 /mnt/nv/BoseApp-Persistence/1/SystemConfigurationDB.xml 2>&1
s inittab;      cat /etc/inittab 2>&1
s initd;        ls -la /etc/init.d /etc/rc*.d 2>&1
s rcS;          cat /etc/init.d/rcS 2>&1 | head -120
s ps;           ps w 2>&1 || ps
s netstat;      netstat -tlnup 2>&1 || netstat -tln 2>&1
s netstat-all;  netstat -an 2>&1 | head -80
s ifconfig;     ifconfig -a 2>&1
s iptables;     iptables -L -n -v 2>&1; iptables -t nat -L -n -v 2>&1
s hosts;        cat /etc/hosts /etc/resolv.conf 2>&1
s busybox;      busybox 2>&1 | head -80
s bins;         ls /bin /sbin /usr/bin /usr/sbin /opt/Bose/bin 2>&1
s which
for b in openssl curl wget python python3 lua perl nc httpd lighttpd dropbear sshd telnetd stunnel sqlite3 base64 sha256sum sha1sum md5sum dd nanddump nandwrite flash_erase flashcp ubiattach mkpasswd cryptpw rw ro logread crond start-stop-daemon; do printf "%s: " $b; which $b 2>/dev/null || echo -; done
s openssl;      openssl version -a 2>&1
s libs;         ls -la /lib /usr/lib 2>&1 | grep -iE 'ssl|crypto|tls|mbed|wolf|gnutls|curl|lua|python'
s certs;        ls -la /etc/ssl /etc/ssl/certs /etc/pki 2>&1 | head -60
s html;         ls -la /opt/Bose/html 2>&1
s usb;          ls -la /media /mnt 2>&1; cat /proc/bus/usb/devices 2>&1 | head -40
s users;        id; cat /etc/passwd; cat /etc/group 2>&1 | head -40
s dmesg;        dmesg 2>&1 | tail -200
s logread;      logread 2>&1 | tail -150
REMOTE
echo "$OUT"
wc -l "$OUT"
