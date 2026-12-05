#!/bin/bash
# Erzeugt ein neues Sitzungspasswort (Web + SSH) und zeigt es 30 s im Display an (Wartungs-Stick muss stecken).
set -euo pipefail
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
cd "$(dirname "$0")/.."
ssh -F scripts/ssh_config "$STREV_HOST" /mnt/nv/strev/bin/strev passwd
