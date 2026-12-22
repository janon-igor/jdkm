# jdkm

Gerenciador de versões do Java JDK para **Windows** e **Linux**, só de linha
de comando, no estilo do
[nvm-windows](https://github.com/coreybutler/nvm-windows). Escrito em Go, gera
um executável único (`jdkm.exe` ou `jdkm`), que não depende de Java nem de
nenhum runtime instalado.

```
C:\> jdkm list
 jdkm 0.2.0
 JDK padrão: Temurin 21.0.5 (x64)
 ------------------------------------------------------------
     Nº  Fornecedor  Versão    Pasta
   >  1  Temurin     21.0.5    ...\temurin-21.0.5   (padrão)
      2  Temurin     25.0.1    ...\temurin-25.0.1

C:\> jdkm update 2
 jdkm 0.2.0
 JDK padrão: Temurin 21.0.5 (x64)
 ------------------------------------------------------------
 Trocando para 2 - Temurin 25.0.1 ...
 [OK] JDK padrão agora: Temurin 25.0.1 (x64)
      java -version confirma: openjdk version "25.0.1" ...
```

## Sistemas operacionais

| Sistema | Situação hoje |
| --- | --- |
| **Windows 10 e 11, x64** | **Pronto para testar.** Os testes automáticos passam no Windows Server 2022 e 2025 (CI do GitHub). O teste à mão (seção 9) ainda não foi feito |
| Windows 10 e 11, ARM64 | O `jdkm-arm64.exe` é compilado, mas nunca rodou num computador ARM |
| **Linux: Ubuntu, Debian, Fedora e Alpine**, x64 e ARM, nos terminais **bash, zsh, fish e ash** | **Pronto para testar.** O CI baixa JDKs de verdade, configura, troca e desinstala em Ubuntu 24.04, Debian 13, Fedora 43 e Alpine 3.22, em contêineres. O teste à mão ([docs/linux.md](docs/linux.md#teste-à-mão)) ainda não foi feito |
| macOS | Fora do plano. Dá para compilar e rodar os testes, mas não para usar (seção 8.8) |

Os comandos e as telas são os mesmos nos dois sistemas. O Windows precisa ser
o 10 ou mais novo (ou Windows Server 2016 ou mais novo), porque é o mínimo do
Go.

## Precisa de administrador ou de sudo?

| | Windows | Linux |
| --- | --- | --- |
| Trocar de JDK, listar, configurar | **Não** | **Não** |
| Baixar e apagar JDKs | **Sim**, uma confirmação, na pasta sugerida. **Não**, numa pasta sua | **Não** |

### No Windows

Trocar de JDK nunca pede administrador. Só gravar e apagar JDKs na pasta de
programas (`C:\Program Files\jdkm\java`, o padrão) pede.

| Comando | Pede administrador? |
| --- | --- |
| `jdkm list`, `jdkm --version`, `jdkm --help` | Não |
| `jdkm update` | **Não.** A troca mexe só na junction em `%LOCALAPPDATA%\jdkm\current`, que é sua |
| Primeira configuração (no primeiro `download` ou `update`) | **Não.** O `JAVA_HOME` e o `PATH` gravados são os do **seu usuário** (`HKCU\Environment`), não os do sistema |
| `jdkm download` na pasta sugerida (pasta de programas) | **Sim, uma confirmação do UAC**, só na hora de extrair. O resto (consultar, baixar, conferir) roda sem administrador |
| `jdkm download --dir <pasta sua>` | **Não**, por exemplo `--dir %LOCALAPPDATA%\jdkm\java\temurin-25` |
| `jdkm uninstall` | **Sim, uma confirmação do UAC**, só se houver JDKs na pasta de programas. Sem elas, não pede |

O jdkm não precisa ser aberto num CMD "como administrador": ele mesmo pede o
UAC quando precisa, para um processo auxiliar que só extrai e apaga JDKs.

**Conta comum, sem a senha de administrador:** use sempre uma pasta sua no
`download`, com `--dir` ou digitando o caminho em `Instalar em [...]`. Tudo
funciona sem administrador. Se você aceitar a pasta de programas e não tiver
a senha, o jdkm para com o código 4 e mostra o comando com a pasta sua. Se
alguém digitar a senha de administrador de outra conta no UAC, a extração
funciona, mas o log do processo auxiliar vai para a pasta daquela conta.

**Não rode o jdkm num CMD aberto com outra conta** (por exemplo, "Executar
como administrador" numa conta comum, digitando a senha de outra pessoa).
Ele configuraria o `JAVA_HOME` e o `PATH` dessa outra conta, e não os seus.

Um caso futuro pede administrador uma vez: quando outro Java vem antes no
`PATH` do sistema, corrigir esse `PATH` é do comando `doctor` (fase 2).
Hoje o jdkm só avisa.

### No Linux

O jdkm **nunca precisa de sudo**. As JDKs ficam em
`~/.local/share/jdkm/java`, na sua pasta de usuário, e o `JAVA_HOME` e o
`PATH` ficam nos arquivos do seu terminal. Tudo vale só para a sua conta.

Rodar `sudo jdkm` é **recusado** com uma explicação, porque a JDK iria para a
conta do administrador. Entrar direto como root, como nos contêineres, é
aceito. Detalhes em [docs/linux.md](docs/linux.md#precisa-de-sudo).

## Começando agora

| Você quer | Siga |
| --- | --- |
| Usar o jdkm no Windows sem compilar | Seção 7 (pegar o `.exe`), seção 9 (testar numa máquina de teste) e seção 10 (usar) |
| Usar o jdkm no Linux sem compilar | Seção 7 (pegar o pacote) e [docs/linux.md](docs/linux.md) (instalar, usar e testar) |
| Compilar para Windows ou Linux | Seções 4, 5 e 6 |
| Rodar os testes automáticos | Seções 4, 5 e 8 |
| Entender o projeto antes de mexer | Seção 2, [docs/arquitetura.md](docs/arquitetura.md) e seção 13 |
| Saber o que vem depois | [docs/roadmap.md](docs/roadmap.md) |

## Sumário

- [Sistemas operacionais](#sistemas-operacionais)
- [Precisa de administrador ou de sudo?](#precisa-de-administrador-ou-de-sudo)
- [Começando agora](#começando-agora)

1. [Estado do projeto](#1-estado-do-projeto)
2. [Como o jdkm funciona](#2-como-o-jdkm-funciona)
3. [O que já funciona e o que ainda falta](#3-o-que-já-funciona-e-o-que-ainda-falta)
4. [Preparar o computador para compilar](#4-preparar-o-computador-para-compilar)
5. [Baixar o código](#5-baixar-o-código)
6. [Compilar](#6-compilar)
7. [Pegar o executável pronto, sem compilar](#7-pegar-o-executável-pronto-sem-compilar)
8. [Rodar os testes automáticos](#8-rodar-os-testes-automáticos)
9. [Testar à mão](#9-testar-à-mão)
10. [Usar o jdkm](#10-usar-o-jdkm)
11. [Onde o jdkm guarda as coisas](#11-onde-o-jdkm-guarda-as-coisas)
12. [Problemas comuns](#12-problemas-comuns)
13. [Estrutura do código](#13-estrutura-do-código)
14. [Documentação detalhada](#14-documentação-detalhada)
15. [Licença](#15-licença)

---

## 1. Estado do projeto

Versão **0.2.0**, em desenvolvimento. As fases 0 e 1 do plano e a versão para
Linux estão escritas, com testes automáticos.

| O quê | Situação |
| --- | --- |
| Testes automáticos no Windows Server 2022 e 2025 (CI do GitHub) | **Passam.** Incluem junctions de verdade, as pastas lidas do Windows, a trava e o fluxo completo `download` → `list` → `update` → `uninstall` |
| Testes automáticos no Linux, em x64 (com detector de corridas) e ARM | **Passam** |
| Uso com JDKs de verdade em Ubuntu, Debian, Fedora e Alpine, x64 e ARM (CI, em contêineres) | **Passa:** baixar, configurar bash, zsh, fish e ash, trocar num terminal já aberto e desinstalar |
| `govulncheck` (falhas conhecidas no Go e nas bibliotecas), para Linux e Windows | **Nenhuma falha encontrada** |
| Compilação dos executáveis pelo CI | **Funciona** |
| Teste à mão num Windows de verdade (seção 9) | **Ainda não feito** |
| Teste à mão num Linux de verdade ([docs/linux.md](docs/linux.md#teste-à-mão)) | **Ainda não feito** |

Nos testes automáticos do Windows, quatro coisas são simuladas e só o teste à
mão confirma: a janela de confirmação do administrador (UAC), a gravação no
registro do Windows (`JAVA_HOME` e `PATH`), o download real da API da
Adoptium e a troca do `java -version` numa janela do CMD que já estava
aberta.

> **Importante:** como o jdkm muda o `JAVA_HOME` e o `PATH`, faça o teste à
> mão numa máquina de teste (Área Restrita do Windows ou máquina virtual),
> não no seu computador de trabalho.

## 2. Como o jdkm funciona

A ideia é a mesma nos dois sistemas: um atalho de pasta chamado `current`
aponta para a JDK padrão. O `JAVA_HOME` e o `PATH` apontam para o atalho uma
vez só, e trocar de JDK é só fazer o atalho apontar para outra pasta.

### 2.1. No Windows

O jdkm cria uma **junction** do NTFS (um tipo de atalho de pasta) em
`%LOCALAPPDATA%\jdkm\current`. O `JAVA_HOME` do usuário aponta para ela uma
vez só, e o `PATH` do usuário recebe `%JAVA_HOME%\bin`.

Trocar de JDK é só fazer a junction apontar para outra pasta:

- não pede administrador, porque criar uma junction não pede (diferente de
  um symlink, que é o problema do nvm-windows e do jvms);
- não muda nenhuma variável de ambiente;
- vale na hora em todas as janelas do CMD, até nas que já estavam abertas,
  porque elas continuam olhando para `...\current\bin`, e só o destino da
  junction mudou.

As JDKs ficam em `<pasta de programas>\jdkm\java\temurin-<versão>`, com a
pasta de programas perguntada ao Windows na hora (nenhum caminho é fixo no
código). Gravar lá pede administrador, então o jdkm pede a confirmação do
UAC só para extrair e para apagar essas pastas. A troca de versão nunca
pede.

### 2.2. No Linux

O atalho é um link simbólico em `~/.local/share/jdkm/current`, trocado num
passo só. Como não há registro, o jdkm acrescenta um bloco curto nos arquivos
do seu terminal, depois de mostrar quais são e perguntar uma vez. As JDKs ficam
em `~/.local/share/jdkm/java/temurin-<versão>`. A troca também vale na hora nos
terminais que já carregaram a configuração.

O porquê de cada escolha está em [docs/arquitetura.md](docs/arquitetura.md).

## 3. O que já funciona e o que ainda falta

### Já funciona

| Comando | O que faz |
| --- | --- |
| `jdkm list` | Mostra a JDK padrão e a lista numerada das JDKs instaladas pelo jdkm |
| `jdkm update <n>` | Troca a JDK padrão para a de número n (apelido: `use`). Sem número, mostra a lista e pergunta |
| `jdkm download [n] [--dir <pasta>]` | Lista a Eclipse Temurin para o seu sistema pela API da Adoptium, marca com `*` as já instaladas, baixa, confere o SHA-256 e extrai |
| `jdkm --version` | Mostra a versão, o sistema e o caminho do executável |
| `jdkm --help` e `jdkm <comando> --help` | Ajuda geral e por comando |
| `jdkm uninstall [--dry-run]` | Desfaz tudo o que o jdkm fez, a partir do backup e do registro de mudanças |

E também:

- primeira configuração do `JAVA_HOME` e do `PATH` no primeiro `download`,
  perguntando antes se já existe um `JAVA_HOME` de outra JDK;
- backup do `JAVA_HOME` e do `PATH` antes da primeira mudança;
- travas de segurança antes de apagar qualquer coisa (veja
  [SECURITY.md](SECURITY.md));
- no Linux, configuração do bash, zsh, fish e ash, com cópia dos arquivos
  antes, e `uninstall` que os deixa como estavam;
- log diário, trava contra dois jdkm ao mesmo tempo, Ctrl+C limpo e códigos
  de saída para scripts;
- a prova de conceito da fase 0, `jdkm-poc.exe` (só no Windows).

### Ainda falta

- Os comandos `init`, `list-remote`, `current`, `remove`, `import`, `scan`,
  `forget`, `doctor`, `exec`, `alias` e `config install-root`. Eles aparecem
  na ajuda e respondem que chegam na fase 2.
- Outros fornecedores além da Temurin.
- Conferir a assinatura GPG da Adoptium (hoje só o SHA-256 é conferido).
- Corrigir sozinho o `PATH` do sistema quando outro `java.exe` vem antes. O
  jdkm já avisa; quem vai corrigir é o `doctor`.
- Instalador, entrada em "Aplicativos instalados", auto-remoção do
  `jdkm.exe` e assinatura digital do executável.
- Script de instalação no Linux.

A ordem das próximas fases está em [docs/roadmap.md](docs/roadmap.md).

---

## 4. Preparar o computador para compilar

Pule esta seção se você só quer o executável pronto (seção 7).

### 4.1. Instalar o Go

1. Abra https://go.dev/dl/ e baixe o instalador **`.msi`** para Windows
   (`windows-amd64`; em computador com processador ARM, `windows-arm64`).
2. Rode o instalador e aceite as opções padrão.
3. Feche e abra de novo o CMD (para ele enxergar o `PATH` novo) e confira:

   ```
   go version
   ```

   Deve aparecer algo como `go version go1.27.5 windows/amd64`.

Qualquer Go a partir do **1.21** serve. O `go.mod` pede o toolchain
**Go 1.27.5**: se o seu Go for mais antigo que isso, o próprio Go baixa essa
versão na primeira compilação (precisa de internet) e usa ela. Assim o
executável sai com as correções de segurança mais recentes da biblioteca padrão.

### 4.1.1. Instalar o Go no Linux ou no macOS

Baixe o pacote do seu sistema em
https://go.dev/dl/ e siga as instruções da própria página (no Linux,
extrair em `/usr/local/go` e pôr `/usr/local/go/bin` no `PATH`). O Go dos
pacotes da distribuição também serve, se for 1.21 ou mais novo:

```
sudo apt install golang-go        (Ubuntu e Debian)
sudo dnf install golang           (Fedora)
sudo apk add go                   (Alpine)
```

Esse `sudo` é para instalar o Go, não o jdkm. Confira com `go version`.

### 4.2. Instalar o Git (opcional)

O Git só é preciso para clonar o repositório (seção 5.1). No Windows, baixe
em https://git-scm.com/download/win e instale com as opções padrão. No
Linux, ele vem nos pacotes `git` da distribuição.

## 5. Baixar o código

O repositório é público: qualquer pessoa pode baixar o código, sem login.
(Isso não dá permissão de uso; veja a seção 15.)

### 5.1. Com o Git

No Windows:

```
cd %USERPROFILE%\Documents
git clone https://github.com/janon-igor/jdkm.git
cd jdkm
```

No Linux ou no macOS:

```
git clone https://github.com/janon-igor/jdkm.git
cd jdkm
```

### 5.2. Sem o Git

1. Abra https://github.com/janon-igor/jdkm.
2. Clique em **Code** → **Download ZIP**.
3. Extraia o zip (por exemplo, em `%USERPROFILE%\Documents\jdkm`) e abra o
   CMD, ou o terminal do Linux, nessa pasta.

## 6. Compilar

Todos os comandos abaixo rodam na pasta do código (a que tem o `go.mod`).

### 6.1. No Windows, com o script

```
scripts\build.cmd 0.2.0
```

O número no fim é a versão que o `jdkm --version` vai mostrar (sem ele, o
script usa `0.2.0`). No fim aparece:

```
Pronto: dist\jdkm.exe e dist\jdkm-poc.exe
```

O que o script faz, passo a passo:

1. vai para a pasta do projeto, de onde quer que você o rode;
2. cria a pasta `dist\`;
3. compila `cmd\jdkm` para Windows 64 bits (x64), sem compilador C
   (`CGO_ENABLED=0`), sem caminhos da sua máquina dentro do `.exe`
   (`-trimpath`) e com a versão gravada no executável;
4. compila a prova de conceito `cmd\jdkm-poc`.

O `jdkm.exe` tem uns 11 MB e o `jdkm-poc.exe`, uns 3 MB.

### 6.2. No Windows, comando por comando

O mesmo que o script faz, comando por comando, no CMD:

```
set CGO_ENABLED=0
set GOOS=windows
set GOARCH=amd64
go build -trimpath -ldflags "-s -w -X jdkm/internal/app.Version=0.2.0" -o dist\jdkm.exe .\cmd\jdkm
go build -trimpath -ldflags "-s -w" -o dist\jdkm-poc.exe .\cmd\jdkm-poc
```

- `-s -w` tira as informações de depuração e deixa o `.exe` menor.
- `-X jdkm/internal/app.Version=0.2.0` grava a versão. Sem isso, o
  `jdkm --version` mostra `0.2.0-dev`.
- Para processador ARM, troque `set GOARCH=amd64` por `set GOARCH=arm64`.

Para uma compilação rápida, só para experimentar:

```
go build -o jdkm.exe .\cmd\jdkm
```

### 6.3. No Linux ou no macOS

Para usar no próprio Linux, basta:

```
CGO_ENABLED=0 go build -o jdkm ./cmd/jdkm
./jdkm --version
```

O `CGO_ENABLED=0` faz um executável que não depende das bibliotecas do
sistema; o mesmo arquivo roda em Ubuntu, Debian, Fedora e Alpine.

Para gerar os executáveis de todos os sistemas de uma vez:

```
./scripts/build.sh 0.2.0
```

Isso cria em `dist/`:

| Arquivo | Para |
| --- | --- |
| `jdkm.exe` | Windows x64 |
| `jdkm-arm64.exe` | Windows ARM |
| `jdkm-poc.exe` | a prova de conceito do Windows |
| `jdkm-linux-x64.tar.gz` | Linux x64 |
| `jdkm-linux-arm64.tar.gz` | Linux ARM de 64 bits |
| `SHA256SUMS.txt` e `SHA256SUMS-linux.txt` | o SHA-256 de cada um |

Os do Linux vêm em `.tar.gz` para não perder a permissão de execução.

### 6.4. Conferir o executável

```
dist\jdkm.exe --version
```

Deve mostrar `Versão: 0.2.0` e `Compilado: windows/amd64`. No Linux,
`./jdkm --version` mostra `linux/amd64` ou `linux/arm64`.

Para ver o SHA-256 de um arquivo (e comparar com o `SHA256SUMS.txt`, quando
ele existir):

```
certutil -hashfile dist\jdkm.exe SHA256
```

No Linux, dentro da pasta dos arquivos: `sha256sum -c SHA256SUMS-linux.txt`.

## 7. Pegar o executável pronto, sem compilar

Toda vez que um envio para o GitHub passa nos testes, o CI compila os
executáveis. Para baixar, é preciso estar com a sua conta do GitHub aberta:

1. No repositório, abra a aba **Actions**.
2. Clique na execução mais recente do fluxo **ci** com o sinal verde.
3. No fim da página, em **Artifacts**, baixe **jdkm-windows** ou
   **jdkm-linux**.
4. Extraia o zip. No do Windows estão `jdkm.exe`, `jdkm-arm64.exe`,
   `jdkm-poc.exe` e `SHA256SUMS.txt`. No do Linux, `jdkm-linux-x64.tar.gz`,
   `jdkm-linux-arm64.tar.gz` e `SHA256SUMS-linux.txt`; os próximos passos
   estão em [docs/linux.md](docs/linux.md#instalar).

O GitHub apaga esses arquivos depois de 90 dias (o padrão dele).

O executável do Windows ainda não é assinado digitalmente. Ao abrir, o Windows pode
mostrar o aviso do SmartScreen; em uma máquina de teste, use **Mais
informações** → **Executar assim mesmo**.

---

## 8. Rodar os testes automáticos

Os testes não mexem no seu `JAVA_HOME`, no `PATH`, no registro nem na pasta
de programas: eles simulam essas partes dentro de pastas temporárias, que
são apagadas no fim. Por isso podem rodar no seu computador normal.

### 8.1. Todos os testes

Na pasta do código:

```
go test ./...
```

O resultado esperado é uma linha `ok` por pacote, por exemplo:

```
ok      jdkm/internal/app        2.999s
ok      jdkm/internal/catalog    0.033s
ok      jdkm/internal/envsetup   1.075s
...
```

Pacotes sem testes aparecem com `[no test files]`, e isso é normal. Se
algum teste falhar, aparece `FAIL` com o nome do teste e o motivo.

### 8.2. Ver cada teste

```
go test -v ./...
```

### 8.3. Rodar um teste ou um pacote só

```
go test -v ./internal/platform
go test -v -run TestFullFlow ./internal/app
```

`-run` aceita parte do nome do teste.

### 8.4. Rodar de novo sem usar o resultado guardado

O Go guarda o resultado de testes que já passaram e mostra `(cached)`. Para
forçar a rodar de novo:

```
go test -count=1 ./...
```

### 8.5. Conferir o código antes de enviar

```
go vet ./...
```

### 8.6. O que os testes cobrem

| Pacote | O que testa |
| --- | --- |
| Telas do Windows (`internal/app/telas_test.go`) | As telas de todos os comandos, linha por linha, contra um arquivo de referência gravado antes da versão para Linux |
| Linux (`internal/app/linux_test.go`) | O fluxo completo numa conta simulada, recusa de mudar arquivos, `JAVA_HOME` de outra JDK, Alpine, JDK que não roda, sudo, pastas do sistema, cancelamento e falta de certificados |
| `internal/app` | O fluxo completo com um servidor falso no lugar da API da Adoptium: primeiro `download` numa máquina sem Java, segundo `download`, `list`, `update` (com número, sem número, repetido, inválido), `uninstall --dry-run`, `uninstall` cancelado e de verdade. Também: `JAVA_HOME` de outra JDK (não e depois sim), checksum errado, administrador negado, banco adulterado apontando para a pasta do Windows, ajuda e versão sem criar pastas, e o auxiliar de administrador recusando destinos fora da base |
| `internal/platform` | No Linux: reconhecimento do Alpine, pastas, terminal da conta, sudo e pasta de rede. No Windows: pastas lidas do Windows, junction com espaço e acento no nome, trava exclusiva, arquivo travado contra escrita, disco local, pasta de rede e espaço livre |
| `internal/installer` | Zip com `..`, caminho absoluto, letra de disco, atalho, nomes repetidos, nome terminado em ponto ou espaço, limites de tamanho; `.tar.gz` com permissão de execução, links que saem da JDK e outros tipos recusados; download com checksum errado, Ctrl+C no meio e redirecionamento para outro domínio |
| `internal/safety` | JDK sem marcador, pasta do Windows, pasta fora da base, atalho no lugar da JDK, atalho dentro da JDK apontando para fora, arquivo somente leitura |
| `internal/envsetup` | Configuração e restauração do `JAVA_HOME` e do `PATH`, usuário que mudou o `JAVA_HOME` depois, conflito com o `javapath` da Oracle. No Linux: escolha dos arquivos de cada terminal, abertura do bash, zsh, fish, dash e ash instalados na máquina, e arquivos idênticos depois de desfazer |
| `internal/switcher` | Troca da junction e recusa quando `current` é uma pasta de verdade |
| `internal/catalog`, `jdkinfo`, `layout`, `store` | Leitura da API, versões (`21.0.5+11`, `1.8.0_432`, `8u432`), arquivo `release`, pastas proibidas e banco |

Os testes do Windows rodam também no Linux, com um link simbólico no lugar da
junction. No Windows, usam junctions de verdade.

### 8.7. Testes no GitHub (CI)

O arquivo `.github/workflows/ci.yml` roda a cada envio:

| Job | O que faz |
| --- | --- |
| `test (windows-2022)` e `test (windows-2025)` | `go vet` e `go test -v` no Windows |
| `test (ubuntu-latest)` e `test (ubuntu-24.04-arm)` | `go vet` e `go test -race` (procura acessos simultâneos à memória), em x64 e ARM |
| `distros (<imagem>, <máquina>)` | Só nos pull requests e no `main`: [scripts/teste-conteiner.sh](scripts/teste-conteiner.sh) em Ubuntu, Debian, Fedora e Alpine, em x64 e ARM, com JDKs de verdade |
| `vulncheck` | `govulncheck` analisando o código para Linux e para Windows |
| `build` | Roda `scripts/build.sh` e publica os executáveis em **Artifacts** |

O `build` só roda se os outros passarem. Os resultados ficam na aba
**Actions** do repositório.

### 8.8. Ver as telas do Windows sem Windows (modo de simulação)

Com a variável `JDKM_DEV_ROOT`, o jdkm compilado para Linux **imita o
Windows** dentro de uma pasta: as pastas do Windows viram subpastas, o
registro vira um arquivo JSON e a junction vira um link simbólico. Serve para
ver as telas e depurar, não para gerenciar JDKs. No macOS, o jdkm só tem esse
modo.

```
JDKM_DEV_ROOT=/tmp/jdkm-sim go run ./cmd/jdkm --help
JDKM_DEV_ROOT=/tmp/jdkm-sim go run ./cmd/jdkm list
```

No macOS, sem `JDKM_DEV_ROOT`, a simulação fica em `~/.jdkm-dev`. Nada fora
dessa pasta é tocado. O `download` nesse modo baixa JDKs **para Windows**: a troca com
`update` acontece dentro da simulação, mas o `java` baixado não roda no
Linux, e o jdkm avisa que não conseguiu confirmar o `java -version`. Apague
a pasta quando terminar:

```
rm -r /tmp/jdkm-sim
```

---

## 9. Testar à mão

Esta seção é do Windows. O roteiro do Linux está em
[docs/linux.md](docs/linux.md#teste-à-mão).

### 9.1. Preparar uma máquina de teste

O jdkm muda o `JAVA_HOME` e o `PATH` do usuário e grava na pasta de
programas. Teste numa máquina separada:

- **Área Restrita do Windows (Windows Sandbox)**, nas edições Pro,
  Enterprise e Education. Tudo o que acontece nela some quando ela fecha.
  Para ligar: menu Iniciar → "Ativar ou desativar recursos do Windows" →
  marque **Área Restrita do Windows** → OK → reinicie. Depois abra
  "Área Restrita do Windows" pelo menu Iniciar.
- **Máquina virtual** (Hyper-V, VirtualBox ou VMware), se o seu Windows for
  Home. Numa máquina virtual com um usuário comum (não administrador), a
  janela do UAC aparece de verdade.

Na Sandbox o usuário já é administrador, então o UAC pode não aparecer. Para
testar o UAC, use a máquina virtual.

Copie o `jdkm.exe` e o `jdkm-poc.exe` para dentro da máquina de teste
(na Sandbox, copiar e colar do seu Windows funciona), por exemplo para
`C:\tools\jdkm\`.

### 9.2. Fase 0: a junction troca o java numa janela já aberta

Este é o teste mais importante: ele prova a ideia em que o jdkm inteiro se
apoia. O `jdkm-poc` não mexe no registro; as variáveis valem só para a
janela de teste.

1. Na máquina de teste, abra https://adoptium.net e baixe dois **zips**
   (não o `.msi`) da Temurin para Windows x64, por exemplo a JDK 21 e a
   JDK 25.
2. Extraia em `C:\poc\jdk21` e `C:\poc\jdk25`, de modo que exista
   `C:\poc\jdk21\bin\java.exe` (se o zip criar uma pasta a mais, como
   `jdk-21.0.5+11`, mova o conteúdo dela para cima ou ajuste o caminho).
3. Abra o CMD (**janela A**) em `C:\tools\jdkm` e rode:

   ```
   jdkm-poc link C:\poc\jdk21
   jdkm-poc env
   ```

4. O `env` mostra duas linhas `set`. Copie e cole as duas na janela A.
5. Ainda na janela A:

   ```
   java -version
   ```

   Deve mostrar a **21**.
6. Abra outra janela do CMD (**janela B**) em `C:\tools\jdkm` e rode:

   ```
   jdkm-poc link C:\poc\jdk25
   ```

7. Volte para a **janela A**, sem fechar nem abrir outra, e rode de novo:

   ```
   java -version
   ```

   **Deve mostrar a 25.** Se mostrar, a fase 0 está confirmada.
8. Para limpar: `jdkm-poc clean`. Ele apaga só a junction, nunca as JDKs.

### 9.3. Fase 1: os comandos do jdkm

Faça na ordem; cada passo usa o anterior.

1. **Ajuda e lista vazia.** No CMD, em `C:\tools\jdkm`:

   ```
   jdkm --help
   jdkm --version
   jdkm list
   ```

   O `list` deve dizer "Nenhuma JDK instalada pelo jdkm ainda."

2. **Primeiro download.**

   ```
   jdkm download
   ```

   Escolha o número da 21. Em `Instalar em [...]`, aperte Enter para
   aceitar a pasta sugerida. Confirme o UAC, se aparecer. O fim esperado:

   ```
    [OK] Temurin 21.0.5 instalada e definida como JDK padrão.
    [!] Abra uma nova janela do CMD para ela enxergar o JAVA_HOME e o PATH.
   ```

   (o número da versão pode ser mais novo que o deste exemplo).

3. **Conferir numa janela nova.** Abra uma nova janela do CMD:

   ```
   echo %JAVA_HOME%
   java -version
   ```

   O `JAVA_HOME` deve ser `C:\Users\<você>\AppData\Local\jdkm\current`, e
   o java, a 21.

4. **Segundo download e troca.** Na mesma janela:

   ```
   jdkm download
   ```

   Escolha a 25 e aceite a pasta. Agora a mensagem é só "instalada", com o
   número para usar. Depois:

   ```
   jdkm list
   jdkm update 2
   java -version
   ```

   O `java -version` deve mostrar a 25 **sem abrir janela nova**.

5. **Erros esperados.**

   ```
   jdkm update 9
   jdkm update abc
   ```

   Os dois devem mostrar `[ERRO]` com a explicação. Rode `jdkm download` e
   aperte Enter sem número: deve cancelar sem baixar nada.

6. **Ctrl+C no meio do download.** Rode `jdkm download`, escolha uma versão
   que você não tem e aperte Ctrl+C enquanto a barra anda. Depois confira
   que a pasta de cache ficou vazia:

   ```
   dir %LOCALAPPDATA%\jdkm\cache
   ```

7. **Trava de execução.** Rode `jdkm download` numa janela e, enquanto ele
   baixa, `jdkm update 1` em outra. A segunda deve avisar que outro jdkm
   está em execução, esperar até 10 segundos e sair com erro se o primeiro
   ainda não tiver terminado.

8. **Desinstalar.**

   ```
   jdkm uninstall --dry-run
   ```

   Mostra o que seria feito, sem mudar nada. Depois:

   ```
   jdkm uninstall
   ```

   Responda `s`. Numa **nova janela**:

   ```
   echo %JAVA_HOME%
   ```

   Deve mostrar o próprio texto `%JAVA_HOME%` (a variável sumiu). As pastas
   `C:\Program Files\jdkm` e `%LOCALAPPDATA%\jdkm` não devem existir. O
   `jdkm.exe` continua em `C:\tools\jdkm`; ele não se apaga sozinho nesta
   versão.

9. **Com um JAVA_HOME que já existia.**

   ```
   setx JAVA_HOME C:\poc\jdk21
   ```

   Abra uma nova janela e rode `jdkm download`. Quando ele perguntar
   "Deixar o jdkm cuidar do JAVA_HOME e do PATH?", responda `N`. Depois
   rode `jdkm update 1` e responda `s`. Por fim, `jdkm uninstall` e `s`.
   Numa nova janela, `echo %JAVA_HOME%` deve mostrar `C:\poc\jdk21` de novo.

10. **Se algo der errado**, o log do dia está em
    `%LOCALAPPDATA%\jdkm\logs\jdkm-AAAA-MM-DD.log`. Para ver o mesmo
    detalhe na tela, rode o comando com `--verbose`.

---

## 10. Usar o jdkm

### 10.1. Onde deixar o executável

No Linux, siga [docs/linux.md](docs/linux.md#instalar). No Windows:

Nesta versão ainda não há instalador. Guarde o `jdkm.exe` numa pasta sua,
por exemplo `C:\tools\jdkm`, e rode de lá. Para chamar `jdkm` de qualquer
pasta, acrescente essa pasta ao `PATH` do usuário em "Editar as variáveis
de ambiente para sua conta". O jdkm não faz isso sozinho.

### 10.2. Comandos

```
jdkm list                       lista as JDKs instaladas, numeradas
jdkm update 2                   troca a JDK padrão para a número 2
jdkm update                     mostra a lista e pergunta o número
jdkm download                   lista as versões, pergunta o número e a pasta
jdkm download 1 --dir D:\jdks\temurin-25   sem perguntar a pasta (scripts)
jdkm --version                  versão do jdkm
jdkm --help                     ajuda geral
jdkm update --help              ajuda de um comando
jdkm uninstall --dry-run        mostra o que a desinstalação faria
jdkm uninstall                  desfaz tudo o que o jdkm fez
```

Opções que valem para todos: `--no-header` (sem cabeçalho), `--verbose`
(mostra o log na tela) e `--no-color` (sem cores).

### 10.3. Códigos de saída (para scripts)

| Código | Significado |
| --- | --- |
| 0 | sucesso |
| 1 | erro geral (inclui outro jdkm em execução por mais de 10 segundos) |
| 2 | comando, opção ou número inválido |
| 3 | sem conexão ou servidor fora do ar |
| 4 | permissão de administrador negada (só no Windows) |
| 5 | falha na verificação de checksum, ou endereço fora da lista oficial |
| 6 | cancelado pelo usuário |

Telas e detalhes de cada comando: [docs/comandos.md](docs/comandos.md).

## 11. Onde o jdkm guarda as coisas

No Windows (para o Linux, veja
[docs/linux.md](docs/linux.md#onde-o-jdkm-guarda-as-coisas)):

| Caminho | O que é |
| --- | --- |
| `<pasta de programas>\jdkm\java\temurin-<versão>\` | Cada JDK instalada, com um arquivo `.jdkm` que marca que ela é do jdkm |
| `%LOCALAPPDATA%\jdkm\current` | A junction que aponta para a JDK padrão |
| `%LOCALAPPDATA%\jdkm\jdkm.db` | Banco SQLite: JDKs, configurações, histórico de trocas e registro de mudanças |
| `%LOCALAPPDATA%\jdkm\backup\` | `backup.json` (o `JAVA_HOME` e o `PATH` de antes) e `changes.log` (cópia em texto das mudanças) |
| `%LOCALAPPDATA%\jdkm\cache\` | Zips baixados (apagados depois de instalar) |
| `%LOCALAPPDATA%\jdkm\logs\` | Um log por dia, apagado depois de 30 dias |

No registro do Windows, o jdkm só mexe nas variáveis `JAVA_HOME` e `Path`
do **usuário** (`HKCU\Environment`).

## 12. Problemas comuns

No Windows e ao compilar (para o Linux, veja
[docs/linux.md](docs/linux.md#problemas-comuns)):

| O que aparece | O que fazer |
| --- | --- |
| `[!] O java que o PATH encontra primeiro não é o do jdkm` | Outro `java.exe` está no `PATH` do sistema, que vem antes do `PATH` do usuário (é comum o atalho da Oracle em `...\Oracle\Java\javapath`). Tire essa pasta do `PATH` do sistema em "Editar as variáveis de ambiente do sistema" (pede administrador). O `doctor`, que vai fazer isso sozinho, chega na fase 2 |
| `java -version` não mudou depois do primeiro `download` | É esperado nas janelas que já estavam abertas antes da primeira configuração. Abra uma nova janela do CMD. Das próximas trocas em diante, não precisa |
| `[ERRO] A permissão de administrador foi negada` | Confirme o UAC, ou instale numa pasta sua, sem administrador: `jdkm download --dir %LOCALAPPDATA%\jdkm\java\temurin-25` |
| `[ERRO] Não consegui falar com o servidor da Adoptium` | Confira a internet. Em rede de empresa com proxy, defina `HTTPS_PROXY` antes de rodar |
| `[!] Outro jdkm está em execução` | Espere o outro terminar e rode de novo |
| O SmartScreen bloqueia o `.exe` | O executável ainda não é assinado. Em máquina de teste, use "Mais informações" → "Executar assim mesmo" |
| `go: downloading go1.27.5` na primeira compilação | Normal: o Go está baixando o toolchain que o projeto pede |

## 13. Estrutura do código

```
cmd/jdkm/            executável principal
cmd/jdkm-poc/        prova de conceito da fase 0
internal/app/        comandos, cabeçalho e o processo auxiliar de administrador
internal/platform/   tudo que depende do sistema: Windows (pastas, registro,
                     junction, UAC), Linux (pastas, terminal, Alpine, sudo) e
                     um Windows simulado para testes
internal/layout/     caminhos do app e lista de pastas proibidas
internal/switcher/   troca do atalho current
internal/envsetup/   JAVA_HOME, PATH, backup, conflitos e restauração: no
                     registro do Windows ou nos arquivos do terminal do Linux
internal/catalog/    API da Adoptium
internal/netx/       cliente HTTP: só HTTPS e só domínios oficiais
internal/installer/  download com SHA-256, extração segura do zip e do tar.gz,
                     marcador .jdkm
internal/safety/     travas antes de apagar e remoção que não segue atalhos
internal/store/      banco SQLite
internal/jdkinfo/    leitura do arquivo release e comparação de versões
internal/javaexec/   roda java -version pelo caminho completo
internal/logx/       log diário
internal/ui/         saída no padrão [OK], [!] e [ERRO]
scripts/             build.cmd (Windows), build.sh (Linux e macOS) e os testes
                     do Linux com JDKs de verdade
docs/                documentação detalhada
```

## 14. Documentação detalhada

| Documento | Conteúdo |
| --- | --- |
| [docs/arquitetura.md](docs/arquitetura.md) | As decisões do projeto e o porquê de cada uma: junction, `JAVA_HOME` fixo, Go, pastas lidas do Windows, administrador só na extração, banco, backup e desinstalação |
| [docs/comandos.md](docs/comandos.md) | Cada comando em detalhe, opções, log e trava |
| [docs/testes.md](docs/testes.md) | Os testes automáticos e o roteiro de teste à mão |
| [docs/roadmap.md](docs/roadmap.md) | As fases 0 a 4, as fases do Linux e o que está pendente |
| [docs/linux.md](docs/linux.md) | O jdkm no Linux: instalar, usar, terminais, contêineres, limites, problemas comuns e roteiro de teste |
| [SECURITY.md](SECURITY.md) | As regras de segurança e como reportar uma falha |
| [CHANGELOG.md](CHANGELOG.md) | O que mudou em cada versão |

## 15. Licença

Ainda não há licença escolhida. Até existir um arquivo `LICENSE`, ninguém
além do autor tem permissão de usar, copiar ou distribuir o código.
