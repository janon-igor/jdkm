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
	if it.Miss || !jdkinfo.HasJava(it.JDK.Path, a.p.Traits()) {
		return fail(ExitError, fmt.Sprintf("A pasta da JDK %s não existe mais ou não tem %s:", name, a.tx.noJava),
			it.JDK.Path, "Baixe de novo com: jdkm download")
	}

	if err := a.checkRuns(it.JDK.Path); err != nil {
		return fail(ExitError, fmt.Sprintf("A JDK %s não roda neste sistema. Nada mudou.", name), err.Error())
	}

	if !configured {
		ok, err := a.askTakeOver()
		if err != nil {
			return err
		}
		if !ok {
			return cancelled("Nada mudou. O JAVA_HOME e o PATH ficaram como estavam.", a.pasteHint(it.N)...)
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
		return nil
	}
	if err := a.env.Refresh(); err != nil {
		a.log.Printf("refazer os arquivos do terminal: %v", err)
	}
	if !a.env.Loaded() {
		a.newWindowHint()
	}
	return nil
}

// checkRuns roda java -version antes de a JDK virar a padrão. Só no Linux,
// onde a mesma JDK pode não rodar em toda distribuição.
func (a *App) checkRuns(jdkDir string) error {
	if !a.p.Traits().Unix {
		return nil
	}
	_, _, err := javaexec.Version(jdkDir, a.p.Traits().JavaExe)
	if err != nil {
		a.log.Printf("java -version em %s falhou: %v", jdkDir, err)
	}
	return err
}

// askTakeOver pergunta antes de assumir o JAVA_HOME quando ele já aponta
// para outra JDK. No Linux, mostra também os arquivos do terminal que vão
// mudar. É uma pergunta só. Devolve true se pode configurar.
func (a *App) askTakeOver() (bool, error) {
	owner, jh, err := a.env.JavaHome()
	if err != nil {
		return false, err
	}
	files, err := a.env.Files()
	if err != nil {
		return false, err
	}
	if owner == envsetup.OwnerOther {
		a.ui.Warn("O JAVA_HOME já aponta para outra JDK:", jh)
	}
	if len(files) > 0 {
		a.ui.Warn("Para definir o JAVA_HOME e o PATH, o jdkm acrescenta um bloco curto no fim de:", files...)
		return a.confirm("      Posso mudar? Antes, guardo uma cópia de cada um."), nil
	}
	if owner != envsetup.OwnerOther {
		return true, nil
	}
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
			a.tx.switchHint)
	}
	a.log.Printf("atalho current: %q -> %q", before, jdkDir)
	_ = st.AddHistory(before, jdkDir)
	return nil
}

// confirmActive mostra a JDK ativa e roda java -version pela junction.
func (a *App) confirmActive() {
	desc, _ := describe(a.l.Current)
	a.ui.OK("JDK padrão agora: " + desc)
	if line, ver, err := javaexec.Version(a.l.Current, a.p.Traits().JavaExe); err == nil {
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
	rep, err := a.env.Configure()
	if err != nil {
		a.log.Printf("configuração falhou: %v", err)
		return fail(ExitError, "Não consegui configurar o JAVA_HOME e o PATH: "+err.Error(),
			"Nada foi apagado. Veja o log em "+a.l.Logs)
	}
	a.log.Printf("JAVA_HOME e PATH do usuário configurados")
	for _, line := range rep.Done {
		a.ui.Printf("   %s ok\n", dotted(line))
	}
	for _, m := range rep.Manual {
		a.log.Printf("sem permissão para mudar %s", m.Path)
		a.ui.Warn("Não consigo gravar em "+m.Path+". Cole estas linhas no fim dele:", m.Lines...)
	}
	for _, n := range rep.Notes {
		a.ui.Warn(n, "Nos outros, comuns em contêineres, ponha o JAVA_HOME e o PATH no ambiente,", "ou rode a linha que aparece no fim desta tela.")
	}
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
	more := a.tx.newWindowMore
	if cmd := a.env.ReloadCommand(); cmd != "" {
		more = append(append([]string{}, more...), "  "+cmd)
	}
	a.ui.Warn(a.tx.newWindow, more...)
}

// pasteHint são as linhas para quem não quer que o jdkm mude os arquivos do
// terminal. n é o número da JDK no list.
func (a *App) pasteHint(n int) []string {
	files := a.env.PasteLines()
	if len(files) == 0 {
		return nil
	}
	var out []string
	for _, f := range files {
		out = append(out, "Se preferir, cole você mesmo no fim de "+f.Path+":")
		for _, l := range f.Lines {
			out = append(out, "  "+l)
		}
	}
	return append(out, fmt.Sprintf("e depois rode: jdkm update %d", n))
}
