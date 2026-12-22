package platform

import "os"

// ShellHost é o que a configuração por arquivos do terminal precisa do
// sistema. Só o Linux implementa.
type ShellHost interface {
	Platform
	// Getenv lê uma variável do terminal que chamou o jdkm.
	Getenv(name string) string
	// AccountShells são os terminais padrão da conta: o do cadastro do
	// usuário e o da variável SHELL. Só os nomes, como "bash".
	AccountShells() []string
	// ParentShell é o terminal que chamou o jdkm, ou "".
	ParentShell() string
	// CanWrite diz se dá para mudar o arquivo, ou criá-lo se não existir.
	CanWrite(path string) bool
	// ReplaceFile troca o conteúdo do arquivo de uma vez só: grava ao lado
	// e renomeia por cima.
	ReplaceFile(path string, data []byte, perm os.FileMode) error
}

// Refuser é a plataforma que pode se negar a rodar o jdkm.
type Refuser interface {
	// Refuse devolve a explicação, com o próximo passo nas linhas seguintes,
	// ou nil se está tudo certo.
	Refuse() []string
}
