// Package installer baixa, confere e extrai as JDKs.
package installer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"jdkm/internal/netx"
)

// ErrChecksum indica que o SHA-256 do arquivo não bate com o publicado.
var ErrChecksum = errors.New("o checksum SHA-256 não bate")

// Progress recebe bytes baixados e total (total pode ser 0).
type Progress func(done, total int64)

// Download baixa url para dest, conferindo o SHA-256. Se dest já existir com
// o checksum certo, reaproveita. Em erro ou cancelamento, não deixa arquivo
// parcial.
func Download(ctx context.Context, client *http.Client, policy netx.Policy, url, dest, wantSHA string, size int64, progress Progress) error {
	wantSHA = strings.ToLower(strings.TrimSpace(wantSHA))
	if len(wantSHA) != 64 {
		return fmt.Errorf("checksum publicado inválido")
	}
	if err := policy.Check(url); err != nil {
		return err
	}
	if sum, err := FileSHA256(dest); err == nil {
		if sum == wantSHA {
			if progress != nil {
				progress(size, size)
			}
			return nil
		}
		_ = os.Remove(dest)
	}

	part := dest + ".part"
	_ = os.Remove(part)
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(part)
		}
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "jdkm")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("baixar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("baixar: o servidor respondeu %s", resp.Status)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = size
	}
	// Limite: nunca baixar muito mais que o tamanho publicado.
	limit := int64(4 << 30)
	if size > 0 {
		limit = size + 1<<20
	}

	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	w := io.MultiWriter(f, h)
	var done int64
	buf := make([]byte, 256<<10)
	body := io.LimitReader(resp.Body, limit+1)
	for {
		if ctx.Err() != nil {
			f.Close()
			return ctx.Err()
		}
		n, rerr := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			done += int64(n)
			if done > limit {
				f.Close()
				return fmt.Errorf("o arquivo é maior que o tamanho publicado")
			}
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("baixar: %w", rerr)
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != wantSHA {
		return ErrChecksum
	}
	if err := os.Rename(part, dest); err != nil {
		return err
	}
	ok = true
	return nil
}

// FileSHA256 calcula o SHA-256 de um arquivo.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return ReaderSHA256(f)
}

// ReaderSHA256 calcula o SHA-256 de um leitor.
func ReaderSHA256(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
