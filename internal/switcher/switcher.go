// Package switcher troca a JDK ativa reapontando o atalho "current": uma
// junction no Windows, um link simbólico no Linux.
package switcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"jdkm/internal/jdkinfo"
	"jdkm/internal/layout"
	"jdkm/internal/platform"
)

// Target devolve para onde a junction aponta, ou "" se ela não existe.
func Target(p platform.Platform, link string) (string, error) {
	t, err := p.ReadJunction(link)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return t, err
}

// Switch aponta a junction link para jdkDir.
//
// Passos: confere a JDK, cria link.new apontando para ela, apaga a junction
// antiga (só o atalho) e renomeia link.new para link. No Linux, renomeia por
// cima, sem apagar antes. Se link existir e não for um atalho, nada é feito.
func Switch(p platform.Platform, link, jdkDir string) error {
	jdkDir = filepath.Clean(jdkDir)
	if !filepath.IsAbs(jdkDir) {
		return fmt.Errorf("a pasta da JDK precisa ser um caminho completo: %s", jdkDir)
	}
	if !jdkinfo.HasJava(jdkDir, p.Traits()) {
		return fmt.Errorf("a pasta %s não tem %s", jdkDir, javaPath(p))
	}
	if isRP, err := p.IsReparsePoint(jdkDir); err != nil {
		return err
	} else if isRP {
		return fmt.Errorf("a pasta da JDK é um atalho, não uma pasta real: %s", jdkDir)
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}

	// Estado atual do link.
	exists := true
	isRP, err := p.IsReparsePoint(link)
	if errors.Is(err, os.ErrNotExist) {
		exists = false
	} else if err != nil {
		return err
	} else if !isRP {
		return notLink(p, link)
	}

	if !exists {
		return p.CreateJunction(link, jdkDir)
	}

	tmp := link + ".new"
	if rp, err := p.IsReparsePoint(tmp); err == nil {
		if !rp {
			return notLink(p, tmp)
		}
		if err := p.RemoveLink(tmp); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := p.CreateJunction(tmp, jdkDir); err != nil {
		return err
	}
	if p.Traits().Unix {
		// No Linux dá para renomear por cima: o atalho nunca some no meio.
		if err := os.Rename(tmp, link); err != nil {
			_ = p.RemoveLink(tmp)
			return fmt.Errorf("não consegui trocar o atalho: %w", err)
		}
		return nil
	}
	if err := p.RemoveLink(link); err != nil {
		_ = p.RemoveLink(tmp)
		return fmt.Errorf("não consegui trocar a junction (alguma janela está usando a pasta?): %w", err)
	}
	if err := os.Rename(tmp, link); err != nil {
		// Tenta voltar ao estado de antes apontando o link para a JDK nova
		// direto, para não deixar o sistema sem junction.
		if err2 := p.CreateJunction(link, jdkDir); err2 == nil {
			_ = p.RemoveLink(tmp)
			return nil
		}
		return fmt.Errorf("renomear %s: %w", tmp, err)
	}
	return nil
}

// javaPath mostra onde o programa do Java fica dentro da JDK.
func javaPath(p platform.Platform) string {
	if p.Traits().Unix {
		return "bin/" + p.Traits().JavaExe + " com permissão de execução"
	}
	return `bin\` + p.Traits().JavaExe
}

func notLink(p platform.Platform, path string) error {
	if p.Traits().Unix {
		return fmt.Errorf("%s existe e não é um link simbólico; não vou mexer nele", path)
	}
	return fmt.Errorf("%s existe e não é uma junction; não vou mexer nela", path)
}

// Remove apaga a junction, sem tocar na pasta de destino.
func Remove(p platform.Platform, link string) error {
	err := p.RemoveLink(link)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// SameTarget diz se a junction aponta para dir.
func SameTarget(p platform.Platform, link, dir string) bool {
	t, err := Target(p, link)
	return err == nil && t != "" && layout.SamePath(t, dir)
}
