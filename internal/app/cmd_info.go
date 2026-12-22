package app

import (
	"fmt"
	"path/filepath"
	"runtime"

	"jdkm/internal/layout"
)

const helpGeneral = ` Uso: jdkm <comando> [opções]
      jdkm <comando> --help    detalhes e exemplos de um comando

 Principais
   list               Lista as JDKs instaladas, numeradas
   update <n>         Troca a JDK padrão para a de número n no list
   download           Mostra as versões do servidor e baixa a escolhida
   --version          Mostra a versão do jdkm
   --help             Mostra esta ajuda
   uninstall          Desinstala o jdkm e desfaz tudo o que ele mudou

 Outros (chegam na fase 2)
   list-remote [v]    Lista as versões do servidor, sem baixar
   current            Mostra a JDK padrão e o caminho real dela
   remove <n>         Apaga a JDK de número n no list
   import <pasta>     Registra uma JDK instalada fora do jdkm
   scan               Procura JDKs já instaladas no computador
   forget <n>         Tira uma JDK importada da lista, sem apagar
   doctor             Confere JAVA_HOME, PATH e o atalho current
   exec <n> -- <cmd>  Roda um comando com outra JDK, sem trocar a padrão
   alias <nome> <n>   Dá um apelido a uma JDK
   init               Refaz a configuração de JAVA_HOME e PATH
   config install-root <pasta>   Muda a pasta base das instalações

 Opções gerais
   --no-header        Não mostra o cabeçalho (bom para scripts)
   --verbose          Mostra na tela o mesmo detalhe que vai para o log
   --no-color         Sem cores
`

var helpWindows = map[string]string{
	"list": ` jdkm list

 Mostra a JDK padrão e, abaixo, uma lista numerada das JDKs instaladas
 pelo jdkm, em ordem de versão. A padrão aparece com ">" e "(padrão)".
 Os números são os que o update recebe.

 Exemplos:
   jdkm list          lista as JDKs
   jdkm update 3      troca para a de número 3
`,
	"update": ` jdkm update <n>          (apelido: use)

 Troca a JDK padrão do sistema para a de número n no list.
 A troca vale na hora, em todas as janelas do CMD, sem reiniciar.

 Exemplos:
   jdkm list          veja os números
   jdkm update 4      troca para a JDK número 4
   jdkm update        mostra a lista e pergunta o número
`,
	"download": ` jdkm download [n] [--dir <pasta>]

 Consulta a Eclipse Temurin na API da Adoptium e lista as versões para
 Windows. As que já estão instaladas levam "*" e não são baixadas de novo.
 Confere o SHA-256 antes de extrair. Instalar na pasta de programas pede
 confirmação de administrador só na hora de extrair.

 Exemplos:
   jdkm download                  lista e pergunta o número e a pasta
   jdkm download 1                baixa a de número 1 e pergunta a pasta
   jdkm download 1 --dir D:\jdks\temurin-25   sem perguntas (scripts)
`,
	"uninstall": ` jdkm uninstall [--dry-run]

 Mostra tudo o que vai apagar e restaurar e só age depois da confirmação.
 Apaga só o que o jdkm criou: JDKs com o marcador .jdkm dentro das pastas
 do jdkm, o atalho current, o banco, o cache e os logs. Devolve o
 JAVA_HOME ao valor de antes e tira do PATH só a entrada do jdkm.
 JDKs instaladas fora do jdkm nunca são tocadas.

 Exemplos:
   jdkm uninstall --dry-run       mostra o que faria, sem mudar nada
   jdkm uninstall                 desinstala, depois de confirmar
`,
	"--version": ` jdkm --version

 Mostra a versão do jdkm, para qual sistema ele foi compilado e onde o
 executável está.
`,
}

var helpLinux = map[string]string{
	"list": helpWindows["list"],
	"update": ` jdkm update <n>          (apelido: use)

 Troca a JDK padrão do seu usuário para a de número n no list.
 A troca vale na hora, em todos os terminais que já carregaram a
 configuração do jdkm. Não precisa de sudo.

 Exemplos:
   jdkm list          veja os números
   jdkm update 4      troca para a JDK número 4
   jdkm update        mostra a lista e pergunta o número
`,
	"download": ` jdkm download [n] [--dir <pasta>]

 Consulta a Eclipse Temurin na API da Adoptium e lista as versões para o
 seu Linux. As que já estão instaladas levam "*" e não são baixadas de
 novo. Confere o SHA-256 antes de extrair. Instala na sua pasta de usuário,
 em ~/.local/share/jdkm/java, sem sudo.

 Na primeira vez, mostra quais arquivos do terminal precisa mudar para
 definir o JAVA_HOME e o PATH, e pergunta antes.

 Exemplos:
   jdkm download                  lista e pergunta o número e a pasta
   jdkm download 1                baixa a de número 1 e pergunta a pasta
   jdkm download 1 --dir ~/jdks/temurin-25   sem perguntar a pasta
`,
	"uninstall": ` jdkm uninstall [--dry-run]

 Mostra tudo o que vai apagar e restaurar e só age depois da confirmação.
 Apaga só o que o jdkm criou: JDKs com o marcador .jdkm dentro da pasta
 do jdkm, o atalho current, o banco, o cache e os logs. Tira dos arquivos
 do terminal só o bloco do jdkm. JDKs instaladas fora do jdkm nunca são
 tocadas.

 Exemplos:
   jdkm uninstall --dry-run       mostra o que faria, sem mudar nada
   jdkm uninstall                 desinstala, depois de confirmar
`,
	"--version": helpWindows["--version"],
}

func (a *App) cmdHelp(cmd string) error {
	switch cmd {
	case "version", "-v":
		cmd = "--version"
	case "use":
		cmd = "update"
	case "ls":
		cmd = "list"
	}
	a.header()
	if cmd == "" || cmd == "--help" || cmd == "-h" || cmd == "help" {
		a.ui.Printf("%s", helpGeneral)
		return nil
	}
	if text, ok := a.tx.help[cmd]; ok {
		a.ui.Printf("%s", text)
		return nil
	}
	if phase2[cmd] {
		a.ui.Printf(" jdkm %s\n\n Este comando chega na fase 2.\n", cmd)
		return nil
	}
	return fail(ExitUsage, fmt.Sprintf("Comando desconhecido: %s", cmd), "Veja os comandos com: jdkm --help")
}

func (a *App) cmdVersion() error {
	a.header()
	a.ui.Printf(" Versão:     %s\n", Version)
	a.ui.Printf(" Compilado:  %s/%s\n", runtime.GOOS, runtime.GOARCH)
	a.ui.Printf(" Instalado:  %s\n", a.opt.Exe)
	return nil
}

func (a *App) cmdList(args []string) error {
	for _, x := range args {
		switch x {
		case "--all":
			// Importadas chegam na fase 2; por enquanto a lista é a mesma.
		default:
			return fail(ExitUsage, fmt.Sprintf("Opção desconhecida: %s", x), "Veja as opções com: jdkm list --help")
		}
	}
	a.header()
	items, err := a.items()
	if err != nil {
		return err
	}
	if len(items) == 0 {
		a.ui.Println(" Nenhuma JDK instalada pelo jdkm ainda.")
		a.ui.Println(" Para baixar uma: jdkm download")
		return nil
	}
	a.printItems(items)
	return nil
}

func (a *App) printItems(items []item) {
	cur := a.currentTarget()
	a.ui.Println("     Nº  Fornecedor  Versão    Pasta")
	for _, it := range items {
		mark := "  "
		suffix := ""
		if cur != "" && layout.SamePath(cur, it.JDK.Path) {
			mark = "> "
			suffix = "   (padrão)"
		}
		if it.Miss {
			suffix += "   (pasta não encontrada)"
		}
		a.ui.Printf("   %s%2d  %-10s  %-8s  %s%s%s\n", mark, it.N, it.JDK.Vendor, it.Ver.String(),
			a.tx.shortDir, filepath.Base(it.JDK.Path), suffix)
	}
}
