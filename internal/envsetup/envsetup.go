// Package envsetup cuida do JAVA_HOME e do PATH do usuário: backup antes de
// mudar, configuração inicial, detecção de conflitos e restauração.
//
// Há duas versões da mesma interface: Registry, que usa o registro do
// Windows, e Terminal, que usa os arquivos do terminal no Linux.
package envsetup

import (
	"jdkm/internal/layout"
	"jdkm/internal/platform"
	"jdkm/internal/store"
)

// Setup é o que o app precisa para cuidar do JAVA_HOME e do PATH.
type Setup interface {
	// UseStore entrega o banco, quando ele é aberto.
	UseStore(s *store.Store)
	// JavaHome diz qual é o JAVA_HOME do usuário e de quem ele é.
	JavaHome() (Owner, string, error)
	// IsConfigured diz se o jdkm já cuida do JAVA_HOME e do PATH.
	IsConfigured() (bool, error)
	// Files são os arquivos do usuário que o Configure vai mudar. No
	// Windows não há nenhum.
	Files() ([]string, error)
	// Configure faz a primeira configuração.
	Configure() (*Report, error)
	// Refresh confere os arquivos do próprio jdkm que a configuração usa.
	Refresh() error
	// Loaded diz se o terminal que chamou o jdkm já enxerga a configuração.
	Loaded() bool
	// ReloadCommand é o comando que carrega a configuração nesse terminal,
	// ou "" se não há como.
	ReloadCommand() string
	// PasteLines são as linhas para o usuário colar, se não quiser que o
	// jdkm mude os arquivos dele.
	PasteLines() []ManualFile
	// JavaHomeConflict devolve o JAVA_HOME deste terminal, se outra
	// ferramenta o mudou depois do jdkm.
	JavaHomeConflict() string
	// PathConflicts devolve as pastas do PATH com outro java antes do java
	// do jdkm.
	PathConflicts() ([]string, error)
	// PlanUndo monta o que o uninstall precisa desfazer, sem mudar nada.
	PlanUndo() (*Undo, error)
}

// New escolhe a versão certa para a plataforma.
func New(p platform.Platform, l *layout.Layout) Setup {
	if h, ok := p.(platform.ShellHost); ok {
		return &Terminal{H: h, L: l}
	}
	return &Registry{P: p, L: l}
}

// Report é o resultado do Configure.
type Report struct {
	// Done são as linhas para mostrar com "ok" no fim.
	Done []string
	// Manual são os arquivos em que o jdkm não conseguiu gravar.
	Manual []ManualFile
	// Notes são avisos sobre o terminal em uso.
	Notes []string
}

// ManualFile é um arquivo (ou mais de um, com as mesmas linhas) que o
// usuário precisa mudar.
type ManualFile struct {
	Path  string
	Lines []string
}

// Undo é o plano para desfazer a configuração.
type Undo struct {
	Owner Owner
	// Restore são as linhas do que vai voltar ao estado de antes.
	Restore []string
	// Steps rodam no começo do uninstall; After, depois de apagar as JDKs.
	Steps []UndoStep
	After []UndoStep
	// Notes são avisos do que sobra para o usuário.
	Notes []string
}

// UndoStep é um passo do uninstall. Run devolve o texto do resultado; vazio
// quer dizer "ok".
type UndoStep struct {
	Label string
	Run   func() (string, error)
}

// Owner diz quem cuida do JAVA_HOME.
type Owner int

const (
	OwnerNone Owner = iota
	OwnerJdkm
	OwnerOther
)
