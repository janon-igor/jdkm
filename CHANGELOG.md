# Mudanças

## 0.2.0 (em desenvolvimento)

O jdkm passa a funcionar no Linux: Ubuntu, Debian, Fedora e Alpine, em x64 e
ARM, sem sudo.

- Os mesmos comandos do Windows, com a Temurin para Linux e a própria do
  Alpine.
- `JAVA_HOME` e `PATH` configurados no bash, zsh, fish e ash, depois de mostrar
  os arquivos e perguntar uma vez. O `uninstall` deixa os arquivos como
  estavam.
- Extração do `.tar.gz` com permissão de execução e só links para dentro da
  JDK.
- Pacotes `jdkm-linux-x64.tar.gz` e `jdkm-linux-arm64.tar.gz`.
- CI com JDKs de verdade nas quatro distribuições, em x64 e ARM.

No Windows, nenhuma tela muda, com uma correção: a linha "java -version
confirma" mostrava um aviso do Java no lugar da versão quando a variável
`JAVA_TOOL_OPTIONS` existia.

Ainda não testada à mão, nem no Windows nem no Linux.

## 0.1.0 (em desenvolvimento)

Primeira versão do código, com as fases 0 e 1 do plano.

- Prova de conceito da junction (`jdkm-poc`).
- Comandos `list`, `update` (apelido `use`), `download`, `--version`,
  `--help` e `uninstall`.
- Primeira configuração do `JAVA_HOME` e do `PATH` do usuário, com backup.
- Download da Eclipse Temurin pela API da Adoptium, com SHA-256 e extração
  segura do zip.
- Processo auxiliar de administrador só para extrair e apagar na pasta de
  programas.
- Log diário, trava de execução única, Ctrl+C limpo, códigos de saída,
  `--no-header`, `--verbose` e `--no-color`.
- Testes automáticos e CI no Windows e no Linux.
- Documentação: sistemas operacionais atendidos, quando é preciso
  administrador ou sudo, guia passo a passo e o plano do Linux
  (`docs/linux.md`).

Ainda não testada à mão num Windows de verdade.
