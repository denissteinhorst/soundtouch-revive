#!/bin/sh
# soundtouch-revive – Egress-Firewall.
#   strev-fw.sh print   Regeln im iptables-restore-Format (wird in update_iptables eingefügt)
#   strev-fw.sh apply   Regeln sofort setzen (OUTPUT wird neu aufgebaut, STREV_OUT bleibt bestehen)
#   strev-fw.sh input   INPUT-Regeln der Bose-Firewall prüfen und bei Bedarf neu erzeugen lassen
#   strev-fw.sh check   prüfen, ob die eigenen Regeln noch stehen
# Geräte ohne eth0 (SoundTouch 10): Wartung nur über das USB-Kabel (usb0). SSH und Telnet sind
# dort von jeder anderen Schnittstelle aus gesperrt (INPUT-Regeln vorne in der Kette).
# Erlaubt sind nur: Loopback, Antworten auf bestehende Verbindungen, private Netze (Heimnetz,
# DNS zum Router, mDNS/SSDP), NTP zur PTB und die von strev core freigegebenen Sender (STREV_OUT).
# Alles andere – insbesondere jede Verbindung zu Bose – wird verworfen.

IPT=/usr/sbin/iptables

# usbmodel: kein LAN-Anschluss, Wartungszugang über usb0 (SoundTouch 10)
usbmodel() { [ ! -e /sys/class/net/eth0 ]; }

# usbmodel: http://<WLAN-IP>/ zeigt sonst Boses WLAN-Setup-Seite (Port 80). Aus dem WLAN auf die
# Umleitung von strev web (8088 → https) lenken; über USB bleibt die Bose-Seite für die Ersteinrichtung.
NAT_RULE="-i wlan0 -p tcp -m tcp --dport 80 -j REDIRECT --to-ports 8088"

# INPUT-Regeln für usbmodel (Reihenfolge wie nach dem Einfügen mit -I INPUT 1)
input_rules() {
  usbmodel || return 0
  for p in 22 23; do
    echo "! -i usb0 -p tcp -m tcp --dport $p -j DROP"
  done
}

rules() {
  echo "-o lo -j ACCEPT"
  echo "-m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT"
  for net in 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 169.254.0.0/16 224.0.0.0/4 255.255.255.255/32 203.0.113.0/24; do
    echo "-d $net -j ACCEPT"
  done
  for ptb in 192.53.103.108 192.53.103.104 192.53.103.103; do
    echo "-d $ptb/32 -p udp -m udp --dport 123 -j ACCEPT"
  done
  echo "-j STREV_OUT"
  echo "-j DROP"
}

case "$1" in
  print)
    echo ":STREV_OUT - [0:0]"
    rules | while read -r r; do echo "-A OUTPUT $r"; done
    input_rules | while read -r r; do echo "-I INPUT 1 $r"; done
    ;;
  apply)
    $IPT -N STREV_OUT 2>/dev/null
    $IPT -F OUTPUT
    rules | while read -r r; do
      # shellcheck disable=SC2086
      $IPT -A OUTPUT $r
    done
    input_rules | while read -r r; do
      # shellcheck disable=SC2086
      $IPT -C INPUT $r 2>/dev/null || $IPT -I INPUT 1 $r
    done
    # shellcheck disable=SC2086
    usbmodel && { $IPT -t nat -C PREROUTING $NAT_RULE 2>/dev/null || $IPT -t nat -A PREROUTING $NAT_RULE; }
    ;;
  check)
    $IPT -S OUTPUT 2>/dev/null | grep -q -- "-j STREV_OUT" && $IPT -S OUTPUT | grep -q -- "-A OUTPUT -j DROP" || exit 1
    input_rules | while read -r r; do
      # shellcheck disable=SC2086
      $IPT -C INPUT $r 2>/dev/null || exit 1
    done || exit 1
    # shellcheck disable=SC2086
    if usbmodel; then $IPT -t nat -C PREROUTING $NAT_RULE 2>/dev/null || exit 1; fi
    ;;
  input)
    # Die Bose-Firewall erzeugt die INPUT-Regeln bei jeder IP-Änderung aus dem aktuellen Subnetz neu
    # (/opt/Bose/Firewall → update_iptables). Verpasst sie eine Änderung (z. B. eth0 im WLAN-Test
    # schnell aus und ein), fehlt die ACCEPT-Regel und das Heimnetz erreicht das Gerät nicht mehr.
    # Die Bose-Firewall bekommt nur vorhandene Schnittstellen (ohne eth0 bricht update_iptables ab).
    ifs=wlan0
    usbmodel || ifs="eth0 wlan0"
    for i in $ifs; do
      ip -4 addr show dev $i 2>/dev/null | grep -q " inet " || continue
      $IPT -S INPUT | grep -q -- "-i $i -j ACCEPT" && continue
      # shellcheck disable=SC2086
      /etc/init.d/Firewalls/update_iptables $ifs >/dev/null 2>&1
      echo "INPUT-Regel für $i fehlte, update_iptables ausgeführt"
      exit 1
    done
    ;;
  *)
    echo "Aufruf: $0 print|apply|check|input" >&2
    exit 2
    ;;
esac
