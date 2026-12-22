# jdkm no Linux

Como instalar, usar, testar e entender o jdkm no Linux. Os comandos e as
telas são os mesmos do Windows; aqui está o que é próprio do Linux.

## Sistemas atendidos

| Item | Alcance |
| --- | --- |
| Distribuições | Ubuntu, Debian, Fedora e Alpine |
| Arquiteturas | x64 e ARM de 64 bits (aarch64) |
| Terminais | bash, zsh, fish e o ash (padrão do Alpine) |
| Comandos | `list`, `update`, `download`, `--version`, `--help` e `uninstall` |
| JDK | Eclipse Temurin, pela API da Adoptium |

O CI testa Ubuntu 24.04, Debian 13, Fedora 43 e Alpine 3.22, em x64 e ARM,
com JDKs de verdade. Distribuições parecidas com essas (Mint, Pop!_OS, Rocky)
devem funcionar, mas não são testadas.

A lista do `download` mostra só o que a Adoptium publica para o seu sistema.
No Alpine em ARM, por exemplo, há menos versões.

## Precisa de sudo?

**Não.** Nenhum comando do jdkm precisa de sudo no Linux. As JDKs, o banco e
as configurações ficam na sua pasta de usuário, e valem só para a sua conta.

- `sudo jdkm` é **recusado**, com uma explicação: a JDK iria para a conta do
  administrador, e não para a sua. O mesmo vale para `doas` e para um
  terminal aberto com `sudo -i`.
- Entrar direto como root, como nos contêineres, é aceito.
- O sudo só aparece em passos opcionais que não são do jdkm: instalar o Go
  pelos pacotes da distribuição ou guardar o `jdkm` em `/usr/local/bin`.

## Instalar

1. Baixe o pacote do seu processador: `jdkm-linux-x64.tar.gz` ou
   `jdkm-linux-arm64.tar.gz`. Os dois saem da aba **Actions** do GitHub
   (seção 7 do [README](../README.md)) ou de `./scripts/build.sh` (seção 6).
   `uname -m` mostra qual é o seu: `x86_64` é x64 e `aarch64` é ARM. O mesmo
   pacote serve para as quatro distribuições.
2. Extraia e guarde numa pasta do `PATH`:

   ```
   tar -xzf jdkm-linux-x64.tar.gz
   mkdir -p ~/.local/bin
   mv jdkm ~/.local/bin/
   ```

3. Abra outro terminal e confira:

   ```
   jdkm --version
   ```

Se aparecer "comando não encontrado", a pasta `~/.local/bin` não está no seu
`PATH`. No Ubuntu e no Debian ela entra sozinha, mas só depois de sair da
sessão e entrar de novo. No Alpine e em outros casos, ponha você mesmo:

| Terminal | Como pôr `~/.local/bin` no PATH |
| --- | --- |
| bash | acrescente `export PATH="$HOME/.local/bin:$PATH"` no `~/.bashrc` |
| zsh | acrescente a mesma linha no `~/.zshrc` |
| ash | acrescente a mesma linha no `~/.profile` |
| fish | rode uma vez `fish_add_path ~/.local/bin` |

O jdkm não depende de nenhuma biblioteca. Para baixar JDKs, o sistema precisa
dos certificados de sempre; em contêineres mínimos de Ubuntu e Debian, instale
o pacote `ca-certificates`.

## Usar

```
$ jdkm download
 ...
 Instalar em [/home/ana/.local/share/jdkm/java/temurin-25.0.1]:
 ...
 [!] Para definir o JAVA_HOME e o PATH, o jdkm acrescenta um bloco curto no fim de:
     ~/.bashrc
     ~/.profile
      Posso mudar? Antes, guardo uma cópia de cada um. [s/N]: s
 Primeira configuração:
   arquivo ~/.bashrc ............................ ok
   arquivo ~/.profile ........................... ok
 [OK] Temurin 25.0.1 instalada e definida como JDK padrão.
 [!] Os terminais já abertos ainda não enxergam o JAVA_HOME e o PATH.
     Abra outro terminal ou, para usar neste mesmo, rode:
       . "$HOME/.local/share/jdkm/env.sh"
```

A pergunta aparece uma vez só. Depois disso, `jdkm update <n>` troca a JDK na
hora, em todos os terminais que já carregaram a configuração.

**Se você responder não**, a JDK fica instalada e nenhum arquivo seu muda. O
jdkm mostra as linhas para você mesmo colar, e pergunta de novo no próximo
`update` se elas não estiverem lá.

## Onde o jdkm guarda as coisas

| Caminho | O que é |
| --- | --- |
| `~/.local/share/jdkm/java/temurin-<versão>/` | cada JDK, com o marcador `.jdkm` |
| `~/.local/share/jdkm/current` | o link simbólico para a JDK padrão |
| `~/.local/share/jdkm/env.sh` e `env.fish` | definem o `JAVA_HOME` e o `PATH` |
| `~/.local/share/jdkm/jdkm.db` | banco SQLite |
| `~/.local/share/jdkm/backup/` | cópia dos arquivos do terminal antes da mudança; só você consegue ler |
| `~/.local/share/jdkm/cache/` e `logs/` | downloads em andamento e um log por dia, por 30 dias |

Se a variável `XDG_DATA_HOME` existir, a pasta é `$XDG_DATA_HOME/jdkm`. Defina
essa variável antes do primeiro uso: o jdkm não muda de pasta sozinho.

## JAVA_HOME e PATH nos terminais

No Linux não há registro: cada terminal lê arquivos de texto quando abre. O
jdkm grava as variáveis em arquivos dele, e nos seus entra só este bloco:

```
# início do jdkm
if [ -f "$HOME/.local/share/jdkm/env.sh" ]; then . "$HOME/.local/share/jdkm/env.sh"; fi
# fim do jdkm
```

| Terminal | Onde entra |
| --- | --- |
| bash | no `~/.bashrc` e no arquivo de login (o primeiro que existir entre `~/.bash_profile`, `~/.bash_login` e `~/.profile`) |
| zsh | no `.zshrc`, na pasta indicada por `ZDOTDIR` quando ela existir |
| ash (e outros `sh`) | no `~/.profile` |
| fish | num arquivo só do jdkm, `~/.config/fish/conf.d/jdkm.fish` (ou na pasta de `XDG_CONFIG_HOME`) |

- **Quais terminais:** o padrão da sua conta, o que chamou o jdkm e os outros
  que já tenham arquivos de configuração. Se você passar a usar outro depois,
  o próximo `update` pergunta e configura.
- **Arquivo que é um atalho** (comum em quem guarda os arquivos num
  repositório): o jdkm muda o arquivo de verdade e mantém o atalho.
- **Arquivo só de leitura:** o jdkm não mexe e mostra as linhas para colar.
- **Gravação segura:** o texto novo vai para um arquivo temporário, que troca
  de lugar com o antigo no fim. O arquivo nunca fica pela metade.

## Desinstalar

`jdkm uninstall` mostra tudo antes e pede confirmação. Ele tira o bloco dos
arquivos do terminal, mantém o que você escreveu depois e apaga as JDKs que
instalou, o link `current` e a pasta do app. Se você não mudou mais nada, os
arquivos ficam idênticos aos de antes. O `JAVA_HOME` que você já tinha volta
sozinho, porque a linha dele nunca foi apagada.

O executável `jdkm` fica onde você o guardou; apague quando quiser.

## Contêineres e Dockerfile

Os terminais de um contêiner quase nunca são de login, e o ash só lê o
`~/.profile` nos de login. Numa imagem, defina as variáveis no Dockerfile. Com
elas definidas, o jdkm não pergunta nem muda arquivos:

```
ENV JAVA_HOME=/root/.local/share/jdkm/current
ENV PATH=/root/.local/share/jdkm/current/bin:$PATH
RUN jdkm download 1 --dir /root/.local/share/jdkm/java/temurin && jdkm update 1
```

`download 1` pega a versão mais nova da lista. O número de cada versão muda
quando sai uma JDK nova; rode `jdkm download` para ver a lista.

## O que o jdkm não alcança

- **Comandos com sudo** costumam usar um `PATH` próprio e não veem a JDK do
  jdkm. Use o caminho completo: `sudo ~/.local/share/jdkm/current/bin/java`.
- **Serviços do sistema e tarefas agendadas** não leem os arquivos do
  terminal. Use também o caminho completo.
- **IDEs abertas pelo menu** podem não ver o `JAVA_HOME`. Aponte a IDE para
  `~/.local/share/jdkm/current`.
- **Programas já abertos** seguem com a JDK antiga até reiniciar.
- **Pasta de usuário em rede** (NFS, SMB): o `download` recusa, porque o banco
  não é seguro ali. Aponte `XDG_DATA_HOME` para uma pasta da máquina.
- **Outra ferramenta que põe um Java antes**, como o SDKMAN: vale quem mexe no
  `PATH` por último. O jdkm avisa no cabeçalho. No bash e no zsh, deixe o
  bloco do jdkm no fim do arquivo. No fish, o `config.fish` roda depois da
  pasta `conf.d`, então um Java posto ali ganha do jdkm.

## Problemas comuns

| O que aparece | O que fazer |
| --- | --- |
| `[!] Os terminais já abertos ainda não enxergam...` | Abra outro terminal ou rode a linha que o jdkm mostrou |
| `[ERRO] Rode o jdkm sem sudo` | Rode o mesmo comando sem `sudo` |
| `[ERRO] Este sistema não reconhece o certificado...` | Instale o pacote `ca-certificates` com o comando que aparece na tela. Em rede de empresa, instale o certificado do proxy dela |
| `[ERRO] ... foi instalada, mas não roda neste sistema` | A mensagem traz o erro do próprio Java. É comum em Linux muito antigo ou quando a pasta do usuário não permite executar programas (`noexec`) |
| `[!] Neste terminal, o JAVA_HOME não é o do jdkm` | Outra linha define o `JAVA_HOME` depois do bloco do jdkm. Procure `JAVA_HOME` nos arquivos do seu terminal |
| `[!] O java que o PATH encontra primeiro não é o do jdkm` | Outra ferramenta põe a pasta mostrada antes, no `PATH`. Deixe o bloco do jdkm no fim do arquivo |
| Algo mais | O log do dia está em `~/.local/share/jdkm/logs/`; `--verbose` mostra o mesmo na tela |

## Como cada parte difere do Windows

| Parte | Windows | Linux |
| --- | --- | --- |
| Atalho da JDK ativa | junction, apagada e recriada | link simbólico, trocado num passo só (renomeando por cima) |
| Pasta do app | `%LOCALAPPDATA%\jdkm` | `~/.local/share/jdkm` |
| Pasta das JDKs | pasta de programas, com UAC | `~/.local/share/jdkm/java`, sem sudo |
| `JAVA_HOME` e `PATH` | registro do Windows | arquivos do terminal |
| Arquivo baixado | `.zip` | `.tar.gz`; no Alpine, a JDK feita para ele |
| Programa do Java | `bin\java.exe` | `bin/java`, com permissão de execução |
| Antes de virar padrão | confere se o `java.exe` existe | roda o `java -version` da JDK; se falhar, nada muda |
| Fechar o terminal no meio | o download para | cancela como o Ctrl+C; o próximo download limpa as sobras |

**Alpine:** ele usa a biblioteca musl, e a JDK comum de Linux não abre nele. O
jdkm reconhece o Alpine pelo `/etc/os-release`, pede à Adoptium a JDK própria
dele e, depois de extrair, confere no arquivo `release` se veio a certa.

## Testar

Os testes automáticos usam pastas temporárias e não tocam na sua conta:

```
go test ./...
```

Para testar com JDKs de verdade (uns 400 MB de download), também sem tocar na
sua conta:

```
CGO_ENABLED=0 go build -o jdkm ./cmd/jdkm
sh scripts/teste-linux.sh ./jdkm
```

E numa distribuição qualquer, com Docker:

```
./scripts/teste-conteiner.sh alpine:3.22
```

### Teste à mão

Faça numa máquina virtual, num contêiner ou no WSL. O WSL roda um Ubuntu dentro
do próprio Windows: `wsl --install` no PowerShell.

1. Instale como na seção "Instalar" e rode `jdkm --help` e `jdkm list`. O
   `list` deve dizer que não há nenhuma JDK.
2. Rode `sudo jdkm list` (ou `sudo ~/.local/bin/jdkm list`): deve recusar.
3. Guarde uma cópia para comparar no fim: `cp ~/.bashrc /tmp/antes`.
4. Rode `jdkm download`, escolha a 21, aceite a pasta com Enter e responda
   `s`. Deve terminar com "definida como JDK padrão".
5. Abra **outro terminal** e rode `java -version` e `echo $JAVA_HOME`. Deve ser
   a 21, em `~/.local/share/jdkm/current`.
6. Nesse mesmo terminal, rode `jdkm download`, escolha a 25 e depois
   `jdkm list` e `jdkm update 2`. O `java -version` deve mostrar a 25 **sem
   abrir outro terminal**.
7. Rode `jdkm download`, escolha outra versão e aperte Ctrl+C no meio. A pasta
   `~/.local/share/jdkm/cache` deve ficar vazia.
8. Se usa zsh ou fish, abra e repita o `java -version`.
9. Rode `jdkm uninstall --dry-run`, depois `jdkm uninstall` e responda `s`.
   `diff ~/.bashrc /tmp/antes` não deve mostrar nada, e a pasta
   `~/.local/share/jdkm` não deve existir.

## Ideias para depois

Um script de instalação e, se alguém precisar, JDKs em `/opt/jdkm/java` para
todos os usuários da máquina, com sudo.
