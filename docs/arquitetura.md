# Arquitetura e decisões

Este documento explica como o jdkm funciona por dentro e por que cada escolha
foi feita. As decisões vêm dos planos do projeto (21 e 22/12/2026). As
decisões 1 a 7 nasceram no Windows; as que mudam no Linux estão em
[No Linux](#no-linux). O uso no Linux está em [linux.md](linux.md).

## O problema

Trocar a JDK ativa no Windows, em um comando, sem reiniciar nada e sem
editar variáveis de ambiente na mão. As ferramentas parecidas têm pontos
fracos conhecidos:

| Ferramenta | Como troca | Ponto fraco |
| --- | --- | --- |
| nvm-windows (Node) | symlink + PATH | pede administrador ou Modo Desenvolvedor |
| jvms (Java) | symlink no PATH | `init` e trocas pedem shell elevado |
| SDKMAN | scripts de shell | não roda no Windows nativo |
| jabba | altera o PATH da sessão | a troca vale só no terminal atual |
| Scoop (`scoop reset`) | shims e pasta `current` | exige adotar o Scoop inteiro |

## Decisão 1: junction, não symlink

A troca usa uma **junction do NTFS** (mount point), não um symlink.

- Criar uma junction não pede administrador nem o Modo Desenvolvedor. Criar
  um symlink pede. Essa é a reclamação mais comum do nvm-windows e do jvms.
- Junction só aponta para pastas em disco local. Por isso o `download`
  recusa pastas de rede.

A junction fica em `%LOCALAPPDATA%\jdkm\current`, uma pasta do usuário, para
que trocar de versão nunca peça administrador.

Código: `internal/platform/platform_windows.go` (`CreateJunction`,
`ReadJunction`, `RemoveLink`) e `internal/switcher`.

## Decisão 2: JAVA_HOME fixo, só a junction muda

Cada janela do CMD copia as variáveis de ambiente quando abre. Se o app
mudasse o valor do `JAVA_HOME`, as janelas já abertas continuariam com o
valor antigo, e não há como mudar isso por fora.

Por isso:

- **Na primeira configuração**, o jdkm grava `JAVA_HOME =
  %LOCALAPPDATA%\jdkm\current` (com o caminho real) nas variáveis do
  usuário (`HKCU\Environment`), põe `%JAVA_HOME%\bin` no começo do `PATH`
  do usuário e manda a mensagem `WM_SETTINGCHANGE` para o Windows avisar os
  programas. Janelas abertas depois disso já enxergam. As que já estavam
  abertas, não: o jdkm avisa para abrir uma nova.
- **Em cada `update`**, nenhuma variável muda. O jdkm cria
  `current.new` apontando para a JDK escolhida, apaga a junction `current`
  (só o atalho, nunca o conteúdo) e renomeia `current.new` para `current`.
  Como o `java` de `%JAVA_HOME%\bin` agora é outro, qualquer janela, aberta
  ou nova, usa a JDK nova no próximo comando.

Limites:

- Programas que já estavam rodando (IDE, daemon do Gradle) continuam com a
  JDK que abriram até serem reiniciados.
- IDEs como o IntelliJ usam a JDK configurada no projeto, não o `JAVA_HOME`.
- **Ordem do PATH**: o Windows monta o `PATH` com o do sistema primeiro e o
  do usuário depois. Se o `PATH` do sistema tiver outro `java.exe` (por
  exemplo, o atalho do instalador da Oracle em `...\Oracle\Java\javapath`),
  ele ganha do jdkm. O jdkm detecta e avisa no cabeçalho de todo comando.
  A correção automática, que pede administrador uma vez, fica para o
  comando `doctor` (fase 2).

Código: `internal/envsetup`.

## Decisão 3: Go

- Gera um único `.exe`, sem dependências. Um gerenciador de Java escrito em
  Java precisaria de um Java funcionando para existir.
- Biblioteca padrão forte para HTTP, zip e chamadas ao Windows
  (`golang.org/x/sys/windows`).
- SQLite em Go puro (`modernc.org/sqlite`), sem compilador C.
- É a mesma linguagem do nvm-windows e do jvms.

C# com .NET Native AOT foi a alternativa considerada; seria a escolha
natural se houvesse interface gráfica, que ficou fora do plano.

## Decisão 4: nenhum caminho fixo no código

Todas as pastas são perguntadas ao Windows na hora, pela API de Known
Folders (`SHGetKnownFolderPath`), com a variável de ambiente equivalente
como reserva:

| Pasta | Origem | Uso |
| --- | --- | --- |
| Pasta de programas | `FOLDERID_ProgramFiles` | base padrão das JDKs: `<pasta>\jdkm\java\temurin-<versão>` |
| Dados locais do usuário | `FOLDERID_LocalAppData` | `jdkm\`: junction, banco, cache, logs, backup |
| Pasta do usuário | `FOLDERID_Profile` | lista de pastas proibidas; nos logs, vira `%USERPROFILE%` |
| Pasta do Windows | `FOLDERID_Windows` | lista de pastas proibidas |

O executável é compilado em 64 bits, porque um processo de 32 bits
receberia a pasta de programas de 32 bits.

A pasta sugerida para cada JDK aparece num campo editável
(`Instalar em [...]`), e `--dir` serve para scripts. Também dá para
instalar numa base do usuário, sem administrador:
`%LOCALAPPDATA%\jdkm\java\<nome>`.

Código: `internal/layout`.

## Decisão 5: administrador só na extração

Gravar na pasta de programas pede administrador. O jdkm pede a confirmação
do UAC só para extrair uma JDK lá e para apagá-la no `uninstall`. Para isso,
ele roda o próprio `jdkm.exe` como administrador, com o comando interno
`__admin`, e espera o fim.

Esse processo auxiliar faz o mínimo e não confia no processo comum:

- só extrai em uma pasta filha direta de `<pasta de programas>\jdkm\java`;
- abre o zip impedindo que outros processos escrevam nele e confere o
  SHA-256 no mesmo arquivo aberto que extrai;
- só apaga pastas filhas diretas da mesma base, com o marcador `.jdkm`, que
  não sejam atalhos e fora da lista de pastas proibidas;
- não lê o banco (que fica numa pasta que qualquer programa do usuário pode
  editar) e não grava em caminhos indicados pelo processo comum.

Código: `internal/app/admin.go` e `RunElevated` em
`internal/platform/platform_windows.go`.

## Decisão 6: download só da Temurin, pela API da Adoptium

Na versão 1, o `download` busca só a Eclipse Temurin, pela API da Adoptium
(`api.adoptium.net/v3`): uma consulta para saber as linhas disponíveis e uma
para a versão mais recente de cada linha (Windows, JDK, arquitetura do
executável). Sempre o `.zip`, nunca o `.msi`, para não mexer no registro do
Windows.

O plano prevê, depois, a foojay Disco API como catálogo de vários
fornecedores (Temurin, Corretto, Zulu, Liberica, Microsoft, Oracle), com a
Adoptium como reserva.

Código: `internal/catalog`, `internal/netx` e `internal/installer`.

## Decisão 7: banco só para consulta

O SQLite (`%LOCALAPPDATA%\jdkm\jdkm.db`) guarda:

| Tabela | Conteúdo |
| --- | --- |
| `jdks` | fornecedor, versão, arquitetura, pasta, origem (`installed` ou `imported`), LTS, checksum, tamanho, datas |
| `settings` | chave e valor (hoje: se a primeira configuração já foi feita) |
| `history` | cada troca de JDK: data, pasta anterior, pasta nova |
| `changes` | cada mudança no sistema: pasta criada, JDK instalada, junction criada, variável alterada, entrada no PATH, com o valor anterior |

A fonte da verdade de cada JDK é o arquivo `release` dentro da pasta dela.
O cabeçalho de todo comando lê o destino real da junction e esse arquivo,
não o banco. As checagens de segurança também nunca confiam só no banco.

Código: `internal/store`.

## Backup e desinstalação

Antes da primeira mudança, o jdkm grava em
`%LOCALAPPDATA%\jdkm\backup\backup.json` o `JAVA_HOME` e o `PATH` do usuário
e do sistema, como texto bruto do registro (com `%...%` sem expandir). Cada
mudança entra na tabela `changes`, com uma cópia em `backup\changes.log`, e
cada JDK instalada recebe um arquivo `.jdkm`.

O `uninstall`, na ordem:

1. mostra tudo o que vai apagar e restaurar e pede confirmação
   (`--dry-run` só mostra);
2. devolve o `JAVA_HOME` do usuário ao valor do backup, ou apaga a variável
   se ela não existia, mas só se ele ainda aponta para o jdkm;
3. tira do `PATH` do usuário só a entrada que o jdkm colocou; o resto do
   `PATH` fica como está hoje;
4. apaga a junction `current`, sem entrar nela;
5. apaga as JDKs que passam nas travas (com UAC para as da pasta de
   programas) e, nesse mesmo passo, as pastas `jdkm\java` e `jdkm` da
   pasta de programas se ficarem vazias;
6. avisa o Windows da mudança de variáveis;
7. apaga banco, cache, logs e backup.

Se o Ctrl+C chegar ou algo falhar no meio, ele termina o passo atual, mostra
o que já desfez e pode ser rodado de novo para terminar.

Ainda não fazem parte do `uninstall`: apagar o próprio `jdkm.exe` e a
entrada em "Aplicativos instalados" (que só vai existir com o instalador).

## No Linux

O código é o mesmo, e o que muda de um sistema para o outro vem da
plataforma: `platform.Traits` diz o nome do java, o tipo do arquivo, o nome do
sistema na API e as pastas protegidas; `internal/app/textos.go` tem as frases
que mudam; `envsetup.Setup` tem uma versão para o registro e outra para os
arquivos do terminal.

### Troca do atalho num passo só

O link simbólico novo é renomeado por cima do antigo, e o sistema garante que
`current` nunca some no meio. No Windows a troca continua como estava: apaga a
junction e renomeia a nova.

### JAVA_HOME e PATH nos arquivos do terminal

Não há registro no Linux. O jdkm grava as variáveis em `env.sh` e `env.fish`,
na pasta dele, e põe nos arquivos do usuário só um bloco entre duas marcas.
Assim, uma versão nova do jdkm muda os arquivos dela sem tocar nos do usuário.

- O bloco vai no fim do arquivo, para valer mais que o que vem antes.
- O `env.sh` pode ser lido várias vezes: a pasta do java aparece uma vez só no
  `PATH`, sempre no começo. Sem uma JDK em `current`, ele não faz nada.
- A variável `JDKM_HOME` marca o terminal que já carregou a configuração. É
  por ela que o jdkm sabe se precisa avisar para abrir outro.
- O backup guarda cada arquivo antes da mudança, com leitura só para o dono.
  O `uninstall` não devolve a cópia: tira o bloco, para manter o que o usuário
  escreveu depois. A cópia serve para saber se o arquivo existia e se terminava
  com quebra de linha.

Código: `internal/envsetup/terminal.go`.

### Tudo na pasta do usuário

Não há processo auxiliar de administrador. O `sudo` é recusado porque poria a
JDK na conta errada. A pasta do app não pode ficar em rede, porque o SQLite
não é seguro ali.

### A JDK certa para cada Linux

O Alpine usa a biblioteca musl e precisa de uma JDK própria, que a API da
Adoptium chama de `alpine-linux`. O jdkm reconhece o Alpine pelo
`/etc/os-release` e, depois de extrair, confere as linhas `LIBC` e `OS_NAME`
do arquivo `release`. Antes de tornar uma JDK padrão, roda o `java -version`
dela; se falhar, nada muda.

### Extração do .tar.gz

O arquivo precisa ter uma pasta de topo só. De cada arquivo, vale só a
permissão de execução. Links simbólicos entram se forem relativos e levarem a
um arquivo da própria JDK: o destino é conferido pelo texto antes e de verdade
depois de todos criados. Eles são criados no fim, para nenhum arquivo ser
gravado através de um link.

Código: `internal/installer/targz.go`.

## Plataforma simulada para testes

`internal/platform` tem três implementações da mesma interface:

- **Windows** (`platform_windows.go`): APIs de verdade.
- **Linux** (`platform_linux.go`): a de verdade. Os testes apontam a pasta do
  usuário e o `/etc` para pastas temporárias.
- **Windows simulado** (`platform_dev*.go`): pastas do Windows simuladas
  dentro de uma pasta temporária, registro num arquivo JSON e UAC simulado
  rodando o processo direto. Fora do Windows, a junction vira symlink. No
  Windows, os testes usam junctions, travas e disco de verdade.

O `jdkm.exe` no Windows nunca usa a simulação. No Linux, ela só entra com a
variável `JDKM_DEV_ROOT`. No macOS, que não é atendido, é a única que existe.

As telas do Windows ficam gravadas em `internal/app/testdata/telas-windows.txt`
e são conferidas a cada teste, nos dois sistemas.
