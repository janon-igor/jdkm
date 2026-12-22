# Comandos

Os comandos são os mesmos no Windows e no Linux. Onde o texto fala da
junction, do `JAVA_HOME` no registro e de `%LOCALAPPDATA%\jdkm`, no Linux
entram o link simbólico, os arquivos do terminal e `~/.local/share/jdkm`. O
que mais muda está em cada comando e em [linux.md](linux.md).

Todo comando abre com um cabeçalho: a versão do jdkm, a JDK padrão do
momento (lida da junction `current` e do arquivo `release` da JDK) e uma
linha separadora. Se o `JAVA_HOME` aponta para fora do jdkm, o cabeçalho
diz isso. Depois que o jdkm cuida do `JAVA_HOME`, se outro `java.exe` vem
antes no `PATH`, aparece um aviso `[!]`.

As mensagens seguem um padrão: `[OK]` (verde) para sucesso, `[!]` (amarelo)
para aviso e `[ERRO]` (vermelho) para erro, com o próximo passo na linha de
baixo. Sem cores, os prefixos bastam. Perguntas mostram o padrão entre
colchetes; Enter aceita, e Enter vazio numa escolha cancela.

## jdkm list

Mostra a lista numerada das JDKs instaladas pelo jdkm, em ordem de versão.
A padrão aparece com `>` e `(padrão)`. Os números são os que o `update`
recebe. Instalar ou remover uma JDK pode mudar os números, por isso o
`update` sempre mostra o nome da JDK escolhida.

`--all` é aceito e, nesta versão, mostra a mesma lista; as JDKs importadas
chegam com o `import` da fase 2.

## jdkm update [n]

Apelido: `use`. Troca a JDK padrão para a de número n no `list`. Sem número,
mostra a lista e pergunta.

- Se a escolhida já é a padrão, avisa e não muda nada.
- Se o `JAVA_HOME` e o `PATH` ainda não foram configurados pelo jdkm, faz a
  primeira configuração. Se o `JAVA_HOME` aponta para outra JDK, pergunta
  antes; recusando, nada muda.
- Depois da troca, roda `java -version` pelo caminho da junction para
  confirmar.
- Uma vez começada, a troca termina mesmo com Ctrl+C.
- No Linux, roda o `java -version` da JDK escolhida antes de trocar; se ela não
  rodar, nada muda. Se algum terminal em uso ainda não tem a configuração, ou
  se o terminal atual não a carregou, avisa.

## jdkm download [n] [--dir <pasta>]

1. Consulta a API da Adoptium e lista a versão mais recente de cada linha
   da Temurin para o seu sistema, da mais nova para a mais velha, com `LTS` ao
   lado. As já instaladas levam `*`.
2. Pergunta o número (ou usa o `n` dado). Escolher uma já instalada não
   baixa nada.
3. Sugere a pasta `<pasta de programas>\jdkm\java\temurin-<versão>` num
   campo editável (ou usa `--dir`). Confere: pasta inexistente ou vazia,
   disco local, espaço livre (cerca de 3 vezes o tamanho do zip) e
   permissão de escrita. Pastas fora das pastas do jdkm são aceitas, com um
   aviso de que o `uninstall` não vai apagá-las. Dentro da pasta de
   programas, só a base `jdkm\java` é aceita, a não ser que o CMD já esteja
   aberto como administrador.
4. Baixa para `%LOCALAPPDATA%\jdkm\cache`, com barra de progresso, e confere
   o SHA-256 publicado pela API. Ctrl+C apaga o arquivo parcial.
5. Extrai (com UAC, se for na pasta de programas), grava o marcador `.jdkm`,
   registra no banco e apaga o zip do cache.
6. No primeiro `download`, faz a primeira configuração e deixa essa JDK
   como padrão. Se o `JAVA_HOME` já aponta para outra JDK, pergunta antes.
   Nas vezes seguintes, só mostra o número para usar no `update`.

No Linux:

- a pasta sugerida é `~/.local/share/jdkm/java/temurin-<versão>`, sem sudo, e o
  arquivo é um `.tar.gz` (no Alpine, o da JDK feita para ele);
- a primeira configuração mostra quais arquivos do terminal vão mudar e
  pergunta uma vez. Recusando, a JDK fica instalada e o jdkm mostra as linhas
  para colar;
- num script, responda à pergunta pela entrada:
  `echo s | jdkm download 1 --dir <pasta>`. Com o `JAVA_HOME` e o `PATH` já
  definidos no ambiente, não há pergunta (veja
  [linux.md](linux.md#contêineres-e-dockerfile)).

## jdkm --version

Mostra a versão, o sistema para o qual foi compilado (por exemplo,
`windows/amd64` ou `linux/arm64`) e o caminho do executável.

## jdkm --help e jdkm <comando> --help

Ajuda geral, ou detalhes e exemplos de `list`, `update`, `download`,
`uninstall` e `--version`. `jdkm` sozinho mostra a ajuda geral.

## jdkm uninstall [--dry-run]

Mostra tudo o que vai apagar e restaurar e só age depois de `s`. Com
`--dry-run`, só mostra. O passo a passo está em
[arquitetura.md](arquitetura.md#backup-e-desinstalação). Pastas que não
passam nas travas de segurança são listadas com o motivo e ficam onde estão.

No Linux, tira só o bloco do jdkm dos arquivos do terminal e apaga os que ele
criou, se estiverem vazios.

No fim, o executável continua onde estava; apague o arquivo quando quiser.

## Comandos da fase 2

`init`, `list-remote`, `current`, `remove`, `import`, `scan`, `forget`,
`doctor`, `exec`, `alias` e `config install-root` aparecem na ajuda e, nesta
versão, respondem que chegam na fase 2 (código de saída 2).

## Opções gerais

| Opção | Efeito |
| --- | --- |
| `--no-header` | Não mostra o cabeçalho (bom para scripts) |
| `--verbose` | Mostra na tela as mesmas linhas que vão para o log |
| `--no-color` | Sem cores (a variável `NO_COLOR` faz o mesmo) |

## Códigos de saída

| Código | Significado |
| --- | --- |
| 0 | sucesso |
| 1 | erro geral (inclui outro jdkm em execução por mais de 10 segundos) |
| 2 | comando, opção ou número inválido |
| 3 | sem conexão ou servidor fora do ar |
| 4 | permissão de administrador negada (só no Windows) |
| 5 | falha na verificação de checksum, ou endereço fora da lista oficial |
| 6 | cancelado pelo usuário |

## Log e trava

- **Log**: cada execução de `update`, `download` e `uninstall` (e dos outros
  comandos, se o jdkm já existe na máquina) grava em
  `%LOCALAPPDATA%\jdkm\logs\jdkm-AAAA-MM-DD.log`. Arquivos com mais de 30
  dias são apagados. A pasta do usuário aparece como `%USERPROFILE%`.
- **Trava**: `update`, `download` e `uninstall` pegam uma trava em
  `%LOCALAPPDATA%\jdkm\jdkm.lock`. Se outro jdkm estiver mudando o sistema,
  o segundo avisa, espera até 10 segundos e, se o primeiro não terminar,
  sai com o código 1.
