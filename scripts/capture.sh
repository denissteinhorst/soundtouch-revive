#!/bin/bash
# Mitschnitt des gesamten Internet-Verkehrs des Geräts (Mac-Internetfreigabe, bridge100) und Auswertung.
#   scripts/capture.sh           zeigt den Befehl zum Starten (sudo nötig)
#   scripts/capture.sh <pcap>    wertet einen Mitschnitt aus
cd "$(dirname "$0")/.."
if [[ -z "${1:-}" ]]; then
  echo "Starten (im Claude-Prompt mit ! davor), mit Ctrl+C beenden:"
  echo "  sudo tcpdump -i bridge100 -nn -s 256 -w backup/capture-$(date +%Y%m%d-%H%M).pcap 'host 192.168.2.2 and not (src net 192.168.2.0/24 and dst net 192.168.2.0/24)'"
  echo "Zusätzlich DNS zum Mac (192.168.2.1) mitschneiden:"
  echo "  sudo tcpdump -i bridge100 -nn -s 512 -w backup/dns-$(date +%Y%m%d-%H%M).pcap 'host 192.168.2.2 and port 53'"
  exit 0
fi
echo "== Ziele (IP.Port) nach Anzahl Pakete vom Gerät"
tcpdump -r "$1" -nn 'src host 192.168.2.2' 2>/dev/null | awk '{print $5}' | sed 's/:$//' | awk -F. 'NF>=5{print $1"."$2"."$3"."$4" Port "$5}' | sort | uniq -c | sort -rn
echo "== DNS-Anfragen"
tcpdump -r "$1" -nn 'port 53 and src host 192.168.2.2' 2>/dev/null | grep -oE '(A|AAAA)\? [^ ]+' | sort | uniq -c | sort -rn
