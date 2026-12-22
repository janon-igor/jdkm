#!/bin/sh
# Compila o jdkm para Windows e Linux (64 bits, x64 e ARM) e gera os
# checksums. Roda no Linux e no macOS.
# Uso: ./scripts/build.sh [versão]
set -eu
VERSION="${1:-0.2.0}"
cd "$(dirname "$0")/.."
rm -rf dist
mkdir -p dist
LDFLAGS="-s -w -X jdkm/internal/app.Version=${VERSION}"
export CGO_ENABLED=0

# Windows
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o dist/jdkm.exe ./cmd/jdkm
GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "$LDFLAGS" -o dist/jdkm-arm64.exe ./cmd/jdkm
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/jdkm-poc.exe ./cmd/jdkm-poc

# Linux: o mesmo executável serve para Ubuntu, Debian, Fedora e Alpine. Vai
# em .tar.gz porque o GitHub tira a permissão de execução de arquivos soltos.
linux() { # <GOARCH> <nome no pacote>
  mkdir -p "dist/linux-$2"
  GOOS=linux GOARCH="$1" go build -trimpath -ldflags "$LDFLAGS" -o "dist/linux-$2/jdkm" ./cmd/jdkm
  tar -czf "dist/jdkm-linux-$2.tar.gz" -C "dist/linux-$2" jdkm
  rm -r "dist/linux-$2"
}
linux amd64 x64
linux arm64 arm64

soma() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
(cd dist && soma ./*.exe | sed 's#\./##' > SHA256SUMS.txt && soma ./*.tar.gz | sed 's#\./##' > SHA256SUMS-linux.txt)
cat dist/SHA256SUMS.txt dist/SHA256SUMS-linux.txt
