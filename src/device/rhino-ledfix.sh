#!/bin/sh
# soundtouch-revive (SoundTouch 10): startet Boses Rhino (Tasten/LEDs) mit ledfix, das die
# LED-Helligkeit anpasst (src/device/ledfix). strev-boot.sh legt dieses Skript per Bind-Mount über
# /opt/Bose/Rhino; das Original ist unter /var/volatile/strev/orig/Rhino eingehängt.
LD_PRELOAD=/mnt/nv/strev/lib/libledfix.so exec /var/volatile/strev/orig/Rhino "$@"
