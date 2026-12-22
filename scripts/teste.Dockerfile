# Imagem para testar o jdkm numa distribuição (veja teste-conteiner.sh):
# a distribuição com bash, zsh, fish e um usuário comum.
ARG BASE
FROM ${BASE}
RUN if command -v apt-get; then \
      apt-get update -q && apt-get install -y -q --no-install-recommends ca-certificates bash zsh fish; \
    elif command -v dnf; then dnf install -y -q bash zsh fish; \
    elif command -v apk; then apk add -q bash zsh fish; \
    else echo "gerenciador de pacotes desconhecido" && exit 1; fi
RUN grep -q ':1000:' /etc/passwd || echo 'ana:x:1000:1000::/home/ana:/bin/sh' >> /etc/passwd
