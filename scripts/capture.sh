#!/bin/bash
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
# Mitschnitt des gesamten Internet-Verkehrs des Geräts (Mac-Internetfreigabe, bridge100) und Auswertung.
#   scripts/capture.sh           zeigt den Befehl zum Starten (sudo nötig)
#   scripts/capture.sh <pcap>    wertet einen Mitschnitt aus
cd "$(dirname "$0")/.."
HOST=$(ssh -G -F scripts/ssh_config "$STREV_HOST" | awk '$1=="hostname"{print $2}')
NET=$(echo "$HOST" | cut -d. -f1-3).0/24
if [[ -z "${1:-}" ]]; then
  echo "Starten (im Claude-Prompt mit ! davor), mit Ctrl+C beenden:"
  echo "  sudo tcpdump -i bridge100 -nn -s 256 -w backup/capture-$(date +%Y%m%d-%H%M).pcap 'host $HOST and not (src net $NET and dst net $NET)'"
  echo "Zusätzlich DNS-Anfragen des Geräts mitschneiden:"
  echo "  sudo tcpdump -i bridge100 -nn -s 512 -w backup/dns-$(date +%Y%m%d-%H%M).pcap 'host $HOST and port 53'"
  exit 0
fi
echo "== Ziele (IP.Port) nach Anzahl Pakete vom Gerät"
tcpdump -r "$1" -nn "src host $HOST" 2>/dev/null | awk '{print $5}' | sed 's/:$//' | awk -F. 'NF>=5{print $1"."$2"."$3"."$4" Port "$5}' | sort | uniq -c | sort -rn
echo "== DNS-Anfragen"
tcpdump -r "$1" -nn "port 53 and src host $HOST" 2>/dev/null | grep -oE '(A|AAAA)\? [^ ]+' | sort | uniq -c | sort -rn
