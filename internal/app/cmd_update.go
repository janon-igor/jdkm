package app

import (
	"fmt"
	"os"
	"strconv"

	"jdkm/internal/envsetup"
	"jdkm/internal/javaexec"
	"jdkm/internal/jdkinfo"
	"jdkm/internal/store"
	"jdkm/internal/switcher"
)

func (a *App) cmdUpdate(args []string) error {
	if len(args) > 1 {
		return fail(ExitUsage, "O update recebe só um número.", "Exemplo: jdkm update 4")
	}
	a.header()
	items, err := a.items()
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return fail(ExitError, "Nenhuma JDK instalada pelo jdkm ainda.", "Para baixar uma: jdkm download")
	}

	var n int
	if len(args) == 1 {
		n, err = strconv.Atoi(args[0])
		if err != nil {
			return fail(ExitUsage, fmt.Sprintf("%q não é um número da lista.", args[0]), "Veja os números com: jdkm list")
		}
	} else {
		a.printItems(items)
		ans, ok := a.ask(" Digite o número da JDK (Enter cancela): ")
		if !ok || ans == "" {
			return cancelled("Cancelado. Nada mudou.")
		}
		n, err = strconv.Atoi(ans)
		if err != nil {
			return fail(ExitUsage, fmt.Sprintf("%q não é um número da lista.", ans), "Veja os números com: jdkm list")
		}
	}
	if n < 1 || n > len(items) {
		return fail(ExitUsage, fmt.Sprintf("Não existe JDK número %d. A lista vai de 1 a %d.", n, len(items)),
			"Veja os números com: jdkm list")
	}
	it := items[n-1]
	name := fmt.Sprintf("%d - %s %s", it.N, it.JDK.Vendor, it.Ver.String())

	unlock, err := a.lock()
	if err != nil {
		return err
	}
	defer unlock()

	configured, err := a.env.IsConfigured()
	if err != nil {
		return err
	}
	if configured && switcher.SameTarget(a.p, a.l.Current, it.JDK.Path) {
		a.ui.Warn(fmt.Sprintf("A %s já é a JDK padrão. Nada mudou.", name))
		return nil
	}
	if it.Miss || !jdkinfo.HasJavaExe(it.JDK.Path) {
		return fail(ExitError, fmt.Sprintf("A pasta da JDK %s não existe mais ou não tem bin\\java.exe:", name),
			it.JDK.Path, "Baixe de novo com: jdkm download")
	}

	if !configured {
		ok, err := a.askTakeOver()
		if err != nil {
			return err
		}
		if !ok {
			return cancelled("Nada mudou. O JAVA_HOME e o PATH ficaram como estavam.")
		}
	}

	a.ui.Printf(" Trocando para %s ...\n", name)
	if err := a.activate(it.JDK.Path); err != nil {
		return err
	}
	_ = a.st.TouchJDK(it.JDK.ID)
	a.confirmActive()
	if !configured {
		if err := a.configureEnv(); err != nil {
			return err
		}
		a.newWindowHint()
	}
	return nil
}

// askTakeOver pergunta antes de assumir o JAVA_HOME quando ele já aponta
// para outra JDK. Devolve true se pode configurar.
func (a *App) askTakeOver() (bool, error) {
	owner, jh, err := a.env.JavaHome()
	if err != nil {
		return false, err
	}
	switch owner {
	case envsetup.OwnerJdkm, envsetup.OwnerNone:
		return true, nil
	}
	a.ui.Warn("O JAVA_HOME já aponta para outra JDK:", jh)
	return a.confirm("      Deixar o jdkm cuidar do JAVA_HOME e do PATH?"), nil
}

// activate aponta a junction current para a JDK e registra a mudança.
// Uma vez começada, a troca termina mesmo com Ctrl+C.
func (a *App) activate(jdkDir string) error {
	st, err := a.openStore(true)
	if err != nil {
		return err
	}
	before := a.currentTarget()
	_, statErr := os.Lstat(a.l.Current)
	existed := statErr == nil
	if !existed {
		if err := st.RecordChange(store.Change{Kind: store.ChangeJunctionCreated, Target: a.l.Current, NewValue: jdkDir}); err != nil {
			return err
		}
	}
	if err := switcher.Switch(a.p, a.l.Current, jdkDir); err != nil {
		a.log.Printf("troca falhou: %v", err)
		return fail(ExitError, "Não consegui trocar a JDK: "+err.Error(),
			"Feche programas que estejam usando a pasta current e tente de novo.")
	}
	a.log.Printf("junction current: %q -> %q", before, jdkDir)
	_ = st.AddHistory(before, jdkDir)
	return nil
}

// confirmActive mostra a JDK ativa e roda java -version pela junction.
func (a *App) confirmActive() {
	desc, _ := describe(a.l.Current)
	a.ui.OK("JDK padrão agora: " + desc)
	if line, ver, err := javaexec.Version(a.l.Current); err == nil {
		if ver != "" {
			a.ui.Printf("      java -version confirma: %s\n", line)
		}
	} else {
		a.log.Printf("java -version falhou: %v", err)
		a.ui.Printf("      (não consegui rodar o java -version para confirmar)\n")
	}
}

// configureEnv faz a primeira configuração de JAVA_HOME e PATH.
func (a *App) configureEnv() error {
	if _, err := a.openStore(true); err != nil {
		return err
	}
	a.ui.Println(" Primeira configuração:")
	if err := a.env.Configure(); err != nil {
		a.log.Printf("configuração falhou: %v", err)
		return fail(ExitError, "Não consegui configurar o JAVA_HOME e o PATH: "+err.Error(),
			"Nada foi apagado. Veja o log em "+a.l.Logs)
	}
	a.log.Printf("JAVA_HOME e PATH do usuário configurados")
	a.ui.Printf("   %s ok\n", dotted("JAVA_HOME  -> "+a.l.Current))
	a.ui.Printf("   %s ok\n", dotted("PATH       -> "+envsetup.PathEntry()))
	a.warnConflicts()
	return nil
}

func dotted(s string) string {
	const col = 46
	r := []rune(s)
	if len(r) >= col {
		return s
	}
	out := s + " "
	for i := len(r) + 1; i < col; i++ {
		out += "."
	}
	return out
}

func (a *App) newWindowHint() {
	a.ui.Warn("Abra uma nova janela do CMD para ela enxergar o JAVA_HOME e o PATH.",
		"Nas próximas trocas com update, isso não é preciso.")
}
