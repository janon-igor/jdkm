package safety

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"jdkm/internal/installer"
	"jdkm/internal/layout"
	"jdkm/internal/platform"
)

func setup(t *testing.T) (*platform.DevPlatform, *layout.Layout) {
	p := platform.NewDev(t.TempDir())
	l, err := layout.Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(l.AdminBase, 0o755)
	os.MkdirAll(l.UserBase, 0o755)
	return p, l
}

func makeJDK(t *testing.T, dir string, marker bool) {
	os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	os.WriteFile(filepath.Join(dir, "bin", "java.exe"), []byte("x"), 0o644)
	if marker {
		if err := installer.WriteMarker(dir, "21", "x"); err != nil {
			t.Fatal(err)
		}
	}
}

func refused(err error) bool {
	var r *ErrRefused
	return errors.As(err, &r)
}

func TestCheckJDKDeletable(t *testing.T) {
	p, l := setup(t)
	bases := l.KnownBases()

	good := filepath.Join(l.AdminBase, "temurin-21.0.5")
	makeJDK(t, good, true)
	if err := CheckJDKDeletable(p, l, good, bases); err != nil {
		t.Errorf("JDK válida recusada: %v", err)
	}

	noMarker := filepath.Join(l.AdminBase, "temurin-17")
	makeJDK(t, noMarker, false)
	if !refused(CheckJDKDeletable(p, l, noMarker, bases)) {
		t.Error("JDK sem marcador deveria ser recusada")
	}

	// Banco adulterado apontando para a pasta do Windows.
	makeJDK(t, l.WindowsDir, true)
	if !refused(CheckJDKDeletable(p, l, l.WindowsDir, bases)) {
		t.Error("pasta do Windows deveria ser recusada")
	}

	// Fora da base, mesmo com marcador.
	outside := filepath.Join(l.Profile, "jdk")
	makeJDK(t, outside, true)
	if !refused(CheckJDKDeletable(p, l, outside, bases)) {
		t.Error("pasta fora da base deveria ser recusada")
	}

	// Neta da base (não filha direta).
	deep := filepath.Join(l.AdminBase, "x", "jdk")
	makeJDK(t, deep, true)
	if !refused(CheckJDKDeletable(p, l, deep, bases)) {
		t.Error("pasta que não é filha direta da base deveria ser recusada")
	}

	// Atalho no lugar da pasta, apontando para fora.
	victim := filepath.Join(l.WindowsDir, "System32")
	makeJDK(t, victim, true)
	link := filepath.Join(l.AdminBase, "temurin-99")
	if err := p.CreateJunction(link, victim); err != nil {
		t.Fatal(err)
	}
	if !refused(CheckJDKDeletable(p, l, link, bases)) {
		t.Error("atalho deveria ser recusado")
	}

	// Só a base de admin permitida.
	user := filepath.Join(l.UserBase, "temurin-21")
	makeJDK(t, user, true)
	if !refused(CheckJDKDeletable(p, l, user, []string{l.AdminBase})) {
		t.Error("base do usuário não deveria valer no modo admin")
	}
}

func TestRemoveTreeDoesNotFollowLinks(t *testing.T) {
	p, l := setup(t)
	victim := filepath.Join(l.WindowsDir, "importante")
	os.MkdirAll(victim, 0o755)
	os.WriteFile(filepath.Join(victim, "arquivo.dll"), []byte("x"), 0o644)

	jdk := filepath.Join(l.AdminBase, "temurin-21")
	makeJDK(t, jdk, true)
	if err := p.CreateJunction(filepath.Join(jdk, "lib-atalho"), victim); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(jdk, "somente-leitura.txt"), []byte("x"), 0o444)

	if err := RemoveTree(p, jdk); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(jdk); !os.IsNotExist(err) {
		t.Error("a JDK não foi apagada")
	}
	if _, err := os.Stat(filepath.Join(victim, "arquivo.dll")); err != nil {
		t.Error("RemoveTree entrou no atalho e apagou o destino!")
	}
}

func TestDirSize(t *testing.T) {
	p, l := setup(t)
	d := filepath.Join(l.UserBase, "x")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "a"), make([]byte, 100), 0o644)
	os.WriteFile(filepath.Join(d, "b"), make([]byte, 50), 0o644)
	if n := DirSize(p, d); n != 150 {
		t.Errorf("tamanho %d, quer 150", n)
	}
}
