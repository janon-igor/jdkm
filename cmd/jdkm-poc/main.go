//go:build windows

// Command jdkm-poc é a prova de conceito da fase 0.
//
// Ele só cria e troca uma junction em %LOCALAPPDATA%\jdkm-poc\current e roda
// o java por ela. Não mexe no registro, no JAVA_HOME nem no PATH do sistema:
// o teste usa variáveis só da janela do CMD (comando "set").
//
//	jdkm-poc env               mostra os dois "set" para colar no CMD de teste
//	jdkm-poc link <pasta-jdk>  cria ou troca a junction para a JDK
//	jdkm-poc show              mostra para onde a junction aponta
//	jdkm-poc clean             apaga a junction e a pasta jdkm-poc
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"jdkm/internal/javaexec"
	"jdkm/internal/platform"
	"jdkm/internal/switcher"
)

func main() {
	p := platform.New()
	p.SetupConsole()
	code, err := run(p, os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, " [ERRO]", err)
	}
	os.Exit(code)
}

func pocDir(p platform.Platform) (string, error) {
	lad, err := p.LocalAppDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(lad, "jdkm-poc"), nil
}

func run(p platform.Platform, args []string) (int, error) {
	dir, err := pocDir(p)
	if err != nil {
		return 1, err
	}
	link := filepath.Join(dir, "current")
	if len(args) == 0 {
		usage()
		return 2, nil
	}
	switch args[0] {
	case "env":
		fmt.Println(" Cole estas duas linhas numa janela do CMD de teste:")
		fmt.Println()
		fmt.Printf("   set \"JAVA_HOME=%s\"\n", link)
		fmt.Println("   set \"PATH=%JAVA_HOME%\\bin;%PATH%\"")
		fmt.Println()
		fmt.Println(" Elas valem só para aquela janela e somem quando ela fecha.")
		return 0, nil

	case "link":
		if len(args) != 2 {
			return 2, fmt.Errorf("uso: jdkm-poc link <pasta-da-jdk>")
		}
		target, err := filepath.Abs(args[1])
		if err != nil {
			return 2, err
		}
		before, _ := switcher.Target(p, link)
		if err := switcher.Switch(p, link, target); err != nil {
			return 1, err
		}
		after, _ := switcher.Target(p, link)
		if before != "" {
			fmt.Println(" Antes: ", before)
		}
		fmt.Println(" Agora: ", after)
		if line, _, err := javaexec.Version(link, p.Traits().JavaExe); err == nil {
			fmt.Println(" java -version pela junction:", line)
		} else {
			fmt.Println(" [!] Não consegui rodar o java pela junction:", err)
		}
		return 0, nil

	case "show":
		t, err := switcher.Target(p, link)
		if err != nil {
			return 1, err
		}
		if t == "" {
			fmt.Println(" A junction ainda não existe. Use: jdkm-poc link <pasta-da-jdk>")
			return 0, nil
		}
		fmt.Println(" Junction:", link)
		fmt.Println(" Aponta para:", t)
		return 0, nil

	case "clean":
		if err := switcher.Remove(p, link); err != nil {
			return 1, err
		}
		_ = os.Remove(link + ".new")
		_ = os.Remove(dir) // só se estiver vazia
		fmt.Println(" [OK] Junction apagada. As pastas das JDKs não foram tocadas.")
		return 0, nil
	}
	usage()
	return 2, nil
}

func usage() {
	fmt.Println(`jdkm-poc: prova de conceito da troca de JDK por junction

  jdkm-poc env               mostra os "set" para a janela de teste
  jdkm-poc link <pasta-jdk>  cria ou troca a junction para a JDK
  jdkm-poc show              mostra para onde a junction aponta
  jdkm-poc clean             apaga a junction (não apaga as JDKs)`)
}
