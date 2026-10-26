#!/bin/bash
# Erzeugt ein neues Passwort für Weboberfläche und SSH (Wartungs-Stick muss stecken).
set -euo pipefail
cd "$(dirname "$0")/.."
ssh -F scripts/ssh_config soundtouch /mnt/nv/strev/bin/strev passwd
