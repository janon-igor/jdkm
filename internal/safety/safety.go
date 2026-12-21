// Package safety reúne as travas que impedem o jdkm de apagar o que não é
// dele. Essas checagens nunca confiam só no banco, que fica numa pasta que
// qualquer programa do usuário pode editar.
package safety

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"jdkm/internal/installer"
	"jdkm/internal/layout"
	"jdkm/internal/platform"
)

// ErrRefused explica por que uma pasta não pode ser apagada.
type ErrRefused struct{ Path, Reason string }

func (e *ErrRefused) Error() string { return fmt.Sprintf("%s: %s", e.Path, e.Reason) }

// CheckJDKDeletable confere as travas antes de apagar uma pasta de JDK:
//   - caminho completo, fora da lista proibida;
//   - filha direta de uma das bases permitidas (allowedBases);
//   - nem ela nem a base são atalhos (junction/link);
//   - tem o marcador .jdkm válido.
func CheckJDKDeletable(p platform.Platform, l *layout.Layout, path string, allowedBases []string) error {
	refuse := func(reason string) error { return &ErrRefused{Path: path, Reason: reason} }
	if !filepath.IsAbs(path) {
		return refuse("não é um caminho completo")
	}
	path = filepath.Clean(path)
	if l.IsForbidden(path) {
		return refuse("é uma pasta protegida")
	}
	var base string
	for _, b := range allowedBases {
		if layout.SamePath(filepath.Dir(path), b) {
			base = b
			break
		}
	}
	if base == "" {
		return refuse("fica fora da pasta base do jdkm")
	}
	if rp, err := p.IsReparsePoint(base); err != nil {
		return refuse("não consegui conferir a pasta base: " + err.Error())
	} else if rp {
		return refuse("a pasta base é um atalho")
	}
	rp, err := p.IsReparsePoint(path)
	if errors.Is(err, os.ErrNotExist) {
		return refuse("a pasta não existe mais")
	} else if err != nil {
		return refuse(err.Error())
	}
	if rp {
		return refuse("é um atalho (junction ou link), não uma pasta real")
	}
	fi, err := os.Lstat(path)
	if err != nil || !fi.IsDir() {
		return refuse("não é uma pasta")
	}
	if _, err := installer.ReadMarker(path); err != nil {
		return refuse("não tem o marcador .jdkm")
	}
	return nil
}

// RemoveTree apaga a pasta e tudo dentro dela sem nunca entrar em atalhos:
// uma junction ou link encontrado no caminho é apagado como atalho, e o
// destino dele fica intacto.
func RemoveTree(p platform.Platform, root string) error {
	rp, err := p.IsReparsePoint(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if rp {
		return p.RemoveLink(root)
	}
	fi, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return removeFile(root, fi)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := RemoveTree(p, filepath.Join(root, e.Name())); err != nil {
			return err
		}
	}
	return os.Remove(root)
}

func removeFile(path string, fi os.FileInfo) error {
	err := os.Remove(path)
	if err != nil && fi.Mode().Perm()&0o200 == 0 {
		// Arquivo somente leitura: o Windows não deixa apagar sem tirar o
		// atributo antes.
		_ = os.Chmod(path, 0o644)
		err = os.Remove(path)
	}
	return err
}

// DirSize soma o tamanho dos arquivos, sem seguir atalhos.
func DirSize(p platform.Platform, root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path != root {
			if rp, _ := p.IsReparsePoint(path); rp {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	return total
}
