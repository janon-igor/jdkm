#!/bin/sh
# Compila o jdkm para Windows (64 bits, x64 e ARM) e gera os checksums.
# Uso: ./scripts/build.sh [versão]
set -eu
VERSION="${1:-0.1.0}"
cd "$(dirname "$0")/.."
rm -rf dist
mkdir -p dist
LDFLAGS="-s -w -X jdkm/internal/app.Version=${VERSION}"
export CGO_ENABLED=0
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o dist/jdkm.exe ./cmd/jdkm
GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "$LDFLAGS" -o dist/jdkm-arm64.exe ./cmd/jdkm
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/jdkm-poc.exe ./cmd/jdkm-poc
(cd dist && sha256sum *.exe > SHA256SUMS.txt)
cat dist/SHA256SUMS.txt
