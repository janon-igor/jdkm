# jdkm no Linux (planejado)

> **Situação:** nada disto está escrito ainda. O código de hoje funciona só
> no Windows. No Linux, o jdkm compilado roda apenas no modo de simulação
> usado nos testes (veja a seção 8.8 do [README](../README.md)).

## Alcance da primeira versão para Linux

| Item | Alcance |
| --- | --- |
| Distribuições | Ubuntu, Debian, Fedora e Alpine |
| Arquiteturas | x64 e ARM (aarch64) |
| Terminais | bash, zsh e fish |
| Comandos | os mesmos seis do Windows: `list`, `update`, `download`, `--version`, `--help` e `uninstall` |
| JDK | Eclipse Temurin, pela mesma API da Adoptium |

O ganho em relação ao SDKMAN, que já instala e troca JDKs no Linux, é ter
os mesmos comandos, as mesmas telas e os mesmos textos em português nos dois
sistemas.

## Sem sudo

O jdkm no Linux **não vai precisar de sudo** em nenhum comando:

- as JDKs ficam em `~/.local/share/jdkm/java/temurin-<versão>`, na pasta do
  usuário;
- a pasta do app é `~/.local/share/jdkm` (ou `$XDG_DATA_HOME/jdkm`, se essa
  variável existir), com o atalho `current`, o banco, o cache, os logs e o
  backup;
- o `JAVA_HOME` e o `PATH` ficam nos arquivos de início do terminal do
  próprio usuário;
- não existe o processo auxiliar de administrador do Windows;
- `sudo jdkm` é recusado com uma explicação, porque deixaria arquivos do
  administrador na pasta do usuário.

Instalar em `/opt/jdkm/java`, para todos os usuários da máquina e com sudo,
fica como ideia para depois.

## Como cada parte fica no Linux

| Parte | Windows hoje | Linux |
| --- | --- | --- |
| Atalho da JDK ativa | junction | symlink, trocado num passo só (renomeando por cima) |
| Pasta do app | `%LOCALAPPDATA%\jdkm` | `~/.local/share/jdkm` |
| Pasta das JDKs | pasta de programas, com UAC | `~/.local/share/jdkm/java`, sem sudo |
| `JAVA_HOME` e `PATH` | registro do Windows (usuário) | arquivos do terminal |
| Arquivo baixado | `.zip` | `.tar.gz` (no Alpine, a versão da Temurin feita para ele) |
| Programa do Java | `bin\java.exe` | `bin/java`, com permissão de execução |
| Valer numa janela aberta | sim, depois da primeira configuração | igual |
| Executável | `jdkm.exe` | `jdkm`, arquivo único sem dependências |

## JAVA_HOME e PATH nos terminais

O jdkm cria um arquivo próprio que define o `JAVA_HOME` e põe a pasta `bin`
da JDK no começo do `PATH`, sem repetir. Nos arquivos do usuário entra só um
bloco curto, marcado, que chama esse arquivo:

| Terminal | Onde entra o bloco |
| --- | --- |
| bash | no `~/.bashrc` e no arquivo de login (o primeiro que existir entre `~/.bash_profile`, `~/.bash_login` e `~/.profile`) |
| zsh | no `.zshrc`, na pasta indicada por `ZDOTDIR` quando ela existir |
| fish | num arquivo próprio em `~/.config/fish/conf.d/`, com a sintaxe do fish |
| Alpine sem bash | o terminal padrão (ash) lê o `~/.profile` nos terminais de login |

Regras:

- antes da primeira mudança, o jdkm copia cada arquivo que vai editar, e só
  o dono pode ler essas cópias;
- o jdkm mostra quais arquivos vai mudar e pergunta uma vez;
- se o arquivo for um atalho, ele muda o arquivo de verdade e mantém o
  atalho; se não puder gravar, mostra as linhas para colar;
- o `uninstall` tira só o bloco do jdkm e mantém o que o usuário mudou
  depois;
- na janela atual, além de avisar para abrir outra, o jdkm mostra o comando
  que carrega as variáveis ali mesmo.

## Download e extração

- Mesma API da Adoptium, com o sistema e a arquitetura do Linux. Os
  endereços permitidos não mudam.
- O extrator de `.tar.gz` mantém a permissão de execução (sem ela, o `java`
  e o `jspawnhelper` não funcionam) e aceita só atalhos relativos que
  apontem para dentro da própria JDK.
- Continuam valendo o SHA-256, os limites de tamanho, a recusa de `..`, de
  caminho absoluto e de arquivos especiais, e a pasta `.partial`.
- Antes de tornar uma JDK padrão, o jdkm roda o `java -version` dela e
  explica o erro se ela não rodar naquele sistema.

## O que o jdkm não vai alcançar no Linux

- **Comandos com sudo** costumam usar um `PATH` próprio e não veem a JDK do
  jdkm.
- **Serviços e tarefas agendadas** não leem os arquivos do terminal; use o
  caminho completo `~/.local/share/jdkm/current/bin/java`.
- **IDEs abertas pelo menu** podem não ver o `JAVA_HOME`; aponte a IDE para
  `~/.local/share/jdkm/current`.
- **Programas já abertos** seguem com a JDK antiga até reiniciar, como no
  Windows.

## Fases

| Fase | O que entra | Pronto quando |
| --- | --- | --- |
| Antes | Teste à mão do Windows (seção 9 do README) | as fases 0 e 1 funcionam num Windows de verdade |
| L0 | Separar o que é de cada sistema, sem mudar nada no Windows | as telas do Windows saem idênticas e o CI passa |
| L1 | `list`, `update`, `download`, `--version` e `--help` no Linux, com `.tar.gz` e troca do symlink | duas JDKs de verdade baixam, rodam e trocam num terminal já aberto, em x64 e ARM |
| L2 | Primeira configuração no bash, zsh e fish, backup, aviso de conflito e `uninstall` | todo terminal novo acha a JDK do jdkm, nas quatro distribuições, e o `uninstall` devolve os arquivos como estavam |
| L3 | Pacotes x64 e ARM com SHA-256, documentação e roteiro de teste à mão | o roteiro passa num Ubuntu, num Fedora e num Alpine, e o do Windows continua passando (versão 0.2.0) |

Testes previstos: contêineres de Ubuntu, Debian, Fedora e Alpine no CI, com
terminais comuns e de login, e `.bashrc` que é atalho, só de leitura,
inexistente ou com o SDKMAN instalado.

## Regras para não quebrar o Windows

1. O código do registro, da junction e do UAC é movido, não reescrito.
2. O CI roda no Windows a cada envio, e nada entra com ele vermelho.
3. O banco e as pastas do Windows não mudam de formato.
4. O modo de simulação do Windows continua, para pegar erros mesmo de quem
   programa no Linux.
