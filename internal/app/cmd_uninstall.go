package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"jdkm/internal/envsetup"
	"jdkm/internal/layout"
	"jdkm/internal/platform"
	"jdkm/internal/safety"
	"jdkm/internal/store"
	"jdkm/internal/ui"
)

type jdkPlan struct {
	J      store.JDK
	Size   int64
	Admin  bool
	Reason string // vazio = pode apagar
}

type uninstallPlan struct {
	JDKs        []jdkPlan
	Imported    []store.JDK
	Backup      *envsetup.Backup
	JavaHome    string // ação no JAVA_HOME ("" = não mexe)
	JavaHomeOwn envsetup.Owner
	PathEntry   bool
	Junction    bool
}

func (a *App) cmdUninstall(args []string) error {
	dry := false
	for _, x := range args {
		if x == "--dry-run" {
			dry = true
			continue
		}
		return fail(ExitUsage, "Opção desconhecida: "+x, "Veja as opções com: jdkm uninstall --help")
	}
	a.header()
	if !exists(a.l.AppDir) && !exists(a.l.AdminRoot) {
		a.ui.Println(" O jdkm não tem nada instalado neste computador. Nada mudou.")
		return nil
	}
	if !dry {
		unlock, err := a.lock()
		if err != nil {
			return err
		}
		a.releaseLock = unlock
		defer func() { a.releaseLock() }()
	}
	if _, err := a.openStore(true); err != nil {
		return err
	}
	plan, err := a.planUninstall()
	if err != nil {
		return err
	}
	a.printUninstallPlan(plan)
	if dry {
		a.ui.Println()
		a.ui.Println(" (--dry-run: nada foi mudado)")
		return nil
	}
	a.ui.Println()
	if !a.confirm(" Isto não pode ser desfeito. Continuar?") {
		return cancelled("Cancelado. Nada mudou.")
	}
	a.ui.Println()
	return a.runUninstall(plan)
}

func (a *App) planUninstall() (*uninstallPlan, error) {
	plan := &uninstallPlan{}
	all, err := a.st.ListJDKs(true)
	if err != nil {
		return nil, err
	}
	for _, j := range all {
		if j.Source != "installed" {
			plan.Imported = append(plan.Imported, j)
			continue
		}
		jp := jdkPlan{J: j, Admin: layout.SamePath(filepath.Dir(j.Path), a.l.AdminBase)}
		if ok, _ := a.st.HasChange(store.ChangeJDKInstalled, j.Path); !ok {
			jp.Reason = "não está no registro de mudanças do jdkm"
		} else if err := safety.CheckJDKDeletable(a.p, a.l, j.Path, a.l.KnownBases()); err != nil {
			var ref *safety.ErrRefused
			if errors.As(err, &ref) {
				jp.Reason = ref.Reason
			} else {
				jp.Reason = err.Error()
			}
		} else {
			jp.Size = safety.DirSize(a.p, j.Path)
		}
		plan.JDKs = append(plan.JDKs, jp)
	}
	if plan.Backup, err = a.env.LoadBackup(); err != nil {
		return nil, err
	}
	cur, err := a.p.GetEnv(platform.User, "JAVA_HOME")
	if err != nil {
		return nil, err
	}
	owner, _, _ := a.env.JavaHome()
	plan.JavaHomeOwn = owner
	if cur.Exists && owner == envsetup.OwnerJdkm {
		if plan.Backup != nil && plan.Backup.UserJavaHome.Exists {
			plan.JavaHome = "valor de antes do jdkm (" + plan.Backup.UserJavaHome.Value + ")"
		} else {
			plan.JavaHome = "apagar (não existia antes do jdkm)"
		}
	}
	up, _ := a.p.GetEnv(platform.User, "Path")
	for _, en := range envsetup.SplitPath(up.Value) {
		if en == envsetup.PathEntry() || layout.SamePath(en, filepath.Join(a.l.Current, "bin")) {
			plan.PathEntry = true
		}
	}
	plan.Junction = exists(a.l.Current)
	return plan, nil
}

func (a *App) printUninstallPlan(plan *uninstallPlan) {
	a.ui.Println(" O jdkm vai desfazer tudo o que fez neste computador.")
	a.ui.Println()
	a.ui.Println(" Apagar:")
	var ok []jdkPlan
	var skipped []jdkPlan
	var total int64
	for _, jp := range plan.JDKs {
		if jp.Reason == "" {
			ok = append(ok, jp)
			total += jp.Size
		} else {
			skipped = append(skipped, jp)
		}
	}
	if len(ok) > 0 {
		word := "JDKs instaladas"
		if len(ok) == 1 {
			word = "JDK instalada"
		}
		a.ui.Printf("   - %d %s pelo jdkm (%s)\n", len(ok), word, ui.HumanBytes(total))
		for _, jp := range ok {
			a.ui.Printf("       %s\n", jp.J.Path)
		}
	}
	if plan.Junction {
		a.ui.Printf("   - atalho current: %s\n", a.l.Current)
	}
	a.ui.Printf("   - banco, cache, logs e backup: %s\n", a.l.AppDir)
	if plan.JavaHome != "" || plan.PathEntry {
		a.ui.Println(" Restaurar:")
		if plan.JavaHome != "" {
			a.ui.Printf("   - JAVA_HOME  -> %s\n", plan.JavaHome)
		}
		if plan.PathEntry {
			a.ui.Println("   - PATH       -> tirar só a entrada que o jdkm colocou")
		}
	}
	a.ui.Println(" Não mexe em:")
	a.ui.Println("   - JDKs instaladas fora do jdkm")
	if plan.JavaHomeOwn == envsetup.OwnerOther {
		a.ui.Println("   - JAVA_HOME, que hoje aponta para fora do jdkm")
	}
	a.ui.Printf("   - o próprio jdkm.exe (%s)\n", a.opt.Exe)
	if len(skipped) > 0 {
		a.ui.Println()
		a.ui.Warn("Estas pastas não passaram nas travas de segurança e vão ficar onde estão:")
		for _, jp := range skipped {
			a.ui.Printf("      %s\n        motivo: %s\n", jp.J.Path, jp.Reason)
		}
	}
}

// step roda um passo e para se o usuário apertou Ctrl+C antes dele.
func (a *App) runUninstall(plan *uninstallPlan) error {
	var done []string
	step := func(label string, fn func() (string, error)) error {
		if a.ctx.Err() != nil {
			return cancelled("Desinstalação interrompida. Já desfeito: "+joinOrNone(done)+".",
				"Rode jdkm uninstall de novo para terminar.")
		}
		a.ui.Printf(" %s", ui.Dots(label))
		result, err := fn()
		if err != nil {
			a.ui.Println("falhou")
			a.log.Printf("uninstall: %s: %v", label, err)
			var ee *ExitErr
			if errors.As(err, &ee) {
				ee.Hints = append(ee.Hints, "Já desfeito: "+joinOrNone(done)+".", "Rode jdkm uninstall de novo para terminar.")
				return ee
			}
			return fail(ExitError, fmt.Sprintf("Parei em \"%s\": %v", label, err),
				"Já desfeito: "+joinOrNone(done)+".", "Rode jdkm uninstall de novo para terminar.")
		}
		if result == "" {
			result = "ok"
		}
		a.ui.Println(result)
		a.log.Printf("uninstall: %s: %s", label, result)
		done = append(done, label)
		return nil
	}

	if err := step("Restaurando JAVA_HOME", func() (string, error) {
		changed, err := a.env.RestoreJavaHome(plan.Backup)
		if err != nil || changed {
			return "", err
		}
		return "sem mudança", nil
	}); err != nil {
		return err
	}
	if err := step("Limpando PATH", func() (string, error) {
		changed, err := a.env.RemovePathEntry(plan.Backup)
		if err != nil || changed {
			return "", err
		}
		return "sem mudança", nil
	}); err != nil {
		return err
	}
	if err := step("Apagando atalho current", func() (string, error) {
		if !exists(a.l.Current) {
			return "não existia", nil
		}
		if rp, err := a.p.IsReparsePoint(a.l.Current); err != nil {
			return "", err
		} else if !rp {
			return "", fmt.Errorf("%s não é uma junction; não vou apagar", a.l.Current)
		}
		_ = a.p.RemoveLink(a.l.Current + ".new")
		return "", a.p.RemoveLink(a.l.Current)
	}); err != nil {
		return err
	}

	var adminPaths, userPaths []jdkPlan
	for _, jp := range plan.JDKs {
		if jp.Reason != "" {
			continue
		}
		if jp.Admin && !a.p.IsElevated() {
			adminPaths = append(adminPaths, jp)
		} else {
			userPaths = append(userPaths, jp)
		}
	}
	if len(userPaths) > 0 {
		if err := step("Apagando JDKs", func() (string, error) {
			for _, jp := range userPaths {
				if err := removeJDK(a.p, a.l, jp.J.Path, a.l.KnownBases()); err != nil {
					return "", err
				}
				_ = a.st.DeleteJDK(jp.J.ID)
			}
			removeIfEmpty(a.p, a.l.UserBase)
			if a.p.IsElevated() {
				removeIfEmpty(a.p, a.l.AdminBase)
				removeIfEmpty(a.p, a.l.AdminRoot)
			}
			return "", nil
		}); err != nil {
			return err
		}
	}
	if len(adminPaths) > 0 {
		if err := step("Apagando JDKs (pede permissão de administrador)", func() (string, error) {
			args := []string{adminCommand, "remove"}
			for _, jp := range adminPaths {
				args = append(args, "--path", jp.J.Path)
			}
			code, err := a.p.RunElevated(a.opt.Exe, args)
			if errors.Is(err, platform.ErrElevationDenied) {
				return "", fail(ExitAdminDenied, "A permissão de administrador foi negada. As JDKs da pasta de programas ficaram.")
			}
			if err != nil {
				return "", err
			}
			left := 0
			for _, jp := range adminPaths {
				if exists(jp.J.Path) {
					left++
				} else {
					_ = a.st.DeleteJDK(jp.J.ID)
				}
			}
			if code != adminOK || left > 0 {
				return "", fmt.Errorf("%d pasta(s) não foram apagadas (detalhes no log em %s)", left, a.l.Logs)
			}
			return "", nil
		}); err != nil {
			return err
		}
	} else if exists(a.l.AdminRoot) && !a.p.IsElevated() {
		// Pastas vazias na pasta de programas pedem admin para apagar; se
		// não há JDK lá, deixa sem pedir UAC só por isso.
		a.log.Printf("uninstall: %s ficou (vazia, apagar pede admin)", a.l.AdminRoot)
	}

	if err := step("Avisando o Windows da mudança", func() (string, error) {
		return "", a.p.BroadcastEnvChange()
	}); err != nil {
		return err
	}
	if err := step("Apagando cache, banco, logs e backup", func() (string, error) {
		a.log.Printf("uninstall: apagando %s", a.l.AppDir)
		a.close()
		if a.releaseLock != nil {
			a.releaseLock()
			a.releaseLock = func() {}
		}
		return "", a.removeAppDir()
	}); err != nil {
		return err
	}

	a.ui.OK("jdkm desinstalado. O sistema voltou ao estado de antes.")
	if plan.JavaHome != "" || plan.PathEntry {
		a.ui.Warn("Abra uma nova janela do CMD para ela enxergar o JAVA_HOME restaurado.")
	}
	a.ui.Printf("      O arquivo jdkm.exe continua em %s; apague quando quiser.\n", a.opt.Exe)
	if exists(a.l.AdminRoot) {
		if entries, _ := os.ReadDir(a.l.AdminBase); len(entries) > 0 {
			a.ui.Printf("      A pasta %s ficou porque tem arquivos que não são do jdkm.\n", a.l.AdminBase)
		} else {
			a.ui.Printf("      A pasta vazia %s ficou; apagar pede administrador.\n", a.l.AdminRoot)
		}
	}
	return nil
}

// removeAppDir apaga %LOCALAPPDATA%\jdkm sem seguir atalhos. As JDKs da
// base do usuário já saíram no passo anterior; se ainda houver alguma lá
// (que não passou nas travas), a pasta java fica.
func (a *App) removeAppDir() error {
	entries, err := os.ReadDir(a.l.AppDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := filepath.Join(a.l.AppDir, e.Name())
		if layout.SamePath(p, a.l.UserBase) {
			removeIfEmpty(a.p, p)
			continue
		}
		if err := safety.RemoveTree(a.p, p); err != nil {
			return err
		}
	}
	removeIfEmpty(a.p, a.l.AppDir)
	return nil
}

func joinOrNone(s []string) string {
	if len(s) == 0 {
		return "nada"
	}
	out := ""
	for i, x := range s {
		if i > 0 {
			out += ", "
		}
		out += x
	}
	return out
}
