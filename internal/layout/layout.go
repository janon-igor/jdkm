// Package layout monta todos os caminhos do jdkm a partir das pastas que o
// sistema informa. Nenhum caminho é fixo no código.
package layout

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"jdkm/internal/platform"
)

// AppName é o nome da pasta do app em todo lugar.
const AppName = "jdkm"

// MarkerFile marca cada pasta de JDK instalada pelo jdkm.
const MarkerFile = ".jdkm"

// Layout reúne as pastas e arquivos do jdkm.
type Layout struct {
	ProgramFiles string
	LocalAppData string
	Profile      string
	WindowsDir   string

	AppDir  string // %LOCALAPPDATA%\jdkm
	Current string // %LOCALAPPDATA%\jdkm\current (junction)
	DB      string
	Cache   string
	Logs    string
	Backup  string
	Tmp     string
	Lock    string

	// No Linux não há pasta de programas: AdminRoot e AdminBase ficam vazias.
	AdminRoot string // <pasta de programas>\jdkm
	AdminBase string // <pasta de programas>\jdkm\java (padrão no Windows)
	UserBase  string // %LOCALAPPDATA%\jdkm\java (padrão no Linux)

	traits platform.Traits
}

// Resolve pergunta ao sistema pelas pastas e monta o Layout.
func Resolve(p platform.Platform) (*Layout, error) {
	pf, err := p.ProgramFilesDir()
	if err != nil {
		return nil, err
	}
	lad, err := p.LocalAppDataDir()
	if err != nil {
		return nil, err
	}
	prof, err := p.UserProfileDir()
	if err != nil {
		return nil, err
	}
	win, err := p.WindowsDir()
	if err != nil {
		return nil, err
	}
	t := p.Traits()
	dirs := []string{lad, prof}
	if !t.Unix {
		dirs = []string{pf, lad, prof, win}
	}
	for _, d := range dirs {
		if !filepath.IsAbs(d) {
			return nil, fmt.Errorf("o sistema devolveu uma pasta inválida: %q", d)
		}
	}
	app := filepath.Join(lad, AppName)
	l := &Layout{
		LocalAppData: filepath.Clean(lad),
		Profile:      filepath.Clean(prof),
		AppDir:       app,
		Current:      filepath.Join(app, "current"),
		DB:           filepath.Join(app, "jdkm.db"),
		Cache:        filepath.Join(app, "cache"),
		Logs:         filepath.Join(app, "logs"),
		Backup:       filepath.Join(app, "backup"),
		Tmp:          filepath.Join(app, "tmp"),
		Lock:         filepath.Join(app, "jdkm.lock"),
		UserBase:     filepath.Join(app, "java"),
		traits:       t,
	}
	if !t.Unix {
		l.ProgramFiles = filepath.Clean(pf)
		l.WindowsDir = filepath.Clean(win)
		l.AdminRoot = filepath.Join(pf, AppName)
		l.AdminBase = filepath.Join(pf, AppName, "java")
	}
	return l, nil
}

// SamePath compara caminhos como o Windows compara: sem diferenciar
// maiúsculas e ignorando barra no fim.
func SamePath(a, b string) bool {
	a = strings.TrimRight(filepath.Clean(a), `\/`)
	b = strings.TrimRight(filepath.Clean(b), `\/`)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// IsWithin diz se p fica estritamente dentro de base (nunca igual a base).
func IsWithin(base, p string) bool {
	if !filepath.IsAbs(base) || !filepath.IsAbs(p) {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(base), filepath.Clean(p))
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// isDriveRoot diz se o caminho é a raiz de um disco (C:\ ou /).
func isDriveRoot(p string) bool {
	c := filepath.Clean(p)
	return filepath.Dir(c) == c
}

// Forbidden devolve os caminhos que nunca podem ser apagados.
func (l *Layout) Forbidden() []string {
	all := []string{
		l.WindowsDir, l.ProgramFiles, l.Profile, l.LocalAppData,
		l.AdminRoot, l.AdminBase, l.UserBase, l.AppDir,
	}
	all = append(all, l.traits.Protected...)
	all = append(all, l.traits.ProtectedTrees...)
	return nonEmpty(all)
}

func nonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// IsForbidden diz se o caminho é proibido de apagar: raiz de disco, pasta
// do Windows, pasta de programas, pasta do usuário, as bases do app, ou
// qualquer pasta que contenha uma delas.
func (l *Layout) IsForbidden(p string) bool {
	if !filepath.IsAbs(p) || isDriveRoot(p) {
		return true
	}
	for _, f := range l.Forbidden() {
		if SamePath(p, f) || IsWithin(p, f) {
			return true
		}
	}
	for _, f := range l.traits.ProtectedTrees {
		if IsWithin(f, p) {
			return true
		}
	}
	return false
}

// KnownBases são as bases onde o jdkm instala JDKs e pode apagar.
func (l *Layout) KnownBases() []string { return nonEmpty([]string{l.AdminBase, l.UserBase}) }

// DefaultBase é a base sugerida no download.
func (l *Layout) DefaultBase() string { return l.KnownBases()[0] }

// BaseOf devolve a base conhecida que contém p, ou "".
func (l *Layout) BaseOf(p string) string {
	for _, b := range l.KnownBases() {
		if IsWithin(b, p) {
			return b
		}
	}
	return ""
}

// NeedsAdmin diz se gravar em p pede administrador (fica na pasta de
// programas).
func (l *Layout) NeedsAdmin(p string) bool {
	if l.ProgramFiles == "" {
		return false
	}
	return IsWithin(l.ProgramFiles, p) || SamePath(l.ProgramFiles, p)
}

// RedactUser troca a pasta do usuário por %USERPROFILE%, ou por ~ no Linux
// (para os logs).
func (l *Layout) RedactUser(s string) string {
	if l == nil || l.Profile == "" {
		return s
	}
	if runtime.GOOS == "windows" {
		lower := strings.ToLower(s)
		prof := strings.ToLower(l.Profile)
		var b strings.Builder
		for {
			i := strings.Index(lower, prof)
			if i < 0 {
				b.WriteString(s)
				return b.String()
			}
			b.WriteString(s[:i])
			b.WriteString(l.traits.HomeAlias)
			s = s[i+len(prof):]
			lower = lower[i+len(prof):]
		}
	}
	return strings.ReplaceAll(s, l.Profile, l.traits.HomeAlias)
}
