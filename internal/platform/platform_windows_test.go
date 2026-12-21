//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Estes testes só rodam no Windows e usam as APIs de verdade.

func TestKnownFolders(t *testing.T) {
	p := New()
	for name, f := range map[string]func() (string, error){
		"ProgramFiles": p.ProgramFilesDir, "LocalAppData": p.LocalAppDataDir,
		"Profile": p.UserProfileDir, "Windows": p.WindowsDir,
	} {
		dir, err := f()
		if err != nil || !filepath.IsAbs(dir) {
			t.Errorf("%s: %q %v", name, dir, err)
		}
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s não existe: %v", name, err)
		}
	}
	pf, _ := p.ProgramFilesDir()
	if strings.Contains(strings.ToLower(pf), "(x86)") {
		t.Errorf("devolveu a pasta de 32 bits: %s", pf)
	}
}

func TestJunctionRoundTrip(t *testing.T) {
	p := New()
	dir := t.TempDir()
	target := filepath.Join(dir, "Pasta com espaço e acentuação ção")
	os.MkdirAll(target, 0o755)
	os.WriteFile(filepath.Join(target, "a.txt"), []byte("x"), 0o644)
	link := filepath.Join(dir, "current")

	if err := p.CreateJunction(link, target); err != nil {
		t.Fatal(err)
	}
	rp, err := p.IsReparsePoint(link)
	if err != nil || !rp {
		t.Fatalf("deveria ser reparse point: %v %v", rp, err)
	}
	got, err := p.ReadJunction(link)
	if err != nil || !strings.EqualFold(got, target) {
		t.Fatalf("ReadJunction = %q %v", got, err)
	}
	if b, err := os.ReadFile(filepath.Join(link, "a.txt")); err != nil || string(b) != "x" {
		t.Fatalf("não lê pela junction: %v", err)
	}
	if err := p.RemoveLink(link); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "a.txt")); err != nil {
		t.Fatal("apagar a junction apagou o conteúdo!")
	}
	if err := p.RemoveLink(target); err != ErrNotJunction {
		t.Errorf("RemoveLink numa pasta real deveria recusar, veio %v", err)
	}
	if _, err := p.IsReparsePoint(filepath.Join(dir, "nao-existe")); !os.IsNotExist(err) {
		t.Errorf("caminho inexistente: %v", err)
	}
}

func TestLockFile(t *testing.T) {
	p := New()
	path := filepath.Join(t.TempDir(), "x.lock")
	c, err := p.LockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.LockFile(path); err != ErrLocked {
		t.Errorf("segunda trava: %v", err)
	}
	c.Close()
	c2, err := p.LockFile(path)
	if err != nil {
		t.Errorf("trava depois de soltar: %v", err)
	} else {
		c2.Close()
	}
}

func TestOpenDenyWrite(t *testing.T) {
	p := New()
	path := filepath.Join(t.TempDir(), "z.zip")
	os.WriteFile(path, []byte("abc"), 0o644)
	f, err := p.OpenDenyWrite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if w, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		w.Close()
		t.Error("outro processo conseguiu abrir para escrita")
	}
}

func TestLocalDrive(t *testing.T) {
	p := New()
	ok, err := p.IsLocalFixedDrive(t.TempDir())
	if err != nil || !ok {
		t.Errorf("a pasta temporária deveria estar num disco local: %v %v", ok, err)
	}
	if ok, _ := p.IsLocalFixedDrive(`\\servidor\pasta`); ok {
		t.Error("caminho de rede não é disco local")
	}
	if n, err := p.FreeSpace(t.TempDir()); err != nil || n == 0 {
		t.Errorf("espaço livre: %d %v", n, err)
	}
}
