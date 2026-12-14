#!/bin/sh
# Builds release binaries into dist/.
set -e
cd "$(dirname "$0")/.."
mkdir -p dist
# Android keeps cgo for the system DNS resolver; build it in Termux.
GOOS=android GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/textbridge-android-arm64 ./cmd/textbridge
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/textbridge-windows-amd64.exe ./cmd/textbridge
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/textbridge-linux-amd64 ./cmd/textbridge
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/textbridge-macos-arm64 ./cmd/textbridge
ls -l dist
