# Testes

## Testes automáticos

```
go test ./...
```

Os testes do Windows rodam também fora dele, com a plataforma simulada (veja
[arquitetura.md](arquitetura.md#plataforma-simulada-para-testes)). No
Windows, os mesmos testes usam junctions de verdade, e
`internal/platform/platform_windows_test.go` testa as APIs do Windows:
Known Folders, junction com espaço e acento no nome, trava, arquivo travado
contra escrita, disco local e espaço livre.

O que os testes cobrem:

| Área | Casos |
| --- | --- |
| Fluxo completo | `download` → `list` → `update` → `uninstall`, com um servidor falso no lugar da API da Adoptium e o auxiliar de administrador rodando como processo separado |
| JAVA_HOME | máquina sem Java; JAVA_HOME de outra JDK com resposta não e depois sim; restauração do valor de antes; usuário que mudou o JAVA_HOME depois |
| PATH | entrada adicionada uma vez só; `uninstall` tira só a entrada do jdkm e mantém o que o usuário acrescentou depois; conflito com o `javapath` da Oracle |
| Zip | `..`, caminho absoluto, letra de disco, atalho dentro do zip, nomes repetidos, nome terminado em ponto ou espaço, limite de tamanho e de entradas |
| Download | checksum errado, Ctrl+C no meio, redirecionamento para outro domínio, só HTTPS e só domínios oficiais |
| Remoção | banco adulterado apontando para a pasta do Windows, JDK sem marcador, pasta fora da base, atalho no lugar da pasta da JDK, atalho dentro da JDK apontando para fora, arquivo somente leitura |
| Auxiliar de administrador | recusa destino fora da base, checksum errado e remoção da pasta do Windows |
| Outros | versões (`21.0.5+11`, `1.8.0_432`, `8u432`), arquivo `release`, banco, trava exclusiva |

O CI (`.github/workflows/ci.yml`) roda os testes no Windows Server 2022,
no Windows Server 2025 e no Linux x64 e ARM (com `-race`), roda o
`govulncheck` e compila os executáveis.

## Telas do Windows

`TestTelasWindows` refaz as telas de todos os comandos e compara com
`internal/app/testdata/telas-windows.txt`, gravado antes da versão para Linux.
Depois de uma mudança de propósito numa tela, regrave o arquivo e confira a
diferença no `git diff`:

```
JDKM_GRAVAR_TELAS=1 go test -run TestTelasWindows ./internal/app
```

Para ver as telas de um teste: `JDKM_SHOW_OUTPUT=1 go test -v -run <teste>
./internal/app`.

## Testes no Linux

| Onde | O que confere |
| --- | --- |
| `internal/app/linux_test.go` | o fluxo completo numa conta simulada, com servidor falso |
| `internal/envsetup/terminal_linux_test.go` | os arquivos de cada terminal e a volta ao estado de antes; abre os terminais que existirem na máquina |
| `internal/platform/platform_linux_test.go` | Alpine, pastas, terminal da conta, sudo, pasta de rede e gravação segura |
| `internal/installer/targz_test.go` | permissões, links e arquivos maliciosos |
| `scripts/teste-linux.sh` | duas JDKs de verdade: baixar, abrir cada terminal nos modos comum e de login, trocar num terminal já aberto, abrir outro programa pelo Java e desinstalar |
| `scripts/teste-conteiner.sh <imagem>` | tudo isso num contêiner da distribuição, com um usuário comum e como root |

O CI roda o `teste-conteiner.sh` em Ubuntu 24.04, Debian 13, Fedora 43 e
Alpine 3.22, em x64 e ARM, nos pull requests, no `main` e nos envios com `[distros]` na
mensagem do commit. São uns 600 MB de download por item.

O roteiro de teste à mão está em [linux.md](linux.md#teste-à-mão).

## Teste manual no Windows

Faça numa máquina de teste, não na de trabalho, porque o jdkm muda o
`JAVA_HOME` e o `PATH`. A **Área Restrita do Windows** (Windows Sandbox, nas
edições Pro e Enterprise) serve, e tudo o que acontece nela some quando ela
fecha. Para ligar: "Ativar ou desativar recursos do Windows" → "Área
Restrita do Windows" → reiniciar. No Windows Home, use uma máquina virtual.

Copie `jdkm.exe` e `jdkm-poc.exe` para dentro da Sandbox (copiar e colar
funciona). O executável ainda não é assinado; se o SmartScreen avisar, use
"Mais informações" → "Executar assim mesmo".

Na Sandbox o usuário já é administrador, então o UAC pode não aparecer.
Numa máquina virtual com um usuário comum, a confirmação aparece na extração
e no `uninstall`.

### Fase 0: a junction troca o java numa janela já aberta

1. Na Sandbox, baixe dois zips da Temurin em https://adoptium.net (por
   exemplo, JDK 21 e JDK 25, Windows x64, `.zip`) e extraia em
   `C:\poc\jdk21` e `C:\poc\jdk25`, de modo que exista
   `C:\poc\jdk21\bin\java.exe`.
2. Abra o CMD (janela A) na pasta do `jdkm-poc.exe` e rode:
   ```
   jdkm-poc link C:\poc\jdk21
   jdkm-poc env
   ```
3. Cole na janela A as duas linhas `set` que o `env` mostrou. Elas valem só
   para essa janela. Rode `java -version`: deve mostrar a 21.
4. Abra outra janela (B) e rode `jdkm-poc link C:\poc\jdk25`.
5. Volte para a janela A, sem fechar, e rode `java -version`: **deve
   mostrar a 25**. Esse é o resultado que a fase 0 precisa provar.
6. Para limpar: `jdkm-poc clean` (apaga só a junction, nunca as JDKs).

### Fase 1: os comandos

1. Copie `jdkm.exe` para, por exemplo, `C:\tools\jdkm\` e abra o CMD nessa
   pasta.
2. `jdkm --help` e `jdkm list` (deve dizer que não há JDK).
3. `jdkm download`, escolha a 21, aceite a pasta sugerida com Enter e
   confirme o UAC se aparecer. Deve terminar com "instalada e definida como
   JDK padrão".
4. Abra **uma nova janela** do CMD e rode `echo %JAVA_HOME%` e
   `java -version`: deve ser a 21.
5. `jdkm download` de novo, escolha a 25. Depois `jdkm list`,
   `jdkm update 2` e, na janela que já estava aberta, `java -version`: deve
   ser a 25, sem abrir janela nova.
6. Teste os erros: `jdkm update 9`, `jdkm update abc`, `jdkm download` com
   Enter vazio, e Ctrl+C no meio de um download (depois confira que
   `%LOCALAPPDATA%\jdkm\cache` ficou vazio).
7. Teste a trava: rode `jdkm download` numa janela e, enquanto ele baixa,
   `jdkm update 1` em outra. A segunda deve avisar que outro jdkm está em
   execução, esperar até 10 segundos e sair com erro se o download ainda
   não tiver terminado.
8. `jdkm uninstall --dry-run`, depois `jdkm uninstall` e responda `s`. Numa
   nova janela, `echo %JAVA_HOME%` deve mostrar o próprio texto
   `%JAVA_HOME%` (a variável sumiu), e as pastas
   `C:\Program Files\jdkm` e `%LOCALAPPDATA%\jdkm` não devem existir.
9. Teste com um `JAVA_HOME` que já existe: `setx JAVA_HOME C:\poc\jdk21`,
   abra nova janela, rode `jdkm download`, responda `N` na pergunta; depois
   `jdkm update 1` e responda `s`; por fim `jdkm uninstall`. O `JAVA_HOME`
   deve voltar a `C:\poc\jdk21`.
10. Se algo der errado, o log do dia está em `%LOCALAPPDATA%\jdkm\logs`.

Para rodar os testes automáticos no Windows, instale o Go
(https://go.dev/dl/) e rode `go test ./...` na pasta do código.
