#!/bin/sh
# Teste de ponta a ponta do jdkm no Linux, com JDKs de verdade.
#
# Baixa duas versões da Temurin, configura os terminais, abre cada terminal
# instalado nos modos comum e de login, troca a JDK num terminal já aberto e
# desinstala. No fim, a pasta do usuário precisa estar como antes.
#
# Uso: scripts/teste-linux.sh <jdkm> [terminais obrigatórios]
#   sh scripts/teste-linux.sh ./dist/jdkm "bash zsh fish"
#
# Usa uma pasta de usuário temporária: não toca na sua.
set -eu

JDKM=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
OBRIGATORIOS=${2:-}
unset JAVA_HOME JDKM_HOME JAVA_TOOL_OPTIONS XDG_DATA_HOME XDG_CONFIG_HOME ZDOTDIR SUDO_UID || true

BASE=$(mktemp -d)
trap 'rm -rf "$BASE"' EXIT
HOME="$BASE/conta"
export HOME
mkdir -p "$HOME/.config/fish" "$HOME/outra/bin"
cd "$HOME"

falhou() { echo "FALHOU: $*" >&2; exit 1; }
passo() { echo; echo "== $*"; }
tem() { echo "$1" | grep -qF -- "$2" || { echo "$1"; falhou "faltou na saída: $2"; }; }

# Uma conta com histórico: arquivos dos três terminais e outra ferramenta
# que põe um java próprio no começo do PATH.
printf '#!/bin/sh\necho "java da outra ferramenta"\n' > outra/bin/java
chmod +x outra/bin/java
printf 'export PATH="$HOME/outra/bin:$PATH"\nalias ll="ls -l"' > .bashrc   # sem quebra no fim
printf 'export PATH="$HOME/outra/bin:$PATH"\n' > .zshrc
printf '# login\n' > .profile
mkdir .config/fish/conf.d
printf 'set -gx PATH $HOME/outra/bin $PATH\n' > .config/fish/conf.d/a-outra.fish
chmod 600 .zshrc

foto() { # sem o que os próprios terminais criam ao abrir
  (cd "$HOME" && find . -path ./.local -prune -o -path ./.cache -prune -o -name '.zcompdump*' -o -name '*_history' -o -print | sort | while read -r f; do
    if [ -L "$f" ]; then echo "$f -> $(readlink "$f")"
    elif [ -f "$f" ]; then echo "$f $(stat -c %a "$f") $(sha256sum < "$f")"
    else echo "$f/ $(stat -c %a "$f")"; fi
  done)
}
foto > "$BASE/antes"

passo "ajuda, versão e lista vazia"
"$JDKM" --version
tem "$("$JDKM" list)" "Nenhuma JDK instalada"

passo "versões do servidor"
lista=$("$JDKM" download < /dev/null) || true
echo "$lista"
# As duas LTS mais novas: número e versão.
novas=$(echo "$lista" | grep ' LTS$' | head -2 | awk '{print $1, $2}')
N1=$(echo "$novas" | sed -n 1p | cut -d' ' -f1); V1=$(echo "$novas" | sed -n 1p | cut -d' ' -f2)
N2=$(echo "$novas" | sed -n 2p | cut -d' ' -f1); V2=$(echo "$novas" | sed -n 2p | cut -d' ' -f2)
[ -n "$N2" ] || falhou "o servidor não listou duas versões LTS"

passo "primeiro download ($V1), com a configuração do terminal"
printf '\ns\n' | "$JDKM" download "$N1" | tr '\r' '\n' | grep -v 'Baixando.*[0-9 ][0-9]%$'
passo "segundo download ($V2)"
printf '\n' | "$JDKM" download "$N2" | tr '\r' '\n' | grep -v 'Baixando.*[0-9 ][0-9]%$'
"$JDKM" list
"$JDKM" list | grep -q "> .*$V1.*(padrão)" || falhou "a primeira JDK deveria ser a padrão"
num() { "$JDKM" --no-header list | sed 's/>/ /' | awk -v v="$1" '$3 == v {print $1}'; }

APP="$HOME/.local/share/jdkm"
# O java -version mostra "25.0.1" ou só "25".
curta() { echo "$1" | sed -E 's/(\.0)+$//'; }

passo "terminais novos"
abre() { # <terminal> <argumentos...>: confere o java que um terminal novo acha
  nome="$*"
  saida=$(env -i HOME="$HOME" PATH=/usr/local/bin:/usr/bin:/bin TERM=dumb LC_ALL=C.UTF-8 \
    "$@" 'command -v java; echo "$JAVA_HOME"; java -version 2>&1' 2>/dev/null) || falhou "$nome saiu com erro: $saida"
  tem "$saida" "$APP/current/bin/java"
  tem "$saida" "\"$(curta "$V1")"
  echo "ok: $nome"
}
for t in $OBRIGATORIOS; do command -v "$t" > /dev/null || falhou "$t não está instalado"; done
if command -v bash > /dev/null; then abre bash -i -c; abre bash -l -c; abre bash -l -i -c; fi
if command -v zsh > /dev/null; then abre zsh -i -c; abre zsh -l -i -c; fi
if command -v fish > /dev/null; then abre fish -c; abre fish -i -c; abre fish -l -c; fi
abre sh -l -c

passo "troca num terminal já aberto"
cat > "$BASE/Abre.java" <<'J'
public class Abre {
    public static void main(String[] a) throws Exception {
        // Abrir outro programa usa o lib/jspawnhelper da JDK.
        Process p = new ProcessBuilder("echo", "filho").start();
        String s = new String(p.getInputStream().readAllBytes()).trim();
        System.out.println(System.getProperty("java.version") + " " + s + " " + p.waitFor());
    }
}
J
saida=$(sh -c '. "$HOME/.local/share/jdkm/env.sh"
  java -version 2>&1; java "$1/Abre.java"
  "$2" update "$3" >&2
  java -version 2>&1; java "$1/Abre.java"' sh "$BASE" "$JDKM" "$(num "$V2")")
echo "$saida"
for v in "$V1" "$V2"; do
  tem "$saida" "\"$(curta "$v")"
  echo "$saida" | grep -q "^$(curta "$v").* filho 0\$" || falhou "a JDK $v não abriu outro programa"
done
"$JDKM" list | grep -q "> .*$V2.*(padrão)" || falhou "a segunda JDK deveria ser a padrão agora"

passo "o aviso do JAVA_TOOL_OPTIONS não esconde a versão"
tem "$(JAVA_TOOL_OPTIONS=-Dx=y "$JDKM" update "$(num "$V1")")" "java -version confirma: openjdk version"

passo "sudo é recusado"
if [ "$(id -u)" = 0 ]; then
  if saida=$(SUDO_UID=1000 "$JDKM" list); then falhou "deveria recusar"; fi
  tem "$saida" "Rode o jdkm sem sudo"
fi

passo "desinstalar"
"$JDKM" uninstall --dry-run
echo s | "$JDKM" uninstall
[ ! -e "$APP" ] || falhou "a pasta do jdkm ficou: $(ls -A "$APP")"
foto > "$BASE/depois"
if [ "$(cat "$BASE/antes")" != "$(cat "$BASE/depois")" ]; then
  echo "antes:"; cat "$BASE/antes"; echo "depois:"; cat "$BASE/depois"
  falhou "a pasta do usuário não voltou ao que era"
fi

echo
echo "PASSOU: $(. /etc/os-release && echo "$PRETTY_NAME") $(uname -m), JDKs $V1 e $V2"
