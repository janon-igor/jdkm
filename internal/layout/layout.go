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

	AdminRoot string // <pasta de programas>\jdkm
	AdminBase string // <pasta de programas>\jdkm\java (padrão das instalações)
	UserBase  string // %LOCALAPPDATA%\jdkm\java (alternativa sem admin)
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
	for _, d := range []string{pf, lad, prof, win} {
		if !filepath.IsAbs(d) {
			return nil, fmt.Errorf("o sistema devolveu uma pasta inválida: %q", d)
		}
	}
	app := filepath.Join(lad, AppName)
	l := &Layout{
		ProgramFiles: filepath.Clean(pf),
		LocalAppData: filepath.Clean(lad),
		Profile:      filepath.Clean(prof),
		WindowsDir:   filepath.Clean(win),
		AppDir:       app,
		Current:      filepath.Join(app, "current"),
		DB:           filepath.Join(app, "jdkm.db"),
		Cache:        filepath.Join(app, "cache"),
		Logs:         filepath.Join(app, "logs"),
		Backup:       filepath.Join(app, "backup"),
		Tmp:          filepath.Join(app, "tmp"),
		Lock:         filepath.Join(app, "jdkm.lock"),
		AdminRoot:    filepath.Join(pf, AppName),
		AdminBase:    filepath.Join(pf, AppName, "java"),
		UserBase:     filepath.Join(app, "java"),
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
	return []string{
		l.WindowsDir, l.ProgramFiles, l.Profile, l.LocalAppData,
		l.AdminRoot, l.AdminBase, l.UserBase, l.AppDir,
	}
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
	return false
}

// KnownBases são as bases onde o jdkm instala JDKs e pode apagar.
func (l *Layout) KnownBases() []string { return []string{l.AdminBase, l.UserBase} }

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
	return IsWithin(l.ProgramFiles, p) || SamePath(l.ProgramFiles, p)
}

// RedactUser troca a pasta do usuário por %USERPROFILE% (para os logs).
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
			b.WriteString("%USERPROFILE%")
			s = s[i+len(prof):]
			lower = lower[i+len(prof):]
		}
	}
	return strings.ReplaceAll(s, l.Profile, "%USERPROFILE%")
}
