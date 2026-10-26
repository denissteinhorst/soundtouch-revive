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
