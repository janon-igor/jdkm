# jdkm

Gerenciador de versões do Java JDK para Windows, só de linha de comando, no
estilo do [nvm-windows](https://github.com/coreybutler/nvm-windows). Escrito
em Go, gera um `jdkm.exe` único, sem depender de Java nem de nenhum runtime
instalado.

```
C:\> jdkm list
 jdkm 0.1.0
 JDK padrão: Temurin 21.0.5 (x64)
 ------------------------------------------------------------
     Nº  Fornecedor  Versão    Pasta
   >  1  Temurin     21.0.5    ...\temurin-21.0.5   (padrão)
      2  Temurin     25.0.1    ...\temurin-25.0.1

C:\> jdkm update 2
 ...
 Trocando para 2 - Temurin 25.0.1 ...
 [OK] JDK padrão agora: Temurin 25.0.1 (x64)
```

> **Estado do projeto:** versão 0.1.0, em desenvolvimento. As fases 0 e 1 do
> plano estão escritas e têm testes automáticos. O código ainda não foi
> testado à mão num Windows de verdade: o primeiro teste em Windows é o do
> CI (`.github/workflows/ci.yml`) e o roteiro manual está em
> [docs/testes.md](docs/testes.md). Não use na sua máquina de trabalho antes
> desse teste.

## Como funciona, em uma frase

O `JAVA_HOME` do usuário aponta, uma vez só, para uma junction do NTFS em
`%LOCALAPPDATA%\jdkm\current`, e o `PATH` do usuário recebe
`%JAVA_HOME%\bin`. Trocar de JDK é só reapontar essa junction: não pede
administrador, não muda nenhuma variável e vale na hora, até nas janelas do
CMD que já estavam abertas.

Os motivos de cada escolha estão em [docs/arquitetura.md](docs/arquitetura.md).

## O que já funciona (versão 0.1.0)

| Comando | O que faz |
| --- | --- |
| `jdkm list` | Mostra a JDK padrão e a lista numerada das JDKs instaladas pelo jdkm |
| `jdkm update <n>` | Troca a JDK padrão para a de número n (apelido: `use`). Sem número, mostra a lista e pergunta |
| `jdkm download [n] [--dir <pasta>]` | Lista a Eclipse Temurin para Windows pela API da Adoptium, marca com `*` as já instaladas, baixa, confere o SHA-256 e extrai |
| `jdkm --version` | Versão, sistema e caminho do executável |
| `jdkm --help` e `jdkm <comando> --help` | Ajuda geral e por comando |
| `jdkm uninstall [--dry-run]` | Desfaz tudo o que o jdkm fez, a partir do backup e do registro de mudanças |

Opções gerais: `--no-header`, `--verbose` e `--no-color`. Detalhes, telas e
códigos de saída em [docs/comandos.md](docs/comandos.md).

Também já estão prontos:

- a primeira configuração do `JAVA_HOME` e do `PATH` no primeiro `download`,
  perguntando antes se já existe um `JAVA_HOME` de outra JDK;
- a pasta das JDKs lida do Windows (pasta de programas + `\jdkm\java`),
  editável na hora de instalar, com administrador pedido só para extrair;
- backup do `JAVA_HOME` e do `PATH` antes da primeira mudança e `uninstall`
  que restaura só o que é do jdkm;
- as travas de segurança descritas em [SECURITY.md](SECURITY.md);
- log diário, trava contra dois jdkm ao mesmo tempo, Ctrl+C limpo e códigos
  de saída para scripts.

A fase 0 do plano, a prova de conceito da junction, também está no
repositório: `cmd/jdkm-poc`.

## O que ainda não existe

- Os comandos `init`, `list-remote`, `current`, `remove`, `import`, `scan`,
  `forget`, `doctor`, `exec`, `alias` e `config install-root`. Eles aparecem
  na ajuda e respondem que chegam na fase 2.
- Outros fornecedores além da Temurin.
- Conferir a assinatura GPG da Adoptium (hoje só o SHA-256 é conferido).
- Corrigir sozinho o `PATH` do sistema quando outro `java.exe` vem antes. O
  jdkm já avisa; a correção é do `doctor`.
- Instalador, entrada em "Aplicativos instalados", auto-remoção do
  `jdkm.exe` no `uninstall` e assinatura Authenticode do executável.

A ordem de tudo isso está em [docs/roadmap.md](docs/roadmap.md).

## Compilar

Precisa do Go 1.26 ou mais novo. O `go.mod` pede o toolchain Go 1.27.5, que o
Go baixa sozinho, para os executáveis saírem com as correções de segurança
da biblioteca padrão.

```
scripts\build.cmd 0.1.0          (no Windows)
./scripts/build.sh 0.1.0         (no Linux ou macOS, compila para Windows)
```

Os executáveis saem em `dist\`: `jdkm.exe` (x64), `jdkm-poc.exe` e, no
`build.sh`, também `jdkm-arm64.exe` e o `SHA256SUMS.txt`. Quando os testes
passam, o CI também gera esses arquivos, na aba Actions, como artefato
`jdkm-windows`.

## Testar

```
go test ./...
```

Fora do Windows, os testes usam uma plataforma simulada; no Windows, usam
junctions de verdade. O roteiro de teste manual, para fazer na Área
Restrita do Windows (Windows Sandbox) ou numa máquina virtual, está em
[docs/testes.md](docs/testes.md).

## Estrutura do código

```
cmd/jdkm/            executável principal
cmd/jdkm-poc/        prova de conceito da fase 0
internal/app/        comandos, cabeçalho e o processo auxiliar de administrador
internal/platform/   tudo que depende do Windows (Known Folders, registro,
                     junction, UAC, trava, console) e uma versão simulada
                     para testes
internal/layout/     caminhos do app e lista de pastas proibidas
internal/switcher/   troca da junction current
internal/envsetup/   JAVA_HOME, PATH, backup, conflitos e restauração
internal/catalog/    API da Adoptium
internal/netx/       cliente HTTP: só HTTPS e só domínios oficiais
internal/installer/  download com SHA-256, extração segura do zip, marcador .jdkm
internal/safety/     travas antes de apagar e remoção que não segue atalhos
internal/store/      banco SQLite
internal/jdkinfo/    leitura do arquivo release e comparação de versões
internal/javaexec/   roda java -version pelo caminho completo
internal/logx/       log diário
internal/ui/         saída no padrão [OK], [!] e [ERRO]
docs/                arquitetura, comandos, testes e roadmap
```

## Licença

Ainda não há licença escolhida. Até existir um arquivo `LICENSE`, ninguém
além do autor tem permissão de usar, copiar ou distribuir o código.
