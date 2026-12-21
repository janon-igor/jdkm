# Roadmap

| Fase | Conteúdo | Estado |
| --- | --- | --- |
| 0 | Prova de conceito: criar e trocar a junction em Go e confirmar que `java -version` muda num terminal já aberto (`cmd/jdkm-poc`) | código pronto; falta o teste num Windows de verdade |
| 1 | `list`, `update`, `download`, `--version`, `--help` e `uninstall`, com primeira configuração, backup, segurança, log, trava, Ctrl+C e códigos de saída | código pronto e com testes automáticos; falta o teste manual no Windows |
| 2 | `init`, `list-remote`, `current`, `remove`, `import`, `scan`, `forget`, `doctor` (com a correção do PATH do sistema), `exec`, `alias` e `config install-root`. Com ela, a versão 1 está completa | não começou |
| 3 | `.java-version` por projeto, `update -` (voltar para a anterior), autocompletar no PowerShell, outros fornecedores pela foojay Disco API, cache do catálogo e `jdkm config proxy` | não começou |
| 4 | Instalador por usuário, winget, Scoop, assinatura Authenticode, entrada em "Aplicativos instalados" e auto-remoção no `uninstall` | não começou |

Fora do plano: interface gráfica, Linux e macOS (lá já existem o SDKMAN e
parecidos), gerenciar Maven ou Gradle, atualizar JDKs sozinho em segundo
plano.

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
