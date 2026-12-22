// Package app tem os comandos do jdkm.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"jdkm/internal/catalog"
	"jdkm/internal/envsetup"
	"jdkm/internal/jdkinfo"
	"jdkm/internal/layout"
	"jdkm/internal/logx"
	"jdkm/internal/netx"
	"jdkm/internal/platform"
	"jdkm/internal/store"
	"jdkm/internal/switcher"
	"jdkm/internal/ui"
)

// Version é a versão do app, trocada no build com -ldflags.
var Version = "0.2.0-dev"

// Códigos de saída (seção "Extras da versão 1" do plano).
const (
	ExitOK          = 0
	ExitError       = 1
	ExitUsage       = 2
	ExitNetwork     = 3
	ExitAdminDenied = 4
	ExitIntegrity   = 5
	ExitCancelled   = 6
)

// ExitErr é um erro com código de saída e próximo passo.
type ExitErr struct {
	Code  int
	Msg   string
	Hints []string
	// AsWarning mostra [!] em vez de [ERRO] (ex.: cancelado).
	AsWarning bool
}

func (e *ExitErr) Error() string { return e.Msg }

func fail(code int, msg string, hints ...string) *ExitErr {
	return &ExitErr{Code: code, Msg: msg, Hints: hints}
}

func cancelled(msg string, hints ...string) *ExitErr {
	return &ExitErr{Code: ExitCancelled, Msg: msg, Hints: hints, AsWarning: true}
}

// Options configura o app. Os testes trocam o catálogo, o cliente HTTP e a
// plataforma.
type Options struct {
	Platform   platform.Platform
	Out        io.Writer
	In         io.Reader
	CatalogURL string
	HTTP       *http.Client
	Policy     netx.Policy
	Arch       string
	Exe        string
	Color      bool
}

// DefaultOptions monta as opções reais.
func DefaultOptions(p platform.Platform) Options {
	pol := netx.Policy{AllowedHosts: netx.DefaultAllowedHosts}
	exe, _ := os.Executable()
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return Options{
		Platform:   p,
		Out:        os.Stdout,
		In:         os.Stdin,
		CatalogURL: catalog.DefaultBaseURL,
		HTTP:       netx.Client(pol, nil),
		Policy:     pol,
		Arch:       hostArch(),
		Exe:        exe,
	}
}

func hostArch() string {
	if runtime.GOARCH == "arm64" {
		return "aarch64"
	}
	return "x64"
}

// App guarda o estado de uma execução.
type App struct {
	opt      Options
	p        platform.Platform
	l        *layout.Layout
	ui       *ui.UI
	log      *logx.Logger
	st       *store.Store
	env      envsetup.Setup
	tx       *textos
	noHeader bool
	verbose  bool
	ctx      context.Context

	prompting   atomic.Bool
	releaseLock func()
}

// Run roda o jdkm com os argumentos e devolve o código de saída.
func Run(ctx context.Context, opt Options, args []string) int {
	if len(args) > 0 && args[0] == adminCommand && !opt.Platform.Traits().Unix {
		return runAdmin(ctx, opt.Platform, args[1:])
	}
	a := &App{opt: opt, p: opt.Platform, ctx: ctx, tx: textosFor(opt.Platform.Traits())}
	a.ui = ui.New(opt.Out, opt.In, opt.Color)

	var rest []string
	for _, arg := range args {
		switch arg {
		case "--verbose":
			a.verbose = true
		case "--no-header":
			a.noHeader = true
		case "--no-color":
			a.ui.Color = false
		default:
			rest = append(rest, arg)
		}
	}

	l, err := layout.Resolve(a.p)
	if err != nil {
		a.ui.Error(err.Error())
		return ExitError
	}
	a.l = l
	a.env = envsetup.New(a.p, l)

	cmd := ""
	if len(rest) > 0 {
		cmd = rest[0]
		rest = rest[1:]
	}
	if r, ok := a.p.(platform.Refuser); ok && !readOnly(cmd, rest) {
		if why := r.Refuse(); why != nil {
			a.ui.Error(why[0], why[1:]...)
			return ExitError
		}
	}
	if a.wantsLog(cmd, rest) {
		var verboseW io.Writer
		if a.verbose {
			verboseW = opt.Out
		}
		a.log = logx.Open(l.Logs, verboseW, l.RedactUser)
		a.log.Printf("início: jdkm %s %s (jdkm %s, %s)", cmd, strings.Join(rest, " "), Version, a.p.Name())
	}
	defer a.close()

	// Ctrl+C durante uma pergunta: cancela na hora.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			if a.prompting.Load() {
				a.ui.Println()
				a.ui.Warn("Cancelado. Nada mudou.")
				a.log.Printf("fim: cancelado na pergunta (Ctrl+C)")
				a.close()
				os.Exit(ExitCancelled)
			}
		case <-stop:
		}
	}()

	start := time.Now()
	err = a.dispatch(cmd, rest)
	code := ExitOK
	if err != nil {
		var ee *ExitErr
		if !errors.As(err, &ee) {
			ee = fail(ExitError, err.Error())
		}
		if ee.AsWarning {
			a.ui.Warn(ee.Msg, ee.Hints...)
		} else {
			a.ui.Error(ee.Msg, ee.Hints...)
		}
		code = ee.Code
		a.log.Printf("erro: %s", ee.Msg)
	}
	a.log.Printf("fim: código %d em %s", code, time.Since(start).Round(time.Millisecond))
	return code
}

// readOnly diz se o comando só mostra ajuda ou versão, sem abrir nada.
func readOnly(cmd string, args []string) bool {
	switch cmd {
	case "", "help", "--help", "-h", "/?", "version", "--version", "-v":
		return true
	}
	for _, x := range args {
		if x == "--help" || x == "-h" {
			return true
		}
	}
	return false
}

// wantsLog: comandos que mudam o sistema sempre gravam log; os de leitura
// só gravam se o jdkm já existe na máquina (para não criar pastas à toa).
func (a *App) wantsLog(cmd string, args []string) bool {
	for _, x := range args {
		if x == "--help" || x == "-h" {
			cmd = "help"
		}
	}
	switch cmd {
	case "update", "use", "download":
		return true
	}
	if r, ok := a.p.(platform.Refuser); ok && r.Refuse() != nil {
		return false
	}
	_, err := os.Stat(a.l.AppDir)
	return err == nil
}

func (a *App) close() {
	if a.st != nil {
		a.st.Close()
		a.st = nil
	}
	a.log.Close()
}

var phase2 = map[string]bool{
	"init": true, "list-remote": true, "current": true, "remove": true, "import": true,
	"scan": true, "forget": true, "doctor": true, "exec": true, "alias": true, "config": true,
}

func (a *App) dispatch(cmd string, args []string) error {
	for _, x := range args {
		if x == "--help" || x == "-h" {
			return a.cmdHelp(cmd)
		}
	}
	switch cmd {
	case "", "--help", "-h", "help", "/?":
		if cmd == "help" && len(args) > 0 {
			return a.cmdHelp(args[0])
		}
		return a.cmdHelp("")
	case "--version", "-v", "version":
		return a.cmdVersion()
	case "list", "ls":
		return a.cmdList(args)
	case "update", "use":
		return a.cmdUpdate(args)
	case "download":
		return a.cmdDownload(args)
	case "uninstall":
		return a.cmdUninstall(args)
	}
	if phase2[cmd] {
		return fail(ExitUsage, fmt.Sprintf("O comando %s ainda não existe nesta versão; ele chega na fase 2.", cmd),
			"Veja o que já funciona com: jdkm --help")
	}
	return fail(ExitUsage, fmt.Sprintf("Comando desconhecido: %s", cmd), "Veja os comandos com: jdkm --help")
}

// ---------------------------------------------------------------------------
// Banco, trava e lista

// openStore abre o banco. Se create for false e o jdkm ainda não existe na
// máquina, devolve nil sem criar nada.
func (a *App) openStore(create bool) (*store.Store, error) {
	if a.st != nil {
		return a.st, nil
	}
	if !create {
		if _, err := os.Stat(a.l.DB); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
	}
	if err := os.MkdirAll(a.l.AppDir, 0o755); err != nil {
		return nil, err
	}
	st, err := store.Open(a.l.DB, filepath.Join(a.l.Backup, "changes.log"), pathCase(a.p))
	if err != nil {
		return nil, err
	}
	a.st = st
	a.env.UseStore(st)
	return st, nil
}

// pathCase diz como o banco compara caminhos neste sistema.
func pathCase(p platform.Platform) store.PathCase {
	if p.Traits().Unix {
		return store.KeepCase
	}
	return store.FoldCase
}

// lock pega a trava de execução única. Espera até 10 segundos.
func (a *App) lock() (func(), error) {
	if err := os.MkdirAll(a.l.AppDir, 0o755); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(10 * time.Second)
	warned := false
	for {
		c, err := a.p.LockFile(a.l.Lock)
		if err == nil {
			return func() { c.Close() }, nil
		}
		if !errors.Is(err, platform.ErrLocked) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fail(ExitError, "Outro jdkm está em execução.", "Tente de novo quando ele terminar.")
		}
		if !warned {
			a.ui.Warn("Outro jdkm está em execução. Esperando ele terminar...")
			warned = true
		}
		select {
		case <-a.ctx.Done():
			return nil, cancelled("Cancelado. Nada mudou.")
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// item é uma JDK numerada como no list.
type item struct {
	N    int
	JDK  store.JDK
	Ver  jdkinfo.Version
	Miss bool // pasta não encontrada
}

// items devolve as JDKs instaladas pelo app, em ordem de versão, numeradas
// a partir de 1.
func (a *App) items() ([]item, error) {
	st, err := a.openStore(false)
	if err != nil || st == nil {
		return nil, err
	}
	jdks, err := st.ListJDKs(false)
	if err != nil {
		return nil, err
	}
	out := make([]item, 0, len(jdks))
	for _, j := range jdks {
		src := j.FullVersion
		if src == "" {
			src = j.Version
		}
		v, _ := jdkinfo.ParseVersion(src)
		_, statErr := os.Stat(j.Path)
		out = append(out, item{JDK: j, Ver: v, Miss: statErr != nil})
	}
	sort.SliceStable(out, func(i, k int) bool {
		if c := out[i].Ver.Compare(out[k].Ver); c != 0 {
			return c < 0
		}
		return out[i].JDK.Vendor < out[k].JDK.Vendor
	})
	for i := range out {
		out[i].N = i + 1
	}
	return out, nil
}

// currentTarget devolve a pasta para onde a junction aponta, ou "".
func (a *App) currentTarget() string {
	t, err := switcher.Target(a.p, a.l.Current)
	if err != nil {
		return ""
	}
	return t
}

// describe devolve "Temurin 21.0.5 (x64)" lendo o release da pasta.
func describe(dir string) (string, bool) {
	r, err := jdkinfo.ReadRelease(dir)
	if err != nil {
		return "", false
	}
	return fmt.Sprintf("%s %s (%s)", r.Vendor(), r.Version.String(), r.Arch()), true
}

// ---------------------------------------------------------------------------
// Cabeçalho

func (a *App) header() {
	if a.noHeader {
		return
	}
	a.ui.Printf(" jdkm %s\n", Version)
	owner, jh, _ := a.env.JavaHome()
	target := a.currentTarget()
	switch {
	case owner == envsetup.OwnerOther:
		a.ui.Printf(" JDK padrão: definida fora do jdkm (JAVA_HOME = %s)\n", jh)
	case target != "":
		desc, ok := describe(target)
		if !ok {
			desc = target + " (pasta sem arquivo release)"
		}
		if owner == envsetup.OwnerJdkm {
			a.ui.Printf(" JDK padrão: %s\n", desc)
		} else {
			a.ui.Printf(" JDK do jdkm: %s (o JAVA_HOME ainda não aponta para o jdkm)\n", desc)
		}
	default:
		a.ui.Println(" Nenhuma JDK padrão definida.")
	}
	a.ui.Println(ui.Separator)
	if owner == envsetup.OwnerJdkm {
		a.warnConflicts()
	}
}

// warnConflicts avisa se o java que o PATH encontra primeiro não é o do jdkm.
func (a *App) warnConflicts() {
	if jh := a.env.JavaHomeConflict(); jh != "" {
		a.log.Printf("JAVA_HOME mudado depois do jdkm: %s", jh)
		a.ui.Warn("Neste terminal, o JAVA_HOME não é o do jdkm:", jh,
			"Algo o mudou depois que o jdkm definiu: outra ferramenta ou um export.")
	}
	conf, err := a.env.PathConflicts()
	if err != nil || len(conf) == 0 {
		return
	}
	a.log.Printf("conflito no PATH: %s", conf[0])
	a.ui.Warn("O java que o PATH encontra primeiro não é o do jdkm:",
		append([]string{conf[0]}, a.tx.pathConflict...)...)
}

// ask faz uma pergunta marcando que Ctrl+C deve cancelar na hora.
func (a *App) ask(prompt string) (string, bool) {
	a.prompting.Store(true)
	defer a.prompting.Store(false)
	return a.ui.Ask(prompt)
}

func (a *App) confirm(prompt string) bool {
	a.prompting.Store(true)
	defer a.prompting.Store(false)
	return a.ui.Confirm(prompt)
}
