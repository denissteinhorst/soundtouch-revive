#!/bin/sh
# soundtouch-revive – Start beim Booten (aufgerufen von /mnt/nv/rc.local, S97, vor S99SoundTouch).
# Synchron nur schnelle Schritte; Dienste und Wächter laufen im Hintergrund.

S=/mnt/nv/strev
V=/var/volatile/strev
export GOMAXPROCS=1 GOMEMLIMIT=24MiB GOGC=50

mkdir -p $V
log() { echo "$(date '+%Y-%m-%d %H:%M:%S') $*" >> $V/boot.log; logger -t strev "$*"; }

# 1. Override der Cloud-URLs (BoseApp liest sie beim Start)
cmp -s $S/etc/OverrideSdkPrivateCfg.xml /mnt/nv/OverrideSdkPrivateCfg.xml || {
  cp $S/etc/OverrideSdkPrivateCfg.xml /mnt/nv/OverrideSdkPrivateCfg.xml && log "Override-XML geschrieben"
}

# 2. Systemdateien überlagern (Root-FS bleibt unverändert)
bind_all() {
  for pair in hosts:/etc/hosts ntpservers.txt:/etc/ntpservers.txt update_iptables:/etc/init.d/Firewalls/update_iptables; do
    src=$S/etc/${pair%%:*}
    dst=${pair#*:}
    if [ -f "$src" ] && ! grep -q " $dst " /proc/mounts; then
      mount -o bind "$src" "$dst" && log "Bind-Mount $dst"
    fi
  done
}
bind_all

# 2b. SoundTouch 10: LED-Helligkeit (ledfix). Rhino startet über rhino-ledfix.sh mit LD_PRELOAD.
# Schutz vor Startschleifen: Die Markierung ledfix-probe entfernt erst der Wächter, wenn Rhino eine
# Minute lang läuft. Liegt sie beim nächsten Start noch da, bleibt ledfix aus (Bose-Originalzustand).
# Dauerhaft aus: touch $S/etc/ledfix-aus
LF=$S/etc/ledfix-probe
if [ ! -e /sys/class/net/eth0 ] && [ -f $S/lib/libledfix.so ] && [ ! -e $S/etc/ledfix-aus ]; then
  if [ -e $LF ]; then
    log "ledfix: letzter Start nicht bestätigt, bleibt aus (rm $LF zum erneuten Versuch)"
  elif ! grep -q " /opt/Bose/Rhino " /proc/mounts; then
    mkdir -p $V/orig && touch $V/orig/Rhino && touch $LF && sync \
      && mount -o bind /opt/Bose/Rhino $V/orig/Rhino \
      && mount -o bind $S/bin/rhino-ledfix.sh /opt/Bose/Rhino \
      && log "ledfix: Rhino startet mit angepasster LED-Helligkeit"
  fi
fi

# 3. Egress-Firewall sofort (der Bose-Firewall-Prozess startet erst mit S99 und übernimmt sie dann)
$S/bin/strev-fw.sh apply && log "Firewall-Regeln gesetzt"

# 4. Dienste mit automatischem Neustart
respawn() {
  name=$1; shift
  (
    while :; do
      "$@" >> $V/$name.log 2>&1
      log "$name beendet (Code $?), Neustart in 5 s"
      sleep 5
    done
  ) </dev/null >/dev/null 2>&1 &
}
respawn core $S/bin/strev core
respawn web $S/bin/strev web

# 5. Wächter: stellt alles wieder her, was überschrieben wird; SSH nur mit Wartungs-Stick (ST10: nur über USB)
(
  while :; do
    sleep 30
    $S/bin/strev-fw.sh check || { $S/bin/strev-fw.sh apply; log "Wächter: Firewall-Regeln wiederhergestellt"; }
    [ -e $V/wifitest ] || { m=$($S/bin/strev-fw.sh input) || log "Wächter: $m"; }
    bind_all
    cmp -s $S/etc/OverrideSdkPrivateCfg.xml /mnt/nv/OverrideSdkPrivateCfg.xml || {
      cp $S/etc/OverrideSdkPrivateCfg.xml /mnt/nv/OverrideSdkPrivateCfg.xml; log "Wächter: Override-XML wiederhergestellt"
    }
    # eth0 nie dauerhaft aus lassen (strev core schaltet es nur während eines WLAN-Tests kurz ab)
    if [ -e /sys/class/net/eth0 ] && ! ip link show eth0 | grep -q "[<,]UP[,>]"; then
      if [ ! -e $V/wifitest ] || [ -n "$(find $V/wifitest -mmin +3 2>/dev/null)" ]; then
        ip link set eth0 up; rm -f $V/wifitest; log "Wächter: eth0 wieder eingeschaltet"
      fi
    fi
    # ledfix bestätigen, sobald Rhino eine Minute stabil läuft
    if [ -e $LF ] && grep -q " /opt/Bose/Rhino " /proc/mounts; then
      p=$(pidof Rhino) && [ -n "$p" ] && [ $(( $(cut -d. -f1 /proc/uptime) - $(cut -d" " -f22 /proc/$p/stat) / 100 )) -gt 60 ] \
        && grep -q libledfix /proc/$p/maps && { rm -f $LF; sync; log "Wächter: ledfix aktiv und bestätigt"; }
    fi
    pidof telnetd >/dev/null && { killall telnetd; log "Wächter: telnetd beendet"; }
    if [ -e /sys/class/net/eth0 ]; then
      # SoundTouch 20/30: SSH nur mit Wartungs-Stick
      if [ ! -e /media/sda1/remote_services ] && pidof sshd >/dev/null; then
        killall sshd; log "Wächter: sshd beendet (kein Wartungs-Stick)"
      fi
    else
      # SoundTouch 10 (kein LAN, Stick und USB-Kabel teilen sich eine Buchse): SSH dauerhaft,
      # aber nur über das USB-Kabel (usb0), die Firewall sperrt Port 22 auf allen anderen Schnittstellen
      pidof sshd >/dev/null || { $S/bin/strev-fw.sh check && /usr/sbin/sshd && log "Wächter: sshd gestartet (nur usb0)"; }
    fi
    # Logs im RAM begrenzen
    for f in $V/*.log; do
      [ "$(wc -c < "$f")" -gt 1048576 ] && { tail -n 2000 "$f" > "$f.tmp" && mv "$f.tmp" "$f"; }
    done
  done
) </dev/null >/dev/null 2>&1 &

log "strev-boot.sh fertig"
