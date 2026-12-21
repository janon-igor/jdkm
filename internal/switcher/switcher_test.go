package switcher

import (
	"os"
	"path/filepath"
	"testing"

	"jdkm/internal/layout"
	"jdkm/internal/platform"
)

func jdk(t *testing.T, dir string) string {
	os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	os.WriteFile(filepath.Join(dir, "bin", "java.exe"), []byte("x"), 0o644)
	return dir
}

func TestSwitch(t *testing.T) {
	root := t.TempDir()
	p := platform.NewDev(root)
	a := jdk(t, filepath.Join(root, "jdk-a"))
	b := jdk(t, filepath.Join(root, "jdk-b"))
	link := filepath.Join(root, "app", "current")

	if tgt, _ := Target(p, link); tgt != "" {
		t.Fatal("link não deveria existir")
	}
	if err := Switch(p, link, a); err != nil {
		t.Fatal(err)
	}
	if !SameTarget(p, link, a) {
		t.Error("deveria apontar para a")
	}
	if err := Switch(p, link, b); err != nil {
		t.Fatal(err)
	}
	if !SameTarget(p, link, b) {
		t.Error("deveria apontar para b")
	}
	if _, err := os.Lstat(link + ".new"); err == nil {
		t.Error("current.new ficou para trás")
	}
	// A JDK antiga continua intacta.
	if _, err := os.Stat(filepath.Join(a, "bin", "java.exe")); err != nil {
		t.Error("a troca mexeu na JDK antiga")
	}
	if err := Remove(p, link); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b, "bin", "java.exe")); err != nil {
		t.Error("apagar a junction apagou a JDK")
	}
}

func TestSwitchRefuses(t *testing.T) {
	root := t.TempDir()
	p := platform.NewDev(root)
	a := jdk(t, filepath.Join(root, "jdk-a"))

	// current é uma pasta de verdade: não mexe.
	link := filepath.Join(root, "current")
	os.MkdirAll(link, 0o755)
	if err := Switch(p, link, a); err == nil {
		t.Error("deveria recusar quando current é uma pasta real")
	}
	// Pasta sem java.exe.
	empty := filepath.Join(root, "vazia")
	os.MkdirAll(empty, 0o755)
	if err := Switch(p, filepath.Join(root, "c2"), empty); err == nil {
		t.Error("deveria recusar pasta sem java.exe")
	}
	// Caminho relativo.
	if err := Switch(p, filepath.Join(root, "c3"), "jdk-a"); err == nil {
		t.Error("deveria recusar caminho relativo")
	}
	_ = layout.SamePath
}
