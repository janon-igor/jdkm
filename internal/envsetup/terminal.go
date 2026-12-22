package envsetup

// A versão do Linux: JAVA_HOME e PATH nos arquivos do terminal.
//
// O jdkm grava as variáveis em arquivos dele, na pasta do app: env.sh (sh,
// ash, bash e zsh) e env.fish. Nos arquivos do usuário entra só um bloco
// curto, entre duas marcas, que carrega o env.sh. O fish tem uma pasta para
// isso, então nele o jdkm cria um arquivo próprio.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jdkm/internal/layout"
	"jdkm/internal/platform"
	"jdkm/internal/store"
)

const (
	blockStart = "# início do jdkm"
	blockEnd   = "# fim do jdkm"
	// settingManual marca um arquivo em que o jdkm não conseguiu gravar e
	// cujas linhas ficaram para o usuário colar.
	settingManual = "env_manual:"
)

// Terminal cuida dos arquivos do terminal no Linux.
type Terminal struct {
	H platform.ShellHost
	L *layout.Layout
	S *store.Store
}

// UseStore entrega o banco.
func (e *Terminal) UseStore(s *store.Store) { e.S = s }

// target é um arquivo que precisa carregar a configuração do jdkm.
type target struct {
	path string
	fish bool
}

func (e *Terminal) envSh() string   { return filepath.Join(e.L.AppDir, "env.sh") }
func (e *Terminal) envFish() string { return filepath.Join(e.L.AppDir, "env.fish") }
func (e *Terminal) ourBin() string  { return filepath.Join(e.L.Current, "bin") }

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// configDir é a pasta de configuração do fish: XDG_CONFIG_HOME ou ~/.config.
func (e *Terminal) fishDir() string {
	base := e.H.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(e.L.Profile, ".config")
	}
	return filepath.Join(base, "fish")
}

// targets diz quais arquivos precisam do bloco: os do terminal padrão da
// conta, os do terminal que chamou o jdkm e os dos outros terminais que já
// têm configuração.
func (e *Terminal) targets() []target {
	home := func(name string) string { return filepath.Join(e.L.Profile, name) }
	use := map[string]bool{}
	for _, s := range e.H.AccountShells() {
		switch s {
		case "bash", "zsh", "fish":
			use[s] = true
		case "sh", "ash", "dash", "busybox":
			use["sh"] = true
		}
	}
	switch s := e.H.ParentShell(); s {
	case "bash", "zsh", "fish":
		use[s] = true
	}
	zdir := e.H.Getenv("ZDOTDIR")
	if !filepath.IsAbs(zdir) {
		zdir = e.L.Profile
	}
	if fileExists(home(".bashrc")) || fileExists(home(".bash_profile")) || fileExists(home(".bash_login")) {
		use["bash"] = true
	}
	if fileExists(filepath.Join(zdir, ".zshrc")) {
		use["zsh"] = true
	}
	if fileExists(e.fishDir()) {
		use["fish"] = true
	}
	if len(use) == 0 {
		use["sh"] = true
	}

	var out []target
	add := func(path string, fish bool) {
		for _, t := range out {
			if t.path == path {
				return
			}
		}
		out = append(out, target{path, fish})
	}
	if use["bash"] {
		add(home(".bashrc"), false)
		// O bash de login lê só o primeiro destes que existir.
		login := home(".profile")
		for _, n := range []string{".bash_profile", ".bash_login"} {
			if fileExists(home(n)) {
				login = home(n)
				break
			}
		}
		add(login, false)
	}
	if use["sh"] {
		add(home(".profile"), false)
	}
	if use["zsh"] {
		add(filepath.Join(zdir, ".zshrc"), false)
	}
	if use["fish"] {
		add(filepath.Join(e.fishDir(), "conf.d", "jdkm.fish"), true)
	}
	return out
}

// ---------------------------------------------------------------------------
// Texto dos arquivos

// shQuote protege um texto entre aspas simples para sh, bash e zsh.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// fishQuote faz o mesmo para o fish, em que \ vale dentro das aspas.
func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(s) + "'"
}

// homeRef escreve o caminho com $HOME quando ele fica na pasta do usuário,
// para o bloco continuar valendo se os arquivos forem levados para outra
// máquina. Serve para sh e fish.
func (e *Terminal) homeRef(path string) string {
	rel, ok := strings.CutPrefix(path, strings.TrimRight(e.L.Profile, "/")+"/")
	prefix := "$HOME/"
	if !ok {
		rel, prefix = path, ""
	}
	return `"` + prefix + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`").Replace(rel) + `"`
}

func (e *Terminal) block(fish bool) string {
	if fish {
		p := e.homeRef(e.envFish())
		return blockStart + "\nif test -f " + p + "\n    source " + p + "\nend\n" + blockEnd + "\n"
	}
	p := e.homeRef(e.envSh())
	return blockStart + "\nif [ -f " + p + " ]; then . " + p + "; fi\n" + blockEnd + "\n"
}

// ReloadCommand carrega a configuração no terminal que chamou o jdkm.
func (e *Terminal) ReloadCommand() string {
	if e.H.ParentShell() == "fish" {
		return "source " + e.homeRef(e.envFish())
	}
	return ". " + e.homeRef(e.envSh())
}

func (e *Terminal) envShText() string {
	return `# Criado pelo jdkm, que refaz este arquivo quando precisa: não edite.
# Define o JAVA_HOME e põe o java do jdkm no começo do PATH.
# Vale para sh, ash, bash e zsh.
if [ -x ` + shQuote(filepath.Join(e.ourBin(), "java")) + ` ]; then
  JDKM_HOME=` + shQuote(e.L.AppDir) + `
  JAVA_HOME="$JDKM_HOME/current"
  export JDKM_HOME JAVA_HOME
  case "${PATH-}:" in
    "$JAVA_HOME/bin:"*) ;;
    *)
      # Se a pasta já estava no meio do PATH, sai de lá antes.
      _jdkm_path=":${PATH-}:"
      while :; do
        case "$_jdkm_path" in
          *":$JAVA_HOME/bin:"*)
            _jdkm_path="${_jdkm_path%%":$JAVA_HOME/bin:"*}:${_jdkm_path#*":$JAVA_HOME/bin:"}" ;;
          *) break ;;
        esac
      done
      _jdkm_path="${_jdkm_path#:}"
      _jdkm_path="${_jdkm_path%:}"
      PATH="$JAVA_HOME/bin${_jdkm_path:+:$_jdkm_path}"
      export PATH
      unset _jdkm_path ;;
  esac
fi
`
}

func (e *Terminal) envFishText() string {
	return `# Criado pelo jdkm, que refaz este arquivo quando precisa: não edite.
# Define o JAVA_HOME e põe o java do jdkm no começo do PATH do fish.
if test -x ` + fishQuote(filepath.Join(e.ourBin(), "java")) + `
    set -gx JDKM_HOME ` + fishQuote(e.L.AppDir) + `
    set -gx JAVA_HOME "$JDKM_HOME/current"
    set -l jdkm_path "$JAVA_HOME/bin"
    for d in $PATH
        if test "$d" != "$JAVA_HOME/bin"
            set jdkm_path $jdkm_path "$d"
        end
    end
    set -gx PATH $jdkm_path
end
`
}

// writeEnvFiles grava o env.sh e o env.fish se faltarem ou tiverem mudado.
func (e *Terminal) writeEnvFiles() error {
	if err := os.MkdirAll(e.L.AppDir, 0o755); err != nil {
		return err
	}
	for path, text := range map[string]string{e.envSh(): e.envShText(), e.envFish(): e.envFishText()} {
		if b, err := os.ReadFile(path); err == nil && string(b) == text {
			continue
		}
		if err := e.H.ReplaceFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Bloco nos arquivos do usuário

// findBlock acha o bloco do jdkm: devolve onde ele começa e onde termina,
// com a quebra de linha. Um começo sem fim por perto não conta, para nunca
// levar junto linhas do usuário.
func findBlock(b []byte) (start, end int, ok bool) {
	const maxLines = 10
	start, lines := -1, 0
	for pos := 0; pos < len(b); {
		next := len(b)
		if i := bytes.IndexByte(b[pos:], '\n'); i >= 0 {
			next = pos + i + 1
		}
		line := strings.TrimSpace(string(b[pos:next]))
		switch {
		case line == blockStart:
			start, lines = pos, 0
		case line == blockEnd && start >= 0:
			return start, next, true
		case start >= 0:
			if lines++; lines > maxLines {
				start = -1
			}
		}
		pos = next
	}
	return 0, 0, false
}

func hasBlock(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	_, _, ok := findBlock(b)
	return ok
}

// loadsEnv diz se o arquivo já carrega a configuração do jdkm, pelo bloco ou
// por uma linha que o próprio usuário colou.
func (e *Terminal) loadsEnv(t target) bool {
	b, err := os.ReadFile(t.path)
	if err != nil {
		return false
	}
	file := e.envSh()
	if t.fish {
		file = e.envFish()
	}
	names := []string{file}
	if rel, ok := strings.CutPrefix(file, strings.TrimRight(e.L.Profile, "/")+"/"); ok {
		names = append(names, "$HOME/"+rel, "${HOME}/"+rel, "~/"+rel)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "#") {
			continue
		}
		for _, n := range names {
			if strings.Contains(line, n) {
				return true
			}
		}
	}
	return false
}

// handled diz se o arquivo já está resolvido.
func (e *Terminal) handled(t target) bool {
	if e.loadsEnv(t) {
		return true
	}
	if e.S == nil || e.canEdit(t.path) {
		return false
	}
	_, manual, _ := e.S.Setting(settingManual + t.path)
	return manual
}

// realPath segue o arquivo que é um atalho (comum em quem guarda os
// arquivos num repositório), para mudar o de verdade e manter o atalho.
func (e *Terminal) realPath(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return path
}

// canEdit diz se dá para mudar o arquivo. Um atalho quebrado não conta: o
// jdkm não sabe onde o usuário queria o arquivo.
func (e *Terminal) canEdit(path string) bool {
	real := e.realPath(path)
	if fi, err := os.Lstat(real); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return false
	}
	return e.H.CanWrite(real)
}

// short mostra o caminho com ~ no lugar da pasta do usuário.
func (e *Terminal) short(path string) string {
	if rel, ok := strings.CutPrefix(path, strings.TrimRight(e.L.Profile, "/")+"/"); ok {
		return "~/" + rel
	}
	return path
}

// ---------------------------------------------------------------------------
// Estado

func (e *Terminal) anyBlock() bool {
	for _, t := range e.targets() {
		if e.loadsEnv(t) {
			return true
		}
	}
	return false
}

// managedOutside diz se quem define o JAVA_HOME do jdkm é o próprio ambiente
// (por exemplo, as linhas ENV de um Dockerfile), sem os arquivos do terminal.
func (e *Terminal) managedOutside() bool {
	if e.H.Getenv("JDKM_HOME") != "" || !layout.SamePath(e.javaHomeVar(), e.L.Current) {
		return false
	}
	for _, d := range filepath.SplitList(e.H.Getenv("PATH")) {
		if layout.SamePath(d, e.ourBin()) {
			return true
		}
	}
	return false
}

func (e *Terminal) javaHomeVar() string { return strings.TrimSpace(e.H.Getenv("JAVA_HOME")) }

// Loaded diz se o terminal que chamou o jdkm já enxerga a configuração.
func (e *Terminal) Loaded() bool {
	return e.managedOutside() || layout.SamePath(e.H.Getenv("JDKM_HOME"), e.L.AppDir)
}

// JavaHome: com o bloco do jdkm nos arquivos, o JAVA_HOME é do jdkm, mesmo
// num terminal aberto antes. Sem ele, vale a variável do terminal.
func (e *Terminal) JavaHome() (Owner, string, error) {
	jh := e.javaHomeVar()
	switch {
	case e.anyBlock() || e.managedOutside():
		return OwnerJdkm, e.L.Current, nil
	case jh == "":
		return OwnerNone, "", nil
	case layout.SamePath(jh, e.L.Current):
		if fileExists(e.L.Current) {
			return OwnerJdkm, jh, nil
		}
		return OwnerNone, "", nil // sobra de um jdkm já desinstalado
	}
	return OwnerOther, jh, nil
}

// IsConfigured diz se todos os terminais em uso já carregam a configuração.
func (e *Terminal) IsConfigured() (bool, error) {
	if e.managedOutside() {
		return true, nil
	}
	files, err := e.Files()
	return len(files) == 0, err
}

// Files são os arquivos que ainda precisam do bloco.
func (e *Terminal) Files() ([]string, error) {
	var out []string
	for _, t := range e.targets() {
		if !e.handled(t) {
			out = append(out, e.short(t.path))
		}
	}
	return out, nil
}

// PasteLines são as linhas para quem prefere colar em vez de deixar o jdkm
// mudar os arquivos.
func (e *Terminal) PasteLines() []ManualFile {
	var sh, fish []string
	for _, t := range e.targets() {
		switch {
		case e.handled(t):
		case t.fish:
			fish = append(fish, e.short(t.path))
		default:
			sh = append(sh, e.short(t.path))
		}
	}
	var out []ManualFile
	if len(sh) > 0 {
		out = append(out, ManualFile{strings.Join(sh, " e de "), blockLines(e.block(false))})
	}
	if len(fish) > 0 {
		out = append(out, ManualFile{fish[0], blockLines(e.block(true))})
	}
	return out
}

func blockLines(block string) []string { return strings.Split(strings.TrimSpace(block), "\n") }

// PathConflicts devolve as pastas do PATH deste terminal com outro java
// antes do java do jdkm. Num terminal que ainda não carregou a configuração
// não há o que comparar.
func (e *Terminal) PathConflicts() ([]string, error) {
	if !e.Loaded() {
		return nil, nil
	}
	var out []string
	for _, d := range filepath.SplitList(e.H.Getenv("PATH")) {
		if layout.SamePath(d, e.ourBin()) {
			break
		}
		fi, err := os.Stat(filepath.Join(d, "java"))
		if filepath.IsAbs(d) && err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
			out = append(out, d)
		}
	}
	return out, nil
}

// JavaHomeConflict devolve o JAVA_HOME deste terminal se algo o mudou depois
// de o jdkm definir, ou "".
func (e *Terminal) JavaHomeConflict() string {
	if jh := e.javaHomeVar(); e.Loaded() && !layout.SamePath(jh, e.L.Current) {
		if jh == "" {
			return "(vazio)"
		}
		return jh
	}
	return ""
}

// ---------------------------------------------------------------------------
// Backup e configuração

// terminalBackup é o registro dos arquivos do usuário antes do jdkm.
type terminalBackup struct {
	CreatedAt time.Time    `json:"created_at"`
	Files     []fileBackup `json:"files"`
}

type fileBackup struct {
	// Path é o arquivo que o terminal lê; Real, o que foi mudado, quando o
	// primeiro é um atalho.
	Path    string `json:"path"`
	Real    string `json:"real"`
	Existed bool   `json:"existed"`
	// Copy é o nome da cópia na pasta de backup.
	Copy string `json:"copy,omitempty"`
	// Dirs são as pastas que o jdkm criou para o arquivo, da de dentro para
	// a de fora.
	Dirs []string `json:"dirs,omitempty"`
}

func (e *Terminal) backupFile() string { return filepath.Join(e.L.Backup, "terminal.json") }

func (e *Terminal) loadBackup() (*terminalBackup, error) {
	b, err := os.ReadFile(e.backupFile())
	if errors.Is(err, os.ErrNotExist) {
		return &terminalBackup{CreatedAt: time.Now().UTC()}, nil
	}
	if err != nil {
		return nil, err
	}
	var bk terminalBackup
	if err := json.Unmarshal(b, &bk); err != nil {
		return nil, fmt.Errorf("ler %s: %w", e.backupFile(), err)
	}
	return &bk, nil
}

func (bk *terminalBackup) find(path string) *fileBackup {
	for i := range bk.Files {
		if bk.Files[i].Path == path {
			return &bk.Files[i]
		}
	}
	return nil
}

// saveBackup guarda a cópia do arquivo e o registro, antes da mudança. Só o
// dono pode ler: um .bashrc às vezes tem senhas. Se já há uma cópia de uma
// configuração anterior, ela é trocada pela de agora.
func (e *Terminal) saveBackup(t target, real string, content []byte, existed bool) error {
	if err := os.MkdirAll(e.L.Backup, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(e.L.Backup, 0o700); err != nil {
		return err
	}
	bk, err := e.loadBackup()
	if err != nil {
		return err
	}
	entry := bk.find(t.path)
	if entry == nil {
		bk.Files = append(bk.Files, fileBackup{Path: t.path})
		entry = &bk.Files[len(bk.Files)-1]
	}
	entry.Real, entry.Existed, entry.Copy = real, existed, ""
	if existed {
		entry.Copy = strings.TrimPrefix(strings.ReplaceAll(e.short(t.path), "/", "_"), "~_")
		if err := e.H.ReplaceFile(filepath.Join(e.L.Backup, entry.Copy), content, 0o600); err != nil {
			return err
		}
	} else {
		for d := filepath.Dir(real); !fileExists(d); d = filepath.Dir(d) {
			entry.Dirs = append(entry.Dirs, d)
		}
	}
	data, _ := json.MarshalIndent(bk, "", "  ")
	return e.H.ReplaceFile(e.backupFile(), data, 0o600)
}

// Configure grava o env.sh e o env.fish e põe o bloco nos arquivos que ainda
// não o têm. O arquivo que não puder mudar entra no relatório.
func (e *Terminal) Configure() (*Report, error) {
	if err := e.writeEnvFiles(); err != nil {
		return nil, err
	}
	rep := &Report{}
	for _, t := range e.targets() {
		if e.handled(t) {
			continue
		}
		ok, err := e.addBlock(t)
		if err != nil {
			return nil, err
		}
		if ok {
			rep.Done = append(rep.Done, "arquivo "+e.short(t.path))
			continue
		}
		if err := e.S.SetSetting(settingManual+t.path, "1"); err != nil {
			return nil, err
		}
		rep.Manual = append(rep.Manual, ManualFile{e.short(t.path), blockLines(e.block(t.fish))})
	}
	for _, s := range e.H.AccountShells() {
		if s == "ash" || s == "sh" || s == "dash" || s == "busybox" {
			rep.Notes = append(rep.Notes, "O "+s+" só lê o ~/.profile nos terminais de login ("+s+" -l).")
			break
		}
	}
	return rep, e.S.SetSetting(SettingConfigured, "1")
}

// Refresh refaz o env.sh e o env.fish, se for o caso, sem tocar nos arquivos
// do usuário.
func (e *Terminal) Refresh() error {
	if e.managedOutside() {
		return nil
	}
	return e.writeEnvFiles()
}

// addBlock acrescenta o bloco no fim do arquivo. Devolve false se não dá
// para gravar nele.
func (e *Terminal) addBlock(t target) (bool, error) {
	if !e.canEdit(t.path) {
		return false, nil
	}
	real := e.realPath(t.path)
	perm := os.FileMode(0o644)
	content, err := os.ReadFile(real)
	existed := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if existed {
		if fi, err := os.Stat(real); err == nil {
			perm = fi.Mode().Perm()
		}
	}
	if err := e.saveBackup(t, real, content, existed); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		return false, err
	}
	next := append([]byte{}, content...)
	if len(next) > 0 && next[len(next)-1] != '\n' {
		next = append(next, '\n')
	}
	next = append(next, e.block(t.fish)...)
	if err := e.S.RecordChange(store.Change{Kind: store.ChangeShellFile, Target: real, Scope: "user",
		PreviousExists: existed, NewValue: "bloco do jdkm"}); err != nil {
		return false, err
	}
	return true, e.H.ReplaceFile(real, next, perm)
}

// ---------------------------------------------------------------------------
// Desfazer

// undoFile é um arquivo com o bloco do jdkm.
type undoFile struct {
	path string
	fish bool
	bk   *fileBackup
}

// PlanUndo junta os arquivos do backup com os dos terminais de agora.
func (e *Terminal) PlanUndo() (*Undo, error) {
	bk, err := e.loadBackup()
	if err != nil {
		return nil, err
	}
	u := &Undo{}
	u.Owner, _, _ = e.JavaHome()
	var files []undoFile
	add := func(path string, fish bool) {
		for _, f := range files {
			if f.path == path {
				return
			}
		}
		if hasBlock(path) {
			files = append(files, undoFile{path, fish, bk.find(path)})
		}
	}
	for _, f := range bk.Files {
		add(f.Path, strings.HasSuffix(f.Path, ".fish"))
	}
	for _, t := range e.targets() {
		add(t.path, t.fish)
		if e.loadsEnv(t) && !hasBlock(t.path) {
			u.Notes = append(u.Notes, "Apague você mesmo a linha do jdkm em "+e.short(t.path)+": ela está sem as marcas do jdkm.")
		}
	}
	for _, f := range files {
		what := "tirar só o bloco do jdkm"
		if f.created() {
			what = "apagar, se ficar vazio (foi o jdkm que criou)"
		}
		u.Restore = append(u.Restore, e.short(f.path)+" -> "+what)
	}
	u.Steps = []UndoStep{{"Limpando os arquivos do terminal", func() (string, error) {
		if len(files) == 0 {
			return "sem mudança", nil
		}
		var left []string
		for _, f := range files {
			ok, err := e.removeBlock(f)
			if err != nil {
				return "", err
			}
			if !ok {
				left = append(left, e.short(f.path))
			}
		}
		if len(left) > 0 {
			return "sem permissão em " + strings.Join(left, ", ") + "; apague o bloco do jdkm à mão", nil
		}
		return "", nil
	}}}
	return u, nil
}

func (f undoFile) created() bool {
	if f.bk != nil {
		return !f.bk.Existed
	}
	return f.fish
}

// removeBlock tira o bloco e deixa o resto do arquivo como está. O arquivo
// que o jdkm criou some se não sobrar nada nele.
func (e *Terminal) removeBlock(f undoFile) (bool, error) {
	real := e.realPath(f.path)
	fi, err := os.Stat(real)
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(real)
	if err != nil {
		return false, err
	}
	next := b
	for {
		start, end, ok := findBlock(next)
		if !ok {
			break
		}
		next = append(append([]byte{}, next[:start]...), next[end:]...)
	}
	if !e.H.CanWrite(real) {
		return false, nil
	}
	if f.created() && len(bytes.TrimSpace(next)) == 0 {
		if err := os.Remove(real); err != nil {
			return false, err
		}
		if f.bk != nil {
			for _, d := range f.bk.Dirs {
				_ = os.Remove(d) // falha sozinho se não estiver vazia
			}
		}
		return true, nil
	}
	// Se o arquivo não terminava com quebra de linha, a que o jdkm pôs antes
	// do bloco também sai.
	if f.bk != nil && f.bk.Copy != "" {
		if old, err := os.ReadFile(filepath.Join(e.L.Backup, f.bk.Copy)); err == nil &&
			len(old) > 0 && old[len(old)-1] != '\n' && string(next) == string(old)+"\n" {
			next = old
		}
	}
	return true, e.H.ReplaceFile(real, next, fi.Mode().Perm())
}
