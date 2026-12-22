package envsetup

// A versão do Windows: JAVA_HOME e PATH do usuário no registro.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jdkm/internal/layout"
	"jdkm/internal/platform"
	"jdkm/internal/store"
)

// SettingConfigured marca que o jdkm já configurou JAVA_HOME e PATH.
const SettingConfigured = "env_configured"

// Registry cuida das variáveis do usuário no registro do Windows.
type Registry struct {
	P platform.Platform
	L *layout.Layout
	S *store.Store
}

// PathEntry é a entrada que o jdkm põe no PATH do usuário.
func PathEntry() string { return "%JAVA_HOME%" + string(filepath.Separator) + "bin" }

// Backup é o estado do sistema antes da primeira mudança do jdkm.
type Backup struct {
	CreatedAt      time.Time         `json:"created_at"`
	UserJavaHome   platform.EnvValue `json:"user_java_home"`
	SystemJavaHome platform.EnvValue `json:"system_java_home"`
	UserPath       platform.EnvValue `json:"user_path"`
	SystemPath     platform.EnvValue `json:"system_path"`
}

// UseStore entrega o banco.
func (e *Registry) UseStore(s *store.Store) { e.S = s }

// Files: no Windows nenhum arquivo do usuário muda.
func (e *Registry) Files() ([]string, error) { return nil, nil }

// No Windows, um programa não enxerga o que mudou no registro depois que ele
// abriu, e não há comando que recarregue. Por isso estes não fazem nada.
func (e *Registry) Refresh() error           { return nil }
func (e *Registry) Loaded() bool             { return true }
func (e *Registry) ReloadCommand() string    { return "" }
func (e *Registry) PasteLines() []ManualFile { return nil }
func (e *Registry) JavaHomeConflict() string { return "" }

func (e *Registry) backupFile() string { return filepath.Join(e.L.Backup, "backup.json") }

// LoadBackup lê o backup, ou devolve nil se ainda não existe.
func (e *Registry) LoadBackup() (*Backup, error) {
	b, err := os.ReadFile(e.backupFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var bk Backup
	if err := json.Unmarshal(b, &bk); err != nil {
		return nil, err
	}
	return &bk, nil
}

// EnsureBackup grava o backup uma vez, antes da primeira alteração. O texto
// é guardado bruto, com %VAR% sem expandir.
func (e *Registry) EnsureBackup() (*Backup, error) {
	if bk, err := e.LoadBackup(); err != nil || bk != nil {
		return bk, err
	}
	var bk Backup
	var err error
	bk.CreatedAt = time.Now().UTC()
	if bk.UserJavaHome, err = e.P.GetEnv(platform.User, "JAVA_HOME"); err != nil {
		return nil, err
	}
	if bk.SystemJavaHome, err = e.P.GetEnv(platform.System, "JAVA_HOME"); err != nil {
		return nil, err
	}
	if bk.UserPath, err = e.P.GetEnv(platform.User, "Path"); err != nil {
		return nil, err
	}
	if bk.SystemPath, err = e.P.GetEnv(platform.System, "Path"); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(e.L.Backup, 0o755); err != nil {
		return nil, err
	}
	data, _ := json.MarshalIndent(bk, "", "  ")
	f, err := os.OpenFile(e.backupFile(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return nil, err
	}
	return &bk, f.Close()
}

// JavaHome lê o JAVA_HOME efetivo do usuário (o do usuário vale mais que o
// do sistema) e diz de quem ele é.
func (e *Registry) JavaHome() (Owner, string, error) {
	u, err := e.P.GetEnv(platform.User, "JAVA_HOME")
	if err != nil {
		return OwnerNone, "", err
	}
	if u.Exists && strings.TrimSpace(u.Value) != "" {
		if layout.SamePath(e.expand(u.Value), e.L.Current) {
			return OwnerJdkm, u.Value, nil
		}
		return OwnerOther, u.Value, nil
	}
	s, err := e.P.GetEnv(platform.System, "JAVA_HOME")
	if err != nil {
		return OwnerNone, "", err
	}
	if s.Exists && strings.TrimSpace(s.Value) != "" {
		if layout.SamePath(e.expand(s.Value), e.L.Current) {
			return OwnerJdkm, s.Value, nil
		}
		return OwnerOther, s.Value, nil
	}
	return OwnerNone, "", nil
}

// IsConfigured diz se JAVA_HOME aponta para a junction e o PATH do usuário
// tem a entrada do jdkm.
func (e *Registry) IsConfigured() (bool, error) {
	owner, _, err := e.JavaHome()
	if err != nil || owner != OwnerJdkm {
		return false, err
	}
	up, err := e.P.GetEnv(platform.User, "Path")
	if err != nil {
		return false, err
	}
	return e.pathHasOurEntry(SplitPath(up.Value)), nil
}

func (e *Registry) ourBin() string { return filepath.Join(e.L.Current, "bin") }

func (e *Registry) pathHasOurEntry(entries []string) bool {
	for _, en := range entries {
		if isOurEntry(en) || layout.SamePath(e.expand(en), e.ourBin()) {
			return true
		}
	}
	return false
}

func isOurEntry(en string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(en), `\/`), PathEntry())
}

// Configure faz a configuração inicial: backup, JAVA_HOME do usuário
// apontando para a junction e %JAVA_HOME%\bin no começo do PATH do
// usuário. Cada mudança entra no registro de mudanças. Não pede admin.
func (e *Registry) Configure() (*Report, error) {
	if err := e.configure(); err != nil {
		return nil, err
	}
	return &Report{Done: []string{"JAVA_HOME  -> " + e.L.Current, "PATH       -> " + PathEntry()}}, nil
}

func (e *Registry) configure() error {
	if _, err := e.EnsureBackup(); err != nil {
		return err
	}
	jh, err := e.P.GetEnv(platform.User, "JAVA_HOME")
	if err != nil {
		return err
	}
	if !(jh.Exists && layout.SamePath(e.expand(jh.Value), e.L.Current)) {
		if err := e.S.RecordChange(store.Change{Kind: store.ChangeEnvSet, Target: "JAVA_HOME", Scope: "user",
			Previous: jh.Value, PreviousExists: jh.Exists, NewValue: e.L.Current}); err != nil {
			return err
		}
		if err := e.P.SetEnv(platform.User, "JAVA_HOME", platform.EnvValue{Value: e.L.Current}); err != nil {
			return err
		}
	}
	up, err := e.P.GetEnv(platform.User, "Path")
	if err != nil {
		return err
	}
	entries := SplitPath(up.Value)
	if !e.pathHasOurEntry(entries) {
		newEntries := append([]string{PathEntry()}, entries...)
		newVal := JoinPath(newEntries)
		if err := e.S.RecordChange(store.Change{Kind: store.ChangePathAdded, Target: "Path", Scope: "user",
			Previous: up.Value, PreviousExists: up.Exists, NewValue: PathEntry()}); err != nil {
			return err
		}
		if err := e.P.SetEnv(platform.User, "Path", platform.EnvValue{Value: newVal, Expand: true}); err != nil {
			return err
		}
	}
	if err := e.S.SetSetting(SettingConfigured, "1"); err != nil {
		return err
	}
	return e.P.BroadcastEnvChange()
}

// PathConflicts devolve as pastas do PATH que têm um java.exe e vêm antes
// da entrada do jdkm. O PATH do sistema vem sempre antes do do usuário.
func (e *Registry) PathConflicts() ([]string, error) {
	sp, err := e.P.GetEnv(platform.System, "Path")
	if err != nil {
		return nil, err
	}
	up, err := e.P.GetEnv(platform.User, "Path")
	if err != nil {
		return nil, err
	}
	var out []string
	check := func(entry string) {
		dir := e.expand(entry)
		if dir == "" || strings.Contains(dir, "%") || layout.SamePath(dir, e.ourBin()) {
			return
		}
		if fi, err := os.Stat(filepath.Join(dir, "java.exe")); err == nil && fi.Mode().IsRegular() {
			out = append(out, dir)
		}
	}
	for _, en := range SplitPath(sp.Value) {
		check(en)
	}
	for _, en := range SplitPath(up.Value) {
		if isOurEntry(en) || layout.SamePath(e.expand(en), e.ourBin()) {
			break
		}
		check(en)
	}
	return out, nil
}

// PlanUndo monta o plano para o uninstall.
func (e *Registry) PlanUndo() (*Undo, error) {
	bk, err := e.LoadBackup()
	if err != nil {
		return nil, err
	}
	cur, err := e.P.GetEnv(platform.User, "JAVA_HOME")
	if err != nil {
		return nil, err
	}
	u := &Undo{}
	u.Owner, _, _ = e.JavaHome()
	if cur.Exists && u.Owner == OwnerJdkm {
		if bk != nil && bk.UserJavaHome.Exists {
			u.Restore = append(u.Restore, "JAVA_HOME  -> valor de antes do jdkm ("+bk.UserJavaHome.Value+")")
		} else {
			u.Restore = append(u.Restore, "JAVA_HOME  -> apagar (não existia antes do jdkm)")
		}
	}
	up, _ := e.P.GetEnv(platform.User, "Path")
	for _, en := range SplitPath(up.Value) {
		if en == PathEntry() || layout.SamePath(en, e.ourBin()) {
			u.Restore = append(u.Restore, "PATH       -> tirar só a entrada que o jdkm colocou")
			break
		}
	}
	unchanged := func(changed bool, err error) (string, error) {
		if err != nil || changed {
			return "", err
		}
		return "sem mudança", nil
	}
	u.Steps = []UndoStep{
		{"Restaurando JAVA_HOME", func() (string, error) { return unchanged(e.RestoreJavaHome(bk)) }},
		{"Limpando PATH", func() (string, error) { return unchanged(e.RemovePathEntry(bk)) }},
	}
	u.After = []UndoStep{
		{"Avisando o Windows da mudança", func() (string, error) { return "", e.P.BroadcastEnvChange() }},
	}
	return u, nil
}

// RestoreJavaHome devolve o JAVA_HOME do usuário ao valor do backup, mas só
// se ele ainda aponta para a junction do jdkm. Devolve false se o usuário
// mudou o valor depois (aí o jdkm não mexe).
func (e *Registry) RestoreJavaHome(bk *Backup) (changed bool, err error) {
	cur, err := e.P.GetEnv(platform.User, "JAVA_HOME")
	if err != nil {
		return false, err
	}
	if !cur.Exists {
		return false, nil
	}
	if !layout.SamePath(e.expand(cur.Value), e.L.Current) {
		return false, nil
	}
	if bk != nil && bk.UserJavaHome.Exists {
		return true, e.P.SetEnv(platform.User, "JAVA_HOME", bk.UserJavaHome)
	}
	return true, e.P.DeleteEnv(platform.User, "JAVA_HOME")
}

// RemovePathEntry tira do PATH do usuário só a entrada que o jdkm colocou.
// O resto do PATH fica como está hoje.
func (e *Registry) RemovePathEntry(bk *Backup) (changed bool, err error) {
	up, err := e.P.GetEnv(platform.User, "Path")
	if err != nil || !up.Exists {
		return false, err
	}
	entries := SplitPath(up.Value)
	kept := entries[:0:0]
	for _, en := range entries {
		if isOurEntry(en) || layout.SamePath(e.expand(en), e.ourBin()) {
			changed = true
			continue
		}
		kept = append(kept, en)
	}
	if !changed {
		return false, nil
	}
	if len(kept) == 0 && (bk == nil || !bk.UserPath.Exists) {
		return true, e.P.DeleteEnv(platform.User, "Path")
	}
	expand := up.Expand
	if bk != nil && bk.UserPath.Exists && !bk.UserPath.Expand && !strings.Contains(JoinPath(kept), "%") {
		expand = false
	}
	return true, e.P.SetEnv(platform.User, "Path", platform.EnvValue{Value: JoinPath(kept), Expand: expand})
}

// expand troca %VAR% pelo valor. JAVA_HOME e Path vêm do registro (o
// processo pode ter valores velhos); o resto vem do ambiente do processo.
func (e *Registry) expand(s string) string {
	return ExpandPercent(s, func(name string) (string, bool) {
		if strings.EqualFold(name, "JAVA_HOME") {
			if v, err := e.P.GetEnv(platform.User, "JAVA_HOME"); err == nil && v.Exists {
				return v.Value, true
			}
			if v, err := e.P.GetEnv(platform.System, "JAVA_HOME"); err == nil && v.Exists {
				return v.Value, true
			}
			return "", false
		}
		return os.LookupEnv(name)
	})
}

// ExpandPercent troca %NOME% usando lookup. Nomes desconhecidos ficam como
// estão. Não expande de forma recursiva além de um nível.
func ExpandPercent(s string, lookup func(string) (string, bool)) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			b.WriteString(s)
			break
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			b.WriteString(s)
			break
		}
		name := s[i+1 : i+1+j]
		b.WriteString(s[:i])
		if v, ok := lookup(name); ok && name != "" {
			b.WriteString(v)
		} else {
			b.WriteString(s[i : i+2+j])
		}
		s = s[i+2+j:]
	}
	return strings.TrimSpace(b.String())
}

// SplitPath divide o PATH em entradas, sem as vazias.
func SplitPath(p string) []string {
	var out []string
	for _, e := range strings.Split(p, ";") {
		if t := strings.TrimSpace(e); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// JoinPath junta as entradas do PATH.
func JoinPath(entries []string) string { return strings.Join(entries, ";") }
