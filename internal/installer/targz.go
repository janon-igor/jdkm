package installer

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ErrUnsafeTar indica um tar.gz com caminho perigoso ou grande demais.
var ErrUnsafeTar = errors.New("o arquivo tar.gz tem conteúdo inseguro")

type tarLink struct{ rel, target string }

// ExtractTarGz extrai o tar.gz (lido de r) para dest, que não pode existir.
//
// Todas as entradas precisam ficar numa pasta de topo única
// ("jdk-21.0.5+11"), que é removida. Do modo de cada arquivo só vale a
// permissão de execução. Links simbólicos só entram se forem relativos e
// apontarem para dentro da própria JDK; eles são criados no fim, para
// nenhum arquivo ser gravado através de um link. Links físicos, dispositivos
// e outros tipos são recusados. Em erro, apaga o que extraiu.
func ExtractTarGz(ctx context.Context, r io.Reader, dest string, lim Limits) (err error) {
	if _, statErr := os.Lstat(dest); statErr == nil {
		return fmt.Errorf("a pasta de destino já existe: %s", dest)
	}
	gz, err := gzip.NewReader(bufio.NewReaderSize(r, 1<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsafeTar, err)
	}
	defer gz.Close()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dest) // dest acabou de ser criada por nós
		}
	}()

	var (
		top     string
		total   int64
		entries int
		links   []tarLink
		seen    = map[string]bool{} // true = não é pasta
	)
	tr := tar.NewReader(gz)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrUnsafeTar, err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if entries++; entries > lim.MaxEntries {
			return fmt.Errorf("%w: entradas demais", ErrUnsafeTar)
		}
		name, err := cleanTarName(h.Name)
		if err != nil {
			return err
		}
		if name == "" {
			continue // "./"
		}
		first, rel, _ := strings.Cut(name, "/")
		if top == "" {
			top = first
		}
		if first != top {
			return fmt.Errorf("%w: mais de uma pasta de topo (%q)", ErrUnsafeTar, h.Name)
		}
		if rel == "" {
			if h.Typeflag != tar.TypeDir {
				return fmt.Errorf("%w: arquivo fora da pasta de topo (%q)", ErrUnsafeTar, h.Name)
			}
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))

		if h.Typeflag == tar.TypeDir {
			if seen[rel] {
				return fmt.Errorf("%w: entrada repetida (%q)", ErrUnsafeTar, h.Name)
			}
			seen[rel] = false
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if _, dup := seen[rel]; dup {
			return fmt.Errorf("%w: entrada repetida (%q)", ErrUnsafeTar, h.Name)
		}
		seen[rel] = true
		switch h.Typeflag {
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			perm := os.FileMode(0o644)
			if h.FileInfo().Mode()&0o111 != 0 {
				perm = 0o755
			}
			n, err := writeEntry(tr, target, perm, lim.MaxTotalBytes-total)
			total += n
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := checkLinkTarget(rel, h.Linkname); err != nil {
				return err
			}
			links = append(links, tarLink{rel, h.Linkname})
		default:
			return fmt.Errorf("%w: tipo de entrada não aceito (%q)", ErrUnsafeTar, h.Name)
		}
	}
	if len(seen) == 0 {
		return fmt.Errorf("%w: arquivo vazio", ErrUnsafeTar)
	}
	return createLinks(dest, links)
}

func cleanTarName(name string) (string, error) {
	if strings.Contains(name, `\`) {
		return "", fmt.Errorf("%w: nome com barra invertida (%q)", ErrUnsafeTar, name)
	}
	n, err := cleanEntryName(name)
	if err != nil {
		// cleanEntryName fala de zip; aqui o erro é do tar.
		return "", fmt.Errorf("%w: nome recusado (%q)", ErrUnsafeTar, name)
	}
	return n, nil
}

// checkLinkTarget confere o destino pelo texto: relativo e dentro da JDK.
func checkLinkTarget(rel, target string) error {
	bad := func(why string) error {
		return fmt.Errorf("%w: link %q aponta para %q (%s)", ErrUnsafeTar, rel, target, why)
	}
	if target == "" || strings.HasPrefix(target, "/") || strings.ContainsAny(target, "\\\x00") {
		return bad("só links relativos são aceitos")
	}
	if p := path.Join(path.Dir(rel), target); p == ".." || strings.HasPrefix(p, "../") {
		return bad("fora da JDK")
	}
	return nil
}

// createLinks cria os links e confere, com todos no lugar, para onde cada um
// leva de verdade. Isso pega uma corrente de links que só junta sai da JDK.
func createLinks(dest string, links []tarLink) error {
	if len(links) == 0 {
		return nil
	}
	for _, l := range links {
		at := filepath.Join(dest, filepath.FromSlash(l.rel))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			return err
		}
	}
	for _, l := range links {
		at := filepath.Join(dest, filepath.FromSlash(l.rel))
		if err := os.Symlink(l.target, at); err != nil {
			return fmt.Errorf("%w: link %q: %v", ErrUnsafeTar, l.rel, err)
		}
	}
	root, err := filepath.EvalSymlinks(dest)
	if err != nil {
		return err
	}
	for _, l := range links {
		real, err := filepath.EvalSymlinks(filepath.Join(dest, filepath.FromSlash(l.rel)))
		if err != nil || !strings.HasPrefix(real, root+string(filepath.Separator)) {
			return fmt.Errorf("%w: link %q não leva a um arquivo da própria JDK", ErrUnsafeTar, l.rel)
		}
	}
	return nil
}

func writeEntry(r io.Reader, target string, perm os.FileMode, remaining int64) (int64, error) {
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(r, remaining+1))
	cerr := out.Close()
	if err != nil {
		return n, fmt.Errorf("%w: %v", ErrUnsafeTar, err)
	}
	if n > remaining {
		return n, fmt.Errorf("%w: conteúdo grande demais", ErrUnsafeTar)
	}
	return n, cerr
}
