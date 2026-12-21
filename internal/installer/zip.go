package installer

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Limits protege contra arquivos zip maliciosos.
type Limits struct {
	MaxTotalBytes int64
	MaxEntries    int
}

// DefaultLimits cabe com folga numa JDK (uma JDK extraída tem ~350 MB).
var DefaultLimits = Limits{MaxTotalBytes: 3 << 30, MaxEntries: 100000}

// ErrUnsafeZip indica um zip com caminho perigoso ou grande demais.
var ErrUnsafeZip = errors.New("o arquivo zip tem conteúdo inseguro")

// cleanEntryName valida o nome de uma entrada do zip e devolve o caminho
// relativo com barras normais. Recusa "..", caminhos absolutos, letras de
// disco e nomes com caracteres de controle.
func cleanEntryName(name string) (string, error) {
	n := strings.ReplaceAll(name, `\`, "/")
	if n == "" || strings.HasPrefix(n, "/") || strings.Contains(n, ":") {
		return "", fmt.Errorf("%w: caminho absoluto %q", ErrUnsafeZip, name)
	}
	for _, r := range n {
		if r < 0x20 {
			return "", fmt.Errorf("%w: nome com caractere de controle", ErrUnsafeZip)
		}
	}
	parts := strings.Split(n, "/")
	out := parts[:0]
	for _, p := range parts {
		switch p {
		case "", ".":
			continue
		case "..":
			return "", fmt.Errorf("%w: entrada com '..' (%q)", ErrUnsafeZip, name)
		}
		if strings.TrimRight(p, ". ") != p {
			// O Windows ignora ponto e espaço no fim do nome; isso abre
			// brecha para colisão de nomes.
			return "", fmt.Errorf("%w: nome terminado em ponto ou espaço (%q)", ErrUnsafeZip, name)
		}
		out = append(out, p)
	}
	return strings.Join(out, "/"), nil
}

// commonTopDir devolve a pasta de topo comum ("jdk-21.0.5+11"), ou "".
func commonTopDir(names []string) string {
	top := ""
	deeper := false
	for _, n := range names {
		if n == "" {
			continue
		}
		first, rest, hasRest := strings.Cut(n, "/")
		if top == "" {
			top = first
		} else if top != first {
			return ""
		}
		if hasRest && rest != "" {
			deeper = true
		}
	}
	if !deeper {
		return ""
	}
	return top
}

// ExtractZip extrai o zip (lido de r) para dest, que não pode existir. A
// pasta de topo única do zip é removida, para dest ficar com bin\, lib\ e o
// arquivo release direto. Em erro, apaga o que extraiu.
func ExtractZip(ctx context.Context, r io.ReaderAt, size int64, dest string, lim Limits) (err error) {
	if _, statErr := os.Lstat(dest); statErr == nil {
		return fmt.Errorf("a pasta de destino já existe: %s", dest)
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsafeZip, err)
	}
	if len(zr.File) > lim.MaxEntries {
		return fmt.Errorf("%w: entradas demais (%d)", ErrUnsafeZip, len(zr.File))
	}

	names := make([]string, len(zr.File))
	for i, f := range zr.File {
		n, err := cleanEntryName(f.Name)
		if err != nil {
			return err
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: atalho dentro do zip (%q)", ErrUnsafeZip, f.Name)
		}
		if mode&(os.ModeDevice|os.ModeNamedPipe|os.ModeSocket|os.ModeCharDevice|os.ModeIrregular) != 0 {
			return fmt.Errorf("%w: entrada especial (%q)", ErrUnsafeZip, f.Name)
		}
		names[i] = n
	}
	strip := commonTopDir(names)

	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dest) // dest acabou de ser criada por nós
		}
	}()

	var total int64
	seen := map[string]bool{}
	for i, f := range zr.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel := names[i]
		if strip != "" {
			rel = strings.TrimPrefix(strings.TrimPrefix(rel, strip), "/")
		}
		if rel == "" {
			continue
		}
		key := strings.ToLower(rel)
		if seen[key] {
			return fmt.Errorf("%w: entrada repetida (%q)", ErrUnsafeZip, f.Name)
		}
		seen[key] = true

		target := filepath.Join(dest, filepath.FromSlash(rel))
		if r, relErr := filepath.Rel(dest, target); relErr != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
			return fmt.Errorf("%w: caminho fora da pasta (%q)", ErrUnsafeZip, f.Name)
		}

		if f.Mode().IsDir() || strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		n, err := extractFile(f, target, lim.MaxTotalBytes-total)
		total += n
		if err != nil {
			return err
		}
	}
	return nil
}

func extractFile(f *zip.File, target string, remaining int64) (int64, error) {
	if remaining <= 0 {
		return 0, fmt.Errorf("%w: conteúdo grande demais", ErrUnsafeZip)
	}
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(rc, remaining+1))
	cerr := out.Close()
	if err != nil {
		return n, err
	}
	if n > remaining {
		return n, fmt.Errorf("%w: conteúdo grande demais", ErrUnsafeZip)
	}
	return n, cerr
}
