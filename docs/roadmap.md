# Roadmap

Fases do Windows:

| Fase | Conteúdo | Estado |
| --- | --- | --- |
| 0 | Prova de conceito: criar e trocar a junction em Go e confirmar que `java -version` muda num terminal já aberto (`cmd/jdkm-poc`) | código pronto; falta o teste num Windows de verdade |
| 1 | `list`, `update`, `download`, `--version`, `--help` e `uninstall`, com primeira configuração, backup, segurança, log, trava, Ctrl+C e códigos de saída | código pronto e com testes automáticos; falta o teste manual no Windows |
| 2 | `init`, `list-remote`, `current`, `remove`, `import`, `scan`, `forget`, `doctor` (com a correção do PATH do sistema), `exec`, `alias` e `config install-root`. Com ela, a versão 1 está completa | não começou |
| 3 | `.java-version` por projeto, `update -` (voltar para a anterior), autocompletar no PowerShell, outros fornecedores pela foojay Disco API, cache do catálogo e `jdkm config proxy` | não começou |
| 4 | Instalador por usuário, winget, Scoop, assinatura Authenticode, entrada em "Aplicativos instalados" e auto-remoção no `uninstall` | não começou |

## Linux

Ubuntu, Debian, Fedora e Alpine, em x64 e ARM, nos terminais bash, zsh, fish e
ash, sem sudo. Como funciona: [linux.md](linux.md).

| Fase | Conteúdo | Estado |
| --- | --- | --- |
| L0 | Separar no código o que é de cada sistema, sem mudar nada no Windows | pronta |
| L1 | `list`, `update`, `download`, `--version` e `--help` | pronta |
| L2 | Primeira configuração nos quatro terminais, backup, conflitos e `uninstall` | pronta |
| L3 | Pacotes x64 e ARM com SHA-256, documentação e roteiro de teste à mão | falta seguir o roteiro numa máquina de verdade |
| L4 | Script de instalação e, se alguém precisar, `/opt` com sudo | não começou |

Ordem prevista:

| Ordem | O que | Vale para |
| --- | --- | --- |
| 1 | Teste à mão das fases 0 e 1 | Windows |
| 2 | Teste à mão da L3 | Linux |
| 3 | Fase 2: os 11 comandos que faltam | os dois |
| 4 | Fase 3: conforto | os dois |
| 5 | Fase 4 e L4: instaladores e distribuição | cada um com o seu |

Fora do plano: interface gráfica, macOS, gerenciar Maven ou Gradle, atualizar
JDKs sozinho em segundo plano.

## Pendências de segurança antes de uma versão pública

- Conferir a assinatura GPG (`.sig`) que a Adoptium publica junto de cada
  JDK, com a chave pública dela embutida no app. Hoje o jdkm confere só o
  SHA-256 que a API informa.
- Assinar o `jdkm.exe` (Authenticode) e publicar os checksums de cada
  versão.

## Decisões em aberto

- Se o `import` deve copiar a JDK para `\jdkm\java` ou só registrá-la onde
  está (o plano diz só registrar). Fica para a fase 2.
- Licença do código.
