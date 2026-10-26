#!/bin/bash
# Erzeugt ein neues Sitzungspasswort (Web + SSH) und zeigt es 60 s im Display an (Wartungs-Stick muss stecken).
set -euo pipefail
cd "$(dirname "$0")/.."
ssh -F scripts/ssh_config soundtouch /mnt/nv/strev/bin/strev passwd
