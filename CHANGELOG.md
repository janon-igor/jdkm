# Mudanças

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
