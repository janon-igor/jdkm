# Segurança do jdkm

O maior risco do jdkm no Windows é ele rodar como administrador em pastas que qualquer
programa do usuário consegue alterar. As regras abaixo fecham essa porta.

## Como reportar uma falha

Não abra uma issue pública. Fale direto com o mantenedor do repositório, ou
use "Report a vulnerability" na aba Security do GitHub, se o recurso estiver
ligado.

## O que o jdkm já faz

- **Download**: só HTTPS, com o certificado sempre conferido, e só dos
  domínios oficiais `api.adoptium.net`, `github.com`,
  `objects.githubusercontent.com` e `release-assets.githubusercontent.com`.
  Redirecionamento para outro domínio é recusado. Todo arquivo passa pelo
  SHA-256 que a API da Adoptium publica, e o download para se o arquivo
  passar de 1 MB além do tamanho publicado.
- **Zip**: recusa entradas com `..`, caminho absoluto, letra de disco,
  atalhos, nomes repetidos e nomes terminados em ponto ou espaço; limita o
  tamanho total (3 GB) e o número de entradas; extrai numa pasta `.partial`
  e só renomeia no fim, com o marcador `.jdkm`.
- **tar.gz (Linux)**: as mesmas recusas do zip, mais links absolutos, links que
  levam para fora da JDK (conferidos de verdade depois de criados), links
  físicos, dispositivos e mais de uma pasta de topo. Só a permissão de execução
  é mantida; setuid e parecidos são descartados.
- **Linux sem administrador**: nada roda como root. `sudo jdkm` é recusado.
- **Arquivos do terminal (Linux)**: mudam só depois do seu sim, com um bloco
  marcado no fim, gravado num arquivo temporário que troca de lugar com o
  antigo. A cópia de antes pode ter senhas, então só o dono consegue ler. O
  `uninstall` tira só o bloco.
- **Administrador (Windows)**: só o processo auxiliar roda elevado. Ele só extrai em
  `<pasta de programas>\jdkm\java\<nome>` e só apaga pastas filhas diretas
  dessa base que tenham o marcador `.jdkm`, não sejam atalhos e estejam fora
  da lista de pastas proibidas. Ele confere o SHA-256 no mesmo arquivo aberto
  que extrai, com o arquivo travado contra escrita, não lê o banco e não
  grava em caminhos indicados pelo processo comum.
- **Pastas proibidas**: no Linux, a raiz, as pastas do sistema (`/usr`, `/etc`,
  `/opt` e outras), a pasta do usuário e as do jdkm. No Windows, raiz de qualquer disco, pasta do Windows, pasta de
  programas, pasta do usuário, `%LOCALAPPDATA%` e as pastas-base do jdkm,
  todas lidas do Windows na hora, além de qualquer pasta que contenha uma
  delas.
- **Remoção**: nunca entra em junctions nem links; apaga só o atalho. O
  `uninstall` só apaga JDKs que estão no registro de mudanças, têm o
  marcador e ficam dentro de uma base do jdkm.
- **PATH e JAVA_HOME**: só mexe nas variáveis do usuário. O `uninstall`
  devolve o `JAVA_HOME` ao valor do backup só se ele ainda aponta para o
  jdkm, e tira do `PATH` só a entrada que o jdkm colocou.
- **Chamadas ao sistema**: APIs do Windows direto, sem montar comandos
  `cmd /c`. O java é chamado pelo caminho completo, nunca pelo PATH nem pela
  pasta atual.
- **Privacidade**: nenhuma coleta de dados. O log troca a pasta do usuário
  por `%USERPROFILE%`, ou por `~` no Linux.
- **Build**: o CI roda o `govulncheck` a cada envio.

## O que ainda falta

- Conferir a assinatura GPG da Adoptium, além do SHA-256.
- Assinar o `jdkm.exe` (Authenticode).
- Teste manual num Windows e num Linux de verdade (veja
  [docs/testes.md](docs/testes.md) e [docs/linux.md](docs/linux.md)).
- No plano, o `PATH` do sistema nunca deve receber uma pasta que o usuário
  consegue alterar. Isso vale quando o `doctor` (fase 2) passar a corrigir
  o `PATH` do sistema; hoje o jdkm não mexe nele.
