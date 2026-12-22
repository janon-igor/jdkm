#!/bin/sh
# Testa o jdkm numa distribuição Linux, num contêiner. Precisa do Docker e do
# Go. Roda os testes automáticos e o teste-linux.sh, com JDKs de verdade.
#
# Uso: scripts/teste-conteiner.sh <imagem>
#   scripts/teste-conteiner.sh alpine:3.22
set -eu
BASE=$1
cd "$(dirname "$0")/.."
OUT=$(mktemp -d)
trap 'rm -rf "$OUT"' EXIT
chmod 755 "$OUT"

export CGO_ENABLED=0 GOOS=linux
go build -trimpath -o "$OUT/jdkm" ./cmd/jdkm
for p in app envsetup installer platform; do go test -c -o "$OUT/$p.test" "./internal/$p"; done

roda() { docker run --rm -v "$PWD:/src:ro" -v "$OUT:/out:ro" -w /src "$@"; }

echo "== imagem sem o pacote de certificados: a mensagem diz o que instalar"
case "$BASE" in
  ubuntu:*|debian:*)
    saida=$(roda "$BASE" /out/jdkm download 1 --dir /tmp/jdk 2>&1) && { echo "deveria falhar"; exit 1; }
    echo "$saida"
    echo "$saida" | grep -q 'apt install ca-certificates' ;;
  *) echo "(esta imagem já vem com os certificados)" ;;
esac

IMG="jdkm-teste-$(echo "$BASE" | tr ':/' '--')"
docker build -q --build-arg BASE="$BASE" -t "$IMG" -f scripts/teste.Dockerfile scripts

echo "== testes automáticos, com os terminais desta distribuição"
roda --user 1000 -e HOME=/tmp "$IMG" sh -ec '
  for p in platform envsetup installer app; do echo "$p"; (cd internal/$p && /out/$p.test); done'

echo "== JDKs de verdade, com um usuário comum"
roda --user 1000 "$IMG" sh scripts/teste-linux.sh /out/jdkm "bash zsh fish"

echo "== root num contêiner, com as linhas ENV da documentação: sem perguntas"
roda -e JAVA_HOME=/root/.local/share/jdkm/current "$IMG" sh -ec '
  export PATH=/root/.local/share/jdkm/current/bin:$PATH
  /out/jdkm download 1 --dir /root/.local/share/jdkm/java/temurin < /dev/null | tail -2
  /out/jdkm update 1 < /dev/null
  java -version
  if SUDO_UID=1000 /out/jdkm list; then echo "deveria recusar o sudo"; exit 1; fi'
