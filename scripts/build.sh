#!/bin/bash
# Prüft und baut strev für den SoundTouch (ARMv7, statisch). Ergebnis: build/strev
set -euo pipefail
cd "$(dirname "$0")/../src"
gofmt -l . | (! grep .) || { echo "FEHLER: gofmt"; exit 1; }
go vet ./...
go test ./... >/dev/null
V=$(git describe --always --dirty)
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w -X main.version=$V" -o ../build/strev ./cmd/strev
file ../build/strev | grep -q "ARM, EABI5.*statically linked" || { echo "FEHLER: falsches Binärformat"; exit 1; }
echo "OK: build/strev ($V, $(du -h ../build/strev | cut -f1))"
# SoundTouch 10: LED-Bibliothek ledfix (C, ARM). Die gebaute Datei liegt im Repo; mit ARM-Compiler
# (Debian: gcc-arm-linux-gnueabihf) wird sie neu gebaut und muss gleich bleiben bzw. wird ersetzt.
L=device/ledfix
cc -Wall -Wextra -O2 -DLEDFIX_HOST_TEST -o ../build/ledfix_test $L/ledfix.c $L/ledfix_test.c 2>/dev/null && ../build/ledfix_test >/dev/null \
  || { command -v cc >/dev/null && { echo "FEHLER: ledfix-Test"; exit 1; }; }
if command -v arm-linux-gnueabihf-gcc >/dev/null; then
  arm-linux-gnueabihf-gcc -shared -fPIC -nostdlib -O2 -march=armv7-a+fp -marm -mfloat-abi=hard -s \
    -ffreestanding -fno-builtin -fno-stack-protector -fno-tree-loop-distribute-patterns \
    -Wl,--hash-style=both -Wl,-soname,libledfix.so -o ../build/libledfix.so $L/ledfix.c
  U=$(arm-linux-gnueabihf-nm -D --undefined-only ../build/libledfix.so | awk '{print $2}' | tr '\n' ' ')
  [[ "$U" == "__errno_location " ]] || { echo "FEHLER: libledfix.so braucht unerwartete Symbole: $U"; exit 1; }
  cmp -s ../build/libledfix.so $L/libledfix.so || { cp ../build/libledfix.so $L/libledfix.so; echo "libledfix.so neu gebaut (bitte committen)"; }
fi
[[ -f $L/libledfix.so ]] || { echo "FEHLER: $L/libledfix.so fehlt"; exit 1; }
