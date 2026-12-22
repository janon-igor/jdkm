package app

// Telas de referência do Windows.
//
// testdata/telas-windows.txt foi gravado antes de o código ser separado por
// sistema. Este teste refaz as mesmas telas e compara linha por linha: o
// que aparece no Windows só muda de propósito.
//
// Para regravar depois de uma mudança intencional:
//
//	JDKM_GRAVAR_TELAS=1 go test -run TestTelasWindows ./internal/app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"jdkm/internal/platform"
)

// reBarra casa os quadros intermediários da barra de progresso, que
// dependem de como a rede entrega os pedaços.
var reBarra = regexp.MustCompile(`\r[^\r\n]*\r`)

type gravador struct {
	e   *env
	out strings.Builder
}

func (g *gravador) run(stdin string, args ...string) {
	g.e.t.Helper()
	code, out := g.e.run(stdin, args...)
	fmt.Fprintf(&g.out, "=== jdkm %s (entrada %q, código %d)\n%s\n", strings.Join(args, " "), stdin, code, out)
}

func normalizaTela(root, s string) string {
	exe, _ := os.Executable()
	s = strings.ReplaceAll(s, exe, "<exe>")
	s = strings.ReplaceAll(s, root, "<raiz>")
	s = strings.ReplaceAll(s, runtime.GOOS+"/"+runtime.GOARCH, "<sistema>")
	// O arquivo de referência foi gravado na versão 0.1.0.
	s = strings.ReplaceAll(s, Version, "0.1.0-dev")
	for reBarra.MatchString(s) {
		s = reBarra.ReplaceAllString(s, "\r")
	}
	// O teste roda nos dois sistemas; a barra dos caminhos depende de onde.
	return strings.ReplaceAll(s, `\`, "/")
}

func TestTelasWindows(t *testing.T) {
	var got strings.Builder

	// Máquina sem Java: do primeiro download ao uninstall.
	e := newEnv(t, jdk25, jdk24, jdk21)
	g := &gravador{e: e}
	g.run("")
	for _, c := range []string{"list", "update", "download", "uninstall", "--version", "doctor", "xyz"} {
		g.run("", c, "--help")
	}
	g.run("", "--version")
	g.run("", "list")
	g.run("", "uninstall")
	g.run("", "update", "1")
	g.run("\n", "download")
	g.run("9\n", "download")
	g.run("3\n\n", "download")
	if _, out := e.run("", "list"); !strings.Contains(out, `...\temurin-21.0.5`) {
		t.Errorf("no Windows, o list mostra a pasta com barra invertida:\n%s", out)
	}
	g.run("", "download", "1", "--dir", filepath.Join(e.l.AdminBase, "temurin-25.0.1"))
	g.run("", "download", "3")
	g.run("", "download", "2", "--dir", e.l.WindowsDir)
	g.run("", "download", "--dir")
	g.run("", "download", "--nada")
	g.run("", "list")
	g.run("", "list", "--nada")
	g.run("", "update", "2")
	g.run("", "update", "2")
	g.run("", "update", "9")
	g.run("", "update", "abc")
	g.run("", "update", "1", "2")
	g.run("1\n", "update")
	g.run("\n", "update")
	g.run("", "doctor")
	g.run("", "xyz")
	g.run("", "uninstall", "--nada")
	g.run("", "uninstall", "--dry-run")
	g.run("n\n", "uninstall")
	g.run("s\n", "uninstall")
	g.run("", "list")
	got.WriteString(normalizaTela(e.p.Root, g.out.String()))

	// Máquina com outra JDK no JAVA_HOME e outro java antes no PATH.
	e = newEnv(t, jdk21)
	g = &gravador{e: e}
	oracle := filepath.Join(e.l.ProgramFiles, "Common Files", "Oracle", "Java", "javapath")
	if err := os.MkdirAll(oracle, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oracle, "java.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.p.SetEnvForTest(platform.User, "JAVA_HOME", platform.EnvValue{Value: `C:\Java\jdk-17`})
	e.p.SetEnvForTest(platform.System, "Path", platform.EnvValue{Value: oracle})
	g.run("n\n", "download", "1", "--dir", filepath.Join(e.l.UserBase, "temurin-21.0.5"))
	g.run("", "list")
	g.run("n\n", "update", "1")
	g.run("s\n", "update", "1")
	g.run("", "list")
	g.run("s\n", "uninstall")
	got.WriteString(normalizaTela(e.p.Root, g.out.String()))

	// Erros: checksum, administrador negado e servidor fora do ar.
	e = newEnv(t, jdk21)
	g = &gravador{e: e}
	e.srv.badSHAFor = 21
	g.run("\n", "download", "1")
	e.srv.badSHAFor = 0
	e.p.DenyElevation = true
	g.run("\n", "download", "1")
	e.srv.Close()
	g.run("", "download", "1")
	got.WriteString(normalizaTela(e.p.Root, g.out.String()))

	golden := filepath.Join("testdata", "telas-windows.txt")
	if os.Getenv("JDKM_GRAVAR_TELAS") != "" {
		if err := os.WriteFile(golden, []byte(got.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	have := strings.Split(got.String(), "\n")
	for i := 0; i < len(want) || i < len(have); i++ {
		var w, h string
		if i < len(want) {
			w = want[i]
		}
		if i < len(have) {
			h = have[i]
		}
		if w != h {
			t.Fatalf("a tela do Windows mudou na linha %d:\n  antes: %q\n  agora: %q", i+1, w, h)
		}
	}
}
