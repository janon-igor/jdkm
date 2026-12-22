// Package platform isola tudo o que depende do sistema operacional.
//
// No Windows (platform_windows.go) usa as APIs do Windows direto: Known
// Folders, registro, junctions do NTFS, UAC. Em outros sistemas
// (platform_dev.go) existe uma implementação de desenvolvimento que simula o
// Windows dentro de uma pasta, para rodar os testes fora do Windows.
package platform

import (
	"errors"
	"io"
	"os"
)

// Scope diz se uma variável de ambiente é do usuário ou do sistema.
type Scope int

const (
	User Scope = iota
	System
)

func (s Scope) String() string {
	if s == System {
		return "system"
	}
	return "user"
}

// EnvValue é o valor bruto de uma variável no registro, sem expandir %VAR%.
type EnvValue struct {
	Exists bool   `json:"exists"`
	Value  string `json:"value"`
	Expand bool   `json:"expand"` // REG_EXPAND_SZ
}

var (
	// ErrLocked indica que outro jdkm segura a trava.
	ErrLocked = errors.New("outro jdkm está em execução")
	// ErrElevationDenied indica que o usuário recusou o UAC.
	ErrElevationDenied = errors.New("permissão de administrador negada")
	// ErrNotJunction indica que o caminho existe mas não é junction nem link.
	ErrNotJunction = errors.New("o caminho não é uma junction")
)

// Traits são as diferenças entre os sistemas que o resto do código precisa
// conhecer. O que muda por sistema vem daqui, nunca de um "if" pelo nome.
type Traits struct {
	// Unix liga as regras do Linux: permissão de execução, maiúsculas e
	// minúsculas diferentes nos caminhos e troca do atalho em um passo só.
	Unix bool
	// JavaExe é o nome do programa do Java dentro de bin.
	JavaExe string
	// CatalogOS é o nome do sistema na API da Adoptium.
	CatalogOS string
	// Label é o nome do sistema para mostrar na tela.
	Label string
	// ArchiveExt é o final do arquivo que o catálogo escolhe.
	ArchiveExt string
	// Musl diz que o sistema usa a biblioteca musl (Alpine), que precisa de
	// uma JDK própria.
	Musl bool
	// HomeAlias entra no lugar da pasta do usuário nos logs.
	HomeAlias string
	// Protected são pastas do sistema que nunca recebem nem perdem uma JDK.
	Protected []string
	// ProtectedTrees são pastas do sistema em que nem as subpastas podem.
	ProtectedTrees []string
}

// WindowsTraits são as características do Windows, usadas também pela
// plataforma simulada dos testes.
var WindowsTraits = Traits{
	JavaExe:    "java.exe",
	CatalogOS:  "windows",
	Label:      "Windows",
	ArchiveExt: ".zip",
	HomeAlias:  "%USERPROFILE%",
}

// Platform é o conjunto de operações que o jdkm precisa do sistema.
type Platform interface {
	// Traits diz o que é diferente neste sistema.
	Traits() Traits

	// Pastas lidas do sistema, nunca fixas no código.
	ProgramFilesDir() (string, error)
	LocalAppDataDir() (string, error)
	UserProfileDir() (string, error)
	WindowsDir() (string, error)

	// Junctions.
	CreateJunction(link, target string) error
	ReadJunction(link string) (string, error)
	// IsReparsePoint diz se o caminho é junction, symlink ou outro reparse
	// point. Não segue o link.
	IsReparsePoint(path string) (bool, error)
	// RemoveLink apaga só o atalho (junction ou link), nunca o conteúdo.
	RemoveLink(path string) error

	// Variáveis de ambiente persistentes (registro).
	GetEnv(scope Scope, name string) (EnvValue, error)
	SetEnv(scope Scope, name string, v EnvValue) error
	DeleteEnv(scope Scope, name string) error
	BroadcastEnvChange() error

	// Elevação.
	IsElevated() bool
	// RunElevated roda o executável como administrador e espera o fim.
	// Devolve o código de saída do processo.
	RunElevated(exe string, args []string) (int, error)

	// Disco.
	IsLocalFixedDrive(path string) (bool, error)
	FreeSpace(path string) (uint64, error)

	// Arquivos.
	// LockFile pega uma trava exclusiva. Devolve ErrLocked se outro processo
	// já tem a trava.
	LockFile(path string) (io.Closer, error)
	// OpenDenyWrite abre um arquivo só para leitura, impedindo que outros
	// processos escrevam nele enquanto estiver aberto.
	OpenDenyWrite(path string) (*os.File, error)

	// Console.
	// SetupConsole liga UTF-8 e cores. Devolve true se cores funcionam.
	SetupConsole() bool

	// Name devolve "windows", "linux" ou "dev".
	Name() string
}
