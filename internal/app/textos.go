package app

import "jdkm/internal/platform"

// textos são as frases que mudam de um sistema para o outro. O que é igual
// nos dois fica direto no código dos comandos.
type textos struct {
	// exeName é o nome do executável.
	exeName string
	// dirSample é um exemplo de --dir, e shortDir o começo da pasta no list.
	dirSample string
	shortDir  string
	// noJava completa "A pasta da JDK X não existe mais ou não tem ...".
	noJava string
	// notAJDK explica que o arquivo extraído não serve.
	notAJDK string
	// localDisk explica a recusa de uma pasta de rede.
	localDisk string
	// switchHint é a dica quando a troca do atalho falha.
	switchHint string
	// notALink completa "<caminho> ...", no uninstall.
	notALink string
	// pathConflict são as linhas depois da pasta em conflito.
	pathConflict []string
	// newWindow e newWindowMore avisam que o terminal aberto não enxerga a
	// configuração nova.
	newWindow     string
	newWindowMore []string
	// afterUninstall avisa que os terminais abertos guardam o valor antigo.
	afterUninstall string
	help           map[string]string
}

func textosFor(t platform.Traits) *textos {
	if t.Unix {
		return &textosLinux
	}
	return &textosWindows
}

var textosLinux = textos{
	exeName:    "jdkm",
	dirSample:  "~/jdks/temurin-25",
	shortDir:   ".../",
	noJava:     "bin/java com permissão de execução",
	notAJDK:    "o arquivo baixado não parece uma JDK (sem release ou sem bin/java)",
	localDisk:  "A pasta precisa ficar num disco desta máquina, não numa pasta de rede: ",
	switchHint: "Confira a permissão da pasta do jdkm e tente de novo.",
	notALink:   "não é um link simbólico; não vou apagar",
	pathConflict: []string{
		"Outra ferramenta põe essa pasta antes, num arquivo do terminal.",
		"Para o jdkm valer, deixe o bloco dele no fim do arquivo, depois dela.",
	},
	newWindow:      "Os terminais já abertos ainda não enxergam o JAVA_HOME e o PATH.",
	newWindowMore:  []string{"Abra outro terminal ou, para usar neste mesmo, rode:"},
	afterUninstall: "Feche os terminais abertos: eles ainda têm o JAVA_HOME do jdkm.",
	help:           helpLinux,
}

var textosWindows = textos{
	exeName:    "jdkm.exe",
	dirSample:  `D:\jdks\temurin-25`,
	shortDir:   `...\`,
	noJava:     `bin\java.exe`,
	notAJDK:    `o arquivo baixado não parece uma JDK (sem release ou sem bin\java.exe)`,
	localDisk:  "A pasta precisa ficar num disco local (a junction não funciona em pasta de rede): ",
	switchHint: "Feche programas que estejam usando a pasta current e tente de novo.",
	notALink:   "não é uma junction; não vou apagar",
	pathConflict: []string{
		"Tire essa pasta do PATH do sistema (pede administrador).",
		"O comando doctor, que faz isso sozinho, chega na fase 2.",
	},
	newWindow:      "Abra uma nova janela do CMD para ela enxergar o JAVA_HOME e o PATH.",
	newWindowMore:  []string{"Nas próximas trocas com update, isso não é preciso."},
	afterUninstall: "Abra uma nova janela do CMD para ela enxergar o JAVA_HOME restaurado.",
	help:           helpWindows,
}
